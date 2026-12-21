package api

import (
	"context"
	"net/http"
)

type accountLanguageOption struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	CatalogLanguage string `json:"catalogLanguage"`
}

var accountLanguageOptions = []accountLanguageOption{
	{Code: "es-ES", Name: "Español (España)", CatalogLanguage: "es-es"},
	{Code: "es-MX", Name: "Español latino", CatalogLanguage: "es-419"},
	{Code: "en-US", Name: "English", CatalogLanguage: "en"},
}

func supportedAccountLanguage(language string) bool {
	for _, option := range accountLanguageOptions {
		if option.Code == language {
			return true
		}
	}
	return false
}

func (a *API) accountLanguage(ctx context.Context, userID string) (string, error) {
	var language string
	err := a.cfg.DB.QueryRow(ctx, `SELECT preferred_language FROM users WHERE id=$1`, userID).Scan(&language)
	return language, err
}

func (a *API) accountPreferences(ctx context.Context, userID string) (string, string, error) {
	var language, progressSource string
	err := a.cfg.DB.QueryRow(ctx, `SELECT preferred_language,progress_source FROM users WHERE id=$1`, userID).Scan(&language, &progressSource)
	return language, progressSource, err
}

func (a *API) getAccountPreferences(w http.ResponseWriter, r *http.Request) {
	userID := requestSession(r).User.ID
	language, progressSource, err := a.accountPreferences(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "ACCOUNT_PREFERENCES_UNAVAILABLE", "No se pudieron cargar las preferencias de la cuenta.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"language": language, "languages": accountLanguageOptions, "progressSource": progressSource})
}

func (a *API) putAccountPreferences(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Language       *string `json:"language"`
		ProgressSource *string `json:"progressSource"`
	}
	decodeErr := decodeJSON(w, r, &input)
	languageProvided := input.Language != nil
	progressProvided := input.ProgressSource != nil
	languageValid := true
	if languageProvided {
		languageValid = supportedAccountLanguage(*input.Language)
	}
	progressValid := true
	if progressProvided {
		progressValid = *input.ProgressSource == "trakt" || *input.ProgressSource == "local"
	}
	hasChange := languageProvided || progressProvided
	if decodeErr != nil || !hasChange || !languageValid || !progressValid {
		writeError(w, http.StatusBadRequest, "INVALID_PREFERENCES", "Revisa las preferencias de la cuenta.")
		return
	}
	userID := requestSession(r).User.ID
	var language, progressSource string
	if input.ProgressSource == nil {
		if err := a.cfg.DB.QueryRow(r.Context(), `UPDATE users SET preferred_language=COALESCE($2,preferred_language)
			WHERE id=$1 RETURNING preferred_language,progress_source`, userID, input.Language).Scan(&language, &progressSource); err != nil {
			writeError(w, http.StatusServiceUnavailable, "ACCOUNT_PREFERENCES_UNAVAILABLE", "No se pudo guardar la preferencia de la cuenta.")
			return
		}
	} else {
		lock := a.traktUserLock(userID)
		lock.Lock()
		defer lock.Unlock()
		tx, err := a.cfg.DB.Begin(r.Context())
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "ACCOUNT_PREFERENCES_UNAVAILABLE", "No se pudo guardar la preferencia de la cuenta.")
			return
		}
		defer tx.Rollback(context.Background())
		if *input.ProgressSource == "trakt" {
			var connected bool
			if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1)`, userID).Scan(&connected); err != nil {
				writeError(w, http.StatusServiceUnavailable, "ACCOUNT_PREFERENCES_UNAVAILABLE", "No se pudo comprobar la conexión con Trakt.")
				return
			}
			if !connected {
				writeError(w, http.StatusConflict, "TRAKT_NOT_CONNECTED", "Conecta Trakt para guardar allí el progreso.")
				return
			}
		}
		if err := tx.QueryRow(r.Context(), `UPDATE users SET preferred_language=COALESCE($2,preferred_language),progress_source=$3
			WHERE id=$1 RETURNING preferred_language,progress_source`, userID, input.Language, *input.ProgressSource).Scan(&language, &progressSource); err != nil {
			writeError(w, http.StatusServiceUnavailable, "ACCOUNT_PREFERENCES_UNAVAILABLE", "No se pudo guardar la preferencia de la cuenta.")
			return
		}
		if progressSource == "local" {
			if _, err := tx.Exec(r.Context(), `DELETE FROM trakt_scrobble_outbox WHERE user_id=$1`, userID); err != nil {
				writeError(w, http.StatusServiceUnavailable, "ACCOUNT_PREFERENCES_UNAVAILABLE", "No se pudieron cancelar los envíos pendientes a Trakt.")
				return
			}
			if _, err := tx.Exec(r.Context(), `DELETE FROM trakt_library_action_outbox WHERE user_id=$1`, userID); err != nil {
				writeError(w, http.StatusServiceUnavailable, "ACCOUNT_PREFERENCES_UNAVAILABLE", "No se pudieron cancelar las acciones pendientes de Trakt.")
				return
			}
			if _, err := tx.Exec(r.Context(), `UPDATE progress SET trakt_sync_status='local' WHERE user_id=$1 AND trakt_sync_status IN ('pending','failed')`, userID); err != nil {
				writeError(w, http.StatusServiceUnavailable, "ACCOUNT_PREFERENCES_UNAVAILABLE", "No se pudo actualizar el progreso local.")
				return
			}
			if _, err := tx.Exec(r.Context(), `UPDATE library_item_state SET trakt_sync_status='not_applicable',trakt_error_code=''
				WHERE user_id=$1 AND trakt_sync_status IN ('pending','failed')`, userID); err != nil {
				writeError(w, http.StatusServiceUnavailable, "ACCOUNT_PREFERENCES_UNAVAILABLE", "No se pudo actualizar el estado de la biblioteca.")
				return
			}
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeError(w, http.StatusServiceUnavailable, "ACCOUNT_PREFERENCES_UNAVAILABLE", "No se pudo guardar la preferencia de la cuenta.")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"language": language, "progressSource": progressSource})
}
