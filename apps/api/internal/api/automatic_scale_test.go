package api

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAutomaticQueueScale(t *testing.T) {
	dsn := os.Getenv("WALACTV_QUEUE_TEST_DSN")
	if dsn == "" || os.Getenv("WALACTV_QUEUE_SCALE") != "1" {
		t.Skip("requires an isolated large PostgreSQL fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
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
	name := "scale_test_" + suffix
	schema := pgx.Identifier{name}.Sanitize()
	if _, err = conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	if _, err = conn.Exec(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(ctx, `CREATE TABLE sources(id text PRIMARY KEY,user_id text NOT NULL);
CREATE TABLE source_catalog_state(source_id text PRIMARY KEY REFERENCES sources(id) ON DELETE CASCADE,active_generation bigint NOT NULL);
CREATE TABLE source_catalog_entries(source_id text REFERENCES sources(id) ON DELETE CASCADE,generation bigint,kind text,id text,title text,release_year integer,tmdb_id bigint,imdb_id text,PRIMARY KEY(source_id,generation,kind,id));
CREATE TABLE tmdb_episode_resolutions(source_id text,series_item_id text);`)
	if err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../migrations/008_automatic_provider_queue.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	fairness, err := os.ReadFile("../../migrations/009_automatic_identity_fairness.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(ctx, string(fairness)); err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(ctx, `INSERT INTO sources VALUES('scale','owner');
INSERT INTO source_catalog_state VALUES('scale',1);
INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,release_year)
SELECT 'scale',1,CASE WHEN n<=210000 THEN 'movie' ELSE 'series' END,n::text,'Fixture '||n,2020 FROM generate_series(1,255000) AS n`)
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = publishAutomaticIdentityQueue(ctx, tx, "scale", 1); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("initial queue for 255000 entries: %s", time.Since(started))
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = name
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	a := &API{cfg: Config{DB: pool}}
	started = time.Now()
	claim, err := a.claimAutomaticIdentity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("claim with 255000 queued entries: %s", time.Since(started))
	started = time.Now()
	seriesClaim, err := a.claimAutomaticIdentityPreferred(ctx, "series")
	if err != nil || seriesClaim.kind != "series" {
		t.Fatalf("series claim was starved: %v", err)
	}
	t.Logf("series claim with 210000 movies pending: %s", time.Since(started))
	if _, err = conn.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,release_year,tmdb_id,imdb_id) SELECT source_id,2,kind,id,title,release_year,tmdb_id,imdb_id FROM source_catalog_entries WHERE source_id='scale' AND generation=1`); err != nil {
		t.Fatal(err)
	}
	started = time.Now()
	tx, err = conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = publishAutomaticIdentityQueue(ctx, tx, "scale", 2); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `UPDATE source_catalog_state SET active_generation=2 WHERE source_id='scale'; DELETE FROM source_catalog_entries WHERE source_id='scale' AND generation=1`); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("publish second generation and remove previous: %s", time.Since(started))
	var state, token string
	var generation int64
	if err = conn.QueryRow(ctx, `SELECT state,lease_token,generation FROM source_automatic_identity_queue WHERE source_id='scale' AND kind=$1 AND item_id=$2`, claim.kind, claim.item.id).Scan(&state, &token, &generation); err != nil || state != "running" || token != claim.token || generation != 2 {
		t.Fatalf("unchanged work was lost: %s %d %v", state, generation, err)
	}
	started = time.Now()
	if _, err = conn.Exec(ctx, `DELETE FROM sources WHERE id='scale'`); err != nil {
		t.Fatal(err)
	}
	t.Logf("delete source and synthetic catalog: %s", time.Since(started))
}
