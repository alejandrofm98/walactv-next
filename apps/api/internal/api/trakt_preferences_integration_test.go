package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type traktPreferencesFixture struct {
	api    *API
	pool   *pgxpool.Pool
	userID string
}

func newTraktPreferencesFixture(t *testing.T) *traktPreferencesFixture {
	t.Helper()
	dsn := os.Getenv("WALACTV_QUEUE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an isolated PostgreSQL fixture via WALACTV_QUEUE_TEST_DSN")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	suffix, err := randomToken(8)
	if err != nil {
		t.Fatal(err)
	}
	schemaName := "trakt_preferences_test_" + suffix
	schema := pgx.Identifier{schemaName}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = conn.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })
	if _, err := conn.Exec(ctx, "SET search_path TO "+schema+",public"); err != nil {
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
	poolConfig.ConnConfig.RuntimeParams["search_path"] = schemaName
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	a := New(Config{DB: pool, TraktClientID: "test-client", TraktEncryptionKey: []byte(strings.Repeat("e", 32)), DisableBackgroundWorkers: true})
	f := &traktPreferencesFixture{api: a, pool: pool, userID: "trakt-user"}
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,username,password_hash,role,preferred_language,progress_source)
		VALUES($1,'tester','unused','admin','es-MX','trakt')`, f.userID); err != nil {
		t.Fatal(err)
	}
	if err := f.addTraktAccount(ctx); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *traktPreferencesFixture) addTraktAccount(ctx context.Context) error {
	_, err := f.pool.Exec(ctx, `INSERT INTO trakt_accounts(user_id,access_token_ciphertext,refresh_token_ciphertext,expires_at)
		VALUES($1,$2,$3,now()+interval '1 hour')`, f.userID, []byte("access-cipher"), []byte("refresh-cipher"))
	return err
}

func (f *traktPreferencesFixture) request(method, target, body string) *httptest.ResponseRecorder {
	r := sessionRequest(method, target, f.userID, strings.NewReader(body))
	w := httptest.NewRecorder()
	if target == "/api/v1/account/preferences" && method == http.MethodPut {
		f.api.putAccountPreferences(w, r)
	} else if target == "/api/v1/integrations/trakt/device" && method == http.MethodDelete {
		f.api.cancelTraktDeviceAuthorization(w, r)
	} else if target == "/api/v1/integrations/trakt" && method == http.MethodDelete {
		f.api.disconnectTrakt(w, r)
	} else {
		panic("unexpected test route")
	}
	return w
}

func TestProgressPreferenceLocalCancelsPendingWorkAndPreservesLinkedAccount(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	contentKey := strings.Repeat("a", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,playback_id,trakt_sync_status)
		VALUES($1,$2,'A film','movie',20,100,'playback-1','pending')`, f.userID, contentKey); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO trakt_scrobble_outbox(user_id,playback_id,content_key,playback_started_at,sequence,event,identity,position_seconds,duration_seconds)
		VALUES($1,'playback-1',$2,now(),1,'pause','{}',20,100)`, f.userID, contentKey); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO library_item_state(user_id,content_key,kind,trakt_sync_status,trakt_error_code,last_action)
		VALUES($1,$2,'movie','pending','remote_unavailable','watched')`, f.userID, contentKey); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO trakt_library_action_outbox(user_id,content_key,action_sequence,action,identity)
		VALUES($1,$2,1,'watched','{}')`, f.userID, contentKey); err != nil {
		t.Fatal(err)
	}
	w := f.request(http.MethodPut, "/api/v1/account/preferences", `{"progressSource":"local"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("switch to local returned %d: %s", w.Code, w.Body.String())
	}
	var prefs struct {
		Language       string `json:"language"`
		ProgressSource string `json:"progressSource"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &prefs); err != nil {
		t.Fatal(err)
	}
	if prefs.Language != "es-MX" || prefs.ProgressSource != "local" {
		t.Fatalf("partial update changed the wrong preferences: %+v", prefs)
	}
	var linked bool
	var queued int
	var progressState, libraryState, libraryError string
	if err := f.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1)`, f.userID).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM trakt_scrobble_outbox WHERE user_id=$1)+(SELECT count(*) FROM trakt_library_action_outbox WHERE user_id=$1)`, f.userID).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT p.trakt_sync_status,s.trakt_sync_status,s.trakt_error_code
		FROM progress p JOIN library_item_state s USING(user_id,content_key) WHERE p.user_id=$1 AND p.content_key=$2`, f.userID, contentKey).Scan(&progressState, &libraryState, &libraryError); err != nil {
		t.Fatal(err)
	}
	if !linked || queued != 0 || progressState != "local" || libraryState != "not_applicable" || libraryError != "" {
		t.Fatalf("local switch side effects: linked=%t queued=%d progress=%s library=%s error=%s", linked, queued, progressState, libraryState, libraryError)
	}
	w = f.request(http.MethodPut, "/api/v1/account/preferences", `{"language":"en-US"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("language partial update returned %d", w.Code)
	}
	if err := f.pool.QueryRow(ctx, `SELECT progress_source FROM users WHERE id=$1`, f.userID).Scan(&prefs.ProgressSource); err != nil {
		t.Fatal(err)
	}
	if prefs.ProgressSource != "local" {
		t.Fatalf("language update changed progress source to %q", prefs.ProgressSource)
	}
}

func TestCancelTraktDeviceAuthorizationPreservesExistingLink(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `INSERT INTO trakt_device_authorizations(user_id,device_code_ciphertext,expires_at,interval_seconds,next_poll_at)
		VALUES($1,$2,now()+interval '10 minutes',5,now())`, f.userID, []byte("device-code-cipher")); err != nil {
		t.Fatal(err)
	}
	w := f.request(http.MethodDelete, "/api/v1/integrations/trakt/device", "")
	if w.Code != http.StatusNoContent {
		t.Fatalf("cancel authorization returned %d: %s", w.Code, w.Body.String())
	}
	var linked, authorizing bool
	var source string
	if err := f.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1),EXISTS(SELECT 1 FROM trakt_device_authorizations WHERE user_id=$1),progress_source FROM users WHERE id=$1`, f.userID).Scan(&linked, &authorizing, &source); err != nil {
		t.Fatal(err)
	}
	if !linked || authorizing || source != "trakt" {
		t.Fatalf("cancel changed linked integration state: linked=%t authorizing=%t source=%s", linked, authorizing, source)
	}
}

func TestDisconnectTraktRollsBackOnFailureAndSelectsLocalOnSuccess(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	contentKey := strings.Repeat("b", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,trakt_sync_status)
		VALUES($1,$2,'A film','movie',20,100,'pending')`, f.userID, contentKey); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO trakt_scrobble_outbox(user_id,playback_id,content_key,playback_started_at,sequence,event,identity,position_seconds,duration_seconds)
		VALUES($1,'playback-2',$2,now(),1,'pause','{}',20,100)`, f.userID, contentKey); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `CREATE FUNCTION fail_trakt_outbox_delete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced rollback'; END $$;
		CREATE TRIGGER fail_trakt_outbox_delete BEFORE DELETE ON trakt_scrobble_outbox FOR EACH ROW EXECUTE FUNCTION fail_trakt_outbox_delete()`); err != nil {
		t.Fatal(err)
	}
	w := f.request(http.MethodDelete, "/api/v1/integrations/trakt", "")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("disconnect with forced failure returned %d", w.Code)
	}
	var linked bool
	var source, progressState string
	if err := f.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1),progress_source FROM users WHERE id=$1`, f.userID).Scan(&linked, &source); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT trakt_sync_status FROM progress WHERE user_id=$1 AND content_key=$2`, f.userID, contentKey).Scan(&progressState); err != nil {
		t.Fatal(err)
	}
	if !linked || source != "trakt" || progressState != "pending" {
		t.Fatalf("failed disconnect partially committed: linked=%t source=%s progress=%s", linked, source, progressState)
	}
	if _, err := f.pool.Exec(ctx, `DROP TRIGGER fail_trakt_outbox_delete ON trakt_scrobble_outbox; DROP FUNCTION fail_trakt_outbox_delete()`); err != nil {
		t.Fatal(err)
	}
	w = f.request(http.MethodDelete, "/api/v1/integrations/trakt", "")
	if w.Code != http.StatusNoContent {
		t.Fatalf("disconnect returned %d: %s", w.Code, w.Body.String())
	}
	var pending int
	if err := f.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1),progress_source FROM users WHERE id=$1`, f.userID).Scan(&linked, &source); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT trakt_sync_status FROM progress WHERE user_id=$1 AND content_key=$2`, f.userID, contentKey).Scan(&progressState); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM trakt_scrobble_outbox WHERE user_id=$1`, f.userID).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if source != "local" || linked || progressState != "local" || pending != 0 {
		t.Fatalf("disconnect result: source=%s linked=%t progress=%s pending=%d", source, linked, progressState, pending)
	}
}

func TestProgressReadRechecksProviderAfterWaitingForAccountLock(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	access, err := encryptTraktValue(f.api.cfg.TraktEncryptionKey, f.userID+"/access", []byte("valid-access"))
	if err != nil {
		t.Fatal(err)
	}
	refresh, err := encryptTraktValue(f.api.cfg.TraktEncryptionKey, f.userID+"/refresh", []byte("valid-refresh"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE trakt_accounts SET access_token_ciphertext=$2,refresh_token_ciphertext=$3 WHERE user_id=$1`, f.userID, access, refresh); err != nil {
		t.Fatal(err)
	}
	var playbackRequests int
	f.api.traktClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/sync/playback" {
			playbackRequests++
		}
		return jsonResponse(http.StatusOK, `[]`), nil
	})}
	lock := f.api.traktUserLock(f.userID)
	lock.Lock()
	finished := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		r := sessionRequest(http.MethodGet, "/api/v1/progress", f.userID, nil)
		w := httptest.NewRecorder()
		f.api.listProgress(w, r)
		finished <- w
	}()
	// The handler cannot check its source until it acquires this same lock.
	if _, err := f.pool.Exec(ctx, `UPDATE users SET progress_source='local' WHERE id=$1`, f.userID); err != nil {
		lock.Unlock()
		t.Fatal(err)
	}
	lock.Unlock()
	w := <-finished
	if w.Code != http.StatusOK {
		t.Fatalf("progress read returned %d: %s", w.Code, w.Body.String())
	}
	var result struct {
		Source string `json:"source"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Source != "local" || playbackRequests != 0 {
		t.Fatalf("stale Trakt read escaped provider lock: source=%s playbackRequests=%d", result.Source, playbackRequests)
	}
}
