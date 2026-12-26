package api

import (
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

type deviceSessionView struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	DeviceName string `json:"deviceName"`
	CreatedAt  string `json:"createdAt"`
	ExpiresAt  string `json:"expiresAt"`
}

type accountSessionView struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	DeviceName string `json:"deviceName,omitempty"`
	CreatedAt  string `json:"createdAt"`
	ExpiresAt  string `json:"expiresAt"`
	Current    bool   `json:"current"`
}

func sanitizeDeviceName(raw string) (string, bool) {
	if !utf8.ValidString(raw) {
		return "", false
	}
	name := strings.TrimSpace(raw)
	if count := utf8.RuneCountInString(name); count < 1 || count > 80 {
		return "", false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return name, true
}

// verifyLoginCredentials applies the shared login rate limit, bcrypt check
// and dummy-hash comparison used by both browser and TV logins.
func (a *API) verifyLoginCredentials(w http.ResponseWriter, r *http.Request, username, password string) (user, string, bool) {
	limitKey := a.loginAttempts.key(a.cfg.SessionSecret, loginClientID(r), username)
	if retryAfter, limited := a.loginAttempts.begin(limitKey, time.Now()); limited {
		seconds := max(1, int((retryAfter+time.Second-1)/time.Second))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		w.Header().Set("Cache-Control", "no-store")
		writeError(w, http.StatusTooManyRequests, "LOGIN_RATE_LIMITED", "Demasiados intentos. Espera antes de volver a intentarlo.")
		return user{}, limitKey, false
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	var u user
	var passwordHash string
	err := a.cfg.DB.QueryRow(ctx, "SELECT id,username,role,password_hash FROM users WHERE username=$1", username).Scan(&u.ID, &u.Username, &u.Role, &passwordHash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Servicio no disponible.")
		return user{}, limitKey, false
	}
	passwordMatches := false
	if errors.Is(err, pgx.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyLoginPasswordHash, []byte(password))
	} else if cost, costErr := bcrypt.Cost([]byte(passwordHash)); costErr != nil || cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		_ = bcrypt.CompareHashAndPassword(dummyLoginPasswordHash, []byte(password))
	} else {
		passwordMatches = bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) == nil
	}
	if errors.Is(err, pgx.ErrNoRows) || !passwordMatches {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Usuario o contraseña incorrectos.")
		return user{}, limitKey, false
	}
	return u, limitKey, true
}

func (a *API) deviceLogin(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) {
		writeError(w, http.StatusForbidden, "ORIGIN", "El origen de la solicitud no está permitido.")
		return
	}
	var input struct {
		Username   string `json:"username"`
		Password   string `json:"password"`
		DeviceName string `json:"deviceName"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Solicitud de inicio de sesión de dispositivo no válida.")
		return
	}
	username := strings.TrimSpace(input.Username)
	deviceName, validName := sanitizeDeviceName(input.DeviceName)
	if username == "" || input.Password == "" || !validName {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Solicitud de inicio de sesión de dispositivo no válida.")
		return
	}
	u, limitKey, ok := a.verifyLoginCredentials(w, r, username, input.Password)
	if !ok {
		return
	}
	token, err := randomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo crear la sesión.")
		return
	}
	csrf := csrfToken(a.cfg.SessionSecret, token)
	now := time.Now().UTC()
	idleExpires := now.Add(deviceSessionIdleDuration)
	absoluteExpires := now.Add(deviceSessionAbsoluteDuration)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	var sessionID string
	var createdAt time.Time
	if err := a.cfg.DB.QueryRow(ctx, `INSERT INTO sessions(token_hash,user_id,idle_expires_at,absolute_expires_at,session_kind,device_name)
		VALUES($1,$2,$3,$4,'device',$5) RETURNING id,created_at`, hashToken(token), u.ID, idleExpires, absoluteExpires, deviceName).Scan(&sessionID, &createdAt); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo crear la sesión")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "walactv_session", Value: token, Path: "/", HttpOnly: true, Secure: strings.HasPrefix(a.cfg.Origin, "https://"), SameSite: http.SameSiteStrictMode, Expires: absoluteExpires})
	a.loginAttempts.clear(limitKey)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":      u,
		"csrfToken": csrf,
		"session": deviceSessionView{
			ID:         sessionID,
			Kind:       "device",
			DeviceName: deviceName,
			CreatedAt:  createdAt.UTC().Format(time.RFC3339),
			ExpiresAt:  absoluteExpires.UTC().Format(time.RFC3339),
		},
	})
}

func (a *API) listAccountSessions(w http.ResponseWriter, r *http.Request) {
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	rows, err := a.cfg.DB.Query(ctx, `SELECT id,session_kind,device_name,created_at,absolute_expires_at, token_hash = $2
		FROM sessions
		WHERE user_id=$1 AND idle_expires_at > now() AND absolute_expires_at > now()
		ORDER BY CASE WHEN session_kind='device' THEN 0 ELSE 1 END, created_at DESC, id
		LIMIT 100`, sess.User.ID, hashToken(sess.Token))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudieron cargar las sesiones.")
		return
	}
	defer rows.Close()
	sessions := make([]accountSessionView, 0)
	for rows.Next() {
		var id, kind, deviceName string
		var createdAt, expiresAt time.Time
		var current bool
		if err := rows.Scan(&id, &kind, &deviceName, &createdAt, &expiresAt, &current); err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudieron cargar las sesiones.")
			return
		}
		item := accountSessionView{
			ID:        id,
			Kind:      kind,
			CreatedAt: createdAt.UTC().Format(time.RFC3339),
			ExpiresAt: expiresAt.UTC().Format(time.RFC3339),
			Current:   current,
		}
		if kind == "device" {
			item.DeviceName = deviceName
		}
		sessions = append(sessions, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudieron cargar las sesiones.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (a *API) revokeAccountSession(w http.ResponseWriter, r *http.Request) {
	sess := requestSession(r)
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || len(id) > 128 {
		writeError(w, http.StatusNotFound, "SESSION_NOT_FOUND", "No se encontró la sesión.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	var tokenHash []byte
	err := a.cfg.DB.QueryRow(ctx, `DELETE FROM sessions WHERE id=$1 AND user_id=$2 RETURNING token_hash`, id, sess.User.ID).Scan(&tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "SESSION_NOT_FOUND", "No se encontró la sesión.")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudo revocar la sesión.")
		return
	}
	sessionHash := hex.EncodeToString(tokenHash)
	a.revokeSessionRuntimeState(sess.User.ID, sessionHash)
	current := sess.ID == id || subtle.ConstantTimeCompare(tokenHash, hashToken(sess.Token)) == 1
	if current {
		http.SetCookie(w, &http.Cookie{Name: "walactv_session", Value: "", Path: "/", HttpOnly: true, Secure: strings.HasPrefix(a.cfg.Origin, "https://"), SameSite: http.SameSiteStrictMode, MaxAge: -1})
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) revokeSessionRuntimeState(userID, sessionHash string) {
	a.private.guide.purgeSession(sessionHash)
	a.private.mu.Lock()
	for id, p := range a.private.playbacks {
		if p.UserID == userID && p.SessionHash == sessionHash {
			a.private.releasePlaybackLocked(id)
		}
	}
	a.private.mu.Unlock()
	a.discovery.invalidateSession(userID, sessionHash)
	a.versions.invalidateSession(userID, sessionHash)
}
