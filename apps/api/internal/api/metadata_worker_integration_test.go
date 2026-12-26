package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOnDemandMetadataUsesSingleRequestAndSharedDecision(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-on-demand-metadata"
	seedProgressTestCatalog(t, f, sourceID)
	title := "Matrix (1999)"
	year := 1999
	tmdb := int64(603)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES
		($1,1,'movie','1',$2,'matrix','cat','es-es','mp4',$3,1999,603),
		($1,1,'movie','2','Shared Film','shared film','cat','es-es','mp4',$4,2020,NULL)`,
		sourceID, title, strings.Repeat("e", 64), strings.Repeat("f", 64)); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	client := &http.Client{Transport: metadataRoundTripper(func(req *http.Request) (*http.Response, error) {
		requests.Add(1)
		appendTo := req.URL.Query().Get("append_to_response")
		if req.URL.Path != "/3/movie/603" || !strings.Contains(appendTo, "credits") || !strings.Contains(appendTo, "external_ids") {
			t.Errorf("unexpected TMDB detail request: %s", req.URL)
			return &http.Response{StatusCode: http.StatusInternalServerError, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		}
		body := `{"id":603,"title":"Matrix","original_title":"Matrix","release_date":"1999-03-30","overview":"Sinopsis","genres":[{"id":28,"name":"Acción"}],"credits":{"cast":[]},"external_ids":{"imdb_id":"tt0133093"}}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	service := newMetadataService(Config{DB: f.pool, TMDBToken: "fixture", HTTPClient: client})
	f.api.metadata = service
	v := metadataIdentity{userID: f.userID, sourceID: sourceID, kind: "movie", itemID: "1", title: title, year: &year, tmdbID: &tmdb, fingerprint: metadataFingerprint(title, &year, &tmdb, nil)}
	response := service.loadMetadata(ctx, v)
	if response.Status != "ready" || response.Metadata == nil || response.Metadata.Overview != "Sinopsis" {
		t.Fatalf("on-demand metadata response: %+v", response)
	}
	if requests.Load() != 1 {
		t.Fatalf("on-demand detail used %d TMDB requests, want 1", requests.Load())
	}
	var externalChecked bool
	var imdb string
	if err := f.pool.QueryRow(ctx, `SELECT external_ids_checked,COALESCE(imdb_id,'') FROM tmdb_item_resolutions WHERE user_id=$1 AND source_id=$2 AND kind='movie' AND item_id='1'`, f.userID, sourceID).Scan(&externalChecked, &imdb); err != nil || !externalChecked || imdb != "tt0133093" {
		t.Fatalf("on-demand resolution external=%v imdb=%q err=%v", externalChecked, imdb, err)
	}

	sharedYear := 2020
	sharedKey := metadataNormalizationKeyFor("Shared Film", &sharedYear, false)
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_metadata_cache(kind,canonical_id,language,payload,fetched_at,expires_at)
		VALUES('movie',700,'es-ES',$1::jsonb,now(),now()+interval '7 days')`,
		`{"id":700,"kind":"movie","title":"Shared Film","originalTitle":"Shared Film","overview":"Compartida","releaseDate":"2020-01-01","year":2020}`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO automatic_identity_cache(kind,search_key,status,canonical_id,imdb_id,canonical_year,expires_at)
		VALUES('movie',$1,'resolved',700,'tt0000700',2020,now()+interval '1 day')`, sharedKey); err != nil {
		t.Fatal(err)
	}
	sharedIdentity := metadataIdentity{userID: f.userID, sourceID: sourceID, kind: "movie", itemID: "2", title: "Shared Film", year: &sharedYear, fingerprint: metadataFingerprint("Shared Film", &sharedYear, nil, nil)}
	sharedResponse := service.loadMetadata(ctx, sharedIdentity)
	if sharedResponse.Status != "ready" || sharedResponse.Metadata == nil || sharedResponse.Metadata.Overview != "Compartida" {
		t.Fatalf("shared decision response: %+v", sharedResponse)
	}
	if requests.Load() != 1 {
		t.Fatalf("shared decision spent extra TMDB requests: %d", requests.Load())
	}
	if err := f.pool.QueryRow(ctx, `SELECT external_ids_checked,COALESCE(imdb_id,'') FROM tmdb_item_resolutions WHERE user_id=$1 AND source_id=$2 AND kind='movie' AND item_id='2'`, f.userID, sourceID).Scan(&externalChecked, &imdb); err != nil || !externalChecked || imdb != "tt0000700" {
		t.Fatalf("shared resolution external=%v imdb=%q err=%v", externalChecked, imdb, err)
	}
}

func TestAutomaticMetadataWorkerRefreshesAndBacksOff(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	var goodCalls, badCalls atomic.Int32
	client := &http.Client{Transport: metadataRoundTripper(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/3/movie/700":
			goodCalls.Add(1)
			body := `{"id":700,"title":"Ficha","original_title":"Ficha","release_date":"2020-01-01","overview":"Sinopsis","genres":[{"id":28,"name":"Acción"}],"credits":{"cast":[]},"external_ids":{"imdb_id":"tt0000700"}}`
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
		case "/3/movie/701":
			badCalls.Add(1)
			return &http.Response{StatusCode: 500, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		default:
			t.Fatalf("unexpected TMDB request: %s", req.URL)
			return nil, nil
		}
	})}
	f.api.cfg.TMDBToken = "fixture"
	f.api.metadata = newMetadataService(Config{DB: f.pool, TMDBToken: "fixture", HTTPClient: client})
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_catalog_metadata_queue(kind,canonical_id,next_attempt_at)
		VALUES('movie',700,now()),('movie',701,now())`); err != nil {
		t.Fatal(err)
	}
	workCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.api.runAutomaticMetadataWorker(workCtx)
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var goodOK, badOK bool
		err := f.pool.QueryRow(ctx, `SELECT
			EXISTS(SELECT 1 FROM tmdb_catalog_metadata_queue WHERE kind='movie' AND canonical_id=700 AND failures=0 AND lease_until IS NULL AND next_attempt_at>now()+interval '6 days')
			AND EXISTS(SELECT 1 FROM tmdb_metadata_cache WHERE kind='movie' AND canonical_id=700 AND language='es-ES' AND payload->>'overview'='Sinopsis')
			AND EXISTS(SELECT 1 FROM tmdb_canonical_identities WHERE kind='movie' AND canonical_id=700 AND imdb_id='tt0000700' AND external_ids_checked_at IS NOT NULL),
			EXISTS(SELECT 1 FROM tmdb_catalog_metadata_queue WHERE kind='movie' AND canonical_id=701 AND failures=1 AND lease_until IS NULL AND next_attempt_at>now()+interval '30 seconds')`).Scan(&goodOK, &badOK)
		if err != nil {
			t.Fatal(err)
		}
		if goodOK && badOK {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("metadata worker did not settle: good=%v bad=%v", goodOK, badOK)
		}
		time.Sleep(25 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("metadata worker did not stop")
	}
	if goodCalls.Load() != 1 || badCalls.Load() != 1 {
		t.Fatalf("TMDB calls good=%d bad=%d, want 1 each", goodCalls.Load(), badCalls.Load())
	}
}
