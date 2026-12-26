package api

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// mediaArtworkRef identifies an active catalog entry owned by the current user.
type mediaArtworkRef struct {
	sourceID string
	kind     string
	itemID   string
}

type mediaArtwork struct {
	posterURL   string
	backdropURL string
	imageURL    string
}

func mediaArtworkKey(sourceID, kind, itemID string) string {
	return sourceID + "\x00" + kind + "\x00" + itemID
}

// lookupMediaArtwork batch-resolves cached TMDB artwork and provider fallback
// images for a small set of movie, series or live entries. Missing or failed
// lookups are non-fatal: callers still render their title-based fallback.
func (a *API) lookupMediaArtwork(ctx context.Context, userID string, refs []mediaArtworkRef) map[string]mediaArtwork {
	out := make(map[string]mediaArtwork)
	if a.cfg.DB == nil || len(refs) == 0 || userID == "" {
		return out
	}
	seen := make(map[string]struct{}, len(refs))
	sourceIDs := make([]string, 0, len(refs))
	kinds := make([]string, 0, len(refs))
	itemIDs := make([]string, 0, len(refs))
	for _, ref := range refs {
		if ref.sourceID == "" || ref.itemID == "" {
			continue
		}
		if ref.kind != "movie" && ref.kind != "series" && ref.kind != "live" {
			continue
		}
		key := mediaArtworkKey(ref.sourceID, ref.kind, ref.itemID)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		sourceIDs = append(sourceIDs, ref.sourceID)
		kinds = append(kinds, ref.kind)
		itemIDs = append(itemIDs, ref.itemID)
	}
	if len(sourceIDs) == 0 {
		return out
	}
	rows, err := a.cfg.DB.Query(ctx, `WITH requested AS (
			SELECT DISTINCT source_id, kind, item_id
			FROM unnest($2::text[],$3::text[],$4::text[]) AS t(source_id,kind,item_id)
		)
		SELECT req.source_id, req.kind, req.item_id,
			COALESCE(m.payload->>'posterUrl',''),
			COALESCE(m.payload->>'backdropUrl',''),
			(e.image_ciphertext IS NOT NULL)
		FROM requested req
		JOIN sources s ON s.id=req.source_id AND s.user_id=$1
		JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
		JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation AND e.kind=req.kind AND e.id=req.item_id
		LEFT JOIN tmdb_item_resolutions r ON r.user_id=s.user_id AND r.source_id=s.id AND r.kind=e.kind AND r.item_id=e.id
			AND r.status='resolved' AND r.expires_at>now() AND r.fingerprint=`+unifiedFingerprintSQL+`
			AND (e.release_year IS NULL OR r.canonical_year IS NULL OR e.release_year=r.canonical_year)
			AND (e.imdb_id IS NULL OR r.imdb_id IS NULL OR e.imdb_id=r.imdb_id)
		LEFT JOIN tmdb_metadata_cache m ON m.kind=e.kind AND m.canonical_id=r.canonical_id AND m.language='es-ES'
			AND m.fetched_at>now()-interval '30 days'`,
		userID, sourceIDs, kinds, itemIDs)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var sourceID, kind, itemID, poster, backdrop string
		var hasImage bool
		if rows.Scan(&sourceID, &kind, &itemID, &poster, &backdrop, &hasImage) != nil {
			continue
		}
		art := mediaArtwork{}
		if safeCachedPosterURL(poster) {
			art.posterURL = poster
		}
		if safeCachedPosterURL(backdrop) {
			art.backdropURL = backdrop
		}
		if hasImage {
			art.imageURL = fmt.Sprintf("/api/v1/sources/%s/images/%s/%s", url.PathEscape(sourceID), kind, url.PathEscape(itemID))
		}
		if art.posterURL != "" || art.backdropURL != "" || art.imageURL != "" {
			out[mediaArtworkKey(sourceID, kind, itemID)] = art
		}
	}
	return out
}

// progressIdentityTMDB returns the canonical TMDB id encoded in a progress
// identity list, selecting the movie id or the show id for an episode.
func progressIdentityTMDB(kind string, identityKeys []string) (string, int64, bool) {
	if kind != "movie" && kind != "episode" {
		return "", 0, false
	}
	targetKind := kind
	if kind == "episode" {
		targetKind = "series"
	}
	for _, key := range identityKeys {
		if !strings.HasPrefix(key, "tmdb:") {
			continue
		}
		raw := strings.TrimPrefix(key, "tmdb:")
		if index := strings.IndexByte(raw, ':'); index >= 0 {
			raw = raw[:index]
		}
		id, err := strconv.ParseInt(raw, 10, 64)
		if err == nil && id > 0 {
			return targetKind, id, true
		}
	}
	return "", 0, false
}

func identityArtworkKey(kind string, id int64) string {
	return kind + "\x00" + strconv.FormatInt(id, 10)
}

// lookupIdentityArtwork loads cached TMDB artwork for explicit (kind, id)
// pairs and resolves a small bounded set of missing records from TMDB so Trakt
// progress entries keep their real artwork even before IPTV catalog matching.
func (a *API) lookupIdentityArtwork(ctx context.Context, kinds []string, ids []int64) map[string]mediaArtwork {
	out := make(map[string]mediaArtwork)
	if a.cfg.DB == nil || len(kinds) == 0 || len(ids) == 0 {
		return out
	}
	type identityRequest struct {
		kind string
		id   int64
	}
	seenRequests := make(map[string]identityRequest, len(kinds))
	uniqueKinds := make([]string, 0, len(kinds))
	uniqueIDs := make([]int64, 0, len(ids))
	for index := 0; index < len(kinds) && index < len(ids); index++ {
		if kinds[index] != "movie" && kinds[index] != "series" || ids[index] <= 0 {
			continue
		}
		key := identityArtworkKey(kinds[index], ids[index])
		if _, exists := seenRequests[key]; exists {
			continue
		}
		seenRequests[key] = identityRequest{kind: kinds[index], id: ids[index]}
		uniqueKinds = append(uniqueKinds, kinds[index])
		uniqueIDs = append(uniqueIDs, ids[index])
	}
	if len(uniqueKinds) == 0 {
		return out
	}
	rows, err := a.cfg.DB.Query(ctx, `WITH requested AS (
			SELECT DISTINCT kind, canonical_id
			FROM unnest($1::text[],$2::bigint[]) AS t(kind,canonical_id)
		)
		SELECT req.kind, req.canonical_id, COALESCE(m.payload->>'posterUrl',''), COALESCE(m.payload->>'backdropUrl','')
		FROM requested req
		JOIN tmdb_metadata_cache m ON m.kind=req.kind AND m.canonical_id=req.canonical_id AND m.language='es-ES'
			AND m.fetched_at>now()-interval '30 days'`, uniqueKinds, uniqueIDs)
	if err == nil {
		for rows.Next() {
			var kind, poster, backdrop string
			var id int64
			if rows.Scan(&kind, &id, &poster, &backdrop) != nil {
				continue
			}
			art := mediaArtwork{}
			if safeCachedPosterURL(poster) {
				art.posterURL = poster
			}
			if safeCachedPosterURL(backdrop) {
				art.backdropURL = backdrop
			}
			if art.posterURL != "" || art.backdropURL != "" {
				out[identityArtworkKey(kind, id)] = art
			}
		}
		rows.Close()
	}
	missing := make([]identityRequest, 0)
	for key, request := range seenRequests {
		if _, ok := out[key]; !ok {
			missing = append(missing, request)
		}
	}
	if len(missing) == 0 || a.metadata == nil || strings.TrimSpace(a.cfg.TMDBToken) == "" {
		return out
	}
	if len(missing) > 32 {
		missing = missing[:32]
	}
	// Keep the progress response snappy. Successful lookups are cached in
	// tmdb_metadata_cache for subsequent requests.
	fetchCtx, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, request := range missing {
		wg.Add(1)
		go func(request identityRequest) {
			defer wg.Done()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-fetchCtx.Done():
				return
			}
			key := fmt.Sprintf("details/%s/%d/%s", request.kind, request.id, metadataLanguage)
			public := a.metadata.canonicalFlight(fetchCtx, key, func(loadCtx context.Context) metadataPublicData {
				return a.metadata.loadCanonicalRecord(loadCtx, request.kind, request.id, metadataLanguage)
			})
			if public.err != nil || public.record == nil {
				return
			}
			art := mediaArtwork{}
			if safeCachedPosterURL(public.record.PosterURL) {
				art.posterURL = public.record.PosterURL
			}
			if safeCachedPosterURL(public.record.BackdropURL) {
				art.backdropURL = public.record.BackdropURL
			}
			if art.posterURL != "" || art.backdropURL != "" {
				mu.Lock()
				out[identityArtworkKey(request.kind, request.id)] = art
				mu.Unlock()
			}
		}(request)
	}
	wg.Wait()
	return out
}

// applyArtworkFields writes public artwork URLs into a JSON response item.
func applyArtworkFields(item map[string]any, art mediaArtwork) {
	if art.posterURL != "" {
		item["posterUrl"] = art.posterURL
	}
	if art.backdropURL != "" {
		item["backdropUrl"] = art.backdropURL
	}
	if art.imageURL != "" {
		item["imageUrl"] = art.imageURL
	}
}

// artworkRefForDestination maps a resolved library destination to the catalog
// entry that owns its artwork. Episodes inherit artwork from their series.
func artworkRefForDestination(kind string, destination map[string]any) (mediaArtworkRef, bool) {
	sourceID, _ := destination["sourceId"].(string)
	if sourceID == "" {
		return mediaArtworkRef{}, false
	}
	switch kind {
	case "movie", "live":
		itemID, _ := destination["itemId"].(string)
		if itemID == "" {
			return mediaArtworkRef{}, false
		}
		return mediaArtworkRef{sourceID: sourceID, kind: kind, itemID: itemID}, true
	case "series":
		seriesID, _ := destination["itemId"].(string)
		if seriesID == "" {
			seriesID, _ = destination["seriesId"].(string)
		}
		if seriesID == "" {
			return mediaArtworkRef{}, false
		}
		return mediaArtworkRef{sourceID: sourceID, kind: "series", itemID: seriesID}, true
	case "episode":
		seriesID, _ := destination["seriesId"].(string)
		if seriesID == "" {
			return mediaArtworkRef{}, false
		}
		return mediaArtworkRef{sourceID: sourceID, kind: "series", itemID: seriesID}, true
	default:
		return mediaArtworkRef{}, false
	}
}
