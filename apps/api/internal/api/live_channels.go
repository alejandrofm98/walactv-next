package api

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	liveNavigationTotalTTL  = 30 * time.Second
	liveNavigationMaxCaches = 128
)

type liveNavTotalCache struct {
	total     int
	expiresAt time.Time
}

// liveChannelNavigation keeps the catalog order used by the live channel list:
// normalized title, then stable item ID. Previous and next wrap around ends.
type liveChannelNavigation struct {
	Current  CatalogItem  `json:"current"`
	Previous *CatalogItem `json:"previous,omitempty"`
	Next     *CatalogItem `json:"next,omitempty"`
	Number   int          `json:"number"`
	Total    int          `json:"total"`
}

func (a *API) getLiveChannelNavigation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	src, ok := a.catalogSource(w, r)
	if !ok {
		return
	}
	channelID := r.PathValue("itemId")
	if !numericID(channelID) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "ID de canal no válido.")
		return
	}
	if a.cfg.DB == nil {
		item, found := a.private.authorizedItem(src.ID, "live", channelID)
		if !found {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el canal.")
			return
		}
		item.Kind = "live"
		writeJSON(w, http.StatusOK, liveChannelNavigation{Current: item, Number: 1, Total: 1})
		return
	}
	generation, found, err := a.activeLiveChannel(r.Context(), src, channelID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el canal.")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el canal.")
		return
	}
	navigation, err := a.queryLiveChannelNavigation(r.Context(), src.ID, generation, channelID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el canal.")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el canal.")
		return
	}
	writeJSON(w, http.StatusOK, navigation)
}

func liveHiddenCacheKey(sourceID string, generation int64, hiddenIDs []string) string {
	hash := fnv.New64a()
	for _, id := range hiddenIDs {
		_, _ = hash.Write([]byte(id))
		_, _ = hash.Write([]byte{0})
	}
	return sourceID + ":" + strconv.FormatInt(generation, 10) + ":" + strconv.FormatUint(hash.Sum64(), 16)
}

func (a *API) liveNavigationVisibleTotal(ctx context.Context, sourceID string, generation int64, hiddenIDs []string) (int, error) {
	key := liveHiddenCacheKey(sourceID, generation, hiddenIDs)
	now := time.Now()
	if a.private != nil {
		a.private.navTotalMu.Lock()
		cached, ok := a.private.navTotals[key]
		if ok && now.Before(cached.expiresAt) {
			a.private.navTotalMu.Unlock()
			return cached.total, nil
		}
		a.private.navTotalMu.Unlock()
	}
	var total int
	err := a.cfg.DB.QueryRow(ctx, `SELECT count(*)
		FROM source_catalog_entries e
		JOIN source_catalog_state s ON s.source_id=e.source_id AND s.active_generation=e.generation
		WHERE e.source_id=$1 AND e.generation=$2 AND e.kind='live'
		  AND (cardinality($3::text[])=0 OR NOT (e.id = ANY($3::text[])))`, sourceID, generation, hiddenIDs).Scan(&total)
	if err != nil {
		return 0, err
	}
	if a.private != nil {
		a.private.navTotalMu.Lock()
		if len(a.private.navTotals) >= liveNavigationMaxCaches {
			for cacheKey, entry := range a.private.navTotals {
				if !now.Before(entry.expiresAt) {
					delete(a.private.navTotals, cacheKey)
				}
			}
			if len(a.private.navTotals) >= liveNavigationMaxCaches {
				a.private.navTotals = map[string]liveNavTotalCache{}
			}
		}
		a.private.navTotals[key] = liveNavTotalCache{total: total, expiresAt: now.Add(liveNavigationTotalTTL)}
		a.private.navTotalMu.Unlock()
	}
	return total, nil
}

func scanLiveNavigationItem(scanner interface{ Scan(dest ...any) error }, sourceID string) (CatalogItem, error) {
	var item CatalogItem
	var hasImage bool
	if err := scanner.Scan(&item.ID, &item.Title, &item.CategoryID, &item.Language, &item.ContainerExtension, &item.ContentKey, &hasImage); err != nil {
		return CatalogItem{}, err
	}
	item.Kind = "live"
	if hasImage {
		item.ImageURL = fmt.Sprintf("/api/v1/sources/%s/images/live/%s", url.PathEscape(sourceID), url.PathEscape(item.ID))
	}
	return item, nil
}

func (a *API) queryLiveNavigationNeighbor(ctx context.Context, sourceID string, generation int64, titleSearch, channelID, operator string, hiddenIDs []string) (CatalogItem, bool, error) {
	if operator != "<" && operator != ">" {
		return CatalogItem{}, false, errors.New("invalid navigation operator")
	}
	order := "ASC"
	if operator == "<" {
		order = "DESC"
	}
	query := fmt.Sprintf(`SELECT e.id,e.title,e.category_id,e.language,e.extension,e.content_key,(e.image_ciphertext IS NOT NULL)
		FROM source_catalog_entries e
		WHERE e.source_id=$1 AND e.generation=$2 AND e.kind='live'
		  AND (e.title_search,e.id) %s ($3,$4)
		  AND (cardinality($5::text[])=0 OR NOT (e.id = ANY($5::text[])))
		ORDER BY e.title_search %s,e.id %s LIMIT 1`, operator, order, order)
	item, err := scanLiveNavigationItem(a.cfg.DB.QueryRow(ctx, query, sourceID, generation, titleSearch, channelID, hiddenIDs), sourceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return CatalogItem{}, false, nil
	}
	if err != nil {
		return CatalogItem{}, false, err
	}
	return item, true, nil
}

func (a *API) queryLiveNavigationEdge(ctx context.Context, sourceID string, generation int64, hiddenIDs []string, reverse bool) (CatalogItem, bool, error) {
	order := "ASC"
	if reverse {
		order = "DESC"
	}
	query := fmt.Sprintf(`SELECT e.id,e.title,e.category_id,e.language,e.extension,e.content_key,(e.image_ciphertext IS NOT NULL)
		FROM source_catalog_entries e
		WHERE e.source_id=$1 AND e.generation=$2 AND e.kind='live'
		  AND (cardinality($3::text[])=0 OR NOT (e.id = ANY($3::text[])))
		ORDER BY e.title_search %s,e.id %s LIMIT 1`, order, order)
	item, err := scanLiveNavigationItem(a.cfg.DB.QueryRow(ctx, query, sourceID, generation, hiddenIDs), sourceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return CatalogItem{}, false, nil
	}
	if err != nil {
		return CatalogItem{}, false, err
	}
	return item, true, nil
}

func (a *API) queryLiveChannelNavigation(ctx context.Context, sourceID string, generation int64, channelID string) (liveChannelNavigation, error) {
	hidden := a.hiddenLiveChannels(ctx, sourceID)
	hiddenIDs := sortedStringSet(hidden)
	var current CatalogItem
	var titleSearch string
	var hasImage bool
	err := a.cfg.DB.QueryRow(ctx, `SELECT e.id,e.title,e.category_id,e.language,e.extension,e.content_key,(e.image_ciphertext IS NOT NULL),e.title_search
		FROM source_catalog_entries e
		JOIN source_catalog_state s ON s.source_id=e.source_id AND s.active_generation=e.generation
		WHERE e.source_id=$1 AND e.generation=$2 AND e.kind='live' AND e.id=$3`, sourceID, generation, channelID).
		Scan(&current.ID, &current.Title, &current.CategoryID, &current.Language, &current.ContainerExtension, &current.ContentKey, &hasImage, &titleSearch)
	if errors.Is(err, pgx.ErrNoRows) {
		return liveChannelNavigation{}, pgx.ErrNoRows
	}
	if err != nil {
		return liveChannelNavigation{}, errSourceStore
	}
	current.Kind = "live"
	if hasImage {
		current.ImageURL = fmt.Sprintf("/api/v1/sources/%s/images/live/%s", url.PathEscape(sourceID), url.PathEscape(current.ID))
	}
	_, currentHidden := hidden[channelID]
	if currentHidden {
		current.Health = "degraded"
	}
	visibleTotal, err := a.liveNavigationVisibleTotal(ctx, sourceID, generation, hiddenIDs)
	if err != nil {
		return liveChannelNavigation{}, errSourceStore
	}
	if visibleTotal == 0 && !currentHidden {
		return liveChannelNavigation{}, pgx.ErrNoRows
	}
	total := visibleTotal
	if currentHidden {
		total++
	}
	var before int
	if err := a.cfg.DB.QueryRow(ctx, `SELECT count(*)
		FROM source_catalog_entries e
		WHERE e.source_id=$1 AND e.generation=$2 AND e.kind='live'
		  AND (e.title_search < $3 OR (e.title_search = $3 AND e.id < $4))
		  AND (cardinality($5::text[])=0 OR NOT (e.id = ANY($5::text[])))`,
		sourceID, generation, titleSearch, channelID, hiddenIDs).Scan(&before); err != nil {
		return liveChannelNavigation{}, errSourceStore
	}
	navigation := liveChannelNavigation{Current: current, Number: before + 1, Total: total}
	if total > 1 {
		previous, ok, err := a.queryLiveNavigationNeighbor(ctx, sourceID, generation, titleSearch, channelID, "<", hiddenIDs)
		if err != nil {
			return liveChannelNavigation{}, errSourceStore
		}
		if !ok {
			previous, ok, err = a.queryLiveNavigationEdge(ctx, sourceID, generation, hiddenIDs, true)
			if err != nil {
				return liveChannelNavigation{}, errSourceStore
			}
		}
		if ok {
			navigation.Previous = &previous
		}
		next, ok, err := a.queryLiveNavigationNeighbor(ctx, sourceID, generation, titleSearch, channelID, ">", hiddenIDs)
		if err != nil {
			return liveChannelNavigation{}, errSourceStore
		}
		if !ok {
			next, ok, err = a.queryLiveNavigationEdge(ctx, sourceID, generation, hiddenIDs, false)
			if err != nil {
				return liveChannelNavigation{}, errSourceStore
			}
		}
		if ok {
			navigation.Next = &next
		}
	}
	return navigation, nil
}
