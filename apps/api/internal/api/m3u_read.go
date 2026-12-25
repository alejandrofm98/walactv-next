package api

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *privateState) m3uEpisodes(ctx context.Context, src *source, seriesID string) (catalogData, error) {
	data := catalogData{categories: map[string][]category{}, items: map[string][]CatalogItem{}, episodes: map[string][]Episode{}}
	if s.cfg.DB == nil {
		parsed, err := s.parseM3UData(ctx, src)
		if err != nil {
			return data, err
		}
		if eps := parsed.episodes[seriesID]; len(eps) > 0 {
			data.episodes[seriesID] = eps
		}
		return data, nil
	}
	var generation int64
	err := s.cfg.DB.QueryRow(ctx, `SELECT active_generation FROM source_catalog_state WHERE source_id=$1 AND active_generation>0`, src.ID).Scan(&generation)
	if errors.Is(err, pgx.ErrNoRows) {
		return data, nil
	}
	if err != nil {
		return data, errSourceStore
	}
	rows, err := s.cfg.DB.Query(ctx, `SELECT id,title,season,episode,extension,content_key,stream_ciphertext
		FROM source_catalog_episodes WHERE source_id=$1 AND generation=$2 AND series_id=$3
		ORDER BY season,episode,id`, src.ID, generation, seriesID)
	if err != nil {
		return data, errSourceStore
	}
	defer rows.Close()
	for rows.Next() {
		var episode Episode
		var contentKey string
		var sealed []byte
		if err := rows.Scan(&episode.ID, &episode.Title, &episode.Season, &episode.Episode, &episode.ContainerExtension, &contentKey, &sealed); err != nil {
			return data, errSourceStore
		}
		if !numericID(episode.ID) || episode.Title == "" || episode.Season < 0 || episode.Episode < 0 {
			continue
		}
		episode.ContainerExtension = validatedExtension(episode.ContainerExtension)
		if contentKey == "" {
			contentKey = stableContentKey(s.cfg.IdentityKey, src.AccountKey, "episode", episode.ID)
		}
		episode.ContentKey = contentKey
		if len(sealed) > 0 {
			opened, decryptErr := decryptCatalogStream(s.cfg.EncryptionKey, src.UserID, src.ID, "episode", episode.ID, sealed)
			if decryptErr != nil {
				continue
			}
			episode.URL = opened
		}
		data.episodes[seriesID] = append(data.episodes[seriesID], episode)
	}
	if err := rows.Err(); err != nil {
		return data, errSourceStore
	}
	if len(data.episodes[seriesID]) > 0 {
		_ = s.saveEpisodeDestinationIndex(ctx, src, data, time.Now().Add(time.Hour))
	}
	return data, nil
}

func (s *privateState) dbCatalogStreamURL(ctx context.Context, src *source, kind, itemID string) (string, error) {
	var sealed []byte
	err := s.cfg.DB.QueryRow(ctx, `SELECT e.stream_ciphertext FROM source_catalog_state s
		JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation
		WHERE s.source_id=$1 AND e.kind=$2 AND e.id=$3 AND s.active_generation>0`, src.ID, kind, itemID).Scan(&sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errCatalog
	}
	if err != nil {
		return "", errSourceStore
	}
	if len(sealed) == 0 {
		return "", errCatalog
	}
	return decryptCatalogStream(s.cfg.EncryptionKey, src.UserID, src.ID, kind, itemID, sealed)
}

func (s *privateState) parseM3UData(ctx context.Context, src *source) (catalogData, error) {
	data := catalogData{categories: map[string][]category{}, items: map[string][]CatalogItem{}, episodes: map[string][]Episode{}}
	categoryNames := map[string]map[string]string{"live": {}, "movie": {}, "series": {}}
	categoryOrder := map[string][]string{"live": {}, "movie": {}, "series": {}}
	seen := map[string]map[string]struct{}{"live": {}, "movie": {}, "series": {}, "episode": {}}
	seriesSeen := make(map[string]m3uSeriesState)
	seriesItems := make(map[string]CatalogItem)
	accepted := 0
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
		accepted++
		if accepted > maxCatalogItems {
			return errTooLarge
		}
		catName := cleanM3UText(class.CategoryName, m3uMaxCategoryRunes)
		if catName == "" {
			catName = "General"
		}
		catID := m3uCategoryID(class.Kind, catName)
		if _, exists := categoryNames[class.Kind][catID]; !exists {
			if len(categoryNames[class.Kind]) >= maxCatalogCategories {
				return errTooLarge
			}
			categoryNames[class.Kind][catID] = catName
			categoryOrder[class.Kind] = append(categoryOrder[class.Kind], catID)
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
				seriesSeen[seriesKey] = series
				item := CatalogItem{ID: seriesID, Title: series.Title, Kind: "series", CategoryID: catID, Language: lang, ContentKey: stableContentKey(s.cfg.IdentityKey, src.AccountKey, "series", seriesID)}
				seriesItems[seriesID] = item
			}
			episodeBase := series.ID + "\x00" + strconv.Itoa(class.Season) + "\x00" + strconv.Itoa(class.Episode)
			episodeID := uniqueM3UID(seen["episode"], "episode", episodeBase, entry.URL)
			data.episodes[series.ID] = append(data.episodes[series.ID], Episode{
				ID: episodeID, Title: title, Season: class.Season, Episode: class.Episode,
				ContainerExtension: class.Extension, URL: streamURL,
				ContentKey: stableContentKey(s.cfg.IdentityKey, src.AccountKey, "episode", episodeID),
			})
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
		data.items[class.Kind+":"+catID] = append(data.items[class.Kind+":"+catID], CatalogItem{
			ID: id, Title: title, Kind: class.Kind, ContainerExtension: class.Extension, CategoryID: catID,
			CategoryName: catName, Language: lang, URL: streamURL,
			ContentKey: stableContentKey(s.cfg.IdentityKey, src.AccountKey, class.Kind, id),
		})
		return nil
	})
	if err != nil {
		return data, err
	}
	if accepted == 0 {
		return data, errCatalogMalformed
	}
	for kind, names := range categoryNames {
		for _, id := range categoryOrder[kind] {
			data.categories[kind] = append(data.categories[kind], category{ID: id, Name: names[id]})
		}
	}
	for _, item := range seriesItems {
		data.items["series:"+item.CategoryID] = append(data.items["series:"+item.CategoryID], item)
	}
	// Episode items are only listed by series themselves in the UI. The raw
	// stream URLs stay in memory for the current request only.
	data.expires = time.Now().Add(60 * time.Second)
	return data, nil
}
