package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func TestSanitizeDeviceName(t *testing.T) {
	valid := []string{"Android TV", "  Salón TV  ", "TV de 2026", strings.Repeat("a", 80)}
	for _, raw := range valid {
		got, ok := sanitizeDeviceName(raw)
		if !ok || got == "" || utf8.RuneCountInString(got) > 80 || strings.HasPrefix(got, " ") || strings.HasSuffix(got, " ") {
			t.Errorf("valid device name %q rejected or malformed: %q", raw, got)
		}
	}
	invalid := []string{"", "   ", strings.Repeat("a", 81), "TV\nsalón", "TV\x00", string([]byte{0xff, 0xfe})}
	for _, raw := range invalid {
		if got, ok := sanitizeDeviceName(raw); ok {
			t.Errorf("invalid device name %q accepted as %q", raw, got)
		}
	}
}

func TestVersionAdvertisesDeviceSessions(t *testing.T) {
	a := testAPI(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"device-sessions"`) {
		t.Fatalf("version missing device-sessions capability: %d %s", rec.Code, rec.Body.String())
	}
}

func TestLocalPostgresDeviceSessionsLifecycle(t *testing.T) {
	dsn := os.Getenv("WALACTV_QUEUE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an isolated PostgreSQL fixture via WALACTV_QUEUE_TEST_DSN")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	suffix, err := randomToken(8)
	if err != nil {
		t.Fatal(err)
	}
	schemaName := "device_sessions_test_" + suffix
	schema := pgx.Identifier{schemaName}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	if _, err := conn.Exec(ctx, "SET search_path TO "+schema+", public"); err != nil {
		t.Fatal(err)
	}
	migrationPaths, err := filepath.Glob("../../migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(migrationPaths)
	for _, migrationPath := range migrationPaths {
		migration, err := os.ReadFile(migrationPath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, string(migration)); err != nil {
			t.Fatalf("migration %s: %v", filepath.Base(migrationPath), err)
		}
	}
	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	poolConfig.ConnConfig.RuntimeParams["search_path"] = schemaName + ",public"
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	userID, err := randomToken(12)
	if err != nil {
		t.Fatal(err)
	}
	password := "device-session-test-password"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,username,password_hash,role) VALUES($1,$2,$3,'admin')`, userID, "device-test-"+userID, string(hash)); err != nil {
		t.Fatal(err)
	}
	// An older image still inserts sessions without knowing the new columns.
	legacyHash := hashToken("legacy-image-session")
	if _, err := pool.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,idle_expires_at,absolute_expires_at) VALUES($1,$2,now()+interval '1 hour',now()+interval '1 hour')`, legacyHash, userID); err != nil {
		t.Fatalf("legacy session insert failed: %v", err)
	}
	var legacyID, legacyKind, legacyName string
	if err := pool.QueryRow(ctx, `SELECT id,session_kind,device_name FROM sessions WHERE token_hash=$1`, legacyHash).Scan(&legacyID, &legacyKind, &legacyName); err != nil || legacyID == "" || legacyKind != "web" || legacyName != "" {
		t.Fatalf("legacy session defaults = %q/%q/%q err=%v", legacyID, legacyKind, legacyName, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, legacyHash); err != nil {
		t.Fatal(err)
	}
	a := New(Config{DB: pool, Origin: "https://app.example", SessionSecret: []byte(strings.Repeat("s", 32)), IdentityKey: []byte(strings.Repeat("k", 32)), EncryptionKey: []byte(strings.Repeat("e", 32)), DisableBackgroundWorkers: true})

	type loginResult struct {
		cookie    *http.Cookie
		token     string
		csrf      string
		sessionID string
	}
	call := func(method, target, origin, body string, auth *loginResult, csrf bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if auth != nil {
			r.AddCookie(auth.cookie)
			if csrf {
				r.Header.Set("X-CSRF-Token", auth.csrf)
			}
		}
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		return w
	}
	cookieFrom := func(w *httptest.ResponseRecorder) *http.Cookie {
		for _, candidate := range w.Result().Cookies() {
			if candidate.Name == "walactv_session" {
				return candidate
			}
		}
		return nil
	}
	deviceLogin := func(name string) (*httptest.ResponseRecorder, loginResult) {
		body, _ := json.Marshal(map[string]string{"username": "device-test-" + userID, "password": password, "deviceName": name})
		w := call(http.MethodPost, "/api/v1/auth/device", "https://app.example", string(body), nil, false)
		var payload struct {
			CSRF    string            `json:"csrfToken"`
			Session deviceSessionView `json:"session"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode device login: %v body=%s", err, w.Body.String())
		}
		cookie := cookieFrom(w)
		result := loginResult{csrf: payload.CSRF, sessionID: payload.Session.ID}
		if cookie != nil {
			result.cookie = cookie
			result.token = cookie.Value
		}
		return w, result
	}

	// Invalid names never create a session.
	for _, bad := range []string{"", "   ", "TV\nsalon"} {
		w, _ := deviceLogin(bad)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("invalid device name %q status=%d body=%s", bad, w.Code, w.Body.String())
		}
	}

	w, device := deviceLogin("Salón TV")
	if w.Code != http.StatusOK || device.cookie == nil || device.csrf == "" || device.sessionID == "" {
		t.Fatalf("device login failed: %d %s", w.Code, w.Body.String())
	}
	if !device.cookie.HttpOnly || device.cookie.SameSite != http.SameSiteStrictMode || !device.cookie.Secure || device.cookie.Path != "/" {
		t.Fatalf("device cookie flags are incorrect: %#v", device.cookie)
	}
	if remaining := time.Until(device.cookie.Expires); remaining < 179*24*time.Hour || remaining > 181*24*time.Hour {
		t.Fatalf("device cookie expiry not ~180d: %v", remaining)
	}
	var kind, name string
	var idleExpires, absoluteExpires time.Time
	if err := pool.QueryRow(ctx, `SELECT session_kind,device_name,idle_expires_at,absolute_expires_at FROM sessions WHERE id=$1`, device.sessionID).Scan(&kind, &name, &idleExpires, &absoluteExpires); err != nil {
		t.Fatal(err)
	}
	if kind != "device" || name != "Salón TV" {
		t.Fatalf("stored session kind/name = %q/%q", kind, name)
	}
	if idleWindow := idleExpires.Sub(time.Now()); idleWindow < 29*24*time.Hour || idleWindow > 30*24*time.Hour+time.Minute {
		t.Fatalf("device idle expiry not ~30d: %v", idleWindow)
	}
	if absoluteWindow := absoluteExpires.Sub(time.Now()); absoluteWindow < 179*24*time.Hour || absoluteWindow > 180*24*time.Hour+time.Minute {
		t.Fatalf("device absolute expiry not ~180d: %v", absoluteWindow)
	}

	// Normal web login keeps the 12h session.
	loginBody, _ := json.Marshal(map[string]string{"username": "device-test-" + userID, "password": password})
	webResp := call(http.MethodPost, "/api/v1/auth/login", "https://app.example", string(loginBody), nil, false)
	webCookie := cookieFrom(webResp)
	var webCSRF struct {
		CSRF string `json:"csrfToken"`
	}
	if webResp.Code != http.StatusOK || webCookie == nil || json.Unmarshal(webResp.Body.Bytes(), &webCSRF) != nil {
		t.Fatalf("web login failed: %d %s", webResp.Code, webResp.Body.String())
	}
	web := &loginResult{cookie: webCookie, token: webCookie.Value, csrf: webCSRF.CSRF}
	if remaining := time.Until(webCookie.Expires); remaining > 12*time.Hour+time.Minute {
		t.Fatalf("web cookie expiry changed: %v", remaining)
	}
	var webKind string
	if err := pool.QueryRow(ctx, `SELECT session_kind FROM sessions WHERE token_hash=$1`, hashToken(web.token)).Scan(&webKind); err != nil || webKind != "web" {
		t.Fatalf("web session kind=%q err=%v", webKind, err)
	}

	// Both sessions are listed, device first, current marked, no secrets leaked.
	list := call(http.MethodGet, "/api/v1/account/sessions", "", "", web, false)
	if list.Code != http.StatusOK {
		t.Fatalf("list sessions failed: %d %s", list.Code, list.Body.String())
	}
	for _, secret := range []string{web.token, device.token, web.csrf, device.csrf, string(hash)} {
		if strings.Contains(list.Body.String(), secret) {
			t.Fatal("session list leaked a secret")
		}
	}
	var listed struct {
		Sessions []accountSessionView `json:"sessions"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %#v", listed.Sessions)
	}
	if listed.Sessions[0].ID != device.sessionID || listed.Sessions[0].Kind != "device" || listed.Sessions[0].DeviceName != "Salón TV" || listed.Sessions[0].Current {
		t.Fatalf("unexpected device session listing: %#v", listed.Sessions[0])
	}
	if listed.Sessions[1].Kind != "web" || !listed.Sessions[1].Current || listed.Sessions[1].DeviceName != "" {
		t.Fatalf("unexpected web session listing: %#v", listed.Sessions[1])
	}

	// Bind an in-memory playback to the device session and verify revocation cancels it.
	playbackDone := make(chan struct{})
	deviceHash := hashToken(device.token)
	a.private.mu.Lock()
	a.private.playbacks["playback-device"] = &playback{ID: "playback-device", UserID: userID, SessionHash: hex.EncodeToString(deviceHash), SourceID: "source", Fingerprint: "fp", Done: playbackDone}
	a.private.mu.Unlock()

	// Another user's/unknown session id is not found.
	if w := call(http.MethodDelete, "/api/v1/account/sessions/does-not-exist", "https://app.example", "", web, true); w.Code != http.StatusNotFound {
		t.Fatalf("unknown session revoke status=%d", w.Code)
	}
	revoke := call(http.MethodDelete, "/api/v1/account/sessions/"+device.sessionID, "https://app.example", "", web, true)
	if revoke.Code != http.StatusNoContent {
		t.Fatalf("revoke device session failed: %d %s", revoke.Code, revoke.Body.String())
	}
	select {
	case <-playbackDone:
	default:
		t.Fatal("revoking device session did not release its playback")
	}
	a.private.mu.Lock()
	_, stillPresent := a.private.playbacks["playback-device"]
	a.private.mu.Unlock()
	if stillPresent {
		t.Fatal("revoked playback remains in memory")
	}
	if w := call(http.MethodGet, "/api/v1/auth/me", "", "", &device, false); w.Code != http.StatusUnauthorized {
		t.Fatalf("revoked device session still authenticates: %d", w.Code)
	}
	if w := call(http.MethodGet, "/api/v1/auth/me", "", "", web, false); w.Code != http.StatusOK {
		t.Fatalf("other session was affected by revoke: %d", w.Code)
	}

	// Revoking the current session clears the cookie.
	self := call(http.MethodDelete, "/api/v1/account/sessions/"+listed.Sessions[1].ID, "https://app.example", "", web, true)
	if self.Code != http.StatusNoContent || cookieFrom(self) == nil || cookieFrom(self).MaxAge >= 0 {
		t.Fatalf("self revoke did not clear cookie: %d %#v", self.Code, self.Result().Cookies())
	}
	if w := call(http.MethodGet, "/api/v1/auth/me", "", "", web, false); w.Code != http.StatusUnauthorized {
		t.Fatalf("self-revoked session still authenticates: %d", w.Code)
	}

	// Password reset revokes remaining device sessions too.
	_, device2 := deviceLogin("TV dormitorio")
	if device2.cookie == nil {
		t.Fatal("second device login failed")
	}
	adminBody, _ := json.Marshal(map[string]string{"username": "device-test-" + userID, "password": password})
	adminResp := call(http.MethodPost, "/api/v1/auth/login", "https://app.example", string(adminBody), nil, false)
	adminCookie := cookieFrom(adminResp)
	var adminPayload struct {
		CSRF string `json:"csrfToken"`
	}
	if adminResp.Code != http.StatusOK || adminCookie == nil || json.Unmarshal(adminResp.Body.Bytes(), &adminPayload) != nil {
		t.Fatalf("admin login failed: %d %s", adminResp.Code, adminResp.Body.String())
	}
	admin := &loginResult{cookie: adminCookie, token: adminCookie.Value, csrf: adminPayload.CSRF}
	resetBody := `{"password":"new-device-test-password","passwordConfirm":"new-device-test-password"}`
	reset := call(http.MethodPut, "/api/v1/admin/users/"+userID+"/password", "https://app.example", resetBody, admin, true)
	if reset.Code != http.StatusNoContent {
		t.Fatalf("password reset failed: %d %s", reset.Code, reset.Body.String())
	}
	if w := call(http.MethodGet, "/api/v1/auth/me", "", "", &device2, false); w.Code != http.StatusUnauthorized {
		t.Fatalf("device session survived password reset: %d", w.Code)
	}

	// Device login shares the login rate limiter.
	badBody, _ := json.Marshal(map[string]string{"username": "device-test-" + userID, "password": "wrong-password", "deviceName": "TV salón"})
	for attempt := 0; attempt < 5; attempt++ {
		w := call(http.MethodPost, "/api/v1/auth/device", "https://app.example", string(badBody), nil, false)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("failed device login attempt %d status=%d body=%s", attempt+1, w.Code, w.Body.String())
		}
	}
	limited := call(http.MethodPost, "/api/v1/auth/device", "https://app.example", string(badBody), nil, false)
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") == "" {
		t.Fatalf("device login was not rate limited: %d %s", limited.Code, limited.Body.String())
	}
}
