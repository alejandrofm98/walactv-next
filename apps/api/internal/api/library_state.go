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
	if !owned || (kind != "movie" && kind != "episode" && kind != "series") {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el elemento de la biblioteca.")
		return
	}
	if kind == "series" && input.Action != libraryActionWatched && input.Action != libraryActionUnwatched {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Acción no válida para una serie.")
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
	// Library-wide actions apply to movies and episodes. Series markers only
	// track completed viewing; Trakt history remains episode-based.
	if connected && configured && kind != "series" {
		identity, identityErr = a.libraryActionIdentity(ctx, sess.User.ID, contentKey, kind)
		if identityErr != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo resolver la identidad exacta para Trakt.")
			return
		}
	}

	syncStatus := "not_applicable"
	errorCode := ""
	if kind != "series" && connected && !configured {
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
	if !owned || (kind != "movie" && kind != "episode" && kind != "series") {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el elemento de la biblioteca.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contentKey": contentKey, "kind": kind, "action": nil,
		"watched": false, "hidden": false, "sequence": 0, "updatedAt": nil,
		"syncStatus": "not_applicable", "syncErrorCode": "",
	})
}

func (a *API) getLibraryWatched(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo consultar el estado de la biblioteca.")
		return
	}
	sess := requestSession(r)
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = "movie"
	}
	if kind != "movie" && kind != "episode" && kind != "series" {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Tipo de contenido no válido.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	rows, err := a.cfg.DB.Query(ctx, `WITH watched_keys AS (
			SELECT content_key,updated_at FROM library_item_state
			WHERE user_id=$1 AND kind=$2 AND watched=true
			UNION ALL
			SELECT p.content_key,p.updated_at FROM progress p
			LEFT JOIN library_item_state s ON s.user_id=p.user_id AND s.content_key=p.content_key
			WHERE p.user_id=$1 AND p.kind=$2 AND p.duration_seconds>0 AND p.position_seconds>0
				AND p.position_seconds / p.duration_seconds >= $3
				AND (s.content_key IS NULL OR s.watched=true OR (s.updated_at IS NOT NULL AND s.updated_at < p.updated_at))
		)
		SELECT content_key FROM watched_keys
		GROUP BY content_key ORDER BY max(updated_at) DESC LIMIT 5000`, sess.User.ID, kind, completedProgressRatio)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo consultar el estado de la biblioteca.")
		return
	}
	defer rows.Close()
	keys := make([]string, 0)
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo consultar el estado de la biblioteca.")
			return
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo consultar el estado de la biblioteca.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"kind": kind, "contentKeys": keys})
}

func (a *API) libraryItemStatesForKeys(ctx context.Context, userID string, keys []string) (map[string]map[string]any, error) {
	states := map[string]map[string]any{}
	if a.cfg.DB == nil || len(keys) == 0 {
		return states, nil
	}
	rows, err := a.cfg.DB.Query(ctx, `SELECT content_key,kind,last_action,watched,hidden,action_sequence,updated_at,trakt_sync_status,trakt_error_code
		FROM library_item_state WHERE user_id=$1 AND content_key=ANY($2::text[])`, userID, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var contentKey, kind, action string
		var watched, hidden bool
		var sequence int64
		var updatedAt time.Time
		var syncStatus, errorCode string
		if err := rows.Scan(&contentKey, &kind, &action, &watched, &hidden, &sequence, &updatedAt, &syncStatus, &errorCode); err != nil {
			return nil, err
		}
		states[contentKey] = map[string]any{
			"contentKey": contentKey, "kind": kind, "action": nullableLibraryAction(action),
			"watched": watched, "hidden": hidden, "sequence": sequence, "updatedAt": updatedAt,
			"syncStatus": syncStatus, "syncErrorCode": errorCode,
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return states, nil
}

func (a *API) putLibraryItemsState(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el estado de la biblioteca.")
		return
	}
	var input struct {
		Action      libraryItemAction `json:"action"`
		ContentKeys []string          `json:"contentKeys"`
	}
	if decodeJSON(w, r, &input) != nil || input.Action != libraryActionWatched || len(input.ContentKeys) == 0 || len(input.ContentKeys) > 500 {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Acción masiva de visionado no válida.")
		return
	}
	keys := make([]string, 0, len(input.ContentKeys))
	seen := make(map[string]struct{}, len(input.ContentKeys))
	for _, contentKey := range input.ContentKeys {
		if !validLibraryContentKey(contentKey) {
			writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Referencia de contenido no válida.")
			return
		}
		if _, exists := seen[contentKey]; exists {
			continue
		}
		seen[contentKey] = struct{}{}
		keys = append(keys, contentKey)
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 20*time.Second)
	defer cancel()
	kinds, err := a.ownedLibraryItemKinds(ctx, sess.User.ID, keys)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo comprobar el elemento de la biblioteca.")
		return
	}
	if len(kinds) != len(keys) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el elemento de la biblioteca.")
		return
	}

	lock := a.traktUserLock(sess.User.ID)
	lock.Lock()
	defer lock.Unlock()

	var connected bool
	if err := a.cfg.DB.QueryRow(ctx, `SELECT progress_source='trakt' AND EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1) FROM users WHERE id=$1`, sess.User.ID).Scan(&connected); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo comprobar la conexión con Trakt.")
		return
	}
	configured := a.traktConfigured()
	type bulkLibraryState struct {
		key          string
		kind         string
		sequence     int64
		updatedAt    time.Time
		syncStatus   string
		errorCode    string
		identityJSON []byte
	}
	prepared := make([]bulkLibraryState, 0, len(keys))
	for _, contentKey := range keys {
		item := bulkLibraryState{key: contentKey, kind: kinds[contentKey], syncStatus: "not_applicable", identityJSON: []byte("{}")}
		if connected && !configured {
			item.syncStatus, item.errorCode = "failed", "trakt_not_configured"
		} else if connected {
			identity, identityErr := a.libraryActionIdentity(ctx, sess.User.ID, contentKey, item.kind)
			if identityErr != nil {
				writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo resolver la identidad exacta para Trakt.")
				return
			}
			if identity != nil {
				encoded, marshalErr := json.Marshal(identity)
				if marshalErr != nil {
					writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo preparar la acción de Trakt.")
					return
				}
				item.identityJSON = encoded
				item.syncStatus = "pending"
			}
		}
		prepared = append(prepared, item)
	}

	actionAt := time.Now().UTC()
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el estado de la biblioteca.")
		return
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	for index := range prepared {
		item := &prepared[index]
		if err := tx.QueryRow(ctx, `INSERT INTO library_item_state(user_id,content_key,kind,watched,hidden,action_sequence,trakt_sync_status,trakt_error_code,last_action,restart_at,updated_at)
			VALUES($1,$2,$3,true,false,1,$4,$5,'watched',NULL,$6::timestamptz)
			ON CONFLICT(user_id,content_key) DO UPDATE SET kind=EXCLUDED.kind,
			watched=true,hidden=false,
			action_sequence=library_item_state.action_sequence+1,
			trakt_sync_status=EXCLUDED.trakt_sync_status,trakt_error_code=EXCLUDED.trakt_error_code,
			last_action='watched',
			updated_at=EXCLUDED.updated_at
			RETURNING action_sequence,updated_at`, sess.User.ID, item.key, item.kind, item.syncStatus, item.errorCode, actionAt).
			Scan(&item.sequence, &item.updatedAt); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el estado de la biblioteca.")
			return
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM progress WHERE user_id=$1 AND content_key=ANY($2::text[])`, sess.User.ID, keys); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo limpiar el progreso local.")
		return
	}
	if _, err := tx.Exec(ctx, `DELETE FROM series_next_up WHERE user_id=$1 AND (content_key=ANY($2::text[]) OR previous_content_key=ANY($2::text[]))`, sess.User.ID, keys); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo actualizar el siguiente episodio.")
		return
	}
	if _, err := tx.Exec(ctx, `DELETE FROM trakt_scrobble_outbox WHERE user_id=$1 AND content_key=ANY($2::text[]) AND playback_started_at<=$3`, sess.User.ID, keys, actionAt); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo ordenar la sincronización de Trakt.")
		return
	}
	localOnlyKeys := make([]string, 0, len(prepared))
	for _, item := range prepared {
		if item.syncStatus != "pending" {
			localOnlyKeys = append(localOnlyKeys, item.key)
		}
	}
	if len(localOnlyKeys) > 0 {
		// A newer local decision without a usable remote identity supersedes
		// any older queued intent for these exact items.
		if _, err := tx.Exec(ctx, `DELETE FROM trakt_library_action_outbox WHERE user_id=$1 AND content_key=ANY($2::text[])`, sess.User.ID, localOnlyKeys); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo ordenar la sincronización de Trakt.")
			return
		}
	}
	existingOutbox := map[string]bool{}
	rows, err := tx.Query(ctx, `SELECT content_key FROM trakt_library_action_outbox WHERE user_id=$1 AND content_key=ANY($2::text[])`, sess.User.ID, keys)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo preparar la sincronización de Trakt.")
		return
	}
	for rows.Next() {
		var contentKey string
		if err := rows.Scan(&contentKey); err != nil {
			rows.Close()
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo preparar la sincronización de Trakt.")
			return
		}
		existingOutbox[contentKey] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo preparar la sincronización de Trakt.")
		return
	}
	rows.Close()
	var queued int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM trakt_library_action_outbox WHERE user_id=$1`, sess.User.ID).Scan(&queued); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo preparar la sincronización de Trakt.")
		return
	}
	for index := range prepared {
		item := &prepared[index]
		if item.syncStatus != "pending" {
			continue
		}
		if !existingOutbox[item.key] && queued >= traktOutboxMaxRowsPerUser {
			item.syncStatus, item.errorCode = "failed", "queue_full"
			if _, err := tx.Exec(ctx, `UPDATE library_item_state SET trakt_sync_status='failed',trakt_error_code='queue_full'
				WHERE user_id=$1 AND content_key=$2 AND action_sequence=$3`, sess.User.ID, item.key, item.sequence); err != nil {
				writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el estado de sincronización.")
				return
			}
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO trakt_library_action_outbox(user_id,content_key,action_sequence,action,identity)
			VALUES($1,$2,$3,'watched',$4::jsonb)
			ON CONFLICT(user_id,content_key) DO UPDATE SET action_sequence=EXCLUDED.action_sequence,action=EXCLUDED.action,
			identity=EXCLUDED.identity,state='pending',attempts=0,next_attempt_at=now(),lease_until=NULL,last_error_code='',updated_at=now()
			WHERE EXCLUDED.action_sequence>=trakt_library_action_outbox.action_sequence`, sess.User.ID, item.key, item.sequence, item.identityJSON); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar la acción pendiente de Trakt.")
			return
		}
		if !existingOutbox[item.key] {
			queued++
		}
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el estado de la biblioteca.")
		return
	}
	states := make([]map[string]any, 0, len(prepared))
	for _, item := range prepared {
		states = append(states, map[string]any{
			"contentKey": item.key, "kind": item.kind, "action": libraryActionWatched,
			"watched": true, "hidden": false, "sequence": item.sequence, "updatedAt": item.updatedAt,
			"syncStatus": item.syncStatus, "syncErrorCode": item.errorCode,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"action": libraryActionWatched, "contentKeys": keys, "updatedAt": actionAt, "states": states,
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
	if _, ok := a.private.knownContent(userID, contentKey, "series"); ok {
		return "series", true, nil
	}
	for _, candidateKind := range []string{"movie", "episode", "series"} {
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

func (a *API) ownedLibraryItemKinds(ctx context.Context, userID string, keys []string) (map[string]string, error) {
	kinds := make(map[string]string, len(keys))
	remaining := make([]string, 0, len(keys))
	for _, key := range keys {
		if _, ok := a.private.knownContent(userID, key, "movie"); ok {
			kinds[key] = "movie"
			continue
		}
		if _, ok := a.private.knownContent(userID, key, "episode"); ok {
			kinds[key] = "episode"
			continue
		}
		remaining = append(remaining, key)
	}
	if len(remaining) == 0 || a.cfg.DB == nil {
		return kinds, nil
	}
	queries := []string{
		`SELECT e.content_key,e.kind FROM sources s
			JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
			JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation
			WHERE s.user_id=$1 AND e.kind IN ('movie','episode') AND e.content_key=ANY($2::text[])`,
		`SELECT content_key,kind FROM favorites WHERE user_id=$1 AND kind IN ('movie','episode') AND content_key=ANY($2::text[])`,
		`SELECT content_key,kind FROM progress WHERE user_id=$1 AND kind IN ('movie','episode') AND content_key=ANY($2::text[])`,
	}
	for _, query := range queries {
		rows, err := a.cfg.DB.Query(ctx, query, userID, remaining)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var contentKey, kind string
			if err := rows.Scan(&contentKey, &kind); err != nil {
				rows.Close()
				return nil, err
			}
			if _, exists := kinds[contentKey]; !exists && (kind == "movie" || kind == "episode") {
				kinds[contentKey] = kind
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	missing := make([]string, 0, len(keys)-len(kinds))
	for _, key := range keys {
		if _, exists := kinds[key]; !exists {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		episodeDestinations, err := a.resolveEpisodeDestinations(ctx, userID, missing)
		if err != nil {
			return nil, err
		}
		for key := range episodeDestinations {
			if _, exists := kinds[key]; !exists {
				kinds[key] = "episode"
			}
		}
	}
	return kinds, nil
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
