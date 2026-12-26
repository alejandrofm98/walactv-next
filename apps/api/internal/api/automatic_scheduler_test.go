package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAutomaticWorkCancellationIsScopedToSource(t *testing.T) {
	a := &API{}
	first, doneFirst := a.automaticWorkContext(context.Background(), "source-a", "one")
	defer doneFirst()
	second, doneSecond := a.automaticWorkContext(context.Background(), "source-a", "two")
	defer doneSecond()
	other, doneOther := a.automaticWorkContext(context.Background(), "source-b", "three")
	defer doneOther()
	a.cancelAutomaticSource("source-a")
	if first.Err() == nil || second.Err() == nil || other.Err() != nil {
		t.Fatal("cancellation was not scoped to the deleted source")
	}
}

func TestAutomaticEpisodePayloadValidation(t *testing.T) {
	for _, tc := range []struct {
		payload string
		valid   bool
	}{
		{`{"episodes":{"1":[{"id":"101","title":"Pilot","episode_num":1}]}}`, true},
		{`{"episodes":{"1":[{"id":"101","title":"Pilot"},null]}}`, false},
		{`{"episodes":{"1":null}}`, false},
		{`{"episodes":{"bad":[{"id":"101","title":"Pilot"}]}}`, false},
		{`{"episodes":{"1":[]}}`, false},
	} {
		var payload map[string]any
		if err := json.Unmarshal([]byte(tc.payload), &payload); err != nil {
			t.Fatal(err)
		}
		if got := validAutomaticEpisodesPayload(payload); got != tc.valid {
			t.Fatalf("invalid validation result: got %t want %t", got, tc.valid)
		}
	}
}

func TestAutomaticSchedulerSyncsSavedSourceWithoutSession(t *testing.T) {
	dsn := os.Getenv("WALACTV_QUEUE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an isolated PostgreSQL fixture")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	suffix, err := randomToken(8)
	if err != nil {
		t.Fatal(err)
	}
	schemaName := "scheduler_test_" + suffix
	schema := pgx.Identifier{schemaName}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	if _, err := conn.Exec(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	files := []string{"001_init.sql", "002_persist_private_sources.sql", "003_persistent_discovery_catalog.sql", "004_on_demand_spanish_metadata.sql", "005_tmdb_identity_enrichment.sql", "006_tmdb_search_dedup.sql", "007_tmdb_identity_lookup_indexes.sql", "008_automatic_provider_queue.sql", "009_automatic_identity_fairness.sql", "010_vod_metadata_queue.sql", "020_m3u_playlist_sources.sql", "021_metadata_identity_cache.sql", "022_external_epg.sql", "023_introdb_segment_cache.sql", "024_tmdb_image_sizes.sql", "025_external_epg_descriptions.sql", "026_progress_lookup_indexes.sql", "027_episode_content_key.sql"}
	for _, name := range files {
		migration, err := os.ReadFile("../../migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = conn.Exec(ctx, string(migration)); err != nil {
			t.Fatalf("migration %s: %v", name, err)
		}
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schemaName
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var requests atomic.Int64
	var cinemetaMode atomic.Int64
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "v3-cinemeta.strem.io" {
			switch r.URL.Path {
			case "/catalog/movie/top.json":
				if cinemetaMode.Load() == 1 {
					return jsonResponse(200, `{"metas":[{"id":"invalid","type":"movie","name":"Ignored"}]}`), nil
				}
				return jsonResponse(200, `{"metas":[{"id":"tt1234567","type":"movie","name":"Film","year":"2020"}]}`), nil
			case "/catalog/movie/top/skip=50.json":
				if cinemetaMode.Load() == 1 {
					return jsonResponse(200, `{"metas":[{"id":"tt1234567","type":"movie","name":"Film","year":"2020"}]}`), nil
				}
				return jsonResponse(200, `{"metas":[{"id":"tt1234567","type":"movie","name":"Film","year":"2020"},{"id":"tt2222222","type":"movie","name":"Film Two","year":"2020"}]}`), nil
			case "/catalog/movie/top/skip=100.json":
				return jsonResponse(200, `{"metas":[{"id":"tt2222222","type":"movie","name":"Film Two","year":"2020"}]}`), nil
			case "/catalog/movie/top/skip=150.json":
				return jsonResponse(200, `{"metas":[]}`), nil
			default:
				return nil, fmt.Errorf("unexpected Cinemeta fixture path")
			}
		}
		if r.URL.Host == "api.themoviedb.org" {
			switch r.URL.Path {
			case "/3/movie/123":
				return jsonResponse(200, `{"id":123,"title":"Film","original_title":"Film","release_date":"2020-01-01","external_ids":{"imdb_id":"tt1234567"}}`), nil
			case "/3/tv/456":
				return jsonResponse(200, `{"id":456,"name":"Series","original_name":"Series","first_air_date":"2020-01-01","external_ids":{"imdb_id":"tt7654321"}}`), nil
			case "/3/tv/456/season/1/episode/1/external_ids":
				return jsonResponse(200, `{"id":789,"imdb_id":"tt1111111"}`), nil
			default:
				return nil, fmt.Errorf("unexpected metadata fixture route")
			}
		}
		requests.Add(1)
		if r.URL.Query().Get("username") != "fixture-user" || r.URL.Query().Get("password") != "fixture-password" {
			t.Error("incorrect account")
		}
		switch r.URL.Query().Get("action") {
		case "get_live_categories":
			return jsonResponse(200, `[{"category_id":"1","category_name":"Live"}]`), nil
		case "get_live_streams":
			return jsonResponse(200, `[{"stream_id":"10","name":"Channel","category_id":"1"}]`), nil
		case "get_vod_categories":
			return jsonResponse(200, `[{"category_id":"2","category_name":"Films"}]`), nil
		case "get_vod_streams":
			return jsonResponse(200, `[{"stream_id":"20","name":"Film","category_id":"2","container_extension":"mp4","year":"2020","tmdb_id":"123"}]`), nil
		case "get_series_categories":
			return jsonResponse(200, `[{"category_id":"3","category_name":"Series"}]`), nil
		case "get_series":
			return jsonResponse(200, `[{"series_id":"30","name":"Series","category_id":"3","year":"2020","tmdb_id":"456"}]`), nil
		case "get_series_info":
			return jsonResponse(200, `{"episodes":{"1":[{"id":"101","title":"Pilot","episode_num":1,"container_extension":"mp4"}]}}`), nil
		default:
			return nil, fmt.Errorf("unexpected fixture action")
		}
	})}
	cfg := Config{DB: pool, IdentityKey: []byte(strings.Repeat("k", 32)), EncryptionKey: []byte(strings.Repeat("e", 32)), AllowedHosts: []string{"provider.example"}, HTTPClient: client, TMDBToken: "fixture"}
	state := newPrivateState(cfg)
	a := &API{cfg: cfg, private: state, metadata: newMetadataService(cfg), discovery: newCinemetaService(cfg), versions: newIPTVVersionsService()}
	secret := sourceSecret{OriginalURL: "https://provider.example/get.php?username=fixture-user&password=fixture-password", Base: "https://provider.example", Username: "fixture-user", Password: "fixture-password"}
	sealed, err := encryptSourceSecret(cfg.EncryptionKey, "owner", "source", secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,username,password_hash,role) VALUES('owner','owner','fixture','admin')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,idle_expires_at,absolute_expires_at) VALUES($1,'owner',now()+interval '1 hour',now()+interval '1 hour')`, hashToken("token")); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sources(id,user_id,label,account_key,fingerprint,max_connections,secret_ciphertext) VALUES('source','owner','fixture',$1,$2,1,$3)`, state.identityKey(secret.Base, secret.Username), state.fingerprint(secret.Base, secret.Username), sealed); err != nil {
		t.Fatal(err)
	}
	a.scheduleDueCatalogs(ctx)
	deadline := time.Now().Add(10 * time.Second)
	for {
		var done bool
		err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM source_automatic_schedule WHERE source_id='source' AND last_succeeded_at IS NOT NULL AND next_sync_at>now()+interval '50 minutes')`).Scan(&done)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("automatic catalog did not finish")
		}
		time.Sleep(20 * time.Millisecond)
	}
	var queued int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM source_automatic_identity_queue WHERE source_id='source'`).Scan(&queued); err != nil || queued != 2 {
		t.Fatalf("identity queue=%d: %v", queued, err)
	}
	a.scheduleDueCatalogs(ctx)
	if requests.Load() != 6 {
		t.Fatalf("unexpected provider request count: %d", requests.Load())
	}
	for _, kind := range []string{"series", "movie"} {
		claim, err := a.claimAutomaticIdentityPreferred(ctx, kind)
		if err != nil {
			t.Fatal(err)
		}
		if claim.kind != kind {
			t.Fatalf("preferred %s work was starved by %s", kind, claim.kind)
		}
		if err = a.processAutomaticIdentityClaim(ctx, claim); err != nil {
			t.Fatalf("identity mapping: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,imdb_id) VALUES('source',1,'movie','21','Film Two','film two','2','und','mp4','film-two',2020,'tt2222222')`); err != nil {
		t.Fatal(err)
	}
	discover := func(query string) discoveryOutput {
		t.Helper()
		r := sessionRequest(http.MethodGet, "/api/v1/sources/source/discovery?"+query, "owner", nil)
		r.SetPathValue("id", "source")
		w := httptest.NewRecorder()
		a.getCinemetaDiscovery(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("discovery HTTP %d: %s", w.Code, w.Body.String())
		}
		var out discoveryOutput
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	first := discover("type=movie")
	if len(first.Items) != 2 || first.Items[0].ExternalID != "tt1234567" || first.Items[1].ExternalID != "tt2222222" || !first.HasMore || first.NextCursor == "" {
		t.Fatalf("short pages were not combined and deduplicated: %+v", first)
	}
	next := discover("type=movie&cursor=" + url.QueryEscape(first.NextCursor))
	if len(next.Items) != 0 || next.HasMore {
		t.Fatalf("empty next page did not end discovery: %+v", next)
	}
	cinemetaMode.Store(1)
	a.discovery = newCinemetaService(cfg)
	afterInvalid := discover("type=movie")
	if len(afterInvalid.Items) != 2 || afterInvalid.Items[0].ExternalID != "tt1234567" || afterInvalid.Items[1].ExternalID != "tt2222222" {
		t.Fatalf("invalid-only first page stopped discovery: %+v", afterInvalid)
	}
	series, err := a.claimAutomaticSeries(ctx)
	if err != nil {
		t.Fatalf("series claim: %v", err)
	}
	if err = a.processAutomaticSeries(ctx, series); err != nil {
		t.Fatalf("series scan: %v", err)
	}
	var scannedState string
	if err = pool.QueryRow(ctx, `SELECT state FROM tmdb_episode_resolutions WHERE source_id='source' AND series_item_id='30' AND episode_item_id='101'`).Scan(&scannedState); err != nil || scannedState != "unresolved" {
		t.Fatalf("episode scanner spent TMDB quota or saved an unexpected state: state=%q err=%v", scannedState, err)
	}
	// Legacy/manual episode processing still works when a pending row is
	// explicitly queued; the normal automatic startup no longer spends quota
	// on per-episode TMDB external IDs.
	if _, err = pool.Exec(ctx, `UPDATE tmdb_episode_resolutions SET state='pending' WHERE source_id='source' AND series_item_id='30' AND episode_item_id='101'`); err != nil {
		t.Fatal(err)
	}
	episode, err := a.claimAutomaticEpisode(ctx)
	if err != nil {
		t.Fatalf("episode claim: %v", err)
	}
	if err = a.processAutomaticEpisode(ctx, episode); err != nil {
		t.Fatalf("episode mapping: %v", err)
	}
	episodes := []Episode{{ID: "101", Title: "Pilot", Season: 1, Episode: 1}}
	a.attachAutomaticEpisodeIdentities(ctx, "owner", "source", "30", episodes)
	if episodes[0].ExternalID != "tt1111111" {
		t.Fatalf("episode IMDb was not attached: %q", episodes[0].ExternalID)
	}
	if _, err = pool.Exec(ctx, `UPDATE source_automatic_schedule SET next_sync_at=now() WHERE source_id='source'`); err != nil {
		t.Fatal(err)
	}
	a.scheduleDueCatalogs(ctx)
	deadline = time.Now().Add(10 * time.Second)
	for {
		var generation int64
		if err = pool.QueryRow(ctx, `SELECT active_generation FROM source_catalog_state WHERE source_id='source'`).Scan(&generation); err != nil {
			t.Fatal(err)
		}
		if generation == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("second synchronization did not finish")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err = pool.Exec(ctx, `UPDATE source_automatic_identity_queue SET episode_scan_next_at=now() WHERE source_id='source' AND kind='series' AND item_id='30'`); err != nil {
		t.Fatal(err)
	}
	series, err = a.claimAutomaticSeries(ctx)
	if err != nil {
		t.Fatalf("series re-scan claim: %v", err)
	}
	if err = a.processAutomaticSeries(ctx, series); err != nil {
		t.Fatalf("series re-scan: %v", err)
	}
	episodes[0].ExternalID = ""
	a.attachAutomaticEpisodeIdentities(ctx, "owner", "source", "30", episodes)
	if episodes[0].ExternalID != "tt1111111" {
		t.Fatal("unchanged episode identity was lost across catalog generations")
	}
	var sourceState string
	var episodeGeneration int64
	if err = pool.QueryRow(ctx, `SELECT state,generation FROM tmdb_episode_resolutions WHERE source_id='source' AND series_item_id='30' AND episode_item_id='101'`).Scan(&sourceState, &episodeGeneration); err != nil || sourceState != "resolved" || episodeGeneration != 2 {
		t.Fatalf("episode state was not retained: %s %d %v", sourceState, episodeGeneration, err)
	}
	if err = a.automaticEpisodeGuard(ctx, episode); err == nil {
		t.Fatal("episode lease from a previous generation remained active")
	}
	if _, err = pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id) VALUES('source',2,'movie','40','Film','film','2','und','mp4','fixture-key',2020,123);
INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,tmdb_id,state,lease_token,lease_expires_at) VALUES('source','movie','40',2,'Film',2020,123,'running','interrupted',now()+interval '1 hour');
UPDATE tmdb_episode_resolutions SET state='pending',imdb_id=NULL,automatic_lease_token='interrupted',automatic_lease_expires_at=now()+interval '1 hour',automatic_next_attempt_at=now()+interval '1 hour' WHERE source_id='source' AND series_item_id='30' AND episode_item_id='101'`); err != nil {
		t.Fatal(err)
	}
	restarted := New(cfg)
	defer restarted.Shutdown(context.Background())
	deadline = time.Now().Add(10 * time.Second)
	for {
		var complete bool
		err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM source_automatic_identity_queue WHERE source_id='source' AND item_id='40' AND state='complete') AND EXISTS(SELECT 1 FROM tmdb_episode_resolutions WHERE source_id='source' AND episode_item_id='101' AND state='pending' AND automatic_lease_token IS NULL)`).Scan(&complete)
		if err != nil {
			t.Fatal(err)
		}
		if complete {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("automatic workers did not resume after restart")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Restart recovery clears an interrupted episode lease, but the retired
	// automatic episode worker does not call TMDB. A manual pending claim still
	// resolves the legacy episode identity when explicitly requested.
	restartedEpisode, err := restarted.claimAutomaticEpisode(ctx)
	if err != nil {
		t.Fatalf("legacy episode claim: %v", err)
	}
	if err = restarted.processAutomaticEpisode(ctx, restartedEpisode); err != nil {
		t.Fatalf("legacy episode mapping: %v", err)
	}
	var resumedEpisode string
	if err = pool.QueryRow(ctx, `SELECT state || ':' || COALESCE(imdb_id,'') FROM tmdb_episode_resolutions WHERE source_id='source' AND episode_item_id='101'`).Scan(&resumedEpisode); err != nil || resumedEpisode != "resolved:tt1111111" {
		t.Fatalf("legacy episode identity was not resolved: %q %v", resumedEpisode, err)
	}
	if err = restarted.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	workCtx, doneWork := a.automaticWorkContext(ctx, "source", "in-flight")
	defer doneWork()
	deleteRequest := sessionRequest(http.MethodDelete, "/api/v1/sources/source", "owner", nil)
	deleteRequest.SetPathValue("id", "source")
	deleteResponse := httptest.NewRecorder()
	a.deleteSource(deleteResponse, deleteRequest)
	if deleteResponse.Code != http.StatusNoContent || workCtx.Err() == nil {
		t.Fatalf("source deletion did not cancel automatic work: %d", deleteResponse.Code)
	}
	if err = a.automaticEpisodeGuard(ctx, episode); err == nil {
		t.Fatal("deleted source left an active episode claim")
	}
}
