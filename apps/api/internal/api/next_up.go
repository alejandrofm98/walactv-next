package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const completedProgressRatio = 0.95

// progressCompleted centralizes the near-end completion rule used by
// continuation and progress consumers. The client applies the same ratio when
// leaving a movie or episode before the media element emits ended.
func progressCompleted(position, duration float64) bool {
	return duration > 0 && position > 0 && position/duration >= completedProgressRatio
}

func isNextUpProgressItem(item map[string]any) bool {
	value, _ := item["nextUp"].(bool)
	return value
}

func progressDestinationSeriesKey(item map[string]any) string {
	if nonEmptyProgressString(item, "kind") != "episode" {
		return ""
	}
	destination, ok := item["destination"].(map[string]any)
	if !ok {
		return ""
	}
	sourceID, _ := destination["sourceId"].(string)
	seriesID, _ := destination["seriesId"].(string)
	if sourceID == "" || seriesID == "" {
		return ""
	}
	return sourceID + "\x00" + seriesID
}

func filterNextUpProgress(items []map[string]any, workKeys map[int][]string) ([]map[string]any, map[int][]string) {
	realWorkKeys := make(map[string]struct{})
	realSeries := make(map[string]struct{})
	realContentKeys := make(map[string]struct{})
	for index, item := range items {
		if isNextUpProgressItem(item) {
			continue
		}
		for _, key := range workKeys[index] {
			realWorkKeys[key] = struct{}{}
		}
		if key := progressDestinationSeriesKey(item); key != "" {
			realSeries[key] = struct{}{}
		}
		if key := nonEmptyProgressString(item, "contentKey"); key != "" {
			realContentKeys[key] = struct{}{}
		}
	}
	filtered := make([]map[string]any, 0, len(items))
	filteredKeys := make(map[int][]string, len(items))
	for index, item := range items {
		if isNextUpProgressItem(item) {
			// A next-up card is only safe when its exact destination still
			// resolves in the active source and no real progress for the series
			// (or for that episode) exists. Actual playback always wins.
			status, _ := item["resolutionStatus"].(string)
			if status != "exact" || progressDestinationSeriesKey(item) == "" {
				continue
			}
			if _, exists := realContentKeys[nonEmptyProgressString(item, "contentKey")]; exists {
				continue
			}
			if _, exists := realSeries[progressDestinationSeriesKey(item)]; exists {
				continue
			}
			conflict := false
			for _, key := range workKeys[index] {
				if _, exists := realWorkKeys[key]; exists {
					conflict = true
					break
				}
			}
			if conflict {
				continue
			}
		}
		outIndex := len(filtered)
		filtered = append(filtered, item)
		filteredKeys[outIndex] = workKeys[index]
	}
	return filtered, filteredKeys
}

func (a *API) attachNextUpProgress(ctx context.Context, userID string, items []map[string]any) ([]map[string]any, error) {
	if a.cfg.DB == nil {
		return items, nil
	}
	rows, err := a.cfg.DB.Query(ctx, `SELECT n.content_key,n.title,n.season,n.episode,n.updated_at,e.title
		FROM series_next_up n
		JOIN sources s ON s.id=n.source_id AND s.user_id=n.user_id
		JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
		JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation
			AND e.kind='series' AND e.id=n.series_id
		WHERE n.user_id=$1
		ORDER BY n.updated_at DESC
		LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var contentKey, episodeTitle, seriesTitle string
		var season, episode int
		var updatedAt time.Time
		if err := rows.Scan(&contentKey, &episodeTitle, &season, &episode, &updatedAt, &seriesTitle); err != nil {
			return nil, err
		}
		title := fmt.Sprintf("%s · T%02d E%02d", seriesTitle, season, episode)
		if trimmed := strings.TrimSpace(episodeTitle); trimmed != "" {
			title += " · " + trimmed
		}
		items = append(items, map[string]any{
			"progressId":       "next:" + contentKey,
			"contentKey":       contentKey,
			"title":            title,
			"catalogTitle":     seriesTitle,
			"kind":             "episode",
			"positionSeconds":  0.0,
			"durationSeconds":  0.0,
			"updatedAt":        updatedAt,
			"syncStatus":       "local",
			"nextUp":           true,
			"resolutionStatus": "unavailable",
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (a *API) putLibraryNextUp(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el siguiente episodio.")
		return
	}
	previousKey := r.PathValue("contentKey")
	if !validLibraryContentKey(previousKey) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Episodio anterior no válido.")
		return
	}
	var input struct {
		ContentKey string `json:"contentKey"`
		Title      string `json:"title"`
		Season     int    `json:"season"`
		Episode    int    `json:"episode"`
	}
	if decodeJSON(w, r, &input) != nil || !validLibraryContentKey(input.ContentKey) || input.ContentKey == previousKey ||
		input.Season <= 0 || input.Season > 100000 || input.Episode <= 0 || input.Episode > 100000 {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Siguiente episodio no válido.")
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" || len(input.Title) > 500 {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Título del siguiente episodio no válido.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	destinations, err := a.resolveEpisodeDestinations(ctx, sess.User.ID, []string{previousKey, input.ContentKey})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo validar el siguiente episodio.")
		return
	}
	previousDestination := destinations[previousKey]
	nextDestination := destinations[input.ContentKey]
	if previousDestination == nil || nextDestination == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "El episodio ya no está disponible en el catálogo activo.")
		return
	}
	previousSource, _ := previousDestination["sourceId"].(string)
	previousSeries, _ := previousDestination["seriesId"].(string)
	nextSource, _ := nextDestination["sourceId"].(string)
	nextSeries, _ := nextDestination["seriesId"].(string)
	previousSeason, previousSeasonOK := resultInt(previousDestination["season"])
	previousEpisode, previousEpisodeOK := resultInt(previousDestination["episode"])
	nextSeason, nextSeasonOK := resultInt(nextDestination["season"])
	nextEpisode, nextEpisodeOK := resultInt(nextDestination["episode"])
	nextEpisodeID, _ := nextDestination["itemId"].(string)
	if previousSource == "" || previousSeries == "" || previousSource != nextSource || previousSeries != nextSeries ||
		!previousSeasonOK || !previousEpisodeOK || !nextSeasonOK || !nextEpisodeOK || previousSeason <= 0 || previousEpisode <= 0 ||
		nextSeason != input.Season || nextEpisode != input.Episode || !numericID(nextEpisodeID) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "El episodio no es un sucesor válido de la serie.")
		return
	}
	if nextSeason < previousSeason || nextSeason == previousSeason && nextEpisode <= previousEpisode {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "El siguiente episodio debe ser posterior al actual.")
		return
	}
	var updatedAt time.Time
	err = a.cfg.DB.QueryRow(ctx, `INSERT INTO series_next_up(user_id,source_id,series_id,previous_content_key,content_key,episode_id,title,season,episode,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,now())
		ON CONFLICT(user_id,source_id,series_id) DO UPDATE SET
			previous_content_key=EXCLUDED.previous_content_key,
			content_key=EXCLUDED.content_key,
			episode_id=EXCLUDED.episode_id,
			title=EXCLUDED.title,
			season=EXCLUDED.season,
			episode=EXCLUDED.episode,
			updated_at=now()
		RETURNING updated_at`, sess.User.ID, previousSource, previousSeries, previousKey, input.ContentKey, nextEpisodeID, input.Title, nextSeason, nextEpisode).Scan(&updatedAt)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el siguiente episodio.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contentKey": input.ContentKey,
		"title":      input.Title,
		"season":     nextSeason,
		"episode":    nextEpisode,
		"updatedAt":  updatedAt,
	})
}
