package api

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

// Reuse only cached public metadata associated with this user's current IPTV
// item. A broken IPTV image never blocks using an already verified TMDB poster.
func (a *API) applyCachedPosters(ctx context.Context, userID, sourceID, kind string, items []CatalogItem) {
	if len(items) == 0 || (kind != "movie" && kind != "series") {
		return
	}
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	rows, err := a.cfg.DB.Query(ctx, `SELECT e.id,COALESCE(m.payload->>'posterUrl',''),COALESCE(m.payload->>'rating',''),COALESCE(m.payload->>'genres','[]')
 FROM source_catalog_state s JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation
 JOIN tmdb_item_resolutions r ON r.user_id=$2 AND r.source_id=e.source_id AND r.kind=e.kind AND r.item_id=e.id
 JOIN tmdb_metadata_cache m ON m.kind=r.kind AND m.canonical_id=r.canonical_id AND m.language='es-ES'
 WHERE s.source_id=$1 AND e.kind=$3 AND e.id=ANY($4::text[])
 AND r.status='resolved' AND r.expires_at>now() AND r.fingerprint=`+unifiedFingerprintSQL+`
 AND m.fetched_at>now()-interval '30 days'
 AND (e.release_year IS NULL OR r.canonical_year IS NULL OR e.release_year=r.canonical_year)
 AND (e.imdb_id IS NULL OR r.imdb_id IS NULL OR e.imdb_id=r.imdb_id)`, sourceID, userID, kind, ids)
	if err == nil {
		posters := map[string]string{}
		ratings := map[string]float64{}
		genres := map[string][]string{}
		for rows.Next() {
			var id, raw, ratingRaw, genresRaw string
			if rows.Scan(&id, &raw, &ratingRaw, &genresRaw) != nil {
				continue
			}
			if safeCachedPosterURL(raw) {
				posters[id] = raw
			}
			if value, parseErr := strconv.ParseFloat(strings.TrimSpace(ratingRaw), 64); parseErr == nil && value > 0 && value <= 10 {
				ratings[id] = value
			}
			var parsed []struct {
				Name string `json:"name"`
			}
			if json.Unmarshal([]byte(genresRaw), &parsed) == nil {
				for _, genre := range parsed {
					name := strings.TrimSpace(genre.Name)
					if name != "" && len(genres[id]) < 3 {
						genres[id] = append(genres[id], name)
					}
				}
			}
		}
		rows.Close()
		for i := range items {
			if poster := posters[items[i].ID]; poster != "" {
				items[i].FallbackImageURL = items[i].ImageURL
				items[i].ImageURL = poster
			}
			if rating, ok := ratings[items[i].ID]; ok {
				value := rating
				items[i].Rating = &value
			}
			if values := genres[items[i].ID]; len(values) > 0 {
				items[i].Genres = values
			}
		}
	} else if rows != nil {
		rows.Close()
	}
	// Category names are purely descriptive; a missing/legacy category table must
	// never block cached posters or ratings.
	categoryRows, categoryErr := a.cfg.DB.Query(ctx, `SELECT e.id,COALESCE(c.name,'')
 FROM source_catalog_state s JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation
 LEFT JOIN source_catalog_categories c ON c.source_id=e.source_id AND c.generation=e.generation AND c.kind=e.kind AND c.id=e.category_id
 WHERE s.source_id=$1 AND e.kind=$2 AND e.id=ANY($3::text[])`, sourceID, kind, ids)
	if categoryErr != nil || categoryRows == nil {
		return
	}
	defer categoryRows.Close()
	categories := map[string]string{}
	for categoryRows.Next() {
		var id, name string
		if categoryRows.Scan(&id, &name) == nil && strings.TrimSpace(name) != "" {
			categories[id] = strings.TrimSpace(name)
		}
	}
	for i := range items {
		if name := categories[items[i].ID]; name != "" {
			items[i].CategoryName = name
		}
	}
}

func safeCachedPosterURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "image.tmdb.org" || u.User != nil ||
		strings.Contains(u.Path, "..") || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	escaped := u.EscapedPath()
	for _, size := range []string{"w500", "w780", "w1280", "original"} {
		if strings.HasPrefix(escaped, "/t/p/"+size+"/") && len(escaped) > len("/t/p/"+size+"/") {
			return true
		}
	}
	return false
}
