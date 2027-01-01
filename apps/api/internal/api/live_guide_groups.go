package api

import (
	"context"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
)

const (
	liveGuideGroupMaxVariants = 64
	liveGuideGroupCacheTTL    = 15 * time.Second
	liveGuideGroupCacheMax    = 64
)

type liveGuideGroupCacheEntry struct {
	items     []CatalogItem
	total     int
	active    bool
	expiresAt time.Time
}

func cloneLiveGuideGroupItems(items []CatalogItem) []CatalogItem {
	out := make([]CatalogItem, len(items))
	for i := range items {
		out[i] = items[i]
		if len(items[i].Variants) > 0 {
			out[i].Variants = append([]CatalogItem(nil), items[i].Variants...)
		}
	}
	return out
}

func liveGuideVariantRank(title string) int {
	text := strings.ToLower(title)
	words := strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	has := func(values ...string) bool {
		for _, word := range words {
			for _, value := range values {
				if word == value {
					return true
				}
			}
		}
		return false
	}
	switch {
	case has("8k", "4320p"):
		return 6
	case has("4k", "uhd", "2160p"):
		return 5
	case has("fhd", "1080p"):
		return 4
	case has("hd", "720p"):
		return 3
	case has("sd", "576p", "480p", "360p"):
		return 2
	default:
		return 1
	}
}

// queryCatalogLiveGuideGroups returns one item per active live channel identity
// (resolved through the external XMLTV guide) and attaches all matching channel
// variants. Grouping happens before pagination so qualities that fall on
// different raw catalog pages still collapse into the same guide row.
func (a *API) queryCatalogLiveGuideGroups(ctx context.Context, sourceID, cat, lang, search string, year, page, pageSize int, hidden map[string]struct{}, includeHidden bool) ([]CatalogItem, int, bool, error) {
	tx, err := a.cfg.DB.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, 0, false, errSourceStore
	}
	defer tx.Rollback(context.Background())
	var generation int64
	err = tx.QueryRow(ctx, `SELECT active_generation FROM source_catalog_state WHERE source_id=$1`, sourceID).Scan(&generation)
	if errors.Is(err, pgx.ErrNoRows) || generation == 0 {
		return []CatalogItem{}, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, errSourceStore
	}
	now := time.Now()
	feedKeys := externalEPGFeedKeys(a.cfg.EPGURLs)
	active, err := a.externalEPGHasPrograms(ctx, tx, feedKeys, now)
	if err != nil {
		return nil, 0, false, errSourceStore
	}
	if !active {
		return nil, 0, false, nil
	}
	search = normalizeCatalogSearch(search)
	hiddenIDs := sortedStringSet(hidden)
	cacheKey := liveHiddenCacheKey(sourceID, generation, hiddenIDs) + "|" + cat + "|" + lang + "|" + search + "|" +
		strconv.Itoa(year) + "|" + strconv.Itoa(page) + "|" + strconv.Itoa(pageSize) + "|" + strconv.FormatBool(includeHidden)
	if a.private != nil {
		a.private.liveGuideMu.Lock()
		if cached, ok := a.private.liveGuidePages[cacheKey]; ok && time.Now().Before(cached.expiresAt) {
			a.private.liveGuideMu.Unlock()
			return cloneLiveGuideGroupItems(cached.items), cached.total, cached.active, nil
		}
		a.private.liveGuideMu.Unlock()
	}
	storeCache := func(items []CatalogItem, total int) ([]CatalogItem, int, bool, error) {
		if a.private != nil {
			a.private.liveGuideMu.Lock()
			if len(a.private.liveGuidePages) >= liveGuideGroupCacheMax {
				nowCache := time.Now()
				for key, entry := range a.private.liveGuidePages {
					if !nowCache.Before(entry.expiresAt) {
						delete(a.private.liveGuidePages, key)
					}
				}
				if len(a.private.liveGuidePages) >= liveGuideGroupCacheMax {
					a.private.liveGuidePages = map[string]liveGuideGroupCacheEntry{}
				}
			}
			a.private.liveGuidePages[cacheKey] = liveGuideGroupCacheEntry{
				items: cloneLiveGuideGroupItems(items), total: total, active: true, expiresAt: time.Now().Add(liveGuideGroupCacheTTL),
			}
			a.private.liveGuideMu.Unlock()
		}
		return cloneLiveGuideGroupItems(items), total, true, nil
	}
	pattern := "%" + escapeLike(search) + "%"
	prefixPattern := escapeLike(search) + "%"
	rows, err := tx.Query(ctx, `SELECT e.id,e.title,e.category_id,e.language,e.extension,e.content_key,(e.image_ciphertext IS NOT NULL),COALESCE(m.epg_channel_id,'')
		FROM source_catalog_entries e
		LEFT JOIN source_live_epg_ids m ON m.source_id=e.source_id AND m.generation=e.generation AND m.channel_id=e.id
		WHERE e.source_id=$1 AND e.generation=$2 AND e.kind='live'
			AND ($3='' OR e.category_id=$3)
			AND ($4='' OR e.language=$4)
			AND ($5='' OR e.title_search LIKE $6 ESCAPE E'\\')
			AND ($7=0 OR e.release_year=$7)
			AND (m.epg_channel_id IS NOT NULL OR e.title ~* $9)
		ORDER BY CASE WHEN $5='' THEN 0 WHEN e.title_search=$5 THEN 0 WHEN e.title_search LIKE $8 ESCAPE E'\\' THEN 1 WHEN e.title_search LIKE $6 ESCAPE E'\\' THEN 2 ELSE 3 END,e.title_search,e.id`,
		sourceID, generation, cat, lang, search, pattern, year, prefixPattern, externalEPGTitlePrefixSQL)
	if err != nil {
		return nil, 0, false, errSourceStore
	}
	defer rows.Close()
	type pendingEntry struct {
		item CatalogItem
		key  string
	}
	pending := make([]pendingEntry, 0, 1024)
	keySet := make(map[string]struct{}, 256)
	for rows.Next() {
		var item CatalogItem
		var hasImage bool
		var epgID string
		if err := rows.Scan(&item.ID, &item.Title, &item.CategoryID, &item.Language, &item.ContainerExtension, &item.ContentKey, &hasImage, &epgID); err != nil {
			return nil, 0, false, errSourceStore
		}
		key := externalEPGChannelKey(item.Title, epgID)
		if key == "" {
			continue
		}
		item.Kind = "live"
		if _, degraded := hidden[item.ID]; degraded {
			if !includeHidden {
				continue
			}
			item.Health = "degraded"
		}
		if hasImage {
			item.ImageURL = "/api/v1/sources/" + url.PathEscape(sourceID) + "/images/live/" + url.PathEscape(item.ID)
		}
		pending = append(pending, pendingEntry{item: item, key: key})
		keySet[key] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, false, errSourceStore
	}
	if len(keySet) == 0 {
		return storeCache([]CatalogItem{}, 0)
	}
	readyKeys, err := a.externalEPGReadyChannelKeys(ctx, tx, feedKeys, sortedStringKeys(keySet), now)
	if err != nil {
		return nil, 0, false, errSourceStore
	}
	byKey := make(map[string][]CatalogItem, len(readyKeys))
	order := make([]string, 0, len(readyKeys))
	for _, entry := range pending {
		if _, ok := readyKeys[entry.key]; !ok {
			continue
		}
		if _, exists := byKey[entry.key]; !exists {
			order = append(order, entry.key)
		}
		byKey[entry.key] = append(byKey[entry.key], entry.item)
	}
	total := len(order)
	if total == 0 {
		return storeCache([]CatalogItem{}, 0)
	}
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	items := make([]CatalogItem, 0, end-start)
	for _, key := range order[start:end] {
		variants := byKey[key]
		sort.SliceStable(variants, func(i, j int) bool {
			leftDegraded := variants[i].Health == "degraded"
			rightDegraded := variants[j].Health == "degraded"
			if leftDegraded != rightDegraded {
				return !leftDegraded
			}
			left, right := liveGuideVariantRank(variants[i].Title), liveGuideVariantRank(variants[j].Title)
			if left != right {
				return left > right
			}
			return variants[i].ID < variants[j].ID
		})
		if len(variants) > liveGuideGroupMaxVariants {
			variants = variants[:liveGuideGroupMaxVariants]
		}
		primary := variants[0]
		if len(variants) > 1 {
			primary.Variants = append([]CatalogItem(nil), variants...)
		}
		items = append(items, primary)
	}
	return storeCache(items, total)
}
