package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type m3uStoredEpisode struct {
	SeriesID, ID, Title, Extension, ContentKey string
	Season, Episode                            int
	StreamCiphertext                           []byte
}

type m3uSeriesState struct {
	ID, Title, CategoryID, Language string
}

func (s *privateState) encryptM3UImage(userID, sourceID, kind, id, raw string) []byte {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 4096 {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || !validImageURLWithPorts(u, s.cfg.ProviderPorts) {
		return nil
	}
	sealed, err := encryptCatalogImage(s.cfg.EncryptionKey, userID, sourceID, kind, id, raw)
	if err != nil {
		return nil
	}
	return sealed
}

func uniqueM3UID(seen map[string]struct{}, scope, baseKey, urlFallback string) string {
	id := m3uNumericID(scope, baseKey)
	if _, exists := seen[id]; !exists {
		seen[id] = struct{}{}
		return id
	}
	for attempt := 0; ; attempt++ {
		if attempt == 0 {
			id = m3uNumericID(scope, baseKey, urlFallback)
		} else {
			id = m3uNumericID(scope, baseKey, urlFallback, strconv.Itoa(attempt))
		}
		if _, exists := seen[id]; !exists {
			seen[id] = struct{}{}
			return id
		}
	}
}

func (s *privateState) syncCatalogM3U(ctx context.Context, src *source) error {
	if s.cfg.DB == nil {
		return errSourceStore
	}
	var generation int64
	if err := s.cfg.DB.QueryRow(ctx, `INSERT INTO source_catalog_state(source_id,status,counts,sync_started_at) SELECT id,'syncing','{"live":0,"movie":0,"series":0}'::jsonb,now() FROM sources WHERE id=$1 ON CONFLICT(source_id) DO UPDATE SET status='syncing',error_code=NULL,sync_started_at=now() RETURNING active_generation+1`, src.ID).Scan(&generation); err != nil {
		return errSourceStore
	}
	tables := []string{"source_catalog_entries", "source_catalog_categories", "source_catalog_languages", "source_catalog_episodes"}
	counts := emptyCounts()
	fail := func(err error) error {
		code := "provider_error"
		if errors.Is(err, errTooLarge) {
			code = "too_large"
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			code = "timeout"
		}
		if errors.Is(err, errSourceStore) {
			code = "database"
		}
		if errors.Is(err, errCatalogNetwork) {
			code = "network"
		}
		if errors.Is(err, errCatalogHTTP) {
			code = "upstream_http"
		}
		if errors.Is(err, errCatalogMalformed) {
			code = "malformed"
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		for _, table := range tables {
			_, _ = s.cfg.DB.Exec(cleanupCtx, `DELETE FROM `+table+` WHERE source_id=$1 AND generation=$2`, src.ID, generation)
		}
		_, _ = s.cfg.DB.Exec(cleanupCtx, `UPDATE source_catalog_state SET status='error',error_code=$2,sync_started_at=NULL WHERE source_id=$1`, src.ID, "catalog_"+code)
		return err
	}
	for _, table := range tables {
		if _, err := s.cfg.DB.Exec(ctx, `DELETE FROM `+table+` WHERE source_id=$1 AND generation=$2`, src.ID, generation); err != nil {
			return fail(errSourceStore)
		}
	}

	categories := map[string]map[string]string{"live": {}, "movie": {}, "series": {}}
	languages := map[string]map[string]struct{}{"live": {}, "movie": {}, "series": {}}
	seen := map[string]map[string]struct{}{"live": {}, "movie": {}, "series": {}, "episode": {}}
	seriesSeen := make(map[string]m3uSeriesState)
	entryBatch := make([]catalogEntry, 0, 500)
	episodeBatch := make([]m3uStoredEpisode, 0, 500)
	totalAccepted := 0

	flushEntries := func() error {
		if len(entryBatch) == 0 {
			return nil
		}
		tx, err := s.cfg.DB.Begin(ctx)
		if err != nil {
			return errSourceStore
		}
		defer tx.Rollback(context.Background())
		query, args := multiRowInsert("source_catalog_entries", []string{"source_id", "generation", "kind", "id", "title", "title_search", "category_id", "language", "extension", "content_key", "image_ciphertext", "stream_ciphertext", "release_year", "tmdb_id", "imdb_id"}, len(entryBatch), func(i int) []any {
			item := entryBatch[i]
			return []any{src.ID, generation, item.Kind, item.ID, item.Title, normalizeCatalogSearch(item.Title), item.CategoryID, item.Language, item.Extension, item.ContentKey, nilIfEmpty(item.ImageCiphertext), nilIfEmpty(item.StreamCiphertext), item.ReleaseYear, item.TMDBID, item.IMDBID}
		})
		if _, err = tx.Exec(ctx, query+" ON CONFLICT (source_id,generation,kind,id) DO NOTHING", args...); err != nil {
			return errSourceStore
		}
		if err = tx.Commit(ctx); err != nil {
			return errSourceStore
		}
		entryBatch = entryBatch[:0]
		return nil
	}
	flushEpisodes := func() error {
		if len(episodeBatch) == 0 {
			return nil
		}
		tx, err := s.cfg.DB.Begin(ctx)
		if err != nil {
			return errSourceStore
		}
		defer tx.Rollback(context.Background())
		query, args := multiRowInsert("source_catalog_episodes", []string{"source_id", "generation", "series_id", "id", "title", "season", "episode", "extension", "content_key", "stream_ciphertext"}, len(episodeBatch), func(i int) []any {
			ep := episodeBatch[i]
			return []any{src.ID, generation, ep.SeriesID, ep.ID, ep.Title, ep.Season, ep.Episode, ep.Extension, ep.ContentKey, nilIfEmpty(ep.StreamCiphertext)}
		})
		if _, err = tx.Exec(ctx, query+" ON CONFLICT (source_id,generation,series_id,id) DO NOTHING", args...); err != nil {
			return errSourceStore
		}
		if err = tx.Commit(ctx); err != nil {
			return errSourceStore
		}
		episodeBatch = episodeBatch[:0]
		return nil
	}

	err := s.fetchM3UPlaylist(ctx, src, func(rawEntry m3uEntry) error {
		streamURL, ok := s.validM3UStreamURL(rawEntry.URL)
		if !ok {
			return nil
		}
		entry := rawEntry
		entry.URL = streamURL
		class, ok := classifyM3UEntry(entry)
		if !ok {
			return nil
		}
		totalAccepted++
		if totalAccepted > maxCatalogItems {
			return errTooLarge
		}
		catName := cleanM3UText(class.CategoryName, m3uMaxCategoryRunes)
		if catName == "" {
			catName = "General"
		}
		catID := m3uCategoryID(class.Kind, catName)
		kindCategories := categories[class.Kind]
		if _, exists := kindCategories[catID]; !exists {
			if len(kindCategories) >= maxCatalogCategories {
				return errTooLarge
			}
			if _, err := s.cfg.DB.Exec(ctx, `INSERT INTO source_catalog_categories(source_id,generation,kind,id,name) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, src.ID, generation, class.Kind, catID, catName); err != nil {
				return errSourceStore
			}
			kindCategories[catID] = catName
		}
		title := cleanM3UText(class.Title, m3uMaxTitleRunes)
		if title == "" {
			return nil
		}
		lang := inferCatalogLanguage(title, catName)
		if class.Kind == "series" {
			seriesKey := normalizeCatalogSearch(class.SeriesTitle)
			if seriesKey == "" {
				return nil
			}
			series, exists := seriesSeen[seriesKey]
			if !exists {
				seriesID := uniqueM3UID(seen["series"], "series", seriesKey, entry.URL)
				series = m3uSeriesState{ID: seriesID, Title: cleanM3UText(class.SeriesTitle, m3uMaxSeriesRunes), CategoryID: catID, Language: lang}
				seriesTMDB, seriesIMDB := m3uStructuredIDs(entry)
				seriesEntry := catalogEntry{
					ID: seriesID, Title: series.Title, Kind: "series", CategoryID: catID, Language: lang,
					ContentKey:      stableContentKey(s.cfg.IdentityKey, src.AccountKey, "series", seriesID),
					ReleaseYear:     class.Year,
					TMDBID:          seriesTMDB,
					IMDBID:          seriesIMDB,
					ImageCiphertext: s.encryptM3UImage(src.UserID, src.ID, "series", seriesID, entry.Logo),
				}
				entryBatch = append(entryBatch, seriesEntry)
				seriesSeen[seriesKey] = series
				counts["series"]++
				if counts["series"] > maxCatalogItems {
					return errTooLarge
				}
				languages["series"][lang] = struct{}{}
				if len(entryBatch) >= cap(entryBatch) {
					if err := flushEntries(); err != nil {
						return err
					}
				}
			}
			episodeBase := series.ID + "\x00" + strconv.Itoa(class.Season) + "\x00" + strconv.Itoa(class.Episode)
			episodeID := uniqueM3UID(seen["episode"], "episode", episodeBase, entry.URL)
			sealed, sealErr := encryptCatalogStream(s.cfg.EncryptionKey, src.UserID, src.ID, "episode", episodeID, entry.URL)
			if sealErr != nil {
				return errSourceStore
			}
			episodeBatch = append(episodeBatch, m3uStoredEpisode{
				SeriesID: series.ID, ID: episodeID, Title: title, Season: class.Season, Episode: class.Episode,
				Extension: class.Extension, ContentKey: stableContentKey(s.cfg.IdentityKey, src.AccountKey, "episode", episodeID),
				StreamCiphertext: sealed,
			})
			if len(episodeBatch) >= cap(episodeBatch) {
				if err := flushEpisodes(); err != nil {
					return err
				}
			}
			return nil
		}
		baseKey := normalizeCatalogSearch(title) + "\x00" + normalizeCatalogSearch(catName)
		if class.Kind == "live" && strings.TrimSpace(entry.TvgID) != "" {
			baseKey = normalizeCatalogSearch(entry.TvgID) + "\x00" + normalizeCatalogSearch(catName)
		}
		if class.Year != nil {
			baseKey += "\x00" + strconv.Itoa(*class.Year)
		}
		id := uniqueM3UID(seen[class.Kind], class.Kind, baseKey, entry.URL)
		sealed, sealErr := encryptCatalogStream(s.cfg.EncryptionKey, src.UserID, src.ID, class.Kind, id, entry.URL)
		if sealErr != nil {
			return errSourceStore
		}
		itemTMDB, itemIMDB := m3uStructuredIDs(entry)
		item := catalogEntry{
			ID: id, Title: title, Kind: class.Kind, CategoryID: catID, Language: lang,
			Extension: class.Extension, ContentKey: stableContentKey(s.cfg.IdentityKey, src.AccountKey, class.Kind, id),
			StreamCiphertext: sealed, ReleaseYear: class.Year,
			TMDBID: itemTMDB, IMDBID: itemIMDB,
			ImageCiphertext: s.encryptM3UImage(src.UserID, src.ID, class.Kind, id, entry.Logo),
		}
		entryBatch = append(entryBatch, item)
		counts[class.Kind]++
		if counts[class.Kind] > maxCatalogItems {
			return errTooLarge
		}
		languages[class.Kind][lang] = struct{}{}
		if len(entryBatch) >= cap(entryBatch) {
			if err := flushEntries(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fail(err)
	}
	if err := flushEntries(); err != nil {
		return fail(err)
	}
	if err := flushEpisodes(); err != nil {
		return fail(err)
	}
	if totalAccepted == 0 {
		return fail(errCatalogMalformed)
	}
	for kind, langs := range languages {
		ids := make([]string, 0, len(langs))
		for value := range langs {
			ids = append(ids, value)
		}
		sort.Strings(ids)
		for start := 0; start < len(ids); start += 500 {
			end := min(start+500, len(ids))
			query, args := multiRowInsert("source_catalog_languages", []string{"source_id", "generation", "kind", "id", "name"}, end-start, func(i int) []any {
				value := ids[start+i]
				return []any{src.ID, generation, kind, value, languageName(value)}
			})
			if _, err = s.cfg.DB.Exec(ctx, query+" ON CONFLICT DO NOTHING", args...); err != nil {
				return fail(errSourceStore)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	tx, err := s.cfg.DB.Begin(ctx)
	if err != nil {
		return fail(errSourceStore)
	}
	var owner string
	if err = tx.QueryRow(ctx, `SELECT user_id FROM sources WHERE id=$1 FOR UPDATE`, src.ID).Scan(&owner); err != nil || owner != src.UserID {
		_ = tx.Rollback(context.Background())
		return fail(errSourceRemoved)
	}
	var previous int64
	if err = tx.QueryRow(ctx, `SELECT active_generation FROM source_catalog_state WHERE source_id=$1 FOR UPDATE`, src.ID).Scan(&previous); err != nil {
		_ = tx.Rollback(context.Background())
		return fail(errSourceStore)
	}
	if previous >= generation {
		_ = tx.Rollback(context.Background())
		return fail(errSourceStore)
	}
	countsJSON, _ := json.Marshal(counts)
	if _, err = tx.Exec(ctx, `UPDATE source_catalog_state SET status='ready',active_generation=$2,updated_at=now(),error_code=NULL,counts=$3::jsonb,sync_started_at=NULL WHERE source_id=$1`, src.ID, generation, string(countsJSON)); err != nil {
		_ = tx.Rollback(context.Background())
		return fail(errSourceStore)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO source_automatic_schedule(source_id,next_sync_at,last_started_at,last_succeeded_at,last_error)
		VALUES($1,now()+interval '1 hour',now(),now(),'') ON CONFLICT(source_id) DO UPDATE
		SET next_sync_at=now()+interval '1 hour',last_started_at=now(),last_succeeded_at=now(),last_error=''`, src.ID); err != nil {
		_ = tx.Rollback(context.Background())
		return fail(errSourceStore)
	}
	if err = publishAutomaticIdentityQueue(ctx, tx, src.ID, generation); err != nil {
		_ = tx.Rollback(context.Background())
		return fail(errSourceStore)
	}
	if err = tx.Commit(ctx); err != nil {
		_ = tx.Rollback(context.Background())
		return fail(errSourceStore)
	}
	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
	_ = s.cleanupCatalogGenerations(cleanupCtx, src.ID)
	cleanupCancel()
	s.guide.invalidateSource(src.ID)
	return nil
}
