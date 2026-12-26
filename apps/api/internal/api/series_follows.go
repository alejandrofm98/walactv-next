package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type followedSeries struct {
	ID           string    `json:"id"`
	SourceID     string    `json:"sourceId"`
	SourceLabel  string    `json:"sourceLabel"`
	SeriesID     string    `json:"seriesId"`
	ContentKey   string    `json:"contentKey"`
	Title        string    `json:"title"`
	Availability string    `json:"availability"`
	PosterURL    string    `json:"posterUrl,omitempty"`
	BackdropURL  string    `json:"backdropUrl,omitempty"`
	ImageURL     string    `json:"imageUrl,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

func (a *API) applyFollowArtwork(ctx context.Context, userID string, follows []followedSeries) {
	refs := make([]mediaArtworkRef, 0, len(follows))
	for _, follow := range follows {
		if follow.SourceID != "" && follow.SeriesID != "" {
			refs = append(refs, mediaArtworkRef{sourceID: follow.SourceID, kind: "series", itemID: follow.SeriesID})
		}
	}
	artwork := a.lookupMediaArtwork(ctx, userID, refs)
	for index := range follows {
		art, ok := artwork[mediaArtworkKey(follows[index].SourceID, "series", follows[index].SeriesID)]
		if !ok {
			continue
		}
		follows[index].PosterURL = art.posterURL
		follows[index].BackdropURL = art.backdropURL
		follows[index].ImageURL = art.imageURL
	}
}

func (a *API) listSeriesFollows(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo cargar el seguimiento de series.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	rows, err := a.cfg.DB.Query(ctx, `SELECT f.id,f.source_id,COALESCE(s.label,''),f.series_id,f.content_key,
		COALESCE(e.title,f.title),
		CASE WHEN s.id IS NULL THEN 'source_unavailable'
			WHEN cs.active_generation IS NULL OR cs.active_generation=0 THEN 'catalog_unavailable'
			WHEN e.id IS NULL THEN 'series_unavailable'
			ELSE 'available' END,
		f.created_at,f.updated_at
		FROM series_follows f
		LEFT JOIN sources s ON s.id=f.source_id AND s.user_id=f.user_id
		LEFT JOIN source_catalog_state cs ON cs.source_id=s.id
		LEFT JOIN source_catalog_entries e ON e.source_id=f.source_id AND e.generation=cs.active_generation
			AND e.kind='series' AND e.id=f.series_id AND e.content_key=f.content_key
		WHERE f.user_id=$1 ORDER BY f.created_at DESC,f.id`, sess.User.ID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo cargar el seguimiento de series.")
		return
	}
	defer rows.Close()
	follows := make([]followedSeries, 0)
	for rows.Next() {
		var follow followedSeries
		if err := rows.Scan(&follow.ID, &follow.SourceID, &follow.SourceLabel, &follow.SeriesID, &follow.ContentKey,
			&follow.Title, &follow.Availability, &follow.CreatedAt, &follow.UpdatedAt); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo cargar el seguimiento de series.")
			return
		}
		follows = append(follows, follow)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo cargar el seguimiento de series.")
		return
	}
	a.applyFollowArtwork(ctx, sess.User.ID, follows)
	writeJSON(w, http.StatusOK, map[string]any{"follows": follows})
}

func (a *API) createSeriesFollow(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el seguimiento de la serie.")
		return
	}
	var input struct {
		SourceID string `json:"sourceId"`
		SeriesID string `json:"seriesId"`
	}
	if decodeJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Seguimiento de serie no válido.")
		return
	}
	if strings.TrimSpace(input.SourceID) == "" || !numericID(input.SeriesID) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Referencia de serie no válida.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el seguimiento de la serie.")
		return
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var contentKey, title, sourceLabel string
	err = tx.QueryRow(ctx, `SELECT e.content_key,e.title,s.label
		FROM sources s
		JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
		JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation
			AND e.kind='series' AND e.id=$3
		WHERE s.id=$1 AND s.user_id=$2 FOR SHARE OF cs`, input.SourceID, sess.User.ID, input.SeriesID).Scan(&contentKey, &title, &sourceLabel)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "La serie ya no está disponible en el catálogo activo.")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo validar la serie en el catálogo.")
		return
	}
	id, err := randomToken(18)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo guardar el seguimiento de la serie.")
		return
	}
	var follow followedSeries
	err = tx.QueryRow(ctx, `INSERT INTO series_follows(id,user_id,source_id,series_id,content_key,title)
		VALUES($1,$2,$3,$4,$5,$6)
		ON CONFLICT(user_id,source_id,series_id) DO UPDATE SET content_key=EXCLUDED.content_key,title=EXCLUDED.title,updated_at=now()
		RETURNING id,source_id,series_id,content_key,title,created_at,updated_at`, id, sess.User.ID, input.SourceID, input.SeriesID, contentKey, title).
		Scan(&follow.ID, &follow.SourceID, &follow.SeriesID, &follow.ContentKey, &follow.Title, &follow.CreatedAt, &follow.UpdatedAt)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el seguimiento de la serie.")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el seguimiento de la serie.")
		return
	}
	follow.Availability = "available"
	follow.SourceLabel = sourceLabel
	ref := mediaArtworkRef{sourceID: follow.SourceID, kind: "series", itemID: follow.SeriesID}
	if art, ok := a.lookupMediaArtwork(ctx, sess.User.ID, []mediaArtworkRef{ref})[mediaArtworkKey(ref.sourceID, ref.kind, ref.itemID)]; ok {
		follow.PosterURL, follow.BackdropURL, follow.ImageURL = art.posterURL, art.backdropURL, art.imageURL
	}
	writeJSON(w, http.StatusOK, follow)
}

func (a *API) deleteSeriesFollow(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo dejar de seguir la serie.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	tag, err := a.cfg.DB.Exec(ctx, `DELETE FROM series_follows WHERE id=$1 AND user_id=$2`, r.PathValue("id"), sess.User.ID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo dejar de seguir la serie.")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el seguimiento de la serie.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) getSeriesContinuation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo resolver la continuación.")
		return
	}
	seriesID := r.PathValue("seriesId")
	if !numericID(seriesID) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Referencia de serie no válida.")
		return
	}
	query := r.URL.Query()
	if len(query["afterEpisodeId"]) > 1 {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Referencia de episodio no válida.")
		return
	}
	afterEpisodeID := query.Get("afterEpisodeId")
	if afterEpisodeID != "" && !numericID(afterEpisodeID) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Referencia de episodio no válida.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 18*time.Second)
	defer cancel()
	sourceID := r.PathValue("id")
	src, ok, err := a.private.sourceFor(ctx, sess, sourceID)
	if err != nil {
		if errors.Is(err, errSourceSessionRevoked) {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
		} else {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar la fuente.")
		}
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	var activeGeneration int64
	err = a.cfg.DB.QueryRow(ctx, `SELECT cs.active_generation
		FROM sources s
		JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
		JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation
			AND e.kind='series' AND e.id=$3
		WHERE s.id=$1 AND s.user_id=$2`, sourceID, sess.User.ID, seriesID).Scan(&activeGeneration)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "unavailable", "reason": "series_or_catalog_unavailable"})
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo comprobar el catálogo activo.")
		return
	}
	data, err := a.private.episodes(ctx, src, seriesID)
	if err != nil {
		if errors.Is(err, errSourceRemoved) || errors.Is(err, errSourceSessionRevoked) {
			writeJSON(w, http.StatusOK, map[string]any{"status": "unavailable", "reason": "source_unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "unavailable", "reason": "episodes_unavailable"})
		return
	}
	var generationStillActive bool
	if err := a.cfg.DB.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM source_catalog_state cs JOIN source_catalog_entries e
			ON e.source_id=cs.source_id AND e.generation=cs.active_generation AND e.kind='series' AND e.id=$3
		JOIN sources s ON s.id=cs.source_id AND s.user_id=$2
		WHERE cs.source_id=$1 AND cs.active_generation=$4 AND cs.active_generation>0)`,
		sourceID, sess.User.ID, seriesID, activeGeneration).Scan(&generationStillActive); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo validar la generación del catálogo.")
		return
	}
	if !generationStillActive {
		writeJSON(w, http.StatusOK, map[string]any{"status": "unavailable", "reason": "catalog_changed"})
		return
	}
	episodes := make([]Episode, 0, len(data.episodes[seriesID]))
	for _, episode := range data.episodes[seriesID] {
		if numericID(episode.ID) && validLibraryContentKey(episode.ContentKey) && episode.Season >= 0 && episode.Episode >= 0 {
			episodes = append(episodes, episode)
		}
	}
	if a.cfg.DB != nil {
		a.attachAutomaticEpisodeIdentities(ctx, sess.User.ID, src.ID, seriesID, episodes)
	}
	result, err := resolveAuthorizedSeriesContinuation(ctx, a.cfg.DB, sess.User.ID, episodes, afterEpisodeID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo consultar el progreso de la serie.")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type continuationResult struct {
	Status  string   `json:"status"`
	Reason  string   `json:"reason,omitempty"`
	Episode *Episode `json:"episode,omitempty"`
}

func resolveAuthorizedSeriesContinuation(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, userID string, episodes []Episode, afterEpisodeID string) (continuationResult, error) {
	regular := make([]Episode, 0, len(episodes))
	byID := make(map[string]Episode, len(episodes))
	byContentKey := make(map[string]Episode, len(episodes))
	coordinateCounts := make(map[[2]int]int)
	idCounts := make(map[string]int)
	for _, episode := range episodes {
		idCounts[episode.ID]++
		if _, exists := byID[episode.ID]; !exists {
			byID[episode.ID] = episode
		}
		if episode.ContentKey != "" {
			byContentKey[episode.ContentKey] = episode
		}
		if episode.Season > 0 && episode.Episode > 0 {
			regular = append(regular, episode)
			coordinateCounts[[2]int{episode.Season, episode.Episode}]++
		}
	}
	sort.Slice(regular, func(i, j int) bool {
		if regular[i].Season != regular[j].Season {
			return regular[i].Season < regular[j].Season
		}
		if regular[i].Episode != regular[j].Episode {
			return regular[i].Episode < regular[j].Episode
		}
		return regular[i].ID < regular[j].ID
	})
	if len(regular) == 0 {
		return continuationResult{Status: "unavailable", Reason: "no_regular_episode"}, nil
	}
	if afterEpisodeID != "" {
		current, ok := byID[afterEpisodeID]
		if !ok {
			return continuationResult{Status: "unavailable", Reason: "episode_not_in_current_series"}, nil
		}
		if idCounts[afterEpisodeID] > 1 {
			return continuationResult{Status: "ambiguous", Reason: "duplicate_episode_id"}, nil
		}
		if current.Season <= 0 || current.Episode <= 0 {
			return continuationResult{Status: "unavailable", Reason: "special_episode_not_ordered"}, nil
		}
		if coordinateCounts[[2]int{current.Season, current.Episode}] > 1 {
			return continuationResult{Status: "ambiguous", Reason: "duplicate_episode_coordinates"}, nil
		}
		return nextRegularEpisode(regular, coordinateCounts, current)
	}
	keys := make([]string, 0, len(byContentKey))
	for key := range byContentKey {
		keys = append(keys, key)
	}
	if len(keys) > 0 {
		var progressKey string
		var position, duration float64
		var progressAt time.Time
		err := db.QueryRow(ctx, `SELECT p.content_key,p.position_seconds,p.duration_seconds,p.updated_at
			FROM progress p LEFT JOIN library_item_state state ON state.user_id=p.user_id AND state.content_key=p.content_key
			WHERE p.user_id=$1 AND p.kind='episode' AND p.content_key=ANY($2::text[])
			AND COALESCE(state.watched,false)=false AND COALESCE(state.hidden,false)=false
			AND (state.restart_at IS NULL OR p.updated_at>state.restart_at)
			ORDER BY p.updated_at DESC LIMIT 1`, userID, keys).Scan(&progressKey, &position, &duration, &progressAt)
		hasProgress := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return continuationResult{}, err
		}
		var nextUpKey string
		var nextUpAt time.Time
		nextUpErr := db.QueryRow(ctx, `SELECT n.content_key,n.updated_at
			FROM series_next_up n LEFT JOIN library_item_state state ON state.user_id=n.user_id AND state.content_key=n.content_key
			WHERE n.user_id=$1 AND n.content_key=ANY($2::text[])
			AND COALESCE(state.watched,false)=false AND COALESCE(state.hidden,false)=false
			AND (state.restart_at IS NULL OR n.updated_at>state.restart_at)
			ORDER BY n.updated_at DESC LIMIT 1`, userID, keys).Scan(&nextUpKey, &nextUpAt)
		if nextUpErr != nil && !errors.Is(nextUpErr, pgx.ErrNoRows) {
			return continuationResult{}, nextUpErr
		}
		if nextUpErr == nil && (!hasProgress || nextUpAt.After(progressAt)) {
			current, ok := byContentKey[nextUpKey]
			if ok {
				if current.Season <= 0 || current.Episode <= 0 {
					return continuationResult{Status: "unavailable", Reason: "special_episode_not_ordered"}, nil
				}
				if coordinateCounts[[2]int{current.Season, current.Episode}] > 1 {
					return continuationResult{Status: "ambiguous", Reason: "duplicate_episode_coordinates"}, nil
				}
				return continuationResult{Status: "ready", Reason: "next_up", Episode: &current}, nil
			}
		}
		if hasProgress {
			current := byContentKey[progressKey]
			if current.Season <= 0 || current.Episode <= 0 {
				return continuationResult{Status: "unavailable", Reason: "special_episode_not_ordered"}, nil
			}
			if coordinateCounts[[2]int{current.Season, current.Episode}] > 1 {
				return continuationResult{Status: "ambiguous", Reason: "duplicate_episode_coordinates"}, nil
			}
			if progressCompleted(position, duration) {
				return nextRegularEpisode(regular, coordinateCounts, current)
			}
			return continuationResult{Status: "ready", Reason: "in_progress", Episode: &current}, nil
		}
	}
	first := regular[0]
	if coordinateCounts[[2]int{first.Season, first.Episode}] > 1 {
		return continuationResult{Status: "ambiguous", Reason: "duplicate_episode_coordinates"}, nil
	}
	return continuationResult{Status: "ready", Reason: "first_regular_episode", Episode: &first}, nil
}

func nextRegularEpisode(episodes []Episode, coordinateCounts map[[2]int]int, current Episode) (continuationResult, error) {
	for i := range episodes {
		candidate := episodes[i]
		if candidate.Season < current.Season || candidate.Season == current.Season && candidate.Episode <= current.Episode {
			continue
		}
		if coordinateCounts[[2]int{candidate.Season, candidate.Episode}] > 1 {
			return continuationResult{Status: "ambiguous", Reason: "duplicate_episode_coordinates"}, nil
		}
		return continuationResult{Status: "ready", Reason: "next_regular_episode", Episode: &candidate}, nil
	}
	return continuationResult{Status: "finished", Reason: "no_regular_successor"}, nil
}
