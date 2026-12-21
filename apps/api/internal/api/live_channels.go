package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/jackc/pgx/v5"
)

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

func (a *API) queryLiveChannelNavigation(ctx context.Context, sourceID string, generation int64, channelID string) (liveChannelNavigation, error) {
	rows, err := a.cfg.DB.Query(ctx, `WITH ordered AS (
SELECT e.id,e.title,e.category_id,e.language,e.extension,e.content_key,(e.image_ciphertext IS NOT NULL) AS has_image,
       ROW_NUMBER() OVER (ORDER BY e.title_search,e.id) AS position,
       COUNT(*) OVER () AS total
FROM source_catalog_entries e
JOIN source_catalog_state s ON s.source_id=e.source_id AND s.active_generation=e.generation
WHERE e.source_id=$1 AND e.generation=$2 AND e.kind='live'
), current_row AS (
SELECT position,total FROM ordered WHERE id=$3
)
SELECT o.id,o.title,o.category_id,o.language,o.extension,o.content_key,o.has_image,o.position,o.total
FROM ordered o CROSS JOIN current_row c
WHERE o.id=$3
   OR (c.total>1 AND o.position = CASE WHEN c.position=1 THEN c.total ELSE c.position-1 END)
   OR (c.total>1 AND o.position = CASE WHEN c.position=c.total THEN 1 ELSE c.position+1 END)
ORDER BY o.position`, sourceID, generation, channelID)
	if err != nil {
		return liveChannelNavigation{}, errSourceStore
	}
	defer rows.Close()
	type entry struct {
		item     CatalogItem
		position int
	}
	entries := make([]entry, 0, 3)
	var currentPosition, total int
	for rows.Next() {
		var item CatalogItem
		var hasImage bool
		var position, rowTotal int
		if err := rows.Scan(&item.ID, &item.Title, &item.CategoryID, &item.Language, &item.ContainerExtension, &item.ContentKey, &hasImage, &position, &rowTotal); err != nil {
			return liveChannelNavigation{}, errSourceStore
		}
		item.Kind = "live"
		if hasImage {
			item.ImageURL = fmt.Sprintf("/api/v1/sources/%s/images/live/%s", url.PathEscape(sourceID), url.PathEscape(item.ID))
		}
		entries = append(entries, entry{item: item, position: position})
		if item.ID == channelID {
			currentPosition, total = position, rowTotal
		}
	}
	if err := rows.Err(); err != nil {
		return liveChannelNavigation{}, errSourceStore
	}
	if currentPosition == 0 || total == 0 {
		return liveChannelNavigation{}, pgx.ErrNoRows
	}
	navigation := liveChannelNavigation{Number: currentPosition, Total: total}
	if total > 1 {
		previousPosition := currentPosition - 1
		if previousPosition < 1 {
			previousPosition = total
		}
		nextPosition := currentPosition + 1
		if nextPosition > total {
			nextPosition = 1
		}
		for _, candidate := range entries {
			item := candidate.item
			if item.ID == channelID {
				navigation.Current = item
				continue
			}
			if candidate.position == previousPosition {
				previous := item
				navigation.Previous = &previous
			}
			if candidate.position == nextPosition {
				next := item
				navigation.Next = &next
			}
		}
	} else {
		for _, candidate := range entries {
			if candidate.item.ID == channelID {
				navigation.Current = candidate.item
			}
		}
	}
	if navigation.Current.ID == "" {
		return liveChannelNavigation{}, pgx.ErrNoRows
	}
	return navigation, nil
}
