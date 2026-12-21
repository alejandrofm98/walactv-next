package api

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestQueryLiveChannelNavigationOrdersWrapsAndNumbers(t *testing.T) {
	dsn := os.Getenv("WALACTV_QUEUE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated PostgreSQL fixture")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	token, err := randomToken(8)
	if err != nil {
		t.Fatal(err)
	}
	schema := pgx.Identifier{"live_" + token}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = "live_" + token
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `CREATE TABLE source_catalog_state(source_id text,active_generation bigint);
CREATE TABLE source_catalog_entries(source_id text,generation bigint,kind text,id text,title text,title_search text,category_id text,language text,extension text,content_key text,image_ciphertext bytea);
INSERT INTO source_catalog_state VALUES('one',1);
INSERT INTO source_catalog_entries VALUES
 ('one',1,'live','4','Zeta','zeta','a','es','m3u8','key4',NULL),
 ('one',1,'live','2','Canal 2','canal','a','es','m3u8','key2',NULL),
 ('one',1,'live','10','Canal 10','canal','a','es','m3u8','key10',NULL),
 ('one',1,'live','1','Alfa','alfa','a','es','m3u8','key1',NULL);`)
	if err != nil {
		t.Fatal(err)
	}
	a := &API{cfg: Config{DB: pool}}
	cases := []struct {
		id, previous, next string
		number, total      int
	}{
		{"1", "4", "10", 1, 4},
		{"10", "1", "2", 2, 4},
		{"2", "10", "4", 3, 4},
		{"4", "2", "1", 4, 4},
	}
	for _, tc := range cases {
		nav, err := a.queryLiveChannelNavigation(ctx, "one", 1, tc.id)
		if err != nil {
			t.Fatal(err)
		}
		if nav.Current.ID != tc.id || nav.Number != tc.number || nav.Total != tc.total {
			t.Fatalf("channel %s: current=%s number=%d total=%d", tc.id, nav.Current.ID, nav.Number, nav.Total)
		}
		if nav.Previous == nil || nav.Previous.ID != tc.previous || nav.Next == nil || nav.Next.ID != tc.next {
			t.Fatalf("channel %s: previous=%v next=%v", tc.id, nav.Previous, nav.Next)
		}
		if nav.Current.Kind != "live" || nav.Current.Title == "" {
			t.Fatalf("channel %s: incomplete current item %+v", tc.id, nav.Current)
		}
	}
	if _, err := a.queryLiveChannelNavigation(ctx, "one", 1, "999"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("missing channel error = %v", err)
	}
}
