package api

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"testing"
)

func TestUnifiedCatalogGroupingAndFilters(t *testing.T) {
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
	schema := pgx.Identifier{"unified_" + token}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = "unified_" + token
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `CREATE TABLE source_catalog_state(source_id text,active_generation bigint);
 CREATE TABLE source_catalog_entries(source_id text,generation bigint,kind text,id text,title text,title_search text,category_id text,language text,extension text,content_key text,image_ciphertext bytea,release_year integer,tmdb_id bigint,imdb_id text);
 CREATE TABLE tmdb_item_resolutions(user_id text,source_id text,kind text,item_id text,fingerprint text,status text,external_ids_checked boolean,expires_at timestamptz,imdb_id text,canonical_year integer,canonical_id bigint);
 CREATE TABLE tmdb_metadata_cache(kind text,canonical_id bigint,language text,payload jsonb,fetched_at timestamptz,expires_at timestamptz);
 INSERT INTO source_catalog_state VALUES ('one',1),('other',1);
 INSERT INTO source_catalog_entries VALUES
 ('one',1,'movie','1','Film HD','film hd','a','es','mkv','key1',NULL,2020,NULL,NULL),
 ('one',1,'movie','2','Different title','different title','a','en','mp4','key2',NULL,2020,NULL,NULL),
 ('one',1,'movie','3','Film pending','film pending','a','es','mkv','key3',NULL,2020,NULL,NULL),
 ('one',1,'movie','4','Film stale','film stale','a','es','mkv','key4',NULL,2020,NULL,NULL),
 ('other',1,'movie','5','Film private','film private','a','es','mkv','key5',NULL,2020,NULL,NULL);
 INSERT INTO tmdb_metadata_cache VALUES ('movie',7,'es-ES','{"title":"Película","originalTitle":"Film","posterUrl":"https://image.tmdb.org/t/p/w500/fixture.jpg","rating":7.8,"genres":[{"id":28,"name":"Acción"}]}',now(),now()+interval '1 day');`)
	if err != nil {
		t.Fatal(err)
	}
	year := 2020
	for _, v := range []struct{ id, title, owner string }{{"1", "Film HD", "owner"}, {"2", "Different title", "owner"}, {"4", "Old title", "owner"}, {"5", "Film private", "someone"}} {
		_, err = pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions VALUES($1,$2,'movie',$3,$4,'resolved',true,now()+interval '1 day','tt1234567',2020,7)`, v.owner, map[bool]string{true: "other", false: "one"}[v.id == "5"], v.id, metadataFingerprint(v.title, &year, nil, nil))
		if err != nil {
			t.Fatal(err)
		}
	}
	migration, err := os.ReadFile("../../migrations/010_vod_metadata_queue.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions VALUES('owner','one','movie','6','x','resolved',true,now()+interval '1 day','tt9999999',2020,8)`); err != nil {
		t.Fatal(err)
	}
	var queued int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM tmdb_catalog_metadata_queue WHERE canonical_id=8`).Scan(&queued); err != nil || queued != 1 {
		t.Fatalf("metadata queue: %d, %v", queued, err)
	}
	a := &API{cfg: Config{DB: pool}}
	check := func(search, lang string, genre int, other bool, want int) []CatalogItem {
		t.Helper()
		items, total, e := a.queryUnifiedCatalog(ctx, "owner", "one", "movie", "", lang, search, genre, other, 0, 1, 40)
		if e != nil {
			t.Fatal(e)
		}
		if total != want || len(items) != want {
			t.Fatalf("search %q lang %q genre %d other %t: got %d/%d want %d", search, lang, genre, other, len(items), total, want)
		}
		return items
	}
	check("", "", 0, false, 3) // one verified group and two independent entries
	check("", "es", 0, false, 3)
	check("", "", 28, false, 1)
	check("", "", 0, true, 2)
	posters := check("película", "", 0, false, 1)
	a.applyCachedPosters(ctx, "owner", "one", "movie", posters)
	if posters[0].ImageURL != "https://image.tmdb.org/t/p/w500/fixture.jpg" {
		t.Fatalf("verified poster was not used")
	}
	if posters[0].Rating == nil || *posters[0].Rating != 7.8 || len(posters[0].Genres) != 1 || posters[0].Genres[0] != "Acción" {
		t.Fatalf("verified rating/genres were not used: %+v", posters[0])
	}
	stale := check("Film stale", "", 0, false, 1)
	a.applyCachedPosters(ctx, "owner", "one", "movie", stale)
	if stale[0].ImageURL != "" {
		t.Fatal("stale resolution supplied a poster")
	}
	check("Film pending", "", 0, false, 1)
	unknown, more, err := a.queryUnidentifiedPage(ctx, "owner", "one", "movie", "", "", 0, 1, 1)
	if err != nil || len(unknown) != 1 || !more {
		t.Fatalf("unidentified pagination: %d %t %v", len(unknown), more, err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO source_catalog_entries VALUES
 ('one',1,'movie','8','Conflict 2000','conflict 2000','a','es','mkv','key8',NULL,2000,NULL,'tt1111111'),
 ('one',1,'movie','9','Conflict 2010','conflict 2010','a','es','mkv','key9',NULL,2010,NULL,'tt1111111')`); err != nil {
		t.Fatal(err)
	}
	check("conflict", "", 0, false, 2)
	_, err = pool.Exec(ctx, `CREATE TABLE source_catalog_categories(source_id text,generation bigint,kind text,id text,name text);
 CREATE TABLE source_catalog_languages(source_id text,generation bigint,kind text,id text,name text,PRIMARY KEY(source_id,generation,kind,id));
 INSERT INTO source_catalog_categories VALUES('one',1,'movie','lat','LAT Movies'),('one',1,'movie','spa','SPAIN [ES]');
 INSERT INTO source_catalog_entries VALUES
 ('one',1,'movie','10','Película LAT','película lat','lat','und','mkv','key10',NULL,NULL,NULL,NULL),
 ('one',1,'movie','11','Película [ES]','película [es]','spa','es','mkv','key11',NULL,NULL,NULL,NULL);`)
	if err != nil {
		t.Fatal(err)
	}
	regionalMigration, err := os.ReadFile("../../migrations/012_spanish_variants.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, string(regionalMigration)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ id, want string }{{"10", "es-419"}, {"11", "es-es"}} {
		var got string
		if err = pool.QueryRow(ctx, `SELECT language FROM source_catalog_entries WHERE source_id='one' AND id=$1`, tc.id).Scan(&got); err != nil || got != tc.want {
			t.Fatalf("regional backfill: got %q want %q (%v)", got, tc.want, err)
		}
	}
	check("", "es-419", 0, false, 1)
	check("", "es-es", 0, false, 1)
	if _, err = pool.Exec(ctx, `INSERT INTO source_catalog_categories VALUES('one',1,'movie','a','Cine de acción')`); err != nil {
		t.Fatal(err)
	}
	a.applyCachedPosters(ctx, "owner", "one", "movie", posters)
	if posters[0].CategoryName != "Cine de acción" {
		t.Fatalf("category name not applied: %q", posters[0].CategoryName)
	}
}

func TestCachedPosterURLValidation(t *testing.T) {
	for _, tc := range []struct {
		url   string
		valid bool
	}{
		{"https://image.tmdb.org/t/p/w500/poster.jpg", true},
		{"https://image.tmdb.org/t/p/w780/still.jpg", true},
		{"https://image.tmdb.org/t/p/w1280/backdrop.jpg", true},
		{"https://image.tmdb.org/t/p/original/backdrop.jpg", true},
		{"https://image.tmdb.org/t/p/w500/../secret", false},
		{"https://image.tmdb.org/t/p/w999/poster.jpg", false},
		{"https://image.tmdb.org.evil.example/t/p/w500/poster.jpg", false},
		{"http://image.tmdb.org/t/p/w500/poster.jpg", false},
		{"https://image.tmdb.org/t/p/w500/poster.jpg?x=1", false},
	} {
		if safeCachedPosterURL(tc.url) != tc.valid {
			t.Errorf("poster URL validation: %q", tc.url)
		}
	}
}
