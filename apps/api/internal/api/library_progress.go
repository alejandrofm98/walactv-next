package api

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"
)

type libraryProgressState struct {
	watched    bool
	hidden     bool
	syncStatus string
	errorCode  string
	sequence   int64
	updatedAt  time.Time
	restarted  bool
	restartAt  time.Time
}

func (a *API) enrichAndDedupeProgress(ctx context.Context, userID string, items []map[string]any) ([]map[string]any, error) {
	enriched, err := a.enrichLibraryProgress(ctx, userID, items)
	if err != nil {
		return nil, err
	}
	sortProgressItems(enriched)
	workKeys, err := a.resolveProgressWorkKeys(ctx, userID, enriched)
	if err != nil {
		return nil, err
	}
	return mergeDuplicateProgressItems(enriched, workKeys), nil
}

func (a *API) enrichLibraryProgress(ctx context.Context, userID string, items []map[string]any) ([]map[string]any, error) {
	keys := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		key, _ := item["contentKey"].(string)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		for _, item := range items {
			delete(item, "_updatedAtKnown")
			if _, ok := item["resolutionStatus"]; !ok {
				item["resolutionStatus"] = "unavailable"
			}
		}
		return items, nil
	}

	states := make(map[string]libraryProgressState, len(keys))
	rows, err := a.cfg.DB.Query(ctx, `SELECT content_key,watched,hidden,trakt_sync_status,trakt_error_code,action_sequence,updated_at,
		restart_at IS NOT NULL,COALESCE(restart_at,'epoch'::timestamptz)
		FROM library_item_state WHERE user_id=$1 AND content_key=ANY($2::text[])`, userID, keys)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var key string
		var state libraryProgressState
		if err := rows.Scan(&key, &state.watched, &state.hidden, &state.syncStatus, &state.errorCode, &state.sequence, &state.updatedAt, &state.restarted, &state.restartAt); err != nil {
			rows.Close()
			return nil, err
		}
		states[key] = state
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	movieLookups := make([]favoriteLookup, 0)
	episodeKeys := make([]string, 0)
	for _, item := range items {
		key, _ := item["contentKey"].(string)
		kind, _ := item["kind"].(string)
		if key == "" {
			continue
		}
		switch kind {
		case "movie":
			movieLookups = append(movieLookups, favoriteLookup{contentKey: key, kind: "movie"})
		case "episode":
			episodeKeys = append(episodeKeys, key)
		}
	}
	destinations := make(map[string]map[string]any, len(keys))
	movieDestinations, err := a.resolveEntryDestinations(ctx, userID, movieLookups)
	if err != nil {
		return nil, err
	}
	for lookup, destination := range movieDestinations {
		destinations[lookup] = destination
	}
	episodeDestinations, err := a.resolveEpisodeDestinations(ctx, userID, episodeKeys)
	if err != nil {
		return nil, err
	}
	for key, destination := range episodeDestinations {
		destinations["episode\x00"+key] = destination
	}

	contentRefs := make(map[string]mediaArtworkRef, len(destinations))
	artRefs := make([]mediaArtworkRef, 0, len(destinations))
	for contentID, destination := range destinations {
		parts := strings.SplitN(contentID, "\x00", 2)
		if len(parts) != 2 {
			continue
		}
		if ref, ok := artworkRefForDestination(parts[0], destination); ok {
			contentRefs[contentID] = ref
			artRefs = append(artRefs, ref)
		}
	}
	artwork := a.lookupMediaArtwork(ctx, userID, artRefs)

	identityKinds := make([]string, 0)
	identityIDs := make([]int64, 0)
	identitySeen := make(map[string]struct{})
	for _, item := range items {
		kind, _ := item["kind"].(string)
		keys, _ := item["identityKeys"].([]string)
		target, id, ok := progressIdentityTMDB(kind, keys)
		if !ok {
			continue
		}
		key := identityArtworkKey(target, id)
		if _, exists := identitySeen[key]; exists {
			continue
		}
		identitySeen[key] = struct{}{}
		identityKinds = append(identityKinds, target)
		identityIDs = append(identityIDs, id)
	}
	identityArtwork := a.lookupIdentityArtwork(ctx, identityKinds, identityIDs)

	enriched := make([]map[string]any, 0, len(items))
	for _, item := range items {
		knownAt, hasKnownAt := item["_updatedAtKnown"].(bool)
		delete(item, "_updatedAtKnown")
		key, _ := item["contentKey"].(string)
		kind, _ := item["kind"].(string)
		if key == "" {
			if _, ok := item["resolutionStatus"]; !ok {
				item["resolutionStatus"] = "unavailable"
			}
			keys, _ := item["identityKeys"].([]string)
			if target, id, ok := progressIdentityTMDB(kind, keys); ok {
				if art, exists := identityArtwork[identityArtworkKey(target, id)]; exists {
					applyArtworkFields(item, art)
				}
			}
			enriched = append(enriched, item)
			continue
		}
		if state, ok := states[key]; ok {
			item["watched"] = state.watched
			item["hidden"] = state.hidden
			item["librarySyncStatus"] = state.syncStatus
			item["librarySyncErrorCode"] = state.errorCode
			item["libraryActionSequence"] = state.sequence
			item["libraryUpdatedAt"] = state.updatedAt
			progressAt, hasProgressAt := progressItemTime(item["updatedAt"])
			if hasKnownAt {
				hasProgressAt = hasProgressAt && knownAt
			}
			newerThanDecision := hasProgressAt && progressAt.After(state.updatedAt)
			if (state.watched || state.hidden) && !newerThanDecision {
				continue
			}
			if state.restarted && (!hasProgressAt || !progressAt.After(state.restartAt)) {
				continue
			}
		} else {
			item["watched"] = false
			item["hidden"] = false
			item["librarySyncStatus"] = "not_applicable"
			item["librarySyncErrorCode"] = ""
			item["libraryActionSequence"] = int64(0)
		}
		if destination, ok := destinations[kind+"\x00"+key]; ok && (kind == "movie" || kind == "episode") {
			item["destination"] = destination
			item["resolutionStatus"] = "exact"
		} else if status, ok := item["resolutionStatus"].(string); !ok || status != "ambiguous" {
			item["resolutionStatus"] = "unavailable"
		}
		if ref, ok := contentRefs[kind+"\x00"+key]; ok {
			if art, exists := artwork[mediaArtworkKey(ref.sourceID, ref.kind, ref.itemID)]; exists {
				applyArtworkFields(item, art)
			}
		}
		if _, hasPoster := item["posterUrl"]; !hasPoster {
			if _, hasBackdrop := item["backdropUrl"]; !hasBackdrop {
				keys, _ := item["identityKeys"].([]string)
				if target, id, ok := progressIdentityTMDB(kind, keys); ok {
					if art, exists := identityArtwork[identityArtworkKey(target, id)]; exists {
						applyArtworkFields(item, art)
					}
				}
			}
		}
		enriched = append(enriched, item)
	}
	return enriched, nil
}

func progressItemTime(value any) (time.Time, bool) {
	switch timestamp := value.(type) {
	case time.Time:
		return timestamp, !timestamp.IsZero()
	case string:
		parsed, err := time.Parse(time.RFC3339Nano, timestamp)
		return parsed, err == nil
	default:
		return time.Time{}, false
	}
}

func sortProgressItems(items []map[string]any) {
	sort.SliceStable(items, func(i, j int) bool {
		left, _ := progressItemTime(items[i]["updatedAt"])
		right, _ := progressItemTime(items[j]["updatedAt"])
		if !left.Equal(right) {
			return left.After(right)
		}
		return progressItemRank(items[i]) > progressItemRank(items[j])
	})
}

func progressItemRank(item map[string]any) int {
	score := 0
	if destination, ok := item["destination"].(map[string]any); ok && len(destination) > 0 {
		score += 2
	}
	if status, _ := item["resolutionStatus"].(string); status == "exact" {
		score += 2
	}
	if key, _ := item["contentKey"].(string); key != "" {
		score++
	}
	return score
}

// progressWorkKeyFromIdentity normalizes an IMDb/TMDB identity key to the work
// (series or movie) it belongs to, removing the episode season/episode suffix.
func progressWorkKeyFromIdentity(value string) string {
	key := strings.ToLower(strings.TrimSpace(value))
	if !strings.HasPrefix(key, "imdb:") && !strings.HasPrefix(key, "tmdb:") {
		return ""
	}
	if i := strings.LastIndexByte(key, ':'); i > 0 && isEpisodeIdentityTail(key[i+1:]) {
		key = key[:i]
	}
	if key == "imdb:" || key == "tmdb:" {
		return ""
	}
	return key
}

func isEpisodeIdentityTail(value string) bool {
	if len(value) < 4 || value[0] != 's' {
		return false
	}
	i := 1
	for i < len(value) && value[i] >= '0' && value[i] <= '9' {
		i++
	}
	if i == 1 || i >= len(value)-1 || value[i] != 'e' {
		return false
	}
	for j := i + 1; j < len(value); j++ {
		if value[j] < '0' || value[j] > '9' {
			return false
		}
	}
	return true
}

func identityKeysOf(item map[string]any) []string {
	switch keys := item["identityKeys"].(type) {
	case []string:
		return keys
	case []any:
		out := make([]string, 0, len(keys))
		for _, raw := range keys {
			if value, ok := raw.(string); ok && value != "" {
				out = append(out, value)
			}
		}
		return out
	default:
		return nil
	}
}

func nonEmptyProgressString(item map[string]any, field string) string {
	value, _ := item[field].(string)
	return strings.TrimSpace(value)
}

func (a *API) resolveProgressWorkKeys(ctx context.Context, userID string, items []map[string]any) (map[int][]string, error) {
	sets := make(map[int]map[string]struct{}, len(items))
	add := func(index int, value string) {
		key := progressWorkKeyFromIdentity(value)
		if key == "" {
			return
		}
		if sets[index] == nil {
			sets[index] = make(map[string]struct{})
		}
		sets[index][key] = struct{}{}
	}
	for index, item := range items {
		for _, key := range identityKeysOf(item) {
			add(index, key)
		}
	}
	if a.cfg.DB != nil {
		episodeItems := make(map[string][]int)
		movieItems := make(map[string][]int)
		for index, item := range items {
			key := nonEmptyProgressString(item, "contentKey")
			if key == "" {
				continue
			}
			switch nonEmptyProgressString(item, "kind") {
			case "episode":
				episodeItems[key] = append(episodeItems[key], index)
			case "movie":
				movieItems[key] = append(movieItems[key], index)
			}
		}
		if len(episodeItems) > 0 {
			keys := make([]string, 0, len(episodeItems))
			for key := range episodeItems {
				keys = append(keys, key)
			}
			rows, err := a.cfg.DB.Query(ctx, `SELECT DISTINCT ON (req.key) req.key,COALESCE(parent.title,''),COALESCE(r.imdb_id,''),COALESCE(r.canonical_id,0)
				FROM unnest($2::text[]) AS req(key)
				JOIN source_catalogs c ON c.catalog_key='episode-key:'||req.key
				JOIN sources s ON s.id=c.source_id AND s.user_id=$1
				JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
				JOIN source_catalog_entries parent ON parent.source_id=s.id AND parent.generation=cs.active_generation AND parent.kind='series' AND parent.id=c.payload->>'seriesId'
				LEFT JOIN tmdb_item_resolutions r ON r.user_id=$1 AND r.source_id=s.id AND r.kind='series' AND r.item_id=c.payload->>'seriesId' AND r.status='resolved'
				WHERE (c.payload->>'seriesId') ~ '^[0-9]{1,32}$'
				ORDER BY req.key,s.id,parent.id`, userID, keys)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var key, seriesTitle, imdb string
				var tmdb int64
				if err := rows.Scan(&key, &seriesTitle, &imdb, &tmdb); err != nil {
					rows.Close()
					return nil, err
				}
				for _, index := range episodeItems[key] {
					item := items[index]
					if nonEmptyProgressString(item, "source") == "local" && seriesTitle != "" {
						catalogTitle := nonEmptyProgressString(item, "catalogTitle")
						if catalogTitle == "" || catalogTitle == nonEmptyProgressString(item, "title") {
							item["catalogTitle"] = seriesTitle
						}
					}
					if imdb != "" {
						add(index, "imdb:"+imdb)
					}
					if tmdb > 0 {
						add(index, "tmdb:"+strconv.FormatInt(tmdb, 10))
					}
				}
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			rows.Close()
		}
		if len(movieItems) > 0 {
			keys := make([]string, 0, len(movieItems))
			for key := range movieItems {
				keys = append(keys, key)
			}
			rows, err := a.cfg.DB.Query(ctx, `SELECT DISTINCT ON (req.key) req.key,COALESCE(r.imdb_id,e.imdb_id,''),COALESCE(r.canonical_id,e.tmdb_id,0)
				FROM unnest($2::text[]) AS req(key)
				JOIN sources s ON s.user_id=$1
				JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
				JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation AND e.kind='movie' AND e.content_key=req.key
				LEFT JOIN tmdb_item_resolutions r ON r.user_id=$1 AND r.source_id=s.id AND r.kind='movie' AND r.item_id=e.id AND r.status='resolved'
				ORDER BY req.key,s.id,e.id`, userID, keys)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var key, imdb string
				var tmdb int64
				if err := rows.Scan(&key, &imdb, &tmdb); err != nil {
					rows.Close()
					return nil, err
				}
				for _, index := range movieItems[key] {
					if imdb != "" {
						add(index, "imdb:"+imdb)
					}
					if tmdb > 0 {
						add(index, "tmdb:"+strconv.FormatInt(tmdb, 10))
					}
				}
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			rows.Close()
		}
	}
	out := make(map[int][]string, len(sets))
	for index, set := range sets {
		keys := make([]string, 0, len(set))
		for key := range set {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out[index] = keys
	}
	return out, nil
}

func mergeDuplicateProgressItems(items []map[string]any, workKeys map[int][]string) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	owner := make(map[string]int)
	for index, item := range items {
		keys := workKeys[index]
		winner := -1
		for _, key := range keys {
			if existing, ok := owner[key]; ok {
				winner = existing
				break
			}
		}
		if winner < 0 {
			out = append(out, item)
			winner = len(out) - 1
		} else {
			mergeMissingProgressFields(out[winner], item)
		}
		for _, key := range keys {
			owner[key] = winner
		}
	}
	return out
}

func mergeMissingProgressFields(target, duplicate map[string]any) {
	for _, field := range []string{"posterUrl", "backdropUrl", "imageUrl"} {
		if nonEmptyProgressString(target, field) == "" && nonEmptyProgressString(duplicate, field) != "" {
			target[field] = duplicate[field]
		}
	}
	if nonEmptyProgressString(target, "contentKey") == "" {
		if duplicateKey := nonEmptyProgressString(duplicate, "contentKey"); duplicateKey != "" {
			target["contentKey"] = duplicateKey
			for _, field := range []string{"destination", "resolutionStatus"} {
				if value, ok := duplicate[field]; ok {
					target[field] = value
				}
			}
		}
	} else if nonEmptyProgressString(target, "contentKey") == nonEmptyProgressString(duplicate, "contentKey") {
		if _, ok := target["destination"]; !ok {
			if value, ok := duplicate["destination"]; ok {
				target["destination"] = value
			}
		}
		if status, _ := target["resolutionStatus"].(string); status != "exact" {
			if value, _ := duplicate["resolutionStatus"].(string); value == "exact" {
				target["resolutionStatus"] = value
			}
		}
	}
	catalogTitle := nonEmptyProgressString(target, "catalogTitle")
	if catalogTitle == "" || catalogTitle == nonEmptyProgressString(target, "title") {
		if duplicateTitle := nonEmptyProgressString(duplicate, "catalogTitle"); duplicateTitle != "" && duplicateTitle != nonEmptyProgressString(duplicate, "title") {
			target["catalogTitle"] = duplicateTitle
		}
	}
	if len(identityKeysOf(target)) == 0 {
		if keys := identityKeysOf(duplicate); len(keys) > 0 {
			target["identityKeys"] = keys
		}
	}
}
