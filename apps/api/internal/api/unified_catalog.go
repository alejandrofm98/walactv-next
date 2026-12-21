package api

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
)

// Only confirmed TMDB genre IDs are used; absent metadata is not a genre match.
var unifiedGenreIDs = map[string]int{
	"Action": 28, "Adventure": 12, "Animation": 16, "Comedy": 35, "Crime": 80,
	"Documentary": 99, "Drama": 18, "Family": 10751, "Fantasy": 14, "History": 36,
	"Horror": 27, "Mystery": 9648, "Romance": 10749, "Sci-Fi": 878,
	"Thriller": 53, "War": 10752, "Western": 37, "Reality-TV": 10764,
	"Talk-Show": 10767,
}

func unifiedGenreID(kind, genre string) (int, bool) {
	if genre == "" {
		return 0, true
	}
	if kind == "series" {
		switch genre {
		case "Action", "Adventure":
			return 10759, true
		case "Sci-Fi", "Fantasy":
			return 10765, true
		case "War":
			return 10768, true
		}
	}
	id, ok := unifiedGenreIDs[genre]
	return id, ok
}

// Unidentified entries have individual identities, so they need no grouping
// or exact count. The ordered index lets the first page stop after 41 rows.
func (a *API) queryUnidentifiedPage(ctx context.Context, userID, sourceID, kind, category, language string, year, page, pageSize int) ([]CatalogItem, bool, error) {
	query := `SELECT e.id,e.title,e.category_id,e.language,e.extension,e.content_key,(e.image_ciphertext IS NOT NULL)
 FROM source_catalog_state s JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation
 LEFT JOIN tmdb_item_resolutions r ON r.user_id=$2 AND r.source_id=e.source_id AND r.kind=e.kind AND r.item_id=e.id
 WHERE s.source_id=$1 AND e.kind IN ('movie','series') AND e.kind=$3
 AND ($4='' OR e.category_id=$4) AND ($5='' OR e.language=$5) AND ($8=0 OR e.release_year=$8)
 AND COALESCE(e.imdb_id,'') !~ '^tt[0-9]{7,10}$' AND COALESCE(e.tmdb_id,0)=0
 AND NOT COALESCE(r.status='resolved' AND r.external_ids_checked AND r.expires_at>now()
  AND (r.imdb_id ~ '^tt[0-9]{7,10}$' OR r.canonical_id IS NOT NULL) AND r.fingerprint=` + unifiedFingerprintSQL + `
  AND (e.release_year IS NULL OR r.canonical_year IS NULL OR e.release_year=r.canonical_year),false)
 ORDER BY e.title_search,e.id LIMIT $6 OFFSET $7`
	rows, err := a.cfg.DB.Query(ctx, query, sourceID, userID, kind, category, language, pageSize+1, (page-1)*pageSize, year)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items := []CatalogItem{}
	for rows.Next() {
		var item CatalogItem
		var hasImage bool
		if err = rows.Scan(&item.ID, &item.Title, &item.CategoryID, &item.Language, &item.ContainerExtension, &item.ContentKey, &hasImage); err != nil {
			return nil, false, err
		}
		item.Kind = kind
		if hasImage {
			item.ImageURL = fmt.Sprintf("/api/v1/sources/%s/images/%s/%s", url.PathEscape(sourceID), kind, url.PathEscape(item.ID))
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return nil, false, err
	}
	more := len(items) > pageSize
	if more {
		items = items[:pageSize]
	}
	return items, more, nil
}

// This is the same byte representation used by metadataFingerprint. The
// fingerprint comparison is a conservative guard: a normalization difference
// can leave an item ungrouped, but cannot attach it to a stale resolution.
const unifiedFingerprintSQL = `encode(sha256(
 convert_to(regexp_replace(btrim(lower(e.title)), '[[:space:]]+', ' ', 'g'), 'UTF8') ||
 decode('00','hex') || convert_to(COALESCE(e.release_year::text,''), 'UTF8') ||
 decode('00','hex') || convert_to(COALESCE(e.tmdb_id::text,''), 'UTF8') ||
 decode('00','hex') || convert_to(COALESCE(e.imdb_id,''), 'UTF8')), 'hex')`

func (a *API) queryUnifiedCatalog(ctx context.Context, userID, sourceID, kind, category, language, search string, genreID int, unidentified bool, year, page, pageSize int) ([]CatalogItem, int, error) {
	search = normalizeCatalogSearch(search)
	pattern := "%" + escapeLike(search) + "%"
	prefix := escapeLike(search) + "%"
	metaCTE := `meta AS MATERIALIZED (
 SELECT kind,canonical_id,payload->>'title' AS title,
  ARRAY(SELECT g->>'id' FROM jsonb_array_elements(COALESCE(payload->'genres','[]'::jsonb)) g) AS genre_ids
 FROM tmdb_metadata_cache WHERE language='es-ES'
 )`
	resolvedCTE := `resolved AS MATERIALIZED (
 SELECT r.item_id,r.imdb_id,r.canonical_id,r.canonical_year,r.fingerprint
 FROM tmdb_item_resolutions r
 WHERE r.user_id=$2 AND r.source_id=$1 AND r.kind=$3
  AND r.status='resolved' AND r.external_ids_checked AND r.expires_at>now()
 )`
	candidatesCTE := `candidates AS MATERIALIZED (
 SELECT e.id,e.title,e.category_id,e.language,e.extension,e.content_key,
  (e.image_ciphertext IS NOT NULL) AS has_image,e.release_year,e.tmdb_id,
  CASE WHEN e.imdb_id ~ '^tt[0-9]{7,10}$' THEN e.imdb_id WHEN r.imdb_id ~ '^tt[0-9]{7,10}$' THEN r.imdb_id END AS verified_imdb,
  COALESCE(r.canonical_id, e.tmdb_id) AS effective_tmdb
 FROM source_catalog_state s
 JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation
 LEFT JOIN resolved r ON r.item_id=e.id
  AND r.fingerprint=` + unifiedFingerprintSQL + `
  AND (e.imdb_id IS NULL OR r.imdb_id IS NULL OR e.imdb_id=r.imdb_id)
  AND (e.release_year IS NULL OR r.canonical_year IS NULL OR e.release_year=r.canonical_year)
 WHERE s.source_id=$1 AND e.kind=$3 AND ($4='' OR e.category_id=$4) AND ($5='' OR e.language=$5) AND ($13=0 OR e.release_year=$13)
 %s
 )`
	imdbConflicts := `imdb_conflicts AS MATERIALIZED (
 SELECT verified_imdb FROM candidates WHERE verified_imdb IS NOT NULL
 GROUP BY verified_imdb HAVING min(release_year) IS DISTINCT FROM max(release_year)
 )`
	normalizedDisplayTitle := normalizedCatalogSearchSQL("display_title")
	fallbackTitleKey := catalogGroupTitleSQL("title")
	compactAndGroup := `, compact AS (
 SELECT c.id,c.title,c.category_id,c.language,c.extension,c.content_key,c.has_image,c.work_key,c.verified_imdb,c.effective_tmdb
 FROM keyed c WHERE (NOT $9 OR (c.verified_imdb IS NULL AND c.effective_tmdb IS NULL))
 ), counted AS (
 SELECT *, count(*) OVER (PARTITION BY work_key) AS variant_count FROM compact
 ), grouped_base AS MATERIALIZED (
 SELECT DISTINCT ON (work_key) * FROM counted ORDER BY work_key,
  CASE language WHEN 'es-es' THEN 0 WHEN 'es-419' THEN 1 WHEN 'es' THEN 2 ELSE 3 END,
  NOT has_image, length(title), id
 ), grouped AS MATERIALIZED (
 SELECT g.id,COALESCE(NULLIF(m.title,''),g.title) AS display_title,g.category_id,g.language,g.extension,g.content_key,g.has_image,g.work_key,g.variant_count,g.verified_imdb,g.effective_tmdb
 FROM grouped_base g LEFT JOIN meta m ON m.kind=$3 AND m.canonical_id=g.effective_tmdb
 WHERE ($8=0 OR $8::text = ANY(COALESCE(m.genre_ids, ARRAY[]::text[])))
 ), paged AS MATERIALIZED (
 SELECT id,display_title,category_id,language,extension,content_key,has_image,variant_count,
  count(*) OVER () AS total_count,
  row_number() OVER (ORDER BY {{ORDER}}) AS row_num
 FROM grouped
 ORDER BY {{ORDER}}
 LIMIT $11 OFFSET $12
 )
 SELECT total_count,id,display_title,category_id,language,extension,content_key,has_image,variant_count,row_num FROM paged
 UNION ALL
 SELECT (SELECT count(*)::bigint FROM grouped),NULL::text,NULL::text,NULL::text,NULL::text,NULL::text,NULL::text,NULL::boolean,NULL::bigint,NULL::bigint
 WHERE NOT EXISTS (SELECT 1 FROM paged)
 ORDER BY row_num NULLS LAST`
	var query string
	if search == "" {
		order := `(verified_imdb IS NULL),(effective_tmdb IS NULL),lower(display_title),id`
		keyedBrowse := `, keyed AS (
 SELECT c.*, CASE
  WHEN c.effective_tmdb IS NOT NULL THEN 't:'||c.effective_tmdb
  WHEN c.verified_imdb IS NOT NULL THEN 'i:'||c.verified_imdb||CASE WHEN ic.verified_imdb IS NOT NULL THEN ':'||COALESCE(c.release_year::text,'unknown') ELSE '' END
  ELSE 'e:'||c.id END AS work_key
 FROM candidates c LEFT JOIN imdb_conflicts ic ON ic.verified_imdb=c.verified_imdb
 WHERE $6::text = '' AND $7::text IS NOT NULL AND $10::text IS NOT NULL
 )`
		query = `WITH ` + metaCTE + `, ` + resolvedCTE + `, ` + fmt.Sprintf(candidatesCTE, "") + `, ` + imdbConflicts + keyedBrowse + strings.ReplaceAll(compactAndGroup, "{{ORDER}}", order)
	} else {
		searchHits := `search_hits AS MATERIALIZED (
 SELECT e.id FROM source_catalog_state s JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation
 WHERE $6<>'' AND s.source_id=$1 AND e.kind IN ('movie','series') AND e.kind=$3 AND e.title_search LIKE $7 ESCAPE E'\\'
 UNION
 SELECT e.id FROM tmdb_metadata_cache mc
 JOIN tmdb_item_resolutions r ON r.kind=mc.kind AND r.canonical_id=mc.canonical_id AND r.user_id=$2 AND r.source_id=$1
 JOIN source_catalog_state s ON s.source_id=r.source_id AND s.active_generation>0
 JOIN source_catalog_entries e ON e.source_id=r.source_id AND e.generation=s.active_generation AND e.kind=r.kind AND e.id=r.item_id
 WHERE $6<>'' AND mc.kind=$3 AND mc.language='es-ES'
  AND r.status='resolved' AND r.external_ids_checked AND r.expires_at>now()
  AND r.fingerprint=` + unifiedFingerprintSQL + `
  AND (e.imdb_id IS NULL OR r.imdb_id IS NULL OR e.imdb_id=r.imdb_id)
  AND (e.release_year IS NULL OR r.canonical_year IS NULL OR e.release_year=r.canonical_year)
  AND (` + normalizedCatalogSearchSQL("COALESCE(mc.payload->>'title','')") + ` LIKE $7 ESCAPE E'\\'
    OR ` + normalizedCatalogSearchSQL("COALESCE(mc.payload->>'originalTitle','')") + ` LIKE $7 ESCAPE E'\\')
 )`
		candidatesSearch := fmt.Sprintf(candidatesCTE, `AND ($6='' OR e.id IN (SELECT id FROM search_hits))`)
		relevance := `CASE WHEN ` + normalizedDisplayTitle + `=$6 THEN 0 WHEN ` + normalizedDisplayTitle + ` LIKE $10 ESCAPE E'\\' THEN 1 WHEN ` + normalizedDisplayTitle + ` LIKE $7 ESCAPE E'\\' THEN 2 ELSE 3 END`
		pagedOrderExpr := relevance + `,(verified_imdb IS NULL),(effective_tmdb IS NULL),lower(display_title),id`
		keyedCTE := `, prekeyed AS (
 SELECT c.*, ` + fallbackTitleKey + ` AS title_key,
  CASE
   WHEN c.effective_tmdb IS NOT NULL THEN 't:'||c.effective_tmdb
   WHEN c.verified_imdb IS NOT NULL THEN 'i:'||c.verified_imdb||CASE WHEN ic.verified_imdb IS NOT NULL THEN ':'||COALESCE(c.release_year::text,'unknown') ELSE '' END
  END AS identified_key
 FROM candidates c LEFT JOIN imdb_conflicts ic ON ic.verified_imdb=c.verified_imdb
 ), title_index AS (
 SELECT title_key, release_year, min(identified_key) AS identified_key
 FROM prekeyed WHERE identified_key IS NOT NULL AND title_key<>''
 GROUP BY title_key, release_year HAVING count(DISTINCT identified_key)=1
 ), keyed AS (
 SELECT p.*, COALESCE(p.identified_key, ti.identified_key,
  CASE WHEN p.title_key<>'' THEN 'n:'||p.title_key||':'||COALESCE(p.release_year::text,'') ELSE 'e:'||p.id END) AS work_key
 FROM prekeyed p LEFT JOIN title_index ti ON ti.title_key=p.title_key AND ti.release_year IS NOT DISTINCT FROM p.release_year
 )`
		query = `WITH ` + searchHits + `, ` + metaCTE + `, ` + resolvedCTE + `, ` + candidatesSearch + `, ` + imdbConflicts + keyedCTE + strings.ReplaceAll(compactAndGroup, "{{ORDER}}", pagedOrderExpr)
	}
	args := []any{sourceID, userID, kind, category, language, search, pattern, genreID, unidentified, prefix, pageSize, (page - 1) * pageSize, year}
	rows, err := a.cfg.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []CatalogItem{}
	total := 0
	for rows.Next() {
		var id, displayTitle, categoryID, lang, extension, contentKey sql.NullString
		var hasImage sql.NullBool
		var variantCount sql.NullInt64
		var rowTotal int64
		var rowNum sql.NullInt64
		if err = rows.Scan(&rowTotal, &id, &displayTitle, &categoryID, &lang, &extension, &contentKey, &hasImage, &variantCount, &rowNum); err != nil {
			return nil, 0, err
		}
		total = int(rowTotal)
		if !id.Valid {
			continue
		}
		item := CatalogItem{
			ID:                 id.String,
			Title:              cleanCatalogDisplayTitle(displayTitle.String),
			Kind:               kind,
			CategoryID:         categoryID.String,
			Language:           lang.String,
			ContainerExtension: extension.String,
			ContentKey:         contentKey.String,
		}
		if variantCount.Valid && variantCount.Int64 > 0 {
			item.VariantCount = int(variantCount.Int64)
		}
		if hasImage.Bool {
			item.ImageURL = fmt.Sprintf("/api/v1/sources/%s/images/%s/%s", url.PathEscape(sourceID), kind, url.PathEscape(item.ID))
		}
		out = append(out, item)
	}
	if err = rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}
