package api

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const traktAPIBase = "https://api.trakt.tv"
const traktHealthTTL = 5 * time.Minute
const traktHealthMaxEntries = 512

type traktHealthObservation struct {
	State      string
	Cause      string
	ObservedAt time.Time
	ExpiresAt  time.Time
}

type traktHealthCache struct {
	mu      sync.Mutex
	entries map[string]traktHealthObservation
}

func newTraktHealthCache() *traktHealthCache {
	return &traktHealthCache{entries: make(map[string]traktHealthObservation)}
}

func (c *traktHealthCache) record(userID, state, cause string, now time.Time) {
	if c == nil || userID == "" {
		return
	}
	if state != "healthy" && state != "degraded" && state != "reauthorization_required" {
		state, cause = "degraded", "invalid_response"
	}
	if !validTraktHealthCause(cause) {
		cause = "invalid_response"
	}
	if state == "healthy" {
		cause = "none"
	} else if state == "reauthorization_required" {
		cause = "authorization_required"
	} else if cause == "none" {
		cause = "invalid_response"
	}
	now = now.UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, observation := range c.entries {
		if !now.Before(observation.ExpiresAt) {
			delete(c.entries, id)
		}
	}
	if _, exists := c.entries[userID]; !exists && len(c.entries) >= traktHealthMaxEntries {
		var oldestID string
		var oldest time.Time
		for id, observation := range c.entries {
			if oldestID == "" || observation.ObservedAt.Before(oldest) {
				oldestID, oldest = id, observation.ObservedAt
			}
		}
		delete(c.entries, oldestID)
	}
	c.entries[userID] = traktHealthObservation{State: state, Cause: cause, ObservedAt: now, ExpiresAt: now.Add(traktHealthTTL)}
}

func (c *traktHealthCache) get(userID string, now time.Time) (traktHealthObservation, bool) {
	if c == nil || userID == "" {
		return traktHealthObservation{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, observation := range c.entries {
		if !now.Before(observation.ExpiresAt) {
			delete(c.entries, id)
		}
	}
	observation, ok := c.entries[userID]
	return observation, ok
}

func validTraktHealthCause(cause string) bool {
	switch cause {
	case "none", "network_error", "rate_limited", "remote_unavailable", "authorization_required", "remote_rejected", "invalid_response", "token_unavailable", "storage_unavailable":
		return true
	default:
		return false
	}
}

func classifyTraktHealth(status int, body []byte, err error) (string, string) {
	if err == nil {
		return "healthy", "none"
	}
	oauthError := traktOAuthError(body)
	if status == http.StatusUnauthorized || oauthError == "invalid_grant" || oauthError == "invalid_token" {
		return "reauthorization_required", "authorization_required"
	}
	switch {
	case status == http.StatusTooManyRequests:
		return "degraded", "rate_limited"
	case status >= http.StatusInternalServerError:
		return "degraded", "remote_unavailable"
	case status == 0:
		return "degraded", "network_error"
	case status >= http.StatusOK && status < http.StatusMultipleChoices:
		return "degraded", "invalid_response"
	default:
		return "degraded", "remote_rejected"
	}
}

func (a *API) observeTraktHealth(userID, state, cause string) {
	if a.traktHealth != nil {
		a.traktHealth.record(userID, state, cause, time.Now())
	}
}

type traktMediaIdentity struct {
	Kind    string
	Title   string
	Year    *int
	IMDbID  string
	TMDBID  *int64
	Season  int
	Episode int
}

type traktTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

type traktDeviceCodeResponse struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

func (a *API) traktConfigured() bool {
	return strings.TrimSpace(a.cfg.TraktClientID) != "" && len(a.cfg.TraktEncryptionKey) == 32
}

func (a *API) traktStatus(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo consultar el estado de Trakt.")
		return
	}
	userID := requestSession(r).User.ID
	var connected, authorizing, syncPending, syncFailed bool
	if err := a.cfg.DB.QueryRow(r.Context(), `SELECT
		EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1),
		EXISTS(SELECT 1 FROM trakt_device_authorizations WHERE user_id=$1 AND expires_at>now()),
		(EXISTS(SELECT 1 FROM trakt_scrobble_outbox WHERE user_id=$1 AND state='pending') OR EXISTS(SELECT 1 FROM trakt_library_action_outbox WHERE user_id=$1 AND state='pending')),
		(EXISTS(SELECT 1 FROM trakt_scrobble_outbox WHERE user_id=$1 AND state='failed') OR EXISTS(SELECT 1 FROM trakt_library_action_outbox WHERE user_id=$1 AND state='failed'))`, userID).Scan(&connected, &authorizing, &syncPending, &syncFailed); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo consultar el estado de Trakt.")
		return
	}
	configured := a.traktConfigured()
	if connected && configured && r.URL.Query().Get("refresh") == "true" {
		ctx, cancel := requestContext(r, 8*time.Second)
		lock := a.traktUserLock(userID)
		lock.Lock()
		token, tokenErr := a.traktAccessToken(ctx, userID)
		if tokenErr == nil && token != "" {
			var settings map[string]any
			status, body, callErr := a.traktCallWithAuthRetry(ctx, userID, http.MethodGet, "/users/settings", nil, token, &settings)
			if callErr != nil {
				if !isTraktAuthRefreshError(callErr) {
					healthState, cause := classifyTraktHealth(status, body, callErr)
					a.observeTraktHealth(userID, healthState, cause)
				}
			} else if len(settings) == 0 {
				a.observeTraktHealth(userID, "degraded", "invalid_response")
			} else {
				a.observeTraktHealth(userID, "healthy", "none")
			}
		}
		lock.Unlock()
		cancel()
	}
	health, observed := a.traktHealth.get(userID, time.Now())
	healthState, healthCause := "unknown", "unknown"
	var healthObservedAt, healthExpiresAt *time.Time
	if observed {
		healthState, healthCause = health.State, health.Cause
		observedAt, expiresAt := health.ObservedAt, health.ExpiresAt
		healthObservedAt, healthExpiresAt = &observedAt, &expiresAt
	}
	state := "disconnected"
	if !configured {
		state = "not_configured"
		if connected {
			state = "configuration_required"
		}
	} else if !connected {
		if authorizing {
			state = "authorization_in_progress"
		}
	} else if connected {
		switch {
		case healthState == "reauthorization_required":
			state = "reauthorization_required"
		case healthState == "degraded" || syncFailed:
			state = "degraded"
		case syncPending:
			state = "sync_pending"
		default:
			state = "connected"
		}
	}
	syncState := "idle"
	if syncPending {
		syncState = "pending"
	} else if syncFailed {
		syncState = "failed"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": configured, "connected": connected, "state": state,
		"health": healthState, "healthCause": healthCause,
		"healthObservedAt": healthObservedAt, "healthExpiresAt": healthExpiresAt,
		"syncState": syncState,
	})
}

func (a *API) startTraktDeviceAuthorization(w http.ResponseWriter, r *http.Request) {
	if !a.traktConfigured() || a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "TRAKT_NOT_CONFIGURED", "La integración con Trakt aún no está configurada.")
		return
	}
	sess := requestSession(r)
	lock := a.traktUserLock(sess.User.ID)
	lock.Lock()
	defer lock.Unlock()

	ctx, cancel := requestContext(r, 8*time.Second)
	defer cancel()
	var result traktDeviceCodeResponse
	if _, _, err := a.traktCall(ctx, http.MethodPost, "/oauth/device/code", map[string]string{"client_id": a.cfg.TraktClientID}, "", &result); err != nil || result.DeviceCode == "" || result.UserCode == "" || !validTraktVerificationURL(result.VerificationURL) {
		writeError(w, http.StatusBadGateway, "TRAKT_UNAVAILABLE", "No se pudo iniciar la conexión con Trakt.")
		return
	}
	if result.ExpiresIn < 60 || result.ExpiresIn > 1800 {
		writeError(w, http.StatusBadGateway, "TRAKT_INVALID_RESPONSE", "Trakt devolvió una autorización no válida.")
		return
	}
	if result.Interval < 1 || result.Interval > 300 {
		result.Interval = 5
	}
	deviceCipher, err := encryptTraktValue(a.cfg.TraktEncryptionKey, sess.User.ID+"/device", []byte(result.DeviceCode))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo guardar la autorización temporal.")
		return
	}
	expiresAt := time.Now().UTC().Add(time.Duration(result.ExpiresIn) * time.Second)
	_, err = a.cfg.DB.Exec(ctx, `INSERT INTO trakt_device_authorizations(user_id,device_code_ciphertext,expires_at,interval_seconds,next_poll_at)
		VALUES($1,$2,$3,$4,now()+make_interval(secs=>$5)) ON CONFLICT(user_id) DO UPDATE SET device_code_ciphertext=EXCLUDED.device_code_ciphertext,expires_at=EXCLUDED.expires_at,interval_seconds=EXCLUDED.interval_seconds,next_poll_at=EXCLUDED.next_poll_at`, sess.User.ID, deviceCipher, expiresAt, result.Interval, float64(result.Interval))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el estado de conexión.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"userCode": result.UserCode, "verificationUrl": result.VerificationURL, "expiresIn": result.ExpiresIn, "interval": result.Interval})
}

func (a *API) pollTraktDeviceAuthorization(w http.ResponseWriter, r *http.Request) {
	if !a.traktConfigured() || a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "TRAKT_NOT_CONFIGURED", "La integración con Trakt aún no está configurada.")
		return
	}
	userID := requestSession(r).User.ID
	lock := a.traktUserLock(userID)
	lock.Lock()
	defer lock.Unlock()

	var encrypted []byte
	var expiresAt, nextPoll time.Time
	var interval int
	err := a.cfg.DB.QueryRow(r.Context(), `SELECT device_code_ciphertext,expires_at,interval_seconds,next_poll_at FROM trakt_device_authorizations WHERE user_id=$1`, userID).Scan(&encrypted, &expiresAt, &interval, &nextPoll)
	if errors.Is(err, pgx.ErrNoRows) {
		var connected bool
		_ = a.cfg.DB.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1)`, userID).Scan(&connected)
		if connected {
			writeJSON(w, http.StatusOK, map[string]string{"status": "connected"})
		} else {
			writeJSON(w, http.StatusOK, map[string]string{"status": "none"})
		}
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo consultar el estado de conexión.")
		return
	}
	if !time.Now().Before(expiresAt) {
		_, _ = a.cfg.DB.Exec(r.Context(), `DELETE FROM trakt_device_authorizations WHERE user_id=$1`, userID)
		writeJSON(w, http.StatusOK, map[string]string{"status": "expired"})
		return
	}
	if interval < 1 {
		interval = 5
	}
	// The settings screen can ask for an immediate check after the user
	// confirms the code in Trakt. Respect Trakt's polling interval for
	// automatic polls, but allow an explicit check after a small two-second
	// cooldown without waiting for the next scheduled tick.
	forceNow := r.URL.Query().Get("now") == "true"
	if now := time.Now(); now.Before(nextPoll) {
		if !forceNow {
			writeJSON(w, http.StatusAccepted, map[string]any{"status": "pending", "retryAfterSeconds": max(1, int(time.Until(nextPoll).Seconds()+0.5))})
			return
		}
		lastPoll := nextPoll.Add(-time.Duration(interval) * time.Second)
		earliest := lastPoll.Add(2 * time.Second)
		if now.Before(earliest) {
			writeJSON(w, http.StatusAccepted, map[string]any{"status": "pending", "retryAfterSeconds": max(1, int(earliest.Sub(now).Seconds()+0.5))})
			return
		}
	}
	if _, err := a.cfg.DB.Exec(r.Context(), `UPDATE trakt_device_authorizations SET next_poll_at=now()+make_interval(secs=>$3) WHERE user_id=$1 AND expires_at=$2`, userID, expiresAt, float64(interval)); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo consultar el estado de conexión.")
		return
	}
	deviceCode, err := decryptTraktValue(a.cfg.TraktEncryptionKey, userID+"/device", encrypted)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo leer la autorización temporal.")
		return
	}
	ctx, cancel := requestContext(r, 8*time.Second)
	defer cancel()
	var tokens traktTokenResponse
	status, body, callErr := a.traktCall(ctx, http.MethodPost, "/oauth/device/token", map[string]string{"code": string(deviceCode), "client_id": a.cfg.TraktClientID}, "", &tokens)
	if callErr != nil {
		oauthErr := traktOAuthError(body)
		// Trakt's device token endpoint currently answers an unauthorized
		// pending poll with HTTP 400 and an empty body instead of the
		// documented {"error":"authorization_pending"} payload. Keep both
		// forms pending so the browser never receives a false 502.
		if oauthErr == "authorization_pending" || (status == http.StatusBadRequest && oauthErr == "") {
			writeJSON(w, http.StatusAccepted, map[string]any{"status": "pending", "retryAfterSeconds": interval})
			return
		}
		if oauthErr == "slow_down" {
			interval = min(300, interval+5)
			_, _ = a.cfg.DB.Exec(ctx, `UPDATE trakt_device_authorizations SET interval_seconds=$2,next_poll_at=now()+make_interval(secs=>$3) WHERE user_id=$1`, userID, interval, float64(interval))
			writeJSON(w, http.StatusAccepted, map[string]any{"status": "pending", "retryAfterSeconds": interval})
			return
		}
		if oauthErr == "expired_token" || oauthErr == "access_denied" || status == http.StatusUnauthorized {
			_, _ = a.cfg.DB.Exec(ctx, `DELETE FROM trakt_device_authorizations WHERE user_id=$1`, userID)
			state := "expired"
			if oauthErr == "access_denied" {
				state = "denied"
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": state})
			return
		}
		// A transient Trakt outage or timeout during device polling must not
		// abort the pending authorization. Keep the code alive and retry soon.
		if status == 0 || status == http.StatusTooManyRequests || status >= http.StatusInternalServerError {
			retry := 2
			if status == http.StatusTooManyRequests {
				retry = 5
			}
			updateCtx, updateCancel := context.WithTimeout(r.Context(), 2*time.Second)
			_, _ = a.cfg.DB.Exec(updateCtx, `UPDATE trakt_device_authorizations SET next_poll_at=now()+make_interval(secs=>$3) WHERE user_id=$1 AND expires_at=$2`, userID, expiresAt, float64(retry))
			updateCancel()
			writeJSON(w, http.StatusAccepted, map[string]any{"status": "pending", "retryAfterSeconds": retry})
			return
		}
		writeError(w, http.StatusBadGateway, "TRAKT_UNAVAILABLE", "No se pudo comprobar la autorización en Trakt.")
		return
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" || tokens.ExpiresIn < 1 {
		writeError(w, http.StatusBadGateway, "TRAKT_INVALID_RESPONSE", "Trakt devolvió tokens no válidos.")
		return
	}
	accessCipher, accessErr := encryptTraktValue(a.cfg.TraktEncryptionKey, userID+"/access", []byte(tokens.AccessToken))
	refreshCipher, refreshErr := encryptTraktValue(a.cfg.TraktEncryptionKey, userID+"/refresh", []byte(tokens.RefreshToken))
	if accessErr != nil || refreshErr != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudieron proteger los tokens de Trakt.")
		return
	}
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar la conexión.")
		return
	}
	defer tx.Rollback(context.Background())
	_, err = tx.Exec(ctx, `INSERT INTO trakt_accounts(user_id,access_token_ciphertext,refresh_token_ciphertext,expires_at) VALUES($1,$2,$3,now()+make_interval(secs=>$4))
		ON CONFLICT(user_id) DO UPDATE SET access_token_ciphertext=EXCLUDED.access_token_ciphertext,refresh_token_ciphertext=EXCLUDED.refresh_token_ciphertext,expires_at=EXCLUDED.expires_at,updated_at=now()`, userID, accessCipher, refreshCipher, float64(tokens.ExpiresIn))
	if err == nil {
		_, err = tx.Exec(ctx, `DELETE FROM trakt_device_authorizations WHERE user_id=$1`, userID)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar la conexión.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "connected"})
}

func (a *API) disconnectTrakt(w http.ResponseWriter, r *http.Request) {
	userID := requestSession(r).User.ID
	lock := a.traktUserLock(userID)
	lock.Lock()
	defer lock.Unlock()
	if a.cfg.DB != nil {
		tx, err := a.cfg.DB.Begin(r.Context())
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo desconectar Trakt.")
			return
		}
		defer tx.Rollback(context.Background())
		if _, err = tx.Exec(r.Context(), `UPDATE users SET progress_source='local' WHERE id=$1`, userID); err == nil {
			_, err = tx.Exec(r.Context(), `DELETE FROM trakt_accounts WHERE user_id=$1`, userID)
		}
		if err == nil {
			_, err = tx.Exec(r.Context(), `DELETE FROM trakt_device_authorizations WHERE user_id=$1`, userID)
		}
		if err == nil {
			_, err = tx.Exec(r.Context(), `DELETE FROM trakt_scrobble_outbox WHERE user_id=$1`, userID)
		}
		if err == nil {
			_, err = tx.Exec(r.Context(), `DELETE FROM trakt_library_action_outbox WHERE user_id=$1`, userID)
		}
		if err == nil {
			_, err = tx.Exec(r.Context(), `UPDATE library_item_state SET trakt_sync_status='not_applicable',trakt_error_code='' WHERE user_id=$1`, userID)
		}
		if err == nil {
			_, err = tx.Exec(r.Context(), `UPDATE progress SET trakt_sync_status='local' WHERE user_id=$1 AND trakt_sync_status IN ('pending','failed')`, userID)
		}
		if err == nil {
			err = tx.Commit(r.Context())
		}
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo desconectar Trakt.")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) cancelTraktDeviceAuthorization(w http.ResponseWriter, r *http.Request) {
	userID := requestSession(r).User.ID
	lock := a.traktUserLock(userID)
	lock.Lock()
	defer lock.Unlock()
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo cancelar la autorización de Trakt.")
		return
	}
	if _, err := a.cfg.DB.Exec(r.Context(), `DELETE FROM trakt_device_authorizations WHERE user_id=$1`, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo cancelar la autorización de Trakt.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) traktScrobble(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Event    string  `json:"event"`
		Position float64 `json:"positionSeconds"`
		Duration float64 `json:"durationSeconds"`
		Sequence int64   `json:"sequence"`
	}
	if decodeJSON(w, r, &input) != nil || input.Event != "start" && input.Event != "pause" && input.Event != "stop" || input.Sequence < 0 || math.IsNaN(input.Position) || math.IsInf(input.Position, 0) || math.IsNaN(input.Duration) || math.IsInf(input.Duration, 0) || input.Position < 0 || input.Duration < 0 || input.Duration > 0 && input.Position > input.Duration {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Evento de reproducción no válido.")
		return
	}
	// A scrobble without a known duration cannot compute a percentage for
	// Trakt (which rejects progress 0 with 422). Skip it instead of queuing a
	// doomed outbox entry that would degrade the integration state.
	if input.Duration <= 0 {
		writeJSON(w, http.StatusOK, map[string]string{"syncStatus": "skipped"})
		return
	}
	sess := requestSession(r)
	a.private.mu.Lock()
	p := a.private.playbacks[r.PathValue("id")]
	if p == nil || p.UserID != sess.User.ID || p.Closing || time.Now().After(p.ExpiresAt) {
		a.private.mu.Unlock()
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Reproducción no encontrada.")
		return
	}
	identity := p.TraktIdentity
	a.private.mu.Unlock()
	if identity == nil || !a.traktConfigured() || a.cfg.DB == nil {
		writeJSON(w, http.StatusOK, map[string]string{"syncStatus": "skipped"})
		return
	}
	ctx, cancel := requestContext(r, 8*time.Second)
	defer cancel()
	lock := a.traktUserLock(sess.User.ID)
	lock.Lock()
	defer lock.Unlock()
	var connected bool
	if err := a.cfg.DB.QueryRow(ctx, `SELECT progress_source='trakt' AND EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1) FROM users WHERE id=$1`, sess.User.ID).Scan(&connected); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el avance pendiente.")
		return
	}
	if !connected {
		writeJSON(w, http.StatusOK, map[string]string{"syncStatus": "skipped"})
		return
	}
	sequence := input.Sequence
	if sequence == 0 {
		_ = a.cfg.DB.QueryRow(ctx, `SELECT COALESCE(max(client_sequence),0)+1 FROM progress WHERE user_id=$1 AND content_key=$2`, sess.User.ID, p.ContentKey).Scan(&sequence)
	}
	playbackStartedAt := p.StartedAt
	if playbackStartedAt.IsZero() {
		playbackStartedAt = time.Now().UTC()
	}
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el avance pendiente.")
		return
	}
	defer tx.Rollback(context.Background())
	var blockedByAction bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_item_state WHERE user_id=$1 AND content_key=$2 AND updated_at >= $3)`, sess.User.ID, p.ContentKey, playbackStartedAt).Scan(&blockedByAction); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo ordenar el scrobble con las acciones de biblioteca.")
		return
	}
	if blockedByAction {
		_ = tx.Rollback(ctx)
		writeJSON(w, http.StatusOK, map[string]string{"syncStatus": "stale"})
		return
	}
	var storedSequence int64
	err = tx.QueryRow(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,playback_id,playback_started_at,client_sequence,trakt_identity,trakt_sync_status)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,true,'pending')
		ON CONFLICT(user_id,content_key) DO UPDATE SET title=EXCLUDED.title,kind=EXCLUDED.kind,position_seconds=EXCLUDED.position_seconds,duration_seconds=EXCLUDED.duration_seconds,
		playback_id=EXCLUDED.playback_id,playback_started_at=EXCLUDED.playback_started_at,client_sequence=EXCLUDED.client_sequence,trakt_identity=true,trakt_sync_status='pending',updated_at=now()
		WHERE EXCLUDED.playback_started_at>progress.playback_started_at OR (progress.playback_id=EXCLUDED.playback_id AND EXCLUDED.client_sequence>progress.client_sequence) RETURNING client_sequence`,
		sess.User.ID, p.ContentKey, p.Title, p.Kind, input.Position, input.Duration, p.ID, playbackStartedAt, sequence).Scan(&storedSequence)
	if err == pgx.ErrNoRows {
		if err := tx.Commit(ctx); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el avance pendiente.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"syncStatus": "stale"})
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el avance pendiente.")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE library_item_state SET hidden=false WHERE user_id=$1 AND content_key=$2 AND hidden=true AND updated_at<$3`, sess.User.ID, p.ContentKey, playbackStartedAt); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo actualizar el estado de la biblioteca.")
		return
	}
	if p.Kind == "episode" {
		if _, err := tx.Exec(ctx, `DELETE FROM series_next_up WHERE user_id=$1 AND content_key=$2`, sess.User.ID, p.ContentKey); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo actualizar el siguiente episodio.")
			return
		}
	}
	if err := enqueueTraktOutbox(ctx, tx, sess.User.ID, p.ID, p.ContentKey, playbackStartedAt, storedSequence, input.Event, identity, input.Position, input.Duration); err != nil {
		syncStatus := "failed"
		if errors.Is(err, errTraktAccountDisconnected) {
			syncStatus = "local"
		}
		_, updateErr := tx.Exec(ctx, `UPDATE progress SET trakt_sync_status=$5 WHERE user_id=$1 AND content_key=$2 AND playback_id=$3 AND client_sequence=$4`, sess.User.ID, p.ContentKey, p.ID, storedSequence, syncStatus)
		if updateErr != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo conservar el avance.")
			return
		}
		if err := tx.Commit(ctx); err != nil {
			writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo conservar el avance.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"syncStatus": syncStatus})
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar el avance pendiente.")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"syncStatus": "pending"})
}

func (a *API) traktAccessToken(ctx context.Context, userID string) (string, error) {
	var accessCipher, refreshCipher []byte
	var expiresAt time.Time
	if err := a.cfg.DB.QueryRow(ctx, `SELECT access_token_ciphertext,refresh_token_ciphertext,expires_at FROM trakt_accounts WHERE user_id=$1`, userID).Scan(&accessCipher, &refreshCipher, &expiresAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			a.observeTraktHealth(userID, "degraded", "token_unavailable")
		} else {
			a.observeTraktHealth(userID, "degraded", "storage_unavailable")
		}
		return "", err
	}
	access, err := decryptTraktValue(a.cfg.TraktEncryptionKey, userID+"/access", accessCipher)
	if err != nil {
		a.observeTraktHealth(userID, "degraded", "token_unavailable")
		return "", err
	}
	if time.Now().Add(45 * time.Second).Before(expiresAt) {
		return string(access), nil
	}
	refresh, err := decryptTraktValue(a.cfg.TraktEncryptionKey, userID+"/refresh", refreshCipher)
	if err != nil {
		a.observeTraktHealth(userID, "degraded", "token_unavailable")
		return "", err
	}
	return a.refreshTraktAccessToken(ctx, userID, refresh)
}

func (a *API) forceRefreshTraktAccessToken(ctx context.Context, userID string) (string, error) {
	var refreshCipher []byte
	if err := a.cfg.DB.QueryRow(ctx, `SELECT refresh_token_ciphertext FROM trakt_accounts WHERE user_id=$1`, userID).Scan(&refreshCipher); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			a.observeTraktHealth(userID, "degraded", "token_unavailable")
		} else {
			a.observeTraktHealth(userID, "degraded", "storage_unavailable")
		}
		return "", err
	}
	refresh, err := decryptTraktValue(a.cfg.TraktEncryptionKey, userID+"/refresh", refreshCipher)
	if err != nil {
		a.observeTraktHealth(userID, "degraded", "token_unavailable")
		return "", err
	}
	return a.refreshTraktAccessToken(ctx, userID, refresh)
}

func (a *API) refreshTraktAccessToken(ctx context.Context, userID string, refresh []byte) (string, error) {
	var tokens traktTokenResponse
	status, response, err := a.traktCall(ctx, http.MethodPost, "/oauth/token", map[string]string{"refresh_token": string(refresh), "client_id": a.cfg.TraktClientID, "grant_type": "refresh_token"}, "", &tokens)
	if err != nil {
		healthState, cause := classifyTraktHealth(status, response, err)
		a.observeTraktHealth(userID, healthState, cause)
		return "", errors.New("Trakt token refresh failed")
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" || tokens.ExpiresIn < 1 {
		a.observeTraktHealth(userID, "degraded", "invalid_response")
		return "", errors.New("Trakt token refresh failed")
	}
	newAccess, err := encryptTraktValue(a.cfg.TraktEncryptionKey, userID+"/access", []byte(tokens.AccessToken))
	if err != nil {
		a.observeTraktHealth(userID, "degraded", "storage_unavailable")
		return "", err
	}
	newRefresh, err := encryptTraktValue(a.cfg.TraktEncryptionKey, userID+"/refresh", []byte(tokens.RefreshToken))
	if err != nil {
		a.observeTraktHealth(userID, "degraded", "storage_unavailable")
		return "", err
	}
	if _, err := a.cfg.DB.Exec(ctx, `UPDATE trakt_accounts SET access_token_ciphertext=$2,refresh_token_ciphertext=$3,expires_at=now()+make_interval(secs=>$4),updated_at=now() WHERE user_id=$1`, userID, newAccess, newRefresh, float64(tokens.ExpiresIn)); err != nil {
		a.observeTraktHealth(userID, "degraded", "storage_unavailable")
		return "", err
	}
	a.observeTraktHealth(userID, "healthy", "none")
	return tokens.AccessToken, nil
}

func (a *API) traktCallWithAuthRetry(ctx context.Context, userID, method, path string, body any, token string, out any) (int, []byte, error) {
	status, response, headers, err := a.traktCallWithHeaders(ctx, method, path, body, token, out)
	status, response, _, err = retryTraktUnauthorized(status, response, headers, err,
		func() (string, error) { return a.forceRefreshTraktAccessToken(ctx, userID) },
		func(refreshed string) (int, []byte, http.Header, error) {
			return a.traktCallWithHeaders(ctx, method, path, body, refreshed, out)
		})
	return status, response, err
}

type traktAuthRefreshError struct{ err error }

func (e *traktAuthRefreshError) Error() string { return "Trakt access token refresh failed" }
func (e *traktAuthRefreshError) Unwrap() error { return e.err }

func isTraktAuthRefreshError(err error) bool {
	var target *traktAuthRefreshError
	return errors.As(err, &target)
}

func retryTraktUnauthorized(status int, body []byte, headers http.Header, err error,
	refresh func() (string, error), call func(string) (int, []byte, http.Header, error),
) (int, []byte, http.Header, error) {
	if status != http.StatusUnauthorized || err == nil {
		return status, body, headers, err
	}
	token, refreshErr := refresh()
	if refreshErr != nil {
		return status, body, headers, &traktAuthRefreshError{err: refreshErr}
	}
	if token == "" {
		return status, body, headers, &traktAuthRefreshError{err: errors.New("empty access token")}
	}
	return call(token)
}

func (a *API) traktCallWithHeadersAuthRetry(ctx context.Context, userID, method, path string, body any, token string, out any) (int, []byte, http.Header, error) {
	status, response, headers, err := a.traktCallWithHeaders(ctx, method, path, body, token, out)
	return retryTraktUnauthorized(status, response, headers, err,
		func() (string, error) { return a.forceRefreshTraktAccessToken(ctx, userID) },
		func(refreshed string) (int, []byte, http.Header, error) {
			return a.traktCallWithHeaders(ctx, method, path, body, refreshed, out)
		})
}

func (a *API) traktUserLock(userID string) *sync.Mutex {
	lock, _ := a.traktUserLocks.LoadOrStore(userID, &sync.Mutex{})
	return lock.(*sync.Mutex)
}

func (a *API) waitTraktWriteSlot(ctx context.Context, userID string) error {
	a.traktRateMu.Lock()
	if a.traktRateNext == nil {
		a.traktRateNext = make(map[string]time.Time)
	}
	now := time.Now()
	next := now
	if previous := a.traktRateNext[userID]; previous.After(now) {
		next = previous.Add(time.Second)
	} else if !previous.IsZero() {
		next = previous.Add(time.Second)
		if next.Before(now) {
			next = now
		}
	}
	a.traktRateNext[userID] = next
	a.traktRateMu.Unlock()
	if delay := time.Until(next); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	return nil
}

func (a *API) traktCall(ctx context.Context, method, path string, body any, token string, out any) (int, []byte, error) {
	status, response, _, err := a.traktCallWithHeaders(ctx, method, path, body, token, out)
	return status, response, err
}

func (a *API) traktCallWithHeaders(ctx context.Context, method, path string, body any, token string, out any) (int, []byte, http.Header, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, nil, nil, err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, traktAPIBase+path, reader)
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("trakt-api-version", "2")
	req.Header.Set("trakt-api-key", a.cfg.TraktClientID)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := a.traktClient.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	headers := resp.Header.Clone()
	response, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, nil, headers, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, response, headers, fmt.Errorf("Trakt returned HTTP %d", resp.StatusCode)
	}
	if out != nil && len(response) > 0 && json.Unmarshal(response, out) != nil {
		return resp.StatusCode, response, headers, errors.New("invalid Trakt response")
	}
	return resp.StatusCode, response, headers, nil
}

func traktOAuthError(body []byte) string {
	var value struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &value) != nil {
		return ""
	}
	return value.Error
}

func validTraktVerificationURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && (u.Hostname() == "trakt.tv" || u.Hostname() == "auth.trakt.tv") && u.User == nil && u.Fragment == ""
}

func encryptTraktValue(key []byte, context string, value []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, value, []byte(context)), nil
}

func decryptTraktValue(key []byte, context string, encrypted []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(encrypted) < gcm.NonceSize() {
		return nil, errors.New("invalid Trakt ciphertext")
	}
	nonce, ciphertext := encrypted[:gcm.NonceSize()], encrypted[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ciphertext, []byte(context))
}

func traktScrobbleBody(identity *traktMediaIdentity, progress float64) map[string]any {
	ids := map[string]any{}
	if identity.IMDbID != "" {
		ids["imdb"] = identity.IMDbID
	}
	if identity.TMDBID != nil && *identity.TMDBID > 0 {
		ids["tmdb"] = *identity.TMDBID
	}
	media := map[string]any{"title": identity.Title, "ids": ids}
	if identity.Year != nil {
		media["year"] = *identity.Year
	}
	if identity.Kind == "movie" {
		return map[string]any{"movie": media, "progress": progress}
	}
	return map[string]any{"show": media, "episode": map[string]int{"season": identity.Season, "number": identity.Episode}, "progress": progress}
}

func (a *API) resolveTraktPlaybackIdentity(ctx context.Context, userID, sourceID, kind, itemID, seriesID string, episode *Episode) *traktMediaIdentity {
	identity, _ := a.resolveTraktPlaybackIdentityChecked(ctx, userID, sourceID, kind, itemID, seriesID, episode)
	return identity
}

// resolvePlaybackIdentity resolves verified aliases used to resume progress
// across IPTV versions. It also accepts a provider TMDB id, matching the
// canonical grouping used by the unified catalog.
func (a *API) resolvePlaybackIdentity(ctx context.Context, userID, sourceID, kind, itemID, seriesID string, episode *Episode) *traktMediaIdentity {
	identity, _ := a.resolveCatalogPlaybackIdentity(ctx, userID, sourceID, kind, itemID, seriesID, episode, true)
	return identity
}

func (a *API) resolveTraktPlaybackIdentityChecked(ctx context.Context, userID, sourceID, kind, itemID, seriesID string, episode *Episode) (*traktMediaIdentity, error) {
	if !a.traktConfigured() {
		return nil, nil
	}
	return a.resolveCatalogPlaybackIdentity(ctx, userID, sourceID, kind, itemID, seriesID, episode, false)
}

func (a *API) resolveCatalogPlaybackIdentity(ctx context.Context, userID, sourceID, kind, itemID, seriesID string, episode *Episode, allowProviderTMDB bool) (*traktMediaIdentity, error) {
	if a.cfg.DB == nil || (kind != "movie" && kind != "episode") {
		return nil, nil
	}
	identityKind, identityID := kind, itemID
	if kind == "episode" {
		if episode == nil || episode.Season < 0 || episode.Episode < 1 || !numericID(seriesID) {
			return nil, nil
		}
		identityKind, identityID = "series", seriesID
	}
	var title string
	var year *int
	var providerTMDB *int64
	var providerIMDb *string
	err := a.cfg.DB.QueryRow(ctx, `SELECT e.title,e.release_year,e.tmdb_id,e.imdb_id FROM sources src
		JOIN source_catalog_state s ON s.source_id=src.id AND s.active_generation>0
		JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation
		WHERE src.user_id=$1 AND s.source_id=$2 AND e.kind=$3 AND e.id=$4`, userID, sourceID, identityKind, identityID).Scan(&title, &year, &providerTMDB, &providerIMDb)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	fingerprint := metadataFingerprint(title, year, providerTMDB, providerIMDb)
	var canonicalID *int64
	var resolvedIMDb *string
	err = a.cfg.DB.QueryRow(ctx, `SELECT r.canonical_id,r.imdb_id FROM tmdb_item_resolutions r
		JOIN sources src ON src.id=r.source_id AND src.user_id=r.user_id
		JOIN source_catalog_entries e ON e.source_id=r.source_id AND e.generation=(SELECT active_generation FROM source_catalog_state WHERE source_id=r.source_id AND active_generation>0) AND e.kind=r.kind AND e.id=r.item_id
		WHERE r.user_id=$1 AND r.source_id=$2 AND r.kind=$3 AND r.item_id=$4 AND r.fingerprint=$5 AND r.status='resolved' AND r.external_ids_checked=true AND r.canonical_id IS NOT NULL AND r.expires_at>now() AND (e.release_year IS NULL OR r.canonical_year IS NULL OR e.release_year=r.canonical_year)`, userID, sourceID, identityKind, identityID, fingerprint).Scan(&canonicalID, &resolvedIMDb)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	imdb := ""
	if resolvedIMDb != nil && imdbPattern.MatchString(*resolvedIMDb) {
		imdb = *resolvedIMDb
	} else if providerIMDb != nil && imdbPattern.MatchString(*providerIMDb) {
		imdb = *providerIMDb
	}
	tmdb := canonicalID
	if allowProviderTMDB && (tmdb == nil || *tmdb <= 0) && providerTMDB != nil && *providerTMDB > 0 {
		tmdb = providerTMDB
	}
	if imdb == "" && (tmdb == nil || *tmdb <= 0) {
		return nil, nil
	}
	if kind == "movie" {
		return &traktMediaIdentity{Kind: "movie", Title: title, Year: year, IMDbID: imdb, TMDBID: tmdb}, nil
	}
	return &traktMediaIdentity{Kind: "episode", Title: title, Year: year, IMDbID: imdb, TMDBID: tmdb, Season: episode.Season, Episode: episode.Episode}, nil
}

func parseTraktRetryAfter(header http.Header, fallback int) int {
	if value, err := strconv.Atoi(header.Get("Retry-After")); err == nil && value > 0 {
		return value
	}
	return fallback
}
