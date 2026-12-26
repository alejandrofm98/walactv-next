package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type contentFeedback struct {
	ContentKey string `json:"contentKey"`
	Liked      bool   `json:"liked"`
	Disliked   bool   `json:"disliked"`
	Seen       bool   `json:"seen"`
	Dismissed  bool   `json:"dismissed"`
}

func (a *API) listContentFeedback(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "FEEDBACK_UNAVAILABLE", "No se pudieron cargar las valoraciones.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	rows, err := a.cfg.DB.Query(ctx, `SELECT content_key,liked,disliked,seen,dismissed FROM user_content_feedback WHERE user_id=$1 ORDER BY updated_at DESC LIMIT 1000`, requestSession(r).User.ID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "FEEDBACK_UNAVAILABLE", "No se pudieron cargar las valoraciones.")
		return
	}
	defer rows.Close()
	items := make([]contentFeedback, 0)
	for rows.Next() {
		var item contentFeedback
		if err := rows.Scan(&item.ContentKey, &item.Liked, &item.Disliked, &item.Seen, &item.Dismissed); err != nil {
			writeError(w, http.StatusServiceUnavailable, "FEEDBACK_UNAVAILABLE", "No se pudieron cargar las valoraciones.")
			return
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		writeError(w, http.StatusServiceUnavailable, "FEEDBACK_UNAVAILABLE", "No se pudieron cargar las valoraciones.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"feedback": items})
}

func (a *API) putContentFeedback(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "FEEDBACK_UNAVAILABLE", "No se pudo guardar la valoración.")
		return
	}
	contentKey := r.PathValue("contentKey")
	if !validLibraryContentKey(contentKey) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Referencia de contenido no válida.")
		return
	}
	var input struct {
		Liked     *bool `json:"liked"`
		Disliked  *bool `json:"disliked"`
		Seen      *bool `json:"seen"`
		Dismissed *bool `json:"dismissed"`
	}
	if decodeJSON(w, r, &input) != nil || (input.Liked == nil && input.Disliked == nil && input.Seen == nil && input.Dismissed == nil) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Valoración no válida.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	var current contentFeedback
	err := a.cfg.DB.QueryRow(ctx, `SELECT content_key,liked,disliked,seen,dismissed FROM user_content_feedback WHERE user_id=$1 AND content_key=$2`, sess.User.ID, contentKey).Scan(
		&current.ContentKey, &current.Liked, &current.Disliked, &current.Seen, &current.Dismissed)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusServiceUnavailable, "FEEDBACK_UNAVAILABLE", "No se pudo guardar la valoración.")
		return
	}
	current.ContentKey = contentKey
	if input.Liked != nil {
		current.Liked = *input.Liked
		if current.Liked {
			current.Disliked = false
		}
	}
	if input.Disliked != nil {
		current.Disliked = *input.Disliked
		if current.Disliked {
			current.Liked = false
		}
	}
	if input.Seen != nil {
		current.Seen = *input.Seen
	}
	if input.Dismissed != nil {
		current.Dismissed = *input.Dismissed
	}
	_, err = a.cfg.DB.Exec(ctx, `INSERT INTO user_content_feedback(user_id,content_key,liked,disliked,seen,dismissed,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,now())
		ON CONFLICT (user_id,content_key) DO UPDATE SET liked=EXCLUDED.liked,disliked=EXCLUDED.disliked,
		seen=EXCLUDED.seen,dismissed=EXCLUDED.dismissed,updated_at=now()`,
		sess.User.ID, contentKey, current.Liked, current.Disliked, current.Seen, current.Dismissed)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "FEEDBACK_UNAVAILABLE", "No se pudo guardar la valoración.")
		return
	}
	writeJSON(w, http.StatusOK, current)
}
