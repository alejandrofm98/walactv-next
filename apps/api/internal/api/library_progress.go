package api

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// activeEpisodeResolutionCondition accepts a verified episode mapping from an
// earlier catalog generation when its series resolution still matches the
// active series entry. M3U catalogs persist episodes per generation, so a
// previous-generation mapping must still exist in the active generation;
// Xtream episode lists are validated from the provider when playback or
// resume requests them.
func activeEpisodeResolutionCondition(erAlias, sourceExpr, seriesExpr, episodeExpr, activeGenerationExpr string) string {
	return `(` + erAlias + `.generation=` + activeGenerationExpr + ` OR EXISTS (SELECT 1 FROM source_catalog_episodes sce WHERE sce.source_id=` + sourceExpr + ` AND sce.generation=` + activeGenerationExpr + ` AND sce.series_id=` + seriesExpr + ` AND sce.id=` + episodeExpr + `) OR NOT EXISTS (SELECT 1 FROM source_catalog_episodes sce WHERE sce.source_id=` + sourceExpr + `))`
}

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
	items, err := a.attachNextUpProgress(ctx, userID, items)
	if err != nil {
		return nil, err
	}
	enriched, err := a.enrichLibraryProgress(ctx, userID, items)
	if err != nil {
		return nil, err
	}
	sortProgressItems(enriched)
	workKeys, err := a.resolveProgressWorkKeys(ctx, userID, enriched)
	if err != nil {
		return nil, err
	}
	enriched, workKeys = filterNextUpProgress(enriched, workKeys)
	attachProgressIdentityKeys(enriched, workKeys)
	merged := mergeDuplicateProgressItems(enriched, workKeys)
	a.prioritizeAutomaticIdentityForProgress(ctx, userID, merged)
	for _, item := range merged {
		delete(item, "_presentationYear")
	}
	return merged, nil
}

func (a *API) enrichLibraryProgress(ctx context.Context, userID string, items []map[string]any) ([]map[string]any, error) {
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
	destinations := make(map[string]map[string]any)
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
	// Local progress created before a catalog refresh can keep an obsolete
	// content_key. Reassociate only exact, verified catalog identities while
	// preserving the old row when the catalog is transiently unavailable.
	a.reassociateStaleProgress(ctx, userID, items, destinations)

	keys := make([]string, 0, len(items)*2)
	seen := make(map[string]struct{}, len(items)*2)
	for _, item := range items {
		for _, field := range []string{"contentKey", "_originalContentKey"} {
			key, _ := item[field].(string)
			if key == "" {
				continue
			}
			if _, ok := seen[key]; !ok {
				seen[key] = struct{}{}
				keys = append(keys, key)
			}
		}
	}
	if len(keys) == 0 {
		for _, item := range items {
			delete(item, "_updatedAtKnown")
			delete(item, "_originalContentKey")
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
		originalKey, _ := item["_originalContentKey"].(string)
		delete(item, "_originalContentKey")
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
		state, hasState := states[key]
		if !hasState && originalKey != "" {
			state, hasState = states[originalKey]
		}
		if hasState {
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
			rows, err := a.cfg.DB.Query(ctx, `WITH active_sources AS MATERIALIZED (
					SELECT s.id AS source_id,s.user_id,cs.active_generation AS generation
					FROM sources s
					JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
					WHERE s.user_id=$1
				), req_rows AS MATERIALIZED (
					SELECT req.key,c.source_id,s.user_id,s.generation,c.payload->>'seriesId' AS series_id
					FROM unnest($2::text[]) AS req(key)
					JOIN source_catalogs c ON c.catalog_key='episode-key:'||req.key
					JOIN active_sources s ON s.source_id=c.source_id
					UNION
					SELECT req.key,se.source_id,s.user_id,s.generation,se.series_id
					FROM unnest($2::text[]) AS req(key)
					JOIN source_catalog_episodes se ON se.content_key=req.key
					JOIN active_sources s ON s.source_id=se.source_id AND s.generation=se.generation
				)
				SELECT DISTINCT ON (req.key) req.key,parent.title,parent.release_year,parent.tmdb_id,parent.imdb_id,
					r.fingerprint,r.status,r.canonical_id,r.imdb_id,r.canonical_year,r.expires_at,r.external_ids_checked
				FROM req_rows req
				JOIN source_catalog_entries parent ON parent.source_id=req.source_id AND parent.generation=req.generation AND parent.kind='series' AND parent.id=req.series_id
				LEFT JOIN tmdb_item_resolutions r ON r.user_id=req.user_id AND r.source_id=req.source_id AND r.kind='series' AND r.item_id=parent.id
				WHERE req.series_id ~ '^[0-9]{1,32}$'
				ORDER BY req.key,req.source_id,parent.id`, userID, keys)
			if err != nil {
				return nil, err
			}
			now := time.Now()
			for rows.Next() {
				var key, seriesTitle string
				var parentYear *int
				var parentTMDB *int64
				var parentIMDB *string
				var fingerprint, resStatus, resIMDB *string
				var canonicalID *int64
				var canonicalYear *int
				var expiresAt *time.Time
				var externalChecked *bool
				if err := rows.Scan(&key, &seriesTitle, &parentYear, &parentTMDB, &parentIMDB, &fingerprint, &resStatus, &canonicalID, &resIMDB, &canonicalYear, &expiresAt, &externalChecked); err != nil {
					rows.Close()
					return nil, err
				}
				var tmdb int64
				imdb := ""
				resolved := resStatus != nil && *resStatus == "resolved" && externalChecked != nil && *externalChecked && expiresAt != nil && expiresAt.After(now) && fingerprint != nil && *fingerprint == metadataFingerprint(seriesTitle, parentYear, parentTMDB, parentIMDB) && (parentYear == nil || canonicalYear == nil || *parentYear == *canonicalYear)
				if resolved && canonicalID != nil && *canonicalID > 0 {
					tmdb = *canonicalID
				} else if resolved && resIMDB != nil && imdbPattern.MatchString(*resIMDB) {
					imdb = *resIMDB
				}
				if (!resolved || (tmdb == 0 && imdb == "")) && parentTMDB != nil && *parentTMDB > 0 {
					tmdb = *parentTMDB
				}
				if imdb == "" && parentIMDB != nil && imdbPattern.MatchString(*parentIMDB) {
					imdb = *parentIMDB
				}
				if resolved && resIMDB != nil && imdbPattern.MatchString(*resIMDB) {
					imdb = *resIMDB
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
			rows, err := a.cfg.DB.Query(ctx, `SELECT DISTINCT ON (req.key) req.key,e.title,e.release_year,e.tmdb_id,e.imdb_id,
					r.fingerprint,r.status,r.canonical_id,r.imdb_id,r.canonical_year,r.expires_at,r.external_ids_checked
				FROM unnest($2::text[]) AS req(key)
				JOIN sources s ON s.user_id=$1
				JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
				JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation AND e.kind='movie' AND e.content_key=req.key
				LEFT JOIN tmdb_item_resolutions r ON r.user_id=$1 AND r.source_id=s.id AND r.kind='movie' AND r.item_id=e.id
				ORDER BY req.key,s.id,e.id`, userID, keys)
			if err != nil {
				return nil, err
			}
			now := time.Now()
			for rows.Next() {
				var key, title string
				var parentYear *int
				var providerTMDB *int64
				var providerIMDB *string
				var fingerprint, resStatus, resIMDB *string
				var canonicalID *int64
				var canonicalYear *int
				var expiresAt *time.Time
				var externalChecked *bool
				if err := rows.Scan(&key, &title, &parentYear, &providerTMDB, &providerIMDB, &fingerprint, &resStatus, &canonicalID, &resIMDB, &canonicalYear, &expiresAt, &externalChecked); err != nil {
					rows.Close()
					return nil, err
				}
				var tmdb int64
				imdb := ""
				resolved := resStatus != nil && *resStatus == "resolved" && externalChecked != nil && *externalChecked && expiresAt != nil && expiresAt.After(now) && fingerprint != nil && *fingerprint == metadataFingerprint(title, parentYear, providerTMDB, providerIMDB) && (parentYear == nil || canonicalYear == nil || *parentYear == *canonicalYear)
				if resolved && canonicalID != nil && *canonicalID > 0 {
					tmdb = *canonicalID
				}
				if resolved && resIMDB != nil && imdbPattern.MatchString(*resIMDB) {
					imdb = *resIMDB
				}
				if (!resolved || (tmdb == 0 && imdb == "")) && providerTMDB != nil && *providerTMDB > 0 {
					tmdb = *providerTMDB
				}
				if imdb == "" && providerIMDB != nil && imdbPattern.MatchString(*providerIMDB) {
					imdb = *providerIMDB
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

func resultInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int32:
		return int(v), true
	case int64:
		return int(v), true
	case float64:
		if v == float64(int(v)) {
			return int(v), true
		}
	}
	return 0, false
}

func progressEpisodeIdentityCoordinates(value string) (int, int, bool) {
	key := strings.ToLower(strings.TrimSpace(value))
	if !strings.HasPrefix(key, "imdb:") && !strings.HasPrefix(key, "tmdb:") {
		return 0, 0, false
	}
	i := strings.LastIndexByte(key, ':')
	if i <= 0 {
		return 0, 0, false
	}
	tail := key[i+1:]
	if !isEpisodeIdentityTail(tail) {
		return 0, 0, false
	}
	e := strings.IndexByte(tail, 'e')
	if e <= 0 {
		return 0, 0, false
	}
	season, sErr := strconv.Atoi(tail[1:e])
	episode, eErr := strconv.Atoi(tail[e+1:])
	if sErr != nil || eErr != nil {
		return 0, 0, false
	}
	return season, episode, true
}

// progressEpisodeCoordinates extracts the exact episode identity from an
// authorized destination, Trakt-style identity keys or catalog episode titles.
func progressEpisodeCoordinates(item map[string]any) (int, int, bool) {
	if destination, ok := item["destination"].(map[string]any); ok {
		season, seasonOK := resultInt(destination["season"])
		episode, episodeOK := resultInt(destination["episode"])
		if seasonOK && episodeOK {
			return season, episode, true
		}
	}
	for _, key := range identityKeysOf(item) {
		if season, episode, ok := progressEpisodeIdentityCoordinates(key); ok {
			return season, episode, true
		}
	}
	for _, field := range []string{"title", "catalogTitle"} {
		if marker, ok := findM3UEpisode(nonEmptyProgressString(item, field)); ok {
			return marker.Season, marker.Episode, true
		}
	}
	return 0, 0, false
}

func progressSeriesIdentity(raw string) (string, *int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil, false
	}
	seriesRaw := raw
	if marker, ok := findM3UEpisode(raw); ok {
		seriesRaw = strings.TrimSpace(strings.Trim(raw[:marker.Start], " -_|:.,·"))
	}
	if seriesRaw == "" {
		return "", nil, false
	}
	clean, year, conflict := prepareIdentitySearch(seriesRaw, nil)
	if conflict || clean == "" {
		return "", nil, false
	}
	return clean, year, true
}

// progressPresentationKey is a strict fallback for presentation-only
// deduplication when one side lacks a work key. It only matches an exact
// normalized title/year (or title/year/season/episode) and never authorizes
// playback.
func progressPresentationKey(item map[string]any) string {
	kind := nonEmptyProgressString(item, "kind")
	switch kind {
	case "movie":
		for _, field := range []string{"catalogTitle", "title"} {
			raw := nonEmptyProgressString(item, field)
			if raw == "" {
				continue
			}
			clean, year, conflict := prepareIdentitySearch(raw, nil)
			if conflict || clean == "" {
				continue
			}
			if year == nil {
				if override, ok := resultInt(item["_presentationYear"]); ok && override > 0 {
					v := override
					year = &v
				}
			}
			if year == nil {
				continue
			}
			return "movie:" + clean + ":" + strconv.Itoa(*year)
		}
	case "episode":
		season, episode, ok := progressEpisodeCoordinates(item)
		if !ok {
			return ""
		}
		for _, field := range []string{"catalogTitle", "title"} {
			clean, year, ok := progressSeriesIdentity(nonEmptyProgressString(item, field))
			if !ok {
				continue
			}
			if year == nil {
				if override, ok := resultInt(item["_presentationYear"]); ok && override > 0 {
					v := override
					year = &v
				}
			}
			if year == nil {
				continue
			}
			return "episode:" + clean + ":" + strconv.Itoa(*year) + ":" + strconv.Itoa(season) + ":" + strconv.Itoa(episode)
		}
	}
	return ""
}

func progressItemsMergeCompatible(item map[string]any, itemPresentation string, itemKeys []string, existing map[string]any, existingPresentation string, existingKeys []string) bool {
	kind := nonEmptyProgressString(item, "kind")
	if kind == "" || kind != nonEmptyProgressString(existing, "kind") {
		return false
	}
	if key := nonEmptyProgressString(item, "contentKey"); key != "" && key == nonEmptyProgressString(existing, "contentKey") {
		return true
	}
	shared := false
	for _, left := range itemKeys {
		for _, right := range existingKeys {
			if left == right {
				shared = true
				break
			}
		}
		if shared {
			break
		}
	}
	switch kind {
	case "episode":
		season, episode, ok := progressEpisodeCoordinates(item)
		otherSeason, otherEpisode, otherOK := progressEpisodeCoordinates(existing)
		if !ok || !otherOK || season != otherSeason || episode != otherEpisode {
			return false
		}
		return shared || itemPresentation != "" && itemPresentation == existingPresentation
	case "movie":
		if shared {
			return true
		}
		return itemPresentation != "" && itemPresentation == existingPresentation
	default:
		return false
	}
}

func mergeDuplicateProgressItems(items []map[string]any, workKeys map[int][]string) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	outKeys := make([][]string, 0, len(items))
	outPresentation := make([]string, 0, len(items))
	owners := map[string][]int{}
	presentationOwners := map[string][]int{}
	addOwner := func(owner map[string][]int, key string, index int) {
		if key == "" {
			return
		}
		for _, existing := range owner[key] {
			if existing == index {
				return
			}
		}
		owner[key] = append(owner[key], index)
	}
	for index, item := range items {
		keys := workKeys[index]
		presentation := progressPresentationKey(item)
		candidateSet := map[int]struct{}{}
		for _, key := range keys {
			for _, owner := range owners[key] {
				candidateSet[owner] = struct{}{}
			}
		}
		if presentation != "" {
			for _, owner := range presentationOwners[presentation] {
				candidateSet[owner] = struct{}{}
			}
		}
		candidates := make([]int, 0, len(candidateSet))
		for candidate := range candidateSet {
			candidates = append(candidates, candidate)
		}
		sort.Ints(candidates)
		winner := -1
		for _, candidate := range candidates {
			if progressItemsMergeCompatible(item, presentation, keys, out[candidate], outPresentation[candidate], outKeys[candidate]) {
				winner = candidate
				break
			}
		}
		if winner < 0 {
			out = append(out, item)
			outKeys = append(outKeys, keys)
			outPresentation = append(outPresentation, presentation)
			winner = len(out) - 1
		} else {
			mergeMissingProgressFields(out[winner], item)
		}
		for _, key := range keys {
			addOwner(owners, key, winner)
		}
		addOwner(presentationOwners, presentation, winner)
	}
	return out
}

func progressHasExactDestination(item map[string]any) bool {
	if status, _ := item["resolutionStatus"].(string); status != "exact" || nonEmptyProgressString(item, "contentKey") == "" {
		return false
	}
	destination, ok := item["destination"].(map[string]any)
	return ok && len(destination) > 0
}

func mergeMissingProgressFields(target, duplicate map[string]any) {
	for _, field := range []string{"posterUrl", "backdropUrl", "imageUrl"} {
		if nonEmptyProgressString(target, field) == "" && nonEmptyProgressString(duplicate, field) != "" {
			target[field] = duplicate[field]
		}
	}
	targetExact := progressHasExactDestination(target)
	duplicateExact := progressHasExactDestination(duplicate)
	if !targetExact && duplicateExact {
		for _, field := range []string{"contentKey", "destination", "resolutionStatus"} {
			if value, ok := duplicate[field]; ok {
				target[field] = value
			}
		}
	} else if nonEmptyProgressString(target, "contentKey") == "" {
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
	keys := identityKeysOf(target)
	if len(keys) == 0 {
		if duplicateKeys := identityKeysOf(duplicate); len(duplicateKeys) > 0 {
			target["identityKeys"] = duplicateKeys
		}
	} else if duplicateKeys := identityKeysOf(duplicate); len(duplicateKeys) > 0 {
		seen := make(map[string]struct{}, len(keys)+len(duplicateKeys))
		for _, key := range keys {
			seen[key] = struct{}{}
		}
		merged := append([]string(nil), keys...)
		for _, key := range duplicateKeys {
			if _, ok := seen[key]; !ok {
				seen[key] = struct{}{}
				merged = append(merged, key)
			}
		}
		if len(merged) != len(keys) {
			target["identityKeys"] = merged
		}
	}
}

type progressWorkIdentity struct {
	tmdb    int64
	hasTMDB bool
	imdb    string
	hasIMDB bool
	set     bool
}

// accepts merges verified external IDs conservatively: candidates must share
// at least one non-empty ID and may never contradict a known ID.
func (w *progressWorkIdentity) accepts(tmdb *int64, imdb *string) (bool, bool) {
	hasTMDB := tmdb != nil && *tmdb > 0
	imdbValue := ""
	if imdb != nil && imdbPattern.MatchString(*imdb) {
		imdbValue = *imdb
	}
	hasIMDB := imdbValue != ""
	if !hasTMDB && !hasIMDB {
		return false, false
	}
	if !w.set {
		w.tmdb, w.hasTMDB = 0, false
		if hasTMDB {
			w.tmdb, w.hasTMDB = *tmdb, true
		}
		w.imdb, w.hasIMDB = "", false
		if hasIMDB {
			w.imdb, w.hasIMDB = imdbValue, true
		}
		w.set = true
		return true, true
	}
	shared := hasTMDB && w.hasTMDB && *tmdb == w.tmdb || hasIMDB && w.hasIMDB && imdbValue == w.imdb
	if !shared {
		return false, true
	}
	if hasTMDB {
		if w.hasTMDB && w.tmdb != *tmdb {
			return false, true
		}
		w.tmdb, w.hasTMDB = *tmdb, true
	}
	if hasIMDB {
		if w.hasIMDB && w.imdb != imdbValue {
			return false, true
		}
		w.imdb, w.hasIMDB = imdbValue, true
	}
	return true, true
}

func (w *progressWorkIdentity) keys(suffix string) []string {
	keys := make([]string, 0, 2)
	if w.hasIMDB {
		keys = append(keys, "imdb:"+w.imdb+suffix)
	}
	if w.hasTMDB {
		keys = append(keys, "tmdb:"+strconv.FormatInt(w.tmdb, 10)+suffix)
	}
	return keys
}

func addProgressIdentityKeys(item map[string]any, extra []string) {
	if len(extra) == 0 {
		return
	}
	existing := identityKeysOf(item)
	seen := make(map[string]struct{}, len(existing)+len(extra))
	merged := append([]string(nil), existing...)
	for _, key := range existing {
		seen[key] = struct{}{}
	}
	for _, key := range extra {
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		merged = append(merged, key)
	}
	if len(merged) > 0 {
		item["identityKeys"] = merged
	}
}

// attachProgressIdentityKeys exposes the verified work identities resolved for
// each progress row so the player can resume another catalog version of the
// same movie or episode. Episode identities always carry their exact season
// and episode suffix; an unsuffixed series key must never match another episode.
func attachProgressIdentityKeys(items []map[string]any, workKeys map[int][]string) {
	for index, item := range items {
		keys := workKeys[index]
		if len(keys) == 0 {
			continue
		}
		switch nonEmptyProgressString(item, "kind") {
		case "movie":
			addProgressIdentityKeys(item, keys)
		case "episode":
			season, episode, ok := progressEpisodeCoordinates(item)
			if !ok {
				continue
			}
			suffix := fmt.Sprintf(":s%02de%02d", season, episode)
			exact := make([]string, 0, len(keys))
			for _, key := range keys {
				if strings.HasPrefix(key, "imdb:") || strings.HasPrefix(key, "tmdb:") {
					exact = append(exact, key+suffix)
				}
			}
			addProgressIdentityKeys(item, exact)
		}
	}
}

type progressIdentityTarget struct {
	kind        string
	title       string
	phrase      string
	year        *int
	season      int
	episode     int
	hasEpisodes bool
}

func progressIdentityTargetFor(item map[string]any) (progressIdentityTarget, bool) {
	kind := nonEmptyProgressString(item, "kind")
	switch kind {
	case "movie":
		var clean string
		var year *int
		for _, field := range []string{"title", "catalogTitle"} {
			raw := nonEmptyProgressString(item, field)
			if raw == "" {
				continue
			}
			candidate, candidateYear, conflict := prepareIdentitySearch(raw, nil)
			if conflict || candidate == "" {
				continue
			}
			if candidateYear != nil {
				clean, year = candidate, candidateYear
				break
			}
			if clean == "" {
				clean, year = candidate, candidateYear
			}
		}
		if clean == "" {
			return progressIdentityTarget{}, false
		}
		if year == nil {
			if override, ok := resultInt(item["_presentationYear"]); ok && override > 0 {
				v := override
				year = &v
			}
		}
		phrase := normalizeCatalogSearch(clean)
		if len(phrase) < 2 {
			return progressIdentityTarget{}, false
		}
		return progressIdentityTarget{kind: "movie", title: clean, phrase: phrase, year: year}, true
	case "episode":
		season, episode, ok := progressEpisodeCoordinates(item)
		if !ok {
			return progressIdentityTarget{}, false
		}
		var clean string
		var year *int
		for _, field := range []string{"catalogTitle", "title"} {
			if candidate, candidateYear, ok := progressSeriesIdentity(nonEmptyProgressString(item, field)); ok {
				clean, year = candidate, candidateYear
				break
			}
		}
		if clean == "" {
			return progressIdentityTarget{}, false
		}
		if year == nil {
			if override, ok := resultInt(item["_presentationYear"]); ok && override > 0 {
				v := override
				year = &v
			}
		}
		phrase := normalizeCatalogSearch(clean)
		if len(phrase) < 2 {
			return progressIdentityTarget{}, false
		}
		return progressIdentityTarget{kind: "series", title: clean, phrase: phrase, year: year, season: season, episode: episode, hasEpisodes: true}, true
	default:
		return progressIdentityTarget{}, false
	}
}

type movieReassociationCandidate struct {
	sourceID, sourceStatus, entryID, title, contentKey, language, titleSearch string
	releaseYear                                                               *int
	tmdbID                                                                    *int64
	imdbID                                                                    *string
	fingerprint                                                               string
	canonicalID                                                               *int64
	resolvedIMDB                                                              *string
	canonicalYear                                                             *int
	expiresAt                                                                 time.Time
}

func (a *API) findProgressMovieReassociation(ctx context.Context, userID string, target progressIdentityTarget) (dest map[string]any, newKey string, identity progressWorkIdentity, presentationYear *int, ready bool, found bool) {
	if a.cfg.DB == nil {
		return nil, "", identity, nil, false, false
	}
	rows, err := a.cfg.DB.Query(ctx, `SELECT s.id,cs.status,e.id,e.title,e.release_year,e.tmdb_id,e.imdb_id,e.content_key,e.language,e.title_search,
			r.fingerprint,r.canonical_id,r.imdb_id,r.canonical_year,r.expires_at
		FROM sources s
		JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
		JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation AND e.kind='movie'
		JOIN tmdb_item_resolutions r ON r.user_id=$1 AND r.source_id=s.id AND r.kind='movie' AND r.item_id=e.id
		WHERE s.user_id=$1 AND e.title_search LIKE '%'||$2||'%'
			AND r.status='resolved' AND r.external_ids_checked=true AND r.expires_at>now()
		ORDER BY CASE e.language WHEN 'es-es' THEN 0 WHEN 'es-419' THEN 1 WHEN 'es' THEN 2 WHEN 'und' THEN 3 ELSE 4 END,e.title_search,e.id,s.id
		LIMIT 500`, userID, target.phrase)
	if err != nil {
		return nil, "", identity, nil, false, false
	}
	defer rows.Close()
	now := time.Now()
	var chosen *movieReassociationCandidate
	for rows.Next() {
		var c movieReassociationCandidate
		if rows.Scan(&c.sourceID, &c.sourceStatus, &c.entryID, &c.title, &c.releaseYear, &c.tmdbID, &c.imdbID, &c.contentKey, &c.language, &c.titleSearch,
			&c.fingerprint, &c.canonicalID, &c.resolvedIMDB, &c.canonicalYear, &c.expiresAt) != nil {
			return nil, "", identity, nil, false, false
		}
		clean, year, conflict := prepareIdentitySearch(c.title, c.releaseYear)
		if conflict || clean != target.title {
			continue
		}
		if target.year != nil && (year == nil || *year != *target.year) {
			continue
		}
		if !c.expiresAt.After(now) || c.fingerprint != metadataFingerprint(c.title, c.releaseYear, c.tmdbID, c.imdbID) {
			continue
		}
		if target.year != nil && c.canonicalYear != nil && *c.canonicalYear != *target.year {
			continue
		}
		ok, valid := identity.accepts(c.canonicalID, c.resolvedIMDB)
		if !valid {
			continue
		}
		if !ok {
			return nil, "", progressWorkIdentity{}, nil, false, false
		}
		if chosen == nil {
			copy := c
			chosen = &copy
		}
	}
	if rows.Err() != nil || chosen == nil || chosen.contentKey == "" || !numericID(chosen.entryID) {
		return nil, "", identity, nil, false, false
	}
	presentation := chosen.canonicalYear
	if presentation == nil {
		presentation = chosen.releaseYear
	}
	return map[string]any{"sourceId": chosen.sourceID, "itemId": chosen.entryID}, chosen.contentKey, identity, presentation, chosen.sourceStatus == "ready", true
}

type seriesReassociationCandidate struct {
	sourceID, sourceStatus, accountKey, seriesID, title string
	generation                                          int64
	releaseYearInt                                      *int
	tmdbID                                              *int64
	imdbID                                              *string
	fingerprint                                         string
	canonicalID                                         *int64
	resolvedIMDB                                        *string
	canonicalYear                                       *int
	expiresAt                                           time.Time
	language, titleSearch                               string
}

func (a *API) findProgressSeriesReassociation(ctx context.Context, userID string, target progressIdentityTarget) (*seriesReassociationCandidate, progressWorkIdentity, bool) {
	if a.cfg.DB == nil {
		return nil, progressWorkIdentity{}, false
	}
	rows, err := a.cfg.DB.Query(ctx, `SELECT s.id,cs.status,s.account_key,cs.active_generation,e.id,e.title,e.release_year,e.tmdb_id,e.imdb_id,
			r.fingerprint,r.canonical_id,r.imdb_id,r.canonical_year,r.expires_at,e.language,e.title_search
		FROM sources s
		JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
		JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation AND e.kind='series'
		JOIN tmdb_item_resolutions r ON r.user_id=$1 AND r.source_id=s.id AND r.kind='series' AND r.item_id=e.id
		WHERE s.user_id=$1 AND e.title_search LIKE '%'||$2||'%'
			AND r.status='resolved' AND r.external_ids_checked=true AND r.expires_at>now()
		ORDER BY CASE e.language WHEN 'es-es' THEN 0 WHEN 'es-419' THEN 1 WHEN 'es' THEN 2 WHEN 'und' THEN 3 ELSE 4 END,e.title_search,e.id,s.id
		LIMIT 500`, userID, target.phrase)
	if err != nil {
		return nil, progressWorkIdentity{}, false
	}
	defer rows.Close()
	now := time.Now()
	identity := progressWorkIdentity{}
	var chosen *seriesReassociationCandidate
	for rows.Next() {
		var c seriesReassociationCandidate
		if rows.Scan(&c.sourceID, &c.sourceStatus, &c.accountKey, &c.generation, &c.seriesID, &c.title, &c.releaseYearInt, &c.tmdbID, &c.imdbID,
			&c.fingerprint, &c.canonicalID, &c.resolvedIMDB, &c.canonicalYear, &c.expiresAt, &c.language, &c.titleSearch) != nil {
			return nil, progressWorkIdentity{}, false
		}
		clean, year, conflict := prepareIdentitySearch(c.title, c.releaseYearInt)
		if conflict || clean != target.title {
			continue
		}
		if target.year != nil && (year == nil || *year != *target.year) {
			continue
		}
		if !c.expiresAt.After(now) || c.fingerprint != metadataFingerprint(c.title, c.releaseYearInt, c.tmdbID, c.imdbID) {
			continue
		}
		if target.year != nil && c.canonicalYear != nil && *c.canonicalYear != *target.year {
			continue
		}
		ok, valid := identity.accepts(c.canonicalID, c.resolvedIMDB)
		if !valid {
			continue
		}
		if !ok {
			return nil, progressWorkIdentity{}, false
		}
		if chosen == nil {
			copy := c
			chosen = &copy
		}
	}
	if rows.Err() != nil || chosen == nil || !numericID(chosen.seriesID) {
		return nil, progressWorkIdentity{}, false
	}
	return chosen, identity, true
}

func (a *API) findReassociatedEpisode(ctx context.Context, userID string, series *seriesReassociationCandidate, target progressIdentityTarget) (map[string]any, string, bool) {
	season, episode := target.season, target.episode
	// M3U catalog episodes are stored with stable active-generation content keys.
	var episodeID, contentKey string
	if err := a.cfg.DB.QueryRow(ctx, `SELECT id,content_key FROM source_catalog_episodes
		WHERE source_id=$1 AND generation=$2 AND series_id=$3 AND season=$4 AND episode=$5
		ORDER BY id LIMIT 1`, series.sourceID, series.generation, series.seriesID, season, episode).Scan(&episodeID, &contentKey); err == nil {
		if contentKey == "" && series.accountKey != "" && len(a.cfg.IdentityKey) > 0 && numericID(episodeID) {
			contentKey = stableContentKey(a.cfg.IdentityKey, series.accountKey, "episode", episodeID)
		}
		if numericID(episodeID) && contentKey != "" {
			return map[string]any{"sourceId": series.sourceID, "itemId": episodeID, "seriesId": series.seriesID, "season": season, "episode": episode}, contentKey, true
		}
	}
	// Cached episode destination indexes cover provider episodes loaded by playback.
	var indexedKey, indexedID string
	if err := a.cfg.DB.QueryRow(ctx, `SELECT payload->>'contentKey',payload->>'itemId'
		FROM source_catalogs
		WHERE source_id=$1 AND catalog_key LIKE 'episode-key:%'
			AND payload->>'seriesId'=$2 AND payload->>'season'=$3 AND payload->>'episode'=$4
			AND (payload->>'itemId') ~ '^[0-9]{1,32}$'
		ORDER BY catalog_key LIMIT 1`, series.sourceID, series.seriesID, strconv.Itoa(season), strconv.Itoa(episode)).Scan(&indexedKey, &indexedID); err == nil {
		if numericID(indexedID) && indexedKey != "" {
			return map[string]any{"sourceId": series.sourceID, "itemId": indexedID, "seriesId": series.seriesID, "season": season, "episode": episode}, indexedKey, true
		}
	}
	// Verified episode identities queued by the automatic scanner can derive the
	// same stable content key even before the episode list enters the cache.
	var queuedEpisodeID string
	if err := a.cfg.DB.QueryRow(ctx, `SELECT er.episode_item_id FROM tmdb_episode_resolutions er
		JOIN source_catalog_state cs ON cs.source_id=er.source_id AND cs.active_generation>0
		WHERE er.user_id=$1 AND er.source_id=$2 AND er.series_item_id=$3
			AND er.parent_fingerprint=$4 AND er.season_number=$5 AND er.episode_number=$6 AND er.state<>'paused'
			AND `+activeEpisodeResolutionCondition("er", "er.source_id", "er.series_item_id", "er.episode_item_id", "cs.active_generation")+`
		ORDER BY er.episode_item_id LIMIT 1`, userID, series.sourceID, series.seriesID, series.fingerprint, season, episode).Scan(&queuedEpisodeID); err == nil {
		if numericID(queuedEpisodeID) && series.accountKey != "" && len(a.cfg.IdentityKey) > 0 {
			contentKey = stableContentKey(a.cfg.IdentityKey, series.accountKey, "episode", queuedEpisodeID)
			return map[string]any{"sourceId": series.sourceID, "itemId": queuedEpisodeID, "seriesId": series.seriesID, "season": season, "episode": episode}, contentKey, true
		}
	}
	return nil, "", false
}

func (a *API) reassociateStaleProgress(ctx context.Context, userID string, items []map[string]any, destinations map[string]map[string]any) {
	if a.cfg.DB == nil {
		return
	}
	attempted := 0
	for _, item := range items {
		if attempted >= 64 {
			return
		}
		kind := nonEmptyProgressString(item, "kind")
		if kind != "movie" && kind != "episode" {
			continue
		}
		if nonEmptyProgressString(item, "source") != "local" {
			continue
		}
		oldKey := nonEmptyProgressString(item, "contentKey")
		if oldKey == "" {
			continue
		}
		if _, found := destinations[kind+"\x00"+oldKey]; found {
			continue
		}
		target, ok := progressIdentityTargetFor(item)
		if !ok {
			continue
		}
		attempted++
		if kind == "movie" {
			dest, newKey, identity, presentationYear, ready, found := a.findProgressMovieReassociation(ctx, userID, target)
			if !found {
				continue
			}
			addProgressIdentityKeys(item, identity.keys(""))
			if presentationYear != nil {
				item["_presentationYear"] = *presentationYear
			}
			if newKey == "" || newKey == oldKey {
				continue
			}
			if !a.reassociateProgressKey(ctx, userID, oldKey, newKey, ready) {
				continue
			}
			item["contentKey"] = newKey
			item["_originalContentKey"] = oldKey
			if nonEmptyProgressString(item, "progressId") == "local:"+oldKey {
				item["progressId"] = "local:" + newKey
			}
			destinations[kind+"\x00"+newKey] = dest
			continue
		}
		series, identity, found := a.findProgressSeriesReassociation(ctx, userID, target)
		if !found {
			continue
		}
		suffix := fmt.Sprintf(":s%02de%02d", target.season, target.episode)
		addProgressIdentityKeys(item, identity.keys(suffix))
		if series.canonicalYear != nil {
			item["_presentationYear"] = *series.canonicalYear
		} else if series.releaseYearInt != nil {
			item["_presentationYear"] = *series.releaseYearInt
		}
		dest, newKey, ok := a.findReassociatedEpisode(ctx, userID, series, target)
		if !ok || newKey == "" || newKey == oldKey {
			continue
		}
		if !a.reassociateProgressKey(ctx, userID, oldKey, newKey, series.sourceStatus == "ready") {
			continue
		}
		item["contentKey"] = newKey
		item["_originalContentKey"] = oldKey
		if nonEmptyProgressString(item, "progressId") == "local:"+oldKey {
			item["progressId"] = "local:" + newKey
		}
		destinations[kind+"\x00"+newKey] = dest
	}
}

func (a *API) progressPlaybackActive(userID, contentKey string) bool {
	if a.private == nil || contentKey == "" {
		return false
	}
	a.private.mu.Lock()
	defer a.private.mu.Unlock()
	now := time.Now()
	for _, playback := range a.private.playbacks {
		if playback != nil && playback.UserID == userID && playback.ContentKey == contentKey && now.Before(playback.ExpiresAt) {
			return true
		}
	}
	return false
}

func migrateProgressLibraryState(ctx context.Context, tx pgx.Tx, userID, oldKey, newKey string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO library_item_state(user_id,content_key,kind,watched,hidden,action_sequence,trakt_sync_status,trakt_error_code,last_action,restart_at,updated_at)
		SELECT user_id,$3,kind,watched,hidden,action_sequence,trakt_sync_status,trakt_error_code,last_action,restart_at,updated_at
		FROM library_item_state WHERE user_id=$1 AND content_key=$2
		ON CONFLICT(user_id,content_key) DO NOTHING`, userID, oldKey, newKey); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM library_item_state WHERE user_id=$1 AND content_key=$2`, userID, oldKey)
	return err
}

// reassociateProgressKey updates an obsolete local progress key only when no
// pending outbox or active playback can still write the old key. If a current
// row already owns the target key, the stale row is removed only when the
// catalog is ready and the current row is at least as recent.
func (a *API) reassociateProgressKey(ctx context.Context, userID, oldKey, newKey string, sourceReady bool) bool {
	if a.cfg.DB == nil || oldKey == "" || newKey == "" || oldKey == newKey || a.progressPlaybackActive(userID, oldKey) {
		return false
	}
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		return false
	}
	defer tx.Rollback(context.Background())
	var oldUpdated time.Time
	var oldStatus string
	if err := tx.QueryRow(ctx, `SELECT updated_at,trakt_sync_status FROM progress WHERE user_id=$1 AND content_key=$2 FOR UPDATE`, userID, oldKey).Scan(&oldUpdated, &oldStatus); err != nil {
		return false
	}
	if oldStatus == "pending" || oldStatus == "failed" || !sourceReady {
		return false
	}
	var queued bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM trakt_scrobble_outbox WHERE user_id=$1 AND content_key=$2)
		OR EXISTS(SELECT 1 FROM trakt_library_action_outbox WHERE user_id=$1 AND content_key=$2)`, userID, oldKey).Scan(&queued); err != nil || queued {
		return false
	}
	var targetUpdated time.Time
	err = tx.QueryRow(ctx, `SELECT updated_at FROM progress WHERE user_id=$1 AND content_key=$2 FOR UPDATE`, userID, newKey).Scan(&targetUpdated)
	switch {
	case err == nil:
		if targetUpdated.Before(oldUpdated) {
			return false
		}
		if err := migrateProgressLibraryState(ctx, tx, userID, oldKey, newKey); err != nil {
			return false
		}
		if _, err := tx.Exec(ctx, `DELETE FROM progress WHERE user_id=$1 AND content_key=$2`, userID, oldKey); err != nil {
			return false
		}
	case errors.Is(err, pgx.ErrNoRows):
		if err := migrateProgressLibraryState(ctx, tx, userID, oldKey, newKey); err != nil {
			return false
		}
		tag, err := tx.Exec(ctx, `UPDATE progress SET content_key=$3 WHERE user_id=$1 AND content_key=$2 AND trakt_sync_status NOT IN ('pending','failed')`, userID, oldKey, newKey)
		if err != nil || tag.RowsAffected() != 1 {
			return false
		}
	default:
		return false
	}
	if err := tx.Commit(ctx); err != nil {
		return false
	}
	return true
}
