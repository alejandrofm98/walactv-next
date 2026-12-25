package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestM3UPostgresSyncPersistenceAndPlayback(t *testing.T) {
	dsn := os.Getenv("WALACTV_QUEUE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an isolated PostgreSQL fixture via WALACTV_QUEUE_TEST_DSN")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	suffix, err := randomToken(8)
	if err != nil {
		t.Fatal(err)
	}
	schemaName := "m3u_test_" + suffix
	schema := pgx.Identifier{schemaName}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	if _, err := conn.Exec(ctx, "SET search_path TO "+schema+", public"); err != nil {
		t.Fatal(err)
	}
	migrations, err := filepath.Glob("../../migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(migrations)
	for _, migrationPath := range migrations {
		sql, readErr := os.ReadFile(migrationPath)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if _, err := conn.Exec(ctx, string(sql)); err != nil {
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
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,username,password_hash,role) VALUES($1,$2,'unused','admin')`, userID, "m3u-test-"+userID); err != nil {
		t.Fatal(err)
	}

	playlist := m3uFixture
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "provider.example" || r.URL.Path != "/list.m3u8" {
			return nil, io.ErrUnexpectedEOF
		}
		return m3uResponse(playlist), nil
	})}
	api := New(Config{
		DB: pool, Origin: "http://127.0.0.1:8081",
		SessionSecret: []byte(strings.Repeat("s", 32)),
		IdentityKey:   []byte(strings.Repeat("k", 32)),
		EncryptionKey: []byte(strings.Repeat("e", 32)),
		AllowedHosts:  []string{"provider.example"},
		HTTPClient:    client, DisableBackgroundWorkers: true,
	})
	registerTestAPIShutdown(t, api)

	parsed, err := parseM3USourceURL("https://provider.example/list.m3u8?token=private-token", nil)
	if err != nil {
		t.Fatal(err)
	}
	accountKey, fingerprint := api.private.sourceIdentity(sourceKindM3U, parsed.Base, "", parsed.URL)
	sourceID, err := randomToken(18)
	if err != nil {
		t.Fatal(err)
	}
	src := &source{
		ID: sourceID, UserID: userID, Label: "Lista M3U", Kind: sourceKindM3U,
		AccountKey: accountKey, Fingerprint: fingerprint, PlaylistURL: parsed.URL, Base: parsed.Base,
		MaxConnections: 1, ExpiresAt: time.Now().Add(time.Hour), Saved: true,
	}
	if err := api.private.saveSource(ctx, src, nil); err != nil {
		t.Fatalf("could not save M3U source: %v", err)
	}
	api.private.mu.Lock()
	src.workContext = api.private.sourceWorkContextLocked(src.ID)
	api.private.sources[src.ID] = src
	api.private.mu.Unlock()

	if err := api.private.syncCatalog(ctx, src); err != nil {
		t.Fatalf("M3U catalog sync failed: %v", err)
	}
	var status string
	var generation int64
	var countsJSON []byte
	if err := pool.QueryRow(ctx, `SELECT status,active_generation,counts::text FROM source_catalog_state WHERE source_id=$1`, src.ID).Scan(&status, &generation, &countsJSON); err != nil {
		t.Fatal(err)
	}
	var counts map[string]int
	if err := json.Unmarshal(countsJSON, &counts); err != nil {
		t.Fatal(err)
	}
	if status != "ready" || generation != 1 || counts["live"] != 2 || counts["movie"] != 1 || counts["series"] != 2 {
		t.Fatalf("unexpected M3U catalog state: status=%s generation=%d counts=%v", status, generation, counts)
	}
	var entryCount, episodeCount int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM source_catalog_entries WHERE source_id=$1 AND generation=1),
		(SELECT count(*) FROM source_catalog_episodes WHERE source_id=$1 AND generation=1)`, src.ID).Scan(&entryCount, &episodeCount); err != nil {
		t.Fatal(err)
	}
	if entryCount != 5 || episodeCount != 3 {
		t.Fatalf("unexpected M3U row counts: entries=%d episodes=%d", entryCount, episodeCount)
	}
	rows, err := pool.Query(ctx, `SELECT stream_ciphertext FROM source_catalog_entries WHERE source_id=$1 AND generation=1 AND stream_ciphertext IS NOT NULL`, src.ID)
	if err != nil {
		t.Fatal(err)
	}
	var streamRows int
	for rows.Next() {
		var sealed []byte
		if err := rows.Scan(&sealed); err != nil {
			t.Fatal(err)
		}
		streamRows++
		if bytes.Contains(sealed, []byte("provider.example")) || bytes.Contains(sealed, []byte("private-token")) {
			t.Fatal("stored M3U stream ciphertext contains plaintext URL")
		}
	}
	rows.Close()
	if streamRows != 3 {
		t.Fatalf("expected encrypted streams for live and movie entries, got %d", streamRows)
	}
	var leakedCatalog int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM source_catalogs WHERE source_id=$1 AND (
		payload::text LIKE '%provider.example%' OR payload::text LIKE '%private-token%' OR payload::text LIKE '%matrix.mp4%')`, src.ID).Scan(&leakedCatalog); err != nil {
		t.Fatal(err)
	}
	if leakedCatalog != 0 {
		t.Fatal("source_catalogs stored private M3U data")
	}

	var movieID, seriesID string
	if err := pool.QueryRow(ctx, `SELECT id FROM source_catalog_entries WHERE source_id=$1 AND generation=1 AND kind='movie' LIMIT 1`, src.ID).Scan(&movieID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM source_catalog_entries WHERE source_id=$1 AND generation=1 AND kind='series' AND title='Mi Serie (2020)' LIMIT 1`, src.ID).Scan(&seriesID); err != nil {
		t.Fatal(err)
	}
	movieURL, err := api.private.dbCatalogStreamURL(ctx, src, "movie", movieID)
	if err != nil || !strings.Contains(movieURL, "provider.example/movie/matrix.mp4") {
		t.Fatalf("movie stream did not decrypt: %q %v", movieURL, err)
	}
	episodesData, err := api.private.m3uEpisodes(ctx, src, seriesID)
	if err != nil {
		t.Fatalf("M3U episodes did not load: %v", err)
	}
	episodes := episodesData.episodes[seriesID]
	if len(episodes) != 2 || episodes[0].Season != 1 || episodes[0].Episode != 1 || episodes[1].Episode != 2 || !strings.Contains(episodes[0].URL, "t1e1.mp4") {
		t.Fatalf("unexpected M3U episodes: %+v", episodes)
	}
	var episodeIndexRows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM source_catalogs WHERE source_id=$1 AND catalog_key LIKE 'episode-key:%' AND payload->>'seriesId'=$2`, src.ID, seriesID).Scan(&episodeIndexRows); err != nil {
		t.Fatal(err)
	}
	if episodeIndexRows != len(episodes) {
		t.Fatalf("episode destination index rows=%d want=%d", episodeIndexRows, len(episodes))
	}

	// M3U playback resolves the encrypted stream URL and keeps it out of the
	// public playback response.
	playbackReq := sessionRequest(http.MethodPost, "/api/v1/playbacks", userID, strings.NewReader(`{"sourceId":"`+src.ID+`","kind":"movie","itemId":"`+movieID+`"}`))
	playbackW := httptest.NewRecorder()
	api.createPlayback(playbackW, playbackReq)
	if playbackW.Code != http.StatusCreated {
		t.Fatalf("M3U DB playback failed: %d %s", playbackW.Code, playbackW.Body.String())
	}
	if strings.Contains(playbackW.Body.String(), "provider.example") || strings.Contains(playbackW.Body.String(), "private-token") {
		t.Fatalf("M3U playback response exposed private URL: %s", playbackW.Body.String())
	}
	api.private.mu.Lock()
	for _, p := range api.private.playbacks {
		if !strings.Contains(p.Assets[p.RootAsset], "provider.example/movie/matrix.mp4") {
			t.Fatalf("DB playback did not use decrypted M3U stream: %+v", p.Assets)
		}
		api.private.releasePlaybackLocked(p.ID)
	}
	api.private.mu.Unlock()
	episodeReq := sessionRequest(http.MethodPost, "/api/v1/playbacks", userID, strings.NewReader(`{"sourceId":"`+src.ID+`","kind":"episode","itemId":"`+episodes[0].ID+`","seriesId":"`+seriesID+`"}`))
	episodeW := httptest.NewRecorder()
	api.createPlayback(episodeW, episodeReq)
	if episodeW.Code != http.StatusCreated {
		t.Fatalf("M3U episode playback failed: %d %s", episodeW.Code, episodeW.Body.String())
	}
	api.private.mu.Lock()
	for _, p := range api.private.playbacks {
		if !strings.Contains(p.Assets[p.RootAsset], "provider.example/series/mi-serie/t1e1.mp4") {
			t.Fatalf("episode playback did not use M3U stream: %+v", p.Assets)
		}
		api.private.releasePlaybackLocked(p.ID)
	}
	api.private.mu.Unlock()

	// Saved M3U sources restore from the encrypted secret after a restart.
	restarted := New(Config{
		DB: pool, Origin: "http://127.0.0.1:8081",
		SessionSecret: []byte(strings.Repeat("s", 32)),
		IdentityKey:   []byte(strings.Repeat("k", 32)),
		EncryptionKey: []byte(strings.Repeat("e", 32)),
		AllowedHosts:  []string{"provider.example"}, DisableBackgroundWorkers: true,
	})
	registerTestAPIShutdown(t, restarted)
	loaded, err := restarted.private.loadSource(ctx, userID, sourceID, time.Now().Add(time.Hour))
	if err != nil || loaded == nil || !loaded.isM3U() || loaded.PlaylistURL != parsed.URL || loaded.Base != parsed.Base || loaded.Username != "" || loaded.Password != "" || loaded.AccountKey != accountKey || loaded.Fingerprint != fingerprint {
		t.Fatalf("M3U source did not restore correctly: %+v %v", loaded, err)
	}

	// A later playlist refresh publishes generation 2 and removes old data.
	playlist = "#EXTM3U\n#EXTINF:-1 group-title=\"Noticias\",Canal Nuevo\nhttps://provider.example/live/new.m3u8\n#EXTINF:-1 group-title=\"Películas\",Nueva Película (2021)\nhttps://provider.example/movie/nueva.mp4\n"
	if err := api.private.syncCatalog(ctx, src); err != nil {
		t.Fatalf("second M3U sync failed: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT status,active_generation,counts::text FROM source_catalog_state WHERE source_id=$1`, src.ID).Scan(&status, &generation, &countsJSON); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(countsJSON, &counts); err != nil {
		t.Fatal(err)
	}
	if status != "ready" || generation != 2 || counts["live"] != 1 || counts["movie"] != 1 || counts["series"] != 0 {
		t.Fatalf("unexpected refreshed M3U state: status=%s generation=%d counts=%v", status, generation, counts)
	}
	var oldGenerationRows int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM source_catalog_entries WHERE source_id=$1 AND generation=1) +
		(SELECT count(*) FROM source_catalog_episodes WHERE source_id=$1 AND generation=1)`, src.ID).Scan(&oldGenerationRows); err != nil {
		t.Fatal(err)
	}
	if oldGenerationRows != 0 {
		t.Fatalf("old M3U generation was not cleaned up: %d rows", oldGenerationRows)
	}
}
