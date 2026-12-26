package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type libraryItemAction string

const (
	libraryActionWatched   libraryItemAction = "watched"
	libraryActionUnwatched libraryItemAction = "unwatched"
	libraryActionHidden    libraryItemAction = "hidden"
	libraryActionRestart   libraryItemAction = "restart"
)

func (a *API) putLibraryItemState(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el estado de la biblioteca.")
		return
	}
	contentKey := r.PathValue("contentKey")
	if !validLibraryContentKey(contentKey) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Referencia de contenido no válida.")
		return
	}
	var input struct {
		Action                libraryItemAction `json:"action"`
		ConfirmHistoryRemoval bool              `json:"confirmHistoryRemoval"`
	}
	if decodeJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Estado de biblioteca no válido.")
		return
	}
	if !validLibraryAction(input.Action) ||
		(input.Action == libraryActionUnwatched && !input.ConfirmHistoryRemoval) ||
		(input.Action != libraryActionUnwatched && input.ConfirmHistoryRemoval) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Acción no válida o falta confirmar la eliminación del historial de Trakt.")
		return
	}

	sess := requestSession(r)
	ctx, cancel := requestContext(r, 8*time.Second)
	defer cancel()
	kind, owned, err := a.ownedLibraryItemKind(ctx, sess.User.ID, contentKey)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo comprobar el elemento de la biblioteca.")
		return
	}
	if !owned || (kind != "movie" && kind != "episode") {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el elemento de la biblioteca.")
		return
	}

	// Keep explicit actions ordered with Trakt disconnect, refresh and playback
	// scrobble operations for this account.
	lock := a.traktUserLock(sess.User.ID)
	lock.Lock()
	defer lock.Unlock()

	var connected bool
	if err := a.cfg.DB.QueryRow(ctx, `SELECT progress_source='trakt' AND EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1) FROM users WHERE id=$1`, sess.User.ID).Scan(&connected); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo comprobar la conexión con Trakt.")
		return
	}
	configured := a.traktConfigured()
	var identity *traktMediaIdentity
	var identityErr error
	if connected && configured {
		identity, identityErr = a.libraryActionIdentity(ctx, sess.User.ID, contentKey, kind)
		if identityErr != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo resolver la identidad exacta para Trakt.")
			return
		}
	}

	syncStatus := "not_applicable"
	errorCode := ""
	if connected && !configured {
		syncStatus, errorCode = "failed", "trakt_not_configured"
	} else if connected && identity != nil {
		syncStatus = "pending"
	}
	identityJSON := []byte("{}")
	if identity != nil {
		identityJSON, err = json.Marshal(identity)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo preparar la acción de Trakt.")
			return
		}
	}

	actionAt := time.Now().UTC()
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el estado de la biblioteca.")
		return
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var sequence int64
	var watched, hidden bool
	var updatedAt time.Time
	err = tx.QueryRow(ctx, `INSERT INTO library_item_state(user_id,content_key,kind,watched,hidden,action_sequence,trakt_sync_status,trakt_error_code,last_action,restart_at,updated_at)
		VALUES($1,$2,$3,$4,$5,1,$6,$7,$8::text,CASE WHEN $8::text='restart' THEN $9::timestamptz ELSE NULL END,$9::timestamptz)
		ON CONFLICT(user_id,content_key) DO UPDATE SET kind=EXCLUDED.kind,
		watched=CASE WHEN $8::text='watched' THEN true WHEN $8::text='unwatched' THEN false ELSE library_item_state.watched END,
		hidden=CASE WHEN $8::text='hidden' THEN true ELSE false END,
		action_sequence=library_item_state.action_sequence+1,
		trakt_sync_status=EXCLUDED.trakt_sync_status,trakt_error_code=EXCLUDED.trakt_error_code,
		last_action=EXCLUDED.last_action,
		restart_at=CASE WHEN $8::text='restart' THEN EXCLUDED.restart_at ELSE library_item_state.restart_at END,
		updated_at=EXCLUDED.updated_at
		RETURNING action_sequence,watched,hidden,updated_at`, sess.User.ID, contentKey, kind,
		input.Action == libraryActionWatched, input.Action == libraryActionHidden, syncStatus, errorCode, string(input.Action), actionAt).
		Scan(&sequence, &watched, &hidden, &updatedAt)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el estado de la biblioteca.")
		return
	}
	if input.Action != libraryActionUnwatched {
		if _, err := tx.Exec(ctx, `DELETE FROM progress WHERE user_id=$1 AND content_key=$2`, sess.User.ID, contentKey); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo limpiar el progreso local.")
			return
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM series_next_up WHERE user_id=$1 AND (content_key=$2 OR previous_content_key=$2)`, sess.User.ID, contentKey); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo actualizar el siguiente episodio.")
		return
	}
	if _, err := tx.Exec(ctx, `DELETE FROM trakt_scrobble_outbox WHERE user_id=$1 AND content_key=$2 AND playback_started_at<=$3`, sess.User.ID, contentKey, actionAt); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo ordenar la sincronización de Trakt.")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE progress SET trakt_sync_status='local'
		WHERE user_id=$1 AND content_key=$2 AND trakt_sync_status='pending'
		AND NOT EXISTS (SELECT 1 FROM trakt_scrobble_outbox o WHERE o.user_id=progress.user_id AND o.playback_id=progress.playback_id)`, sess.User.ID, contentKey); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo actualizar el estado de sincronización del progreso.")
		return
	}

	if syncStatus == "pending" {
		var hasExisting bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM trakt_library_action_outbox WHERE user_id=$1 AND content_key=$2)`, sess.User.ID, contentKey).Scan(&hasExisting); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo preparar la sincronización de Trakt.")
			return
		}
		var queued int
		if !hasExisting {
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM trakt_library_action_outbox WHERE user_id=$1`, sess.User.ID).Scan(&queued); err != nil {
				writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo preparar la sincronización de Trakt.")
				return
			}
		}
		if hasExisting || queued < traktOutboxMaxRowsPerUser {
			_, err = tx.Exec(ctx, `INSERT INTO trakt_library_action_outbox(user_id,content_key,action_sequence,action,identity)
				VALUES($1,$2,$3,$4,$5::jsonb)
				ON CONFLICT(user_id,content_key) DO UPDATE SET action_sequence=EXCLUDED.action_sequence,action=EXCLUDED.action,
				identity=EXCLUDED.identity,state='pending',attempts=0,next_attempt_at=now(),lease_until=NULL,last_error_code='',updated_at=now()
				WHERE EXCLUDED.action_sequence>=trakt_library_action_outbox.action_sequence`, sess.User.ID, contentKey, sequence, string(input.Action), identityJSON)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar la acción pendiente de Trakt.")
				return
			}
		} else {
			syncStatus, errorCode = "failed", "queue_full"
			if _, err := tx.Exec(ctx, `UPDATE library_item_state SET trakt_sync_status=$3,trakt_error_code=$4 WHERE user_id=$1 AND content_key=$2 AND action_sequence=$5`, sess.User.ID, contentKey, syncStatus, errorCode, sequence); err != nil {
				writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el estado de sincronización.")
				return
			}
		}
	} else {
		// A newer local decision without a usable remote identity supersedes any
		// older queued intent for this exact item.
		if _, err := tx.Exec(ctx, `DELETE FROM trakt_library_action_outbox WHERE user_id=$1 AND content_key=$2`, sess.User.ID, contentKey); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo ordenar la sincronización de Trakt.")
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el estado de la biblioteca.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contentKey": contentKey, "kind": kind, "action": input.Action,
		"watched": watched, "hidden": hidden, "sequence": sequence,
		"updatedAt": updatedAt, "syncStatus": syncStatus, "syncErrorCode": errorCode,
	})
}

func (a *API) getLibraryItemState(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo consultar el estado de la biblioteca.")
		return
	}
	contentKey := r.PathValue("contentKey")
	if !validLibraryContentKey(contentKey) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Referencia de contenido no válida.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	var kind string
	var action string
	var watched, hidden bool
	var sequence int64
	var updatedAt time.Time
	var syncStatus, errorCode string
	err := a.cfg.DB.QueryRow(ctx, `SELECT kind,last_action,watched,hidden,action_sequence,updated_at,trakt_sync_status,trakt_error_code
		FROM library_item_state WHERE user_id=$1 AND content_key=$2`, sess.User.ID, contentKey).
		Scan(&kind, &action, &watched, &hidden, &sequence, &updatedAt, &syncStatus, &errorCode)
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"contentKey": contentKey, "kind": kind, "action": nullableLibraryAction(action),
			"watched": watched, "hidden": hidden, "sequence": sequence, "updatedAt": updatedAt,
			"syncStatus": syncStatus, "syncErrorCode": errorCode,
		})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo consultar el estado de la biblioteca.")
		return
	}
	kind, owned, err := a.ownedLibraryItemKind(ctx, sess.User.ID, contentKey)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo comprobar el elemento de la biblioteca.")
		return
	}
	if !owned || (kind != "movie" && kind != "episode") {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el elemento de la biblioteca.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contentKey": contentKey, "kind": kind, "action": nil,
		"watched": false, "hidden": false, "sequence": 0, "updatedAt": nil,
		"syncStatus": "not_applicable", "syncErrorCode": "",
	})
}

func nullableLibraryAction(action string) any {
	if action == "" {
		return nil
	}
	return action
}

func validLibraryContentKey(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func validLibraryAction(action libraryItemAction) bool {
	switch action {
	case libraryActionWatched, libraryActionUnwatched, libraryActionHidden, libraryActionRestart:
		return true
	default:
		return false
	}
}

func (a *API) ownedLibraryItemKind(ctx context.Context, userID, contentKey string) (string, bool, error) {
	if _, ok := a.private.knownContent(userID, contentKey, "movie"); ok {
		return "movie", true, nil
	}
	if _, ok := a.private.knownContent(userID, contentKey, "episode"); ok {
		return "episode", true, nil
	}
	for _, candidateKind := range []string{"movie", "episode"} {
		if _, found, err := a.favoriteDestination(ctx, userID, contentKey, candidateKind); err != nil {
			return "", false, err
		} else if found {
			return candidateKind, true, nil
		}
	}
	var kind string
	err := a.cfg.DB.QueryRow(ctx, `SELECT kind FROM progress WHERE user_id=$1 AND content_key=$2 AND kind IN ('movie','episode')`, userID, contentKey).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return kind, true, nil
}

func (a *API) libraryActionIdentity(ctx context.Context, userID, contentKey, kind string) (*traktMediaIdentity, error) {
	destination, found, err := a.favoriteDestination(ctx, userID, contentKey, kind)
	if err != nil || !found {
		return nil, err
	}
	sourceID, _ := destination["sourceId"].(string)
	itemID, _ := destination["itemId"].(string)
	seriesID, _ := destination["seriesId"].(string)
	var episode *Episode
	if kind == "episode" {
		season, seasonOK := destination["season"].(int)
		number, episodeOK := destination["episode"].(int)
		if !seasonOK || !episodeOK {
			return nil, nil
		}
		episode = &Episode{Season: season, Episode: number}
	}
	if strings.TrimSpace(sourceID) == "" || strings.TrimSpace(itemID) == "" {
		return nil, nil
	}
	return a.resolveTraktPlaybackIdentityChecked(ctx, userID, sourceID, kind, itemID, seriesID, episode)
}
