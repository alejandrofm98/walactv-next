package api

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type favoriteLookup struct {
	contentKey string
	kind       string
}

func (a *API) listFavorites(w http.ResponseWriter, r *http.Request) {
	s := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	rows, err := a.cfg.DB.Query(ctx, "SELECT id,content_key,title,kind FROM favorites WHERE user_id=$1 ORDER BY created_at DESC", s.User.ID)
	if err != nil {
		writeError(w, 500, "INTERNAL", "No se pudieron cargar los favoritos")
		return
	}
	type favoriteRow struct{ id, contentKey, title, kind string }
	favorites := []favoriteRow{}
	for rows.Next() {
		var row favoriteRow
		if rows.Scan(&row.id, &row.contentKey, &row.title, &row.kind) != nil {
			rows.Close()
			writeError(w, 500, "INTERNAL", "No se pudieron cargar los favoritos")
			return
		}
		favorites = append(favorites, row)
	}
	if rows.Err() != nil {
		rows.Close()
		writeError(w, 500, "INTERNAL", "No se pudieron cargar los favoritos")
		return
	}
	rows.Close()
	episodeKeys := make([]string, 0)
	otherLookups := make([]favoriteLookup, 0)
	for _, row := range favorites {
		if row.kind == "episode" {
			episodeKeys = append(episodeKeys, row.contentKey)
		} else {
			otherLookups = append(otherLookups, favoriteLookup{contentKey: row.contentKey, kind: row.kind})
		}
	}
	episodeDestinations, err := a.resolveEpisodeDestinations(ctx, s.User.ID, episodeKeys)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo resolver el destino de los favoritos")
		return
	}
	entryDestinations, err := a.resolveEntryDestinations(ctx, s.User.ID, otherLookups)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo resolver el destino de los favoritos")
		return
	}
	favoriteRefs := make(map[int]mediaArtworkRef, len(favorites))
	artRefs := make([]mediaArtworkRef, 0, len(favorites))
	for index, row := range favorites {
		var destination map[string]any
		var found bool
		if row.kind == "episode" {
			destination, found = episodeDestinations[row.contentKey]
		} else {
			destination, found = entryDestinations[row.kind+"\x00"+row.contentKey]
		}
		if found {
			if ref, ok := artworkRefForDestination(row.kind, destination); ok {
				favoriteRefs[index] = ref
				artRefs = append(artRefs, ref)
			}
		}
	}
	artwork := a.lookupMediaArtwork(ctx, s.User.ID, artRefs)
	items := make([]map[string]any, 0, len(favorites))
	for index, row := range favorites {
		item := map[string]any{"id": row.id, "contentKey": row.contentKey, "title": row.title, "kind": row.kind}
		var destination map[string]any
		var found bool
		if row.kind == "episode" {
			destination, found = episodeDestinations[row.contentKey]
		} else {
			destination, found = entryDestinations[row.kind+"\x00"+row.contentKey]
		}
		if found {
			for field, value := range destination {
				item[field] = value
			}
		}
		if ref, ok := favoriteRefs[index]; ok {
			if art, exists := artwork[mediaArtworkKey(ref.sourceID, ref.kind, ref.itemID)]; exists {
				applyArtworkFields(item, art)
			}
		}
		items = append(items, item)
	}
	writeJSON(w, 200, map[string]any{"favorites": items})
}

// resolveEpisodeDestinations resolves many episode content keys in one query
// using the per-episode index rows maintained alongside cached episode lists.
func (a *API) collectEpisodeDestinations(rows pgx.Rows, missingSet map[string]struct{}, out map[string]map[string]any) error {
	defer rows.Close()
	for rows.Next() {
		var sourceID, seriesID, episodeID, accountKey, parentTitle, parentFingerprint, contentKey string
		var season, episode int
		var parentYear, canonicalYear *int
		var parentTMDB *int64
		var parentIMDB *string
		if rows.Scan(&sourceID, &seriesID, &episodeID, &season, &episode, &accountKey,
			&parentTitle, &parentYear, &parentTMDB, &parentIMDB, &parentFingerprint, &canonicalYear, &contentKey) != nil {
			continue
		}
		if !numericID(seriesID) || !numericID(episodeID) || accountKey == "" {
			continue
		}
		if metadataFingerprint(parentTitle, parentYear, parentTMDB, parentIMDB) != parentFingerprint {
			continue
		}
		if parentYear != nil && canonicalYear != nil && *parentYear != *canonicalYear {
			continue
		}
		key := contentKey
		if key == "" {
			if len(a.cfg.IdentityKey) == 0 {
				continue
			}
			key = stableContentKey(a.cfg.IdentityKey, accountKey, "episode", episodeID)
		}
		if _, wanted := missingSet[key]; !wanted {
			continue
		}
		if _, exists := out[key]; !exists {
			out[key] = map[string]any{"sourceId": sourceID, "itemId": episodeID, "seriesId": seriesID, "season": season, "episode": episode}
		}
	}
	return rows.Err()
}

func (a *API) resolveEpisodeDestinations(ctx context.Context, userID string, contentKeys []string) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any, len(contentKeys))
	if len(contentKeys) == 0 {
		return out, nil
	}
	indexKeys := make([]string, 0, len(contentKeys))
	seen := make(map[string]struct{}, len(contentKeys))
	for _, key := range contentKeys {
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		indexKeys = append(indexKeys, "episode-key:"+key)
	}
	if len(indexKeys) == 0 {
		return out, nil
	}
	rows, err := a.cfg.DB.Query(ctx, `WITH active_sources AS MATERIALIZED (
			SELECT s.id AS source_id, s.user_id, cs.active_generation AS generation
			FROM sources s
			JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
			WHERE s.user_id=$1
		), episode_requests AS MATERIALIZED (
			SELECT c.payload->>'contentKey' AS content_key,src.source_id,src.generation,c.payload->>'seriesId' AS series_id,
				c.payload->>'itemId' AS item_id,(c.payload->>'season')::integer AS season,(c.payload->>'episode')::integer AS episode
			FROM unnest($2::text[]) AS req(key)
			JOIN source_catalogs c ON c.catalog_key=req.key
			JOIN active_sources src ON src.source_id=c.source_id
			WHERE (c.payload->>'itemId') ~ '^[0-9]{1,32}$'
				AND (c.payload->>'season') ~ '^[0-9]{1,6}$' AND (c.payload->>'episode') ~ '^[0-9]{1,6}$'
			UNION ALL
			SELECT se.content_key,src.source_id,src.generation,se.series_id,se.id,se.season,se.episode
			FROM source_catalog_episodes se
			JOIN active_sources src ON src.source_id=se.source_id AND src.generation=se.generation
			WHERE se.content_key=ANY($3::text[])
		)
		SELECT er.content_key,er.source_id,er.series_id,er.item_id,er.season,er.episode
		FROM episode_requests er
		JOIN source_catalog_entries parent ON parent.source_id=er.source_id AND parent.generation=er.generation AND parent.kind='series' AND parent.id=er.series_id
		ORDER BY er.content_key,er.source_id,er.series_id,er.item_id`, userID, indexKeys, contentKeys)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var key, sourceID, seriesID, itemID string
		var season, episode int
		if err := rows.Scan(&key, &sourceID, &seriesID, &itemID, &season, &episode); err != nil {
			rows.Close()
			return nil, err
		}
		if _, exists := out[key]; !exists {
			out[key] = map[string]any{"sourceId": sourceID, "itemId": itemID, "seriesId": seriesID, "season": season, "episode": episode}
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	missing := make([]string, 0)
	missingSet := make(map[string]struct{})
	for _, key := range contentKeys {
		if key == "" {
			continue
		}
		if _, resolved := out[key]; resolved {
			continue
		}
		if _, seen := missingSet[key]; seen {
			continue
		}
		missingSet[key] = struct{}{}
		missing = append(missing, key)
	}
	if len(missing) > 0 {
		// Episode resolution rows store their stable content key. Most lookups
		// resolve with one indexed query; the legacy key-unaware fallback below
		// only scans rows that still lack the stored key during background
		// backfill (or in tests/fixtures inserted before the column existed).
		rows, err := a.cfg.DB.Query(ctx, `SELECT er.source_id,er.series_item_id,er.episode_item_id,er.season_number,er.episode_number,s.account_key,
				parent.title,parent.release_year,parent.tmdb_id,parent.imdb_id,er.parent_fingerprint,r.canonical_year,er.content_key
			FROM unnest($2::text[]) AS wanted(content_key)
			JOIN tmdb_episode_resolutions er ON er.user_id=$1 AND er.content_key=wanted.content_key AND er.content_key<>'' AND er.state<>'paused'
			JOIN sources s ON s.id=er.source_id AND s.user_id=$1
			JOIN source_catalog_state cs ON cs.source_id=er.source_id AND cs.active_generation>0
			JOIN source_catalog_entries parent ON parent.source_id=er.source_id AND parent.generation=cs.active_generation AND parent.kind='series' AND parent.id=er.series_item_id
			JOIN tmdb_item_resolutions r ON r.user_id=$1 AND r.source_id=er.source_id AND r.kind='series' AND r.item_id=er.series_item_id AND r.fingerprint=er.parent_fingerprint AND r.status='resolved' AND r.external_ids_checked=true AND r.canonical_id=er.tmdb_series_id AND r.expires_at>now()
			JOIN source_automatic_identity_queue q ON q.source_id=er.source_id AND q.kind='series' AND q.item_id=er.series_item_id AND q.generation=cs.active_generation AND q.state='complete'
			WHERE er.state<>'paused'
				AND `+activeEpisodeResolutionCondition("er", "er.source_id", "er.series_item_id", "er.episode_item_id", "cs.active_generation")+`
			ORDER BY er.source_id,er.series_item_id,er.season_number,er.episode_number,er.episode_item_id`, userID, missing)
		if err != nil {
			return nil, err
		}
		if err := a.collectEpisodeDestinations(rows, missingSet, out); err != nil {
			return nil, err
		}
	}
	remaining := make([]string, 0)
	remainingSet := make(map[string]struct{})
	for _, key := range missing {
		if _, resolved := out[key]; resolved {
			continue
		}
		remaining = append(remaining, key)
		remainingSet[key] = struct{}{}
	}
	if len(remaining) > 0 && len(a.cfg.IdentityKey) > 0 {
		// Episodes queued before storing content_key can still resolve their
		// exact destination from the stable content key. Computing the small
		// HMAC over only the unkeyed rows avoids scanning every resolved episode
		// on each progress request; matching candidates are validated against
		// the active parent and queue below.
		type episodeCandidate struct{ sourceID, seriesID, episodeID string }
		candidates := make([]episodeCandidate, 0)
		rows, err := a.cfg.DB.Query(ctx, `SELECT er.source_id,er.series_item_id,er.episode_item_id,s.account_key
			FROM tmdb_episode_resolutions er
			JOIN sources s ON s.id=er.source_id AND s.user_id=$1
			WHERE er.user_id=$1 AND er.state<>'paused' AND er.content_key=''
			ORDER BY er.source_id,er.series_item_id,er.season_number,er.episode_number,er.episode_item_id`, userID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var sourceID, seriesID, episodeID, accountKey string
			if err := rows.Scan(&sourceID, &seriesID, &episodeID, &accountKey); err != nil {
				rows.Close()
				return nil, err
			}
			if !numericID(seriesID) || !numericID(episodeID) || accountKey == "" {
				continue
			}
			key := stableContentKey(a.cfg.IdentityKey, accountKey, "episode", episodeID)
			if _, wanted := remainingSet[key]; !wanted {
				continue
			}
			candidates = append(candidates, episodeCandidate{sourceID: sourceID, seriesID: seriesID, episodeID: episodeID})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		if len(candidates) > 0 {
			sourceIDs := make([]string, len(candidates))
			seriesIDs := make([]string, len(candidates))
			episodeIDs := make([]string, len(candidates))
			for index, candidate := range candidates {
				sourceIDs[index], seriesIDs[index], episodeIDs[index] = candidate.sourceID, candidate.seriesID, candidate.episodeID
			}
			rows, err := a.cfg.DB.Query(ctx, `SELECT er.source_id,er.series_item_id,er.episode_item_id,er.season_number,er.episode_number,s.account_key,
					parent.title,parent.release_year,parent.tmdb_id,parent.imdb_id,er.parent_fingerprint,r.canonical_year,er.content_key
				FROM unnest($2::text[],$3::text[],$4::text[]) AS cand(source_id,series_item_id,episode_item_id)
				JOIN tmdb_episode_resolutions er ON er.user_id=$1 AND er.source_id=cand.source_id AND er.series_item_id=cand.series_item_id AND er.episode_item_id=cand.episode_item_id
				JOIN sources s ON s.id=er.source_id AND s.user_id=$1
				JOIN source_catalog_state cs ON cs.source_id=er.source_id AND cs.active_generation>0
				JOIN source_catalog_entries parent ON parent.source_id=er.source_id AND parent.generation=cs.active_generation AND parent.kind='series' AND parent.id=er.series_item_id
				JOIN tmdb_item_resolutions r ON r.user_id=$1 AND r.source_id=er.source_id AND r.kind='series' AND r.item_id=er.series_item_id AND r.fingerprint=er.parent_fingerprint AND r.status='resolved' AND r.external_ids_checked=true AND r.canonical_id=er.tmdb_series_id AND r.expires_at>now()
				JOIN source_automatic_identity_queue q ON q.source_id=er.source_id AND q.kind='series' AND q.item_id=er.series_item_id AND q.generation=cs.active_generation AND q.state='complete'
				WHERE er.state<>'paused'
					AND `+activeEpisodeResolutionCondition("er", "er.source_id", "er.series_item_id", "er.episode_item_id", "cs.active_generation")+`
				ORDER BY er.source_id,er.series_item_id,er.season_number,er.episode_number,er.episode_item_id`, userID, sourceIDs, seriesIDs, episodeIDs)
			if err != nil {
				return nil, err
			}
			if err := a.collectEpisodeDestinations(rows, remainingSet, out); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// resolveEntryDestinations resolves movie/series/live catalog entries for many
// content keys without issuing one query per favorite or progress row.
func (a *API) resolveEntryDestinations(ctx context.Context, userID string, lookups []favoriteLookup) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any, len(lookups))
	if len(lookups) == 0 {
		return out, nil
	}
	keys := make([]string, 0, len(lookups))
	kinds := make([]string, 0, len(lookups))
	seen := make(map[string]struct{}, len(lookups))
	for _, lookup := range lookups {
		if lookup.contentKey == "" || lookup.kind == "" {
			continue
		}
		id := lookup.kind + "\x00" + lookup.contentKey
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		keys = append(keys, lookup.contentKey)
		kinds = append(kinds, lookup.kind)
	}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := a.cfg.DB.Query(ctx, `SELECT e.content_key,e.kind,src.id,e.id
		FROM unnest($2::text[],$3::text[]) AS requested(content_key,kind)
		JOIN sources src ON src.user_id=$1
		JOIN source_catalog_state cs ON cs.source_id=src.id AND cs.active_generation>0
		JOIN source_catalog_entries e ON e.source_id=src.id AND e.generation=cs.active_generation AND e.content_key=requested.content_key AND e.kind=requested.kind
		ORDER BY e.content_key,e.kind,src.id,e.id`, userID, keys, kinds)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, kind, sourceID, itemID string
		if err := rows.Scan(&key, &kind, &sourceID, &itemID); err != nil {
			return nil, err
		}
		id := kind + "\x00" + key
		if _, exists := out[id]; !exists {
			out[id] = map[string]any{"sourceId": sourceID, "itemId": itemID}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *API) favoriteDestination(ctx context.Context, userID, contentKey, kind string) (map[string]any, bool, error) {
	if kind == "episode" {
		out, err := a.resolveEpisodeDestinations(ctx, userID, []string{contentKey})
		if err != nil {
			return nil, false, err
		}
		destination, found := out[contentKey]
		return destination, found, nil
	}
	out, err := a.resolveEntryDestinations(ctx, userID, []favoriteLookup{{contentKey: contentKey, kind: kind}})
	if err != nil {
		return nil, false, err
	}
	destination, found := out[kind+"\x00"+contentKey]
	return destination, found, nil
}

// favoriteContentTitle validates a favorite against the user's active catalog
// even when the item was reached without populating the RAM authorized map.
func (a *API) favoriteContentTitle(ctx context.Context, userID, contentKey, kind string) (string, bool, error) {
	if a.cfg.DB == nil {
		return "", false, nil
	}
	if kind == "episode" {
		destinations, err := a.resolveEpisodeDestinations(ctx, userID, []string{contentKey})
		if err != nil {
			return "", false, err
		}
		_, found := destinations[contentKey]
		return "", found, nil
	}
	var title string
	err := a.cfg.DB.QueryRow(ctx, `SELECT e.title FROM sources src
		JOIN source_catalog_state cs ON cs.source_id=src.id AND cs.active_generation>0
		JOIN source_catalog_entries e ON e.source_id=src.id AND e.generation=cs.active_generation AND e.content_key=$2 AND e.kind=$3
		WHERE src.user_id=$1 ORDER BY src.id,e.id LIMIT 1`, userID, contentKey, kind).Scan(&title)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return title, true, nil
}

func (a *API) createFavorite(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ContentKey string `json:"contentKey"`
		Title      string `json:"title"`
		Kind       string `json:"kind"`
	}
	if decodeJSON(w, r, &input) != nil || len(input.ContentKey) != 64 || strings.TrimSpace(input.Title) == "" || len(input.Title) > 500 || !validLibraryKind(input.Kind) {
		writeError(w, 400, "INVALID_INPUT", "Favorito no válido.")
		return
	}
	s := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	title, ok := a.private.knownContent(s.User.ID, input.ContentKey, input.Kind)
	if !ok {
		var err error
		title, ok, err = a.favoriteContentTitle(ctx, s.User.ID, input.ContentKey, input.Kind)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo comprobar el elemento del catálogo.")
			return
		}
	}
	if !ok {
		writeError(w, 404, "NOT_FOUND", "No se encontró el elemento del catálogo.")
		return
	}
	if title != "" {
		input.Title = title
	}
	id, err := randomToken(18)
	if err != nil {
		writeError(w, 500, "INTERNAL", "No se pudo guardar el favorito.")
		return
	}
	var favoriteID string
	err = a.cfg.DB.QueryRow(ctx, `INSERT INTO favorites(id,user_id,content_key,title,kind) VALUES($1,$2,$3,$4,$5)
		ON CONFLICT(user_id,content_key) DO UPDATE SET title=EXCLUDED.title RETURNING id`, id, s.User.ID, input.ContentKey, input.Title, input.Kind).Scan(&favoriteID)
	if err != nil {
		writeError(w, 500, "INTERNAL", "No se pudo guardar el favorito.")
		return
	}
	writeJSON(w, 201, map[string]string{"id": favoriteID, "contentKey": input.ContentKey, "title": input.Title, "kind": input.Kind})
}

func (a *API) deleteFavorite(w http.ResponseWriter, r *http.Request) {
	s := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	_, err := a.cfg.DB.Exec(ctx, "DELETE FROM favorites WHERE id=$1 AND user_id=$2", r.PathValue("id"), s.User.ID)
	if err != nil {
		writeError(w, 500, "INTERNAL", "No se pudo eliminar el favorito.")
		return
	}
	w.WriteHeader(204)
}

func (a *API) listProgress(w http.ResponseWriter, r *http.Request) {
	s := requestSession(r)
	ctx, cancel := requestContext(r, 12*time.Second)
	defer cancel()
	if a.traktConfigured() {
		items, unmatched, err := a.traktProgress(ctx, s.User.ID)
		if err != nil {
			if errors.Is(err, errTraktLocalStore) {
				writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo resolver el progreso local.")
				return
			}
			if errors.Is(err, errTraktProgressNotSelected) {
				// The source is checked under the account lock. If local is selected,
				// continue directly with the local library.
			} else {
				cause := "remote_unavailable"
				if observation, ok := a.traktHealth.get(s.User.ID, time.Now()); ok {
					cause = safeTraktIntegrationErrorCode(observation.Cause)
				}
				fallbackCtx, fallbackCancel := progressFallbackContext(r)
				defer fallbackCancel()
				a.writeLocalProgressFallback(w, fallbackCtx, s.User.ID, cause)
				return
			}
		}
		if err == nil {
			// Give the local merge its own budget derived from the request; the
			// Trakt lookup above may have consumed most of the original deadline.
			localCtx, localCancel := progressFallbackContext(r)
			defer localCancel()
			local, err := a.localProgress(localCtx, s.User.ID)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo cargar el progreso local pendiente.")
				return
			}
			items = mergeLocalTraktProgress(items, local)
			items, err = a.enrichAndDedupeProgress(localCtx, s.User.ID, items)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo resolver el destino del progreso.")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"progress": items, "source": "trakt", "unmatchedCount": unmatched})
			return
		}
	} else if a.cfg.DB != nil {
		var connected bool
		if err := a.cfg.DB.QueryRow(ctx, `SELECT progress_source='trakt' AND EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1) FROM users WHERE id=$1`, s.User.ID).Scan(&connected); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo comprobar la conexión con Trakt.")
			return
		}
		if connected {
			fallbackCtx, fallbackCancel := progressFallbackContext(r)
			defer fallbackCancel()
			a.writeLocalProgressFallback(w, fallbackCtx, s.User.ID, "configuration_required")
			return
		}
	}
	items, err := a.localProgress(ctx, s.User.ID)
	if err != nil {
		writeError(w, 500, "INTERNAL", "No se pudo cargar el progreso.")
		return
	}
	items, err = a.enrichAndDedupeProgress(ctx, s.User.ID, items)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo resolver el destino del progreso.")
		return
	}
	writeJSON(w, 200, map[string]any{"progress": items, "source": "local", "unmatchedCount": 0})
}

// Give the local fallback its own budget derived from the incoming request,
// not the shorter-lived context already consumed by the Trakt request.
func progressFallbackContext(r *http.Request) (context.Context, context.CancelFunc) {
	return requestContext(r, 12*time.Second)
}

func safeTraktIntegrationErrorCode(code string) string {
	switch code {
	case "authorization_required", "rate_limited", "remote_unavailable", "network_error", "invalid_response", "remote_rejected", "token_unavailable", "storage_unavailable", "configuration_required":
		return code
	default:
		return "remote_unavailable"
	}
}

func localProgressFallbackPayload(items []map[string]any, errorCode string) map[string]any {
	return map[string]any{
		"progress": items, "source": "local", "unmatchedCount": 0,
		"integrationStatus": "degraded", "integrationErrorCode": safeTraktIntegrationErrorCode(errorCode),
	}
}

func (a *API) writeLocalProgressFallback(w http.ResponseWriter, ctx context.Context, userID, errorCode string) {
	items, err := a.localProgress(ctx, userID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo cargar el progreso local pendiente.")
		return
	}
	items, err = a.enrichAndDedupeProgress(ctx, userID, items)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo resolver el destino del progreso.")
		return
	}
	writeJSON(w, http.StatusOK, localProgressFallbackPayload(items, errorCode))
}

func (a *API) localProgress(ctx context.Context, userID string) ([]map[string]any, error) {
	rows, err := a.cfg.DB.Query(ctx, `SELECT content_key,title,kind,position_seconds,duration_seconds,updated_at,trakt_identity,trakt_sync_status
		FROM progress WHERE user_id=$1 ORDER BY updated_at DESC LIMIT 1000`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var key, title, kind, syncStatus string
		var position, duration float64
		var updated time.Time
		var hasIdentity bool
		if err := rows.Scan(&key, &title, &kind, &position, &duration, &updated, &hasIdentity, &syncStatus); err != nil {
			return nil, err
		}
		items = append(items, map[string]any{"progressId": "local:" + key, "contentKey": key, "title": title, "catalogTitle": title, "kind": kind,
			"positionSeconds": position, "durationSeconds": duration, "updatedAt": updated, "syncStatus": syncStatus, "source": "local", "hasTraktIdentity": hasIdentity})
	}
	return items, rows.Err()
}

func mergeLocalTraktProgress(remote, local []map[string]any) []map[string]any {
	byContent := make(map[string]int, len(remote))
	for i, item := range remote {
		if key, ok := item["contentKey"].(string); ok && key != "" {
			byContent[key] = i
		}
	}
	for _, item := range local {
		key, _ := item["contentKey"].(string)
		status, _ := item["syncStatus"].(string)
		hasIdentity, _ := item["hasTraktIdentity"].(bool)
		remoteIndex, matched := byContent[key]
		if hasIdentity && status == "sent" {
			if matched {
				remote[remoteIndex]["syncStatus"] = "sent"
			}
			continue
		}
		if hasIdentity && status == "local" && matched {
			continue
		}
		if matched {
			if keys, ok := remote[remoteIndex]["identityKeys"]; ok {
				item["identityKeys"] = keys
			}
			if progressID, ok := remote[remoteIndex]["progressId"]; ok {
				item["progressId"] = progressID
			}
			if catalogTitle, ok := remote[remoteIndex]["catalogTitle"]; ok {
				item["catalogTitle"] = catalogTitle
			}
			remote[remoteIndex] = item
			continue
		}
		remote = append(remote, item)
	}
	sort.SliceStable(remote, func(i, j int) bool {
		left, _ := remote[i]["updatedAt"].(time.Time)
		right, _ := remote[j]["updatedAt"].(time.Time)
		return left.After(right)
	})
	return remote
}

func (a *API) putProgress(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ContentKey string  `json:"contentKey"`
		Title      string  `json:"title"`
		Kind       string  `json:"kind"`
		Position   float64 `json:"positionSeconds"`
		Duration   float64 `json:"durationSeconds"`
		PlaybackID string  `json:"playbackId"`
		Sequence   int64   `json:"sequence"`
	}
	if decodeJSON(w, r, &input) != nil || len(input.ContentKey) != 64 || strings.TrimSpace(input.Title) == "" || len(input.Title) > 500 || !validLibraryKind(input.Kind) || len(input.PlaybackID) > 100 || input.Sequence < 0 || math.IsNaN(input.Position) || math.IsInf(input.Position, 0) || math.IsNaN(input.Duration) || math.IsInf(input.Duration, 0) || input.Position < 0 || input.Duration < 0 || input.Duration > 0 && input.Position > input.Duration {
		writeError(w, 400, "INVALID_INPUT", "Progreso no válido.")
		return
	}
	s := requestSession(r)
	var identity *traktMediaIdentity
	playbackStartedAt := time.Now().UTC()
	var title string
	if input.PlaybackID != "" {
		a.private.mu.Lock()
		p := a.private.playbacks[input.PlaybackID]
		validPlayback := p != nil && p.UserID == s.User.ID && p.ContentKey == input.ContentKey && p.Kind == input.Kind && !p.Closing && time.Now().Before(p.ExpiresAt)
		if validPlayback {
			identity = p.TraktIdentity
			title = p.Title
			if !p.StartedAt.IsZero() {
				playbackStartedAt = p.StartedAt
			}
		}
		a.private.mu.Unlock()
		if !validPlayback {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Reproducción no encontrada.")
			return
		}
	} else {
		var ok bool
		title, ok = a.private.knownContent(s.User.ID, input.ContentKey, input.Kind)
		if !ok {
			writeError(w, 404, "NOT_FOUND", "No se encontró el elemento del catálogo.")
			return
		}
	}
	if title != "" {
		input.Title = title
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	lock := a.traktUserLock(s.User.ID)
	lock.Lock()
	defer lock.Unlock()
	var traktConnected bool
	if err := a.cfg.DB.QueryRow(ctx, `SELECT progress_source='trakt' AND EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1) FROM users WHERE id=$1`, s.User.ID).Scan(&traktConnected); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo comprobar la conexión con Trakt.")
		return
	}
	identityKnown := identity != nil
	syncStatus := "local"
	queue := traktConnected && identityKnown && a.traktConfigured() && input.PlaybackID != ""
	if queue {
		syncStatus = "pending"
	} else if traktConnected && identityKnown && !a.traktConfigured() {
		syncStatus = "failed"
	}
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el progreso.")
		return
	}
	defer tx.Rollback(context.Background())
	var blockedByAction bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_item_state
		WHERE user_id=$1 AND content_key=$2 AND updated_at >= $3)`, s.User.ID, input.ContentKey, playbackStartedAt).Scan(&blockedByAction); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo ordenar el progreso con las acciones de biblioteca.")
		return
	}
	if blockedByAction {
		_ = tx.Rollback(ctx)
		writeJSON(w, http.StatusOK, map[string]any{"contentKey": input.ContentKey, "title": input.Title, "kind": input.Kind, "sequence": input.Sequence, "syncStatus": "stale"})
		return
	}
	var sequence int64
	err = tx.QueryRow(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,playback_id,playback_started_at,client_sequence,trakt_identity,trakt_sync_status)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT(user_id,content_key) DO UPDATE SET title=EXCLUDED.title,kind=EXCLUDED.kind,position_seconds=EXCLUDED.position_seconds,duration_seconds=EXCLUDED.duration_seconds,
		playback_id=EXCLUDED.playback_id,playback_started_at=EXCLUDED.playback_started_at,
		client_sequence=CASE WHEN EXCLUDED.playback_id='' OR EXCLUDED.client_sequence=0 THEN progress.client_sequence+1 ELSE EXCLUDED.client_sequence END,
		trakt_identity=EXCLUDED.trakt_identity,trakt_sync_status=EXCLUDED.trakt_sync_status,updated_at=now()
		WHERE EXCLUDED.playback_id='' OR EXCLUDED.playback_started_at>progress.playback_started_at OR (EXCLUDED.playback_id=progress.playback_id AND (EXCLUDED.client_sequence=0 OR EXCLUDED.client_sequence>progress.client_sequence))
		RETURNING client_sequence`, s.User.ID, input.ContentKey, input.Title, input.Kind, input.Position, input.Duration, input.PlaybackID, playbackStartedAt, input.Sequence, identityKnown, syncStatus).Scan(&sequence)
	if err == pgx.ErrNoRows {
		if err := tx.Commit(ctx); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el progreso.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"contentKey": input.ContentKey, "title": input.Title, "kind": input.Kind, "sequence": input.Sequence, "syncStatus": "stale"})
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el progreso.")
		return
	}
	if queue {
		if err := enqueueTraktOutbox(ctx, tx, s.User.ID, input.PlaybackID, input.ContentKey, playbackStartedAt, sequence, "pause", identity, input.Position, input.Duration); err != nil {
			syncStatus = "failed"
			if errors.Is(err, errTraktAccountDisconnected) {
				syncStatus = "local"
			}
			if _, updateErr := tx.Exec(ctx, `UPDATE progress SET trakt_sync_status=$5 WHERE user_id=$1 AND content_key=$2 AND playback_id=$3 AND client_sequence=$4`, s.User.ID, input.ContentKey, input.PlaybackID, sequence, syncStatus); updateErr != nil {
				writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo conservar el progreso pendiente.")
				return
			}
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE library_item_state SET hidden=false WHERE user_id=$1 AND content_key=$2 AND hidden=true AND updated_at<$3`, s.User.ID, input.ContentKey, playbackStartedAt); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo actualizar el estado de la biblioteca.")
		return
	}
	if input.Kind == "episode" {
		if _, err := tx.Exec(ctx, `DELETE FROM series_next_up WHERE user_id=$1 AND content_key=$2`, s.User.ID, input.ContentKey); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo actualizar el siguiente episodio.")
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, 500, "INTERNAL", "No se pudo guardar el progreso.")
		return
	}
	writeJSON(w, 200, map[string]any{"contentKey": input.ContentKey, "title": input.Title, "kind": input.Kind, "positionSeconds": input.Position, "durationSeconds": input.Duration, "sequence": sequence, "syncStatus": syncStatus})
}

func validLibraryKind(v string) bool { return v == "live" || v == "movie" || v == "episode" }
