package api

import (
	"context"
	"net/http"
	"os"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPublishAutomaticIdentityQueue(t *testing.T) {
	dsn := os.Getenv("WALACTV_QUEUE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an isolated PostgreSQL fixture")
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
	schemaName := "queue_test_" + suffix
	schema := pgx.Identifier{schemaName}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	if _, err := conn.Exec(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `CREATE TABLE sources(id text PRIMARY KEY,user_id text NOT NULL);
CREATE TABLE source_catalog_state(source_id text PRIMARY KEY,active_generation bigint NOT NULL);
CREATE TABLE source_catalog_entries(source_id text,generation bigint,kind text,id text,title text,release_year integer,tmdb_id bigint,imdb_id text);
CREATE TABLE tmdb_item_resolutions(user_id text,source_id text,kind text,item_id text,fingerprint text,status text,canonical_id bigint,checked_at timestamptz,expires_at timestamptz,imdb_id text,canonical_year integer,search_key text,external_ids_checked boolean,PRIMARY KEY(user_id,source_id,kind,item_id));
CREATE TABLE tmdb_episode_resolutions(source_id text,series_item_id text);
CREATE TABLE tmdb_provider_cooldowns(scope text PRIMARY KEY,retry_after timestamptz);`); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../migrations/008_automatic_provider_queue.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO sources VALUES('fixture','owner');
INSERT INTO source_catalog_state VALUES('fixture',2);
INSERT INTO source_catalog_entries VALUES
 ('fixture',1,'movie','1','Film',2020,NULL,NULL),
 ('fixture',1,'series','2','Series',2021,NULL,NULL),
 ('fixture',1,'live','3','Channel',NULL,NULL,NULL),
 ('fixture',1,'movie','5','Removed',2021,NULL,NULL)`); err != nil {
		t.Fatal(err)
	}
	publish := func(generation int64) {
		t.Helper()
		tx, e := conn.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		if e = publishAutomaticIdentityQueue(ctx, tx, "fixture", generation); e != nil {
			t.Fatal(e)
		}
		if e = tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
	}
	publish(1)
	if _, err := conn.Exec(ctx, `UPDATE source_automatic_identity_queue SET state='running',lease_token='lease',lease_expires_at=now()+interval '1 hour' WHERE item_id='1';
UPDATE source_automatic_identity_queue SET state='running',lease_token='old',lease_expires_at=now()+interval '1 hour' WHERE item_id='2';
INSERT INTO source_catalog_entries VALUES
 ('fixture',2,'movie','1','Film',2020,NULL,NULL),
 ('fixture',2,'series','2','Series renamed',2021,NULL,NULL),
 ('fixture',2,'movie','4','New film',2022,NULL,NULL)`); err != nil {
		t.Fatal(err)
	}
	publish(2)
	rows, err := conn.Query(ctx, `SELECT item_id,state,COALESCE(lease_token,''),generation FROM source_automatic_identity_queue ORDER BY item_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type result struct {
		id, state, lease string
		generation       int64
	}
	var got []result
	for rows.Next() {
		var v result
		if err := rows.Scan(&v.id, &v.state, &v.lease, &v.generation); err != nil {
			t.Fatal(err)
		}
		got = append(got, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []result{{"1", "running", "lease", 2}, {"2", "pending", "", 2}, {"4", "pending", "", 2}}
	if len(got) != len(want) {
		t.Fatalf("got %d items, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unexpected queue item at %d: %#v", i, got[i])
		}
	}
	rows.Close()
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
	a := &API{cfg: Config{DB: pool}}
	claim, err := a.claimAutomaticIdentity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if claim.userID != "owner" || claim.sourceID != "fixture" || claim.token == "" {
		t.Fatal("invalid claim")
	}
	guard := a.automaticIdentityGuard(claim.userID, claim.sourceID, claim.kind, claim.item, claim.token)
	if err := guard(ctx); err != nil {
		t.Fatalf("valid lease rejected: %v", err)
	}
	id := int64(123)
	imdb := "tt1234567"
	identity := metadataIdentity{userID: claim.userID, sourceID: claim.sourceID, kind: claim.kind, itemID: claim.item.id, fingerprint: metadataFingerprint(claim.item.title, claim.item.year, claim.item.tmdb, claim.item.imdb)}
	if _, err := a.saveAutomaticIdentityResolution(ctx, identity, claim.item, "resolved", &id, &imdb, claim.item.year, nil, claim.token); err != nil {
		t.Fatalf("valid lease could not save: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE source_automatic_identity_queue SET lease_token='replacement' WHERE source_id=$1 AND kind=$2 AND item_id=$3`, claim.sourceID, claim.kind, claim.item.id); err != nil {
		t.Fatal(err)
	}
	if err := guard(ctx); err == nil {
		t.Fatal("stale lease accepted")
	}
	if _, err := a.saveAutomaticIdentityResolution(ctx, identity, claim.item, "resolved", &id, &imdb, claim.item.year, nil, claim.token); err == nil {
		t.Fatal("stale lease saved a resolution")
	}
	if _, err := pool.Exec(ctx, `UPDATE source_automatic_identity_queue SET state='complete',lease_token=NULL,lease_expires_at=NULL,next_attempt_at=now()+interval '1 year' WHERE state='pending';
UPDATE source_automatic_identity_queue SET lease_expires_at=now()-interval '1 minute' WHERE lease_token='replacement'`); err != nil {
		t.Fatal(err)
	}
	reclaimed, err := a.claimAutomaticIdentity(ctx)
	if err != nil || reclaimed.item.id != claim.item.id || reclaimed.token == claim.token {
		t.Fatalf("expired work was not reclaimed: %v", err)
	}
	if err = a.automaticIdentityGuard("another-user", reclaimed.sourceID, reclaimed.kind, reclaimed.item, reclaimed.token)(ctx); err == nil {
		t.Fatal("another user acquired source authority")
	}
	if _, err = pool.Exec(ctx, `UPDATE source_catalog_entries SET title='Different' WHERE source_id=$1 AND generation=2 AND kind=$2 AND id=$3`, reclaimed.sourceID, reclaimed.kind, reclaimed.item.id); err != nil {
		t.Fatal(err)
	}
	if err = a.automaticIdentityGuard(reclaimed.userID, reclaimed.sourceID, reclaimed.kind, reclaimed.item, reclaimed.token)(ctx); err == nil {
		t.Fatal("changed catalog item retained authority")
	}
	if _, err := pool.Exec(ctx, `UPDATE source_automatic_identity_queue SET state='complete',lease_token=NULL,lease_expires_at=NULL,next_attempt_at=now()+interval '1 year';
INSERT INTO source_catalog_entries VALUES ('fixture',2,'movie','6','Example',2020,123,NULL);
INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,tmdb_id) VALUES('fixture','movie','6',2,'Example',2020,123)`); err != nil {
		t.Fatal(err)
	}
	var sharedCalls atomic.Int64
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/3/search/movie" {
			sharedCalls.Add(1)
			return jsonResponse(http.StatusOK, `{"total_results":1,"results":[{"id":789,"title":"Shared","original_title":"Shared","release_date":"2020-01-01"}]}`), nil
		}
		if r.URL.Path == "/3/movie/789" {
			sharedCalls.Add(1)
			return jsonResponse(http.StatusOK, `{"id":789,"title":"Shared","original_title":"Shared","release_date":"2020-01-01","external_ids":{"imdb_id":"tt2222222"}}`), nil
		}
		if r.URL.Path == "/3/movie/456" {
			resp := jsonResponse(http.StatusTooManyRequests, `{}`)
			resp.Header.Set("Retry-After", "120")
			return resp, nil
		}
		if r.URL.Path != "/3/movie/123" {
			t.Fatalf("unexpected metadata route %s", r.URL.Path)
		}
		return jsonResponse(http.StatusOK, `{"id":123,"title":"Example","original_title":"Example","release_date":"2020-01-01","external_ids":{"imdb_id":"tt1234567"}}`), nil
	})}
	a.metadata = newMetadataService(Config{DB: pool, TMDBToken: "fixture", HTTPClient: client})
	claim, err = a.claimAutomaticIdentity(ctx)
	if err != nil || claim.item.id != "6" {
		t.Fatalf("could not claim fixture item: %v", err)
	}
	if err := a.processAutomaticIdentityClaim(ctx, claim); err != nil {
		t.Fatalf("automatic processing failed: %v", err)
	}
	var state, externalID string
	if err := pool.QueryRow(ctx, `SELECT q.state,r.imdb_id FROM source_automatic_identity_queue q JOIN tmdb_item_resolutions r ON r.source_id=q.source_id AND r.kind=q.kind AND r.item_id=q.item_id WHERE q.source_id='fixture' AND q.kind='movie' AND q.item_id='6'`).Scan(&state, &externalID); err != nil || state != "complete" || externalID != "tt1234567" {
		t.Fatalf("automatic result missing: state=%s err=%v", state, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sources VALUES('other','owner2');
INSERT INTO source_catalog_state VALUES('other',2);
INSERT INTO source_catalog_entries VALUES('fixture',2,'movie','8','Shared 1080p',2020,NULL,NULL),('other',2,'movie','9','Shared 720p',2020,NULL,NULL);
INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year) VALUES('fixture','movie','8',2,'Shared 1080p',2020),('other','movie','9',2,'Shared 720p',2020)`); err != nil {
		t.Fatal(err)
	}
	first, err := a.claimAutomaticIdentity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.claimAutomaticIdentity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	errorsCh := make(chan error, 2)
	go func() { errorsCh <- a.processAutomaticIdentityClaim(ctx, first) }()
	go func() { errorsCh <- a.processAutomaticIdentityClaim(ctx, second) }()
	for i := 0; i < 2; i++ {
		if err := <-errorsCh; err != nil {
			t.Fatalf("shared identity: %v", err)
		}
	}
	if sharedCalls.Load() != 2 {
		t.Fatalf("shared variants made %d TMDB calls, want two", sharedCalls.Load())
	}
	var sharedCount int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM tmdb_item_resolutions WHERE imdb_id='tt2222222' AND ((source_id='fixture' AND user_id='owner') OR (source_id='other' AND user_id='owner2'))`).Scan(&sharedCount); err != nil || sharedCount != 2 {
		t.Fatalf("shared results were not stored separately: %d %v", sharedCount, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO source_catalog_entries VALUES ('fixture',2,'movie','7','Other',2020,456,NULL);
INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,tmdb_id) VALUES('fixture','movie','7',2,'Other',2020,456)`); err != nil {
		t.Fatal(err)
	}
	claim, err = a.claimAutomaticIdentity(ctx)
	if err != nil || claim.item.id != "7" {
		t.Fatalf("could not claim rate-limit fixture: %v", err)
	}
	if err := a.processAutomaticIdentityClaim(ctx, claim); err == nil {
		t.Fatal("rate limit was not reported")
	}
	var pending, cooling bool
	if err := pool.QueryRow(ctx, `SELECT state='pending' AND lease_token IS NULL AND next_attempt_at>now(),EXISTS(SELECT 1 FROM tmdb_provider_cooldowns WHERE scope='global' AND retry_after>now()) FROM source_automatic_identity_queue WHERE source_id='fixture' AND item_id='7'`).Scan(&pending, &cooling); err != nil || !pending || !cooling {
		t.Fatalf("rate limit was not saved: %v", err)
	}
}
