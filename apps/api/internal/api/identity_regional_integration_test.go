package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestEnrichIdentityItemAcceptsRegionalSuffixAndCachesNormalizationKey(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-dexter-identity"
	seedProgressTestCatalog(t, f, sourceID)
	title := "ES - Dexter (2006) (US)"
	year := 2006
	tmdb := int64(1405)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,1,'series','32849',$2,'es dexter 2006 us','cat','es-es','',$3,2006,1405)`, sourceID, title, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,tmdb_id,state,lease_token,lease_expires_at,next_attempt_at)
		VALUES($1,'series','32849',1,$2,2006,1405,'running','lease-dexter',now()+interval '5 minutes',now())`, sourceID, title); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	client := &http.Client{Transport: metadataRoundTripper(func(req *http.Request) (*http.Response, error) {
		requests.Add(1)
		if req.URL.Host != "api.themoviedb.org" || req.URL.Path != "/3/tv/1405" {
			t.Fatalf("unexpected TMDB request: %s", req.URL)
		}
		body := `{"id":1405,"name":"Dexter","original_name":"Dexter","first_air_date":"2006-10-01","external_ids":{"imdb_id":"tt0773262"}}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	f.api.metadata = newMetadataService(Config{DB: f.pool, TMDBToken: "fixture-token", HTTPClient: client})
	x := identityCatalogRow{id: "32849", title: title, year: &year, tmdb: &tmdb}
	x.searchTitle, x.searchYear, x.yearConflict = prepareIdentitySearch(title, &year)
	result := f.api.enrichIdentityItem(ctx, f.userID, sourceID, "series", x, 1, "lease-dexter", nil)
	if result.err != nil || result.status != "resolved" || result.canonicalID == nil || *result.canonicalID != 1405 || result.imdbID == nil || *result.imdbID != "tt0773262" {
		t.Fatalf("unexpected enrichment result: %+v", result)
	}
	desiredKey := identityNormalizationKey(x)
	var status, searchKey string
	var external bool
	if err := f.pool.QueryRow(ctx, `SELECT status,search_key,external_ids_checked FROM tmdb_item_resolutions WHERE user_id=$1 AND source_id=$2 AND kind='series' AND item_id='32849'`, f.userID, sourceID).Scan(&status, &searchKey, &external); err != nil {
		t.Fatal(err)
	}
	if status != "resolved" || !external || searchKey != desiredKey {
		t.Fatalf("unexpected saved resolution: status=%s external=%v searchKey=%q want=%q", status, external, searchKey, desiredKey)
	}
	again := f.api.enrichIdentityItem(ctx, f.userID, sourceID, "series", x, 1, "lease-dexter", nil)
	if again.err != nil || again.status != "resolved" || requests.Load() != 1 {
		t.Fatalf("cached resolution was not reused: result=%+v requests=%d", again, requests.Load())
	}
}

func TestEnrichIdentityItemReusesCanonicalIdentityAcrossVariants(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-canonical-identity"
	seedProgressTestCatalog(t, f, sourceID)
	firstTitle := "Matrix (1999)"
	secondTitle := "EN - Matrix (1999) 1080p"
	year := 1999
	tmdb := int64(603)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES
		($1,1,'movie','1',$2,'matrix','cat','es-es','mp4',$3,1999,603),
		($1,1,'movie','2',$4,'en matrix 1999 1080p','cat','es-es','mkv',$5,1999,603)`,
		sourceID, firstTitle, strings.Repeat("c", 64), secondTitle, strings.Repeat("d", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,tmdb_id,state,lease_token,lease_expires_at,next_attempt_at)
		VALUES
		($1,'movie','1',1,$2,1999,603,'running','lease-first',now()+interval '5 minutes',now()),
		($1,'movie','2',1,$3,1999,603,'running','lease-second',now()+interval '5 minutes',now())`,
		sourceID, firstTitle, secondTitle); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	client := &http.Client{Transport: metadataRoundTripper(func(req *http.Request) (*http.Response, error) {
		requests.Add(1)
		if req.URL.Host != "api.themoviedb.org" || req.URL.Path != "/3/movie/603" {
			t.Fatalf("unexpected TMDB request: %s", req.URL)
		}
		body := `{"id":603,"title":"Matrix","original_title":"Matrix","release_date":"1999-03-30","overview":"Sinopsis","genres":[{"id":28,"name":"Acción"}],"credits":{"cast":[]},"external_ids":{"imdb_id":"tt0133093"}}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	f.api.metadata = newMetadataService(Config{DB: f.pool, TMDBToken: "fixture-token", HTTPClient: client})
	makeRow := func(id, title string) identityCatalogRow {
		x := identityCatalogRow{id: id, title: title, year: &year, tmdb: &tmdb}
		x.searchTitle, x.searchYear, x.yearConflict = prepareIdentitySearch(title, &year)
		return x
	}
	first := f.api.enrichIdentityItem(ctx, f.userID, sourceID, "movie", makeRow("1", firstTitle), 1, "lease-first", nil)
	if first.err != nil || first.status != "resolved" || first.imdbID == nil || *first.imdbID != "tt0133093" {
		t.Fatalf("first variant enrichment failed: %+v", first)
	}
	second := f.api.enrichIdentityItem(ctx, f.userID, sourceID, "movie", makeRow("2", secondTitle), 1, "lease-second", nil)
	if second.err != nil || second.status != "resolved" || second.canonicalID == nil || *second.canonicalID != 603 || second.imdbID == nil || *second.imdbID != "tt0133093" {
		t.Fatalf("second variant did not reuse canonical identity: %+v", second)
	}
	if requests.Load() != 1 {
		t.Fatalf("canonical reuse made %d TMDB requests, want 1", requests.Load())
	}
	var imdb string
	if err := f.pool.QueryRow(ctx, `SELECT imdb_id FROM tmdb_item_resolutions WHERE user_id=$1 AND source_id=$2 AND kind='movie' AND item_id='2'`, f.userID, sourceID).Scan(&imdb); err != nil || imdb != "tt0133093" {
		t.Fatalf("second resolution IMDb=%q err=%v", imdb, err)
	}
}

func TestEnrichIdentityItemPersistsDeterministicIdentityMismatchWithoutRetryLoop(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-mismatch-identity"
	seedProgressTestCatalog(t, f, sourceID)
	title := "ES - Wrong Film (2020) (US)"
	year := 2020
	tmdb := int64(999)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,1,'movie','999',$2,'es wrong film 2020 us','cat','es-es','',$3,2020,999)`, sourceID, title, strings.Repeat("b", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,tmdb_id,state,lease_token,lease_expires_at,next_attempt_at)
		VALUES($1,'movie','999',1,$2,2020,999,'running','lease-mismatch',now()+interval '5 minutes',now())`, sourceID, title); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	client := &http.Client{Transport: metadataRoundTripper(func(req *http.Request) (*http.Response, error) {
		requests.Add(1)
		if req.URL.Path != "/3/movie/999" {
			t.Fatalf("unexpected TMDB request: %s", req.URL)
		}
		body := `{"id":999,"title":"Different Film","original_title":"Different Film","release_date":"2020-01-01","external_ids":{"imdb_id":"tt1234567"}}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	f.api.metadata = newMetadataService(Config{DB: f.pool, TMDBToken: "fixture-token", HTTPClient: client})
	x := identityCatalogRow{id: "999", title: title, year: &year, tmdb: &tmdb}
	x.searchTitle, x.searchYear, x.yearConflict = prepareIdentitySearch(title, &year)
	result := f.api.enrichIdentityItem(ctx, f.userID, sourceID, "movie", x, 1, "lease-mismatch", nil)
	if result.err != nil || result.status != "unresolved" || result.unresolved != 1 {
		t.Fatalf("deterministic mismatch was not saved as unresolved: %+v", result)
	}
	desiredKey := identityNormalizationKey(x)
	var status, searchKey string
	if err := f.pool.QueryRow(ctx, `SELECT status,search_key FROM tmdb_item_resolutions WHERE user_id=$1 AND source_id=$2 AND kind='movie' AND item_id='999'`, f.userID, sourceID).Scan(&status, &searchKey); err != nil {
		t.Fatal(err)
	}
	if status != "unresolved" || searchKey != desiredKey {
		t.Fatalf("unexpected negative resolution: status=%s searchKey=%q want=%q", status, searchKey, desiredKey)
	}
	again := f.api.enrichIdentityItem(ctx, f.userID, sourceID, "movie", x, 1, "lease-mismatch", nil)
	if again.err != nil || again.status != "unresolved" || requests.Load() != 1 {
		t.Fatalf("deterministic negative decision retried: result=%+v requests=%d", again, requests.Load())
	}
}
