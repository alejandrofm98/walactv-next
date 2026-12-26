package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
)

const maxHomeRows = 60

type homeRowPreference struct {
	ID      string `json:"id"`
	Visible bool   `json:"visible"`
}

var homeRowIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9:_-]{0,63}$`)

func validHomeRowPreferences(rows []homeRowPreference) bool {
	if len(rows) > maxHomeRows {
		return false
	}
	seen := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if !homeRowIDPattern.MatchString(row.ID) {
			return false
		}
		if _, exists := seen[row.ID]; exists {
			return false
		}
		seen[row.ID] = struct{}{}
	}
	return true
}

func (a *API) loadHomeRowPreferences(ctx context.Context, userID string) ([]homeRowPreference, error) {
	rows := []homeRowPreference{}
	var payload []byte
	err := a.cfg.DB.QueryRow(ctx, `SELECT rows::text FROM user_home_preferences WHERE user_id=$1`, userID).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return rows, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(payload, &rows); err != nil || !validHomeRowPreferences(rows) {
		return []homeRowPreference{}, nil
	}
	return rows, nil
}

func (a *API) getHomePreferences(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "HOME_PREFERENCES_UNAVAILABLE", "No se pudieron cargar las preferencias de Inicio.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	rows, err := a.loadHomeRowPreferences(ctx, requestSession(r).User.ID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "HOME_PREFERENCES_UNAVAILABLE", "No se pudieron cargar las preferencias de Inicio.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows})
}

func (a *API) putHomePreferences(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "HOME_PREFERENCES_UNAVAILABLE", "No se pudieron guardar las preferencias de Inicio.")
		return
	}
	var input struct {
		Rows []homeRowPreference `json:"rows"`
	}
	if decodeJSON(w, r, &input) != nil || input.Rows == nil || !validHomeRowPreferences(input.Rows) {
		writeError(w, http.StatusBadRequest, "INVALID_PREFERENCES", "Revisa las preferencias de Inicio.")
		return
	}
	payload, err := json.Marshal(input.Rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudieron guardar las preferencias de Inicio.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	_, err = a.cfg.DB.Exec(ctx, `INSERT INTO user_home_preferences(user_id,rows,updated_at) VALUES($1,$2::jsonb,now())
		ON CONFLICT (user_id) DO UPDATE SET rows=EXCLUDED.rows,updated_at=now()`, requestSession(r).User.ID, string(payload))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "HOME_PREFERENCES_UNAVAILABLE", "No se pudieron guardar las preferencias de Inicio.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": input.Rows})
}
