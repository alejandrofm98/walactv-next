package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func floatPtr(v float64) *float64 { return &v }

func registerFixtureSource(f *traktPreferencesFixture, sourceID string) {
	f.api.private.mu.Lock()
	f.api.private.sources[sourceID] = &source{ID: sourceID, UserID: f.userID, Label: "Fixture source", AccountKey: "fixture-account", Fingerprint: "fixture-fingerprint", MaxConnections: 1, ExpiresAt: time.Now().Add(time.Hour), Saved: true}
	f.api.private.mu.Unlock()
}

func TestIntroDBFetchParsesMillisecondsAndSeconds(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "api.introdb.app" || r.URL.Path != "/segments" {
			t.Fatalf("unexpected IntroDB request: %s %s", r.Method, r.URL)
		}
		query := r.URL.Query()
		if query.Get("imdb_id") != "tt0903747" || query.Get("season") != "1" || query.Get("episode") != "1" {
			t.Fatalf("unexpected IntroDB query: %v", query)
		}
		if r.Header.Get("Accept") != "application/json" {
			t.Fatalf("missing JSON accept header: %q", r.Header.Get("Accept"))
		}
		body := `{"imdb_id":"tt0903747","media_type":"tv","is_movie":false,"season":1,"episode":1,
			"intro":{"start_sec":1.5,"end_sec":58.25,"start_ms":1500,"end_ms":58250},
			"recap":null,
			"outro":{"start_sec":3431,"end_sec":3500},
			"post_credits":null,"no_intro":false,"no_recap":true,"no_outro":false}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	service := newIntroDBService(Config{HTTPClient: client})
	segments, ttl, err := service.fetch(context.Background(), "tt0903747", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if segments.Status != "ready" || segments.Intro == nil || segments.Outro == nil || segments.Recap != nil {
		t.Fatalf("unexpected normalized segments: %+v", segments)
	}
	if segments.Intro.StartSeconds != 1.5 || segments.Intro.EndSeconds != 58.25 {
		t.Fatalf("unexpected intro segment: %+v", segments.Intro)
	}
	if segments.Outro.StartSeconds != 3431 || segments.Outro.EndSeconds != 3500 {
		t.Fatalf("unexpected outro segment: %+v", segments.Outro)
	}
	if ttl != introDBReadyTTL {
		t.Fatalf("ttl = %s, want %s", ttl, introDBReadyTTL)
	}
}

func TestIntroDBNormalizesMissingAndInvalidSegments(t *testing.T) {
	cases := []struct {
		name         string
		raw          introDBResponse
		wantStatus   string
		wantTTL      time.Duration
		wantSegments int
	}{
		{
			name:       "confirmed absent",
			raw:        introDBResponse{IMDbID: "tt0903747", MediaType: "tv", Season: 1, Episode: 1, NoIntro: true, NoOutro: true},
			wantStatus: "empty",
			wantTTL:    introDBReadyTTL,
		},
		{
			name:       "unknown episode",
			raw:        introDBResponse{IMDbID: "tt0903747", MediaType: "tv", Season: 1, Episode: 1},
			wantStatus: "empty",
			wantTTL:    introDBUnknownTTL,
		},
		{
			name: "invalid segments ignored individually",
			raw: introDBResponse{IMDbID: "tt0903747", MediaType: "tv", Season: 1, Episode: 1,
				Intro: &introDBSegment{StartSec: floatPtr(60), EndSec: floatPtr(30)},
				Outro: &introDBSegment{StartMs: floatPtr(3431000), EndMs: floatPtr(3500000)}},
			wantStatus:   "ready",
			wantTTL:      introDBReadyTTL,
			wantSegments: 1,
		},
		{
			name: "all invalid segments yield empty",
			raw: introDBResponse{IMDbID: "tt0903747", MediaType: "tv", Season: 1, Episode: 1,
				Intro: &introDBSegment{StartSec: floatPtr(-1), EndSec: floatPtr(30)},
				Outro: &introDBSegment{StartSec: floatPtr(30)}},
			wantStatus: "empty",
			wantTTL:    introDBUnknownTTL,
		},
		{
			name: "incomplete milliseconds fall back to seconds",
			raw: introDBResponse{IMDbID: "tt0903747", MediaType: "tv", Season: 1, Episode: 1,
				Intro: &introDBSegment{StartMs: floatPtr(1000), StartSec: floatPtr(2), EndSec: floatPtr(50)}},
			wantStatus:   "ready",
			wantTTL:      introDBReadyTTL,
			wantSegments: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			segments, ttl, err := normalizeIntroDBResponse(tc.raw, "tt0903747", 1, 1)
			if err != nil {
				t.Fatal(err)
			}
			if segments.Status != tc.wantStatus || ttl != tc.wantTTL {
				t.Fatalf("status/ttl = %s/%s, want %s/%s", segments.Status, ttl, tc.wantStatus, tc.wantTTL)
			}
			count := 0
			for _, seg := range []*PlaybackSegment{segments.Intro, segments.Recap, segments.Outro, segments.PostCredits} {
				if seg != nil {
					count++
				}
			}
			if count != tc.wantSegments {
				t.Fatalf("segment count = %d, want %d: %+v", count, tc.wantSegments, segments)
			}
		})
	}
}

func TestIntroDBRejectsMismatchedResponses(t *testing.T) {
	base := introDBResponse{IMDbID: "tt0903747", MediaType: "tv", Season: 1, Episode: 1}
	cases := []struct {
		name string
		edit func(*introDBResponse)
	}{
		{"imdb", func(v *introDBResponse) { v.IMDbID = "tt0000001" }},
		{"season", func(v *introDBResponse) { v.Season = 2 }},
		{"episode", func(v *introDBResponse) { v.Episode = 2 }},
		{"movie", func(v *introDBResponse) { v.IsMovie = true }},
		{"media type", func(v *introDBResponse) { v.MediaType = "movie" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := base
			tc.edit(&raw)
			if _, _, err := normalizeIntroDBResponse(raw, "tt0903747", 1, 1); err == nil {
				t.Fatal("mismatched response was accepted")
			}
		})
	}
}

func TestIntroDBRejectsOversizedBody(t *testing.T) {
	body := `{"imdb_id":"tt0903747","media_type":"tv","season":1,"episode":1}` + strings.Repeat(" ", introDBMaxBody)
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	service := newIntroDBService(Config{HTTPClient: client})
	if _, _, err := service.fetch(context.Background(), "tt0903747", 1, 1); err == nil {
		t.Fatal("oversized response was accepted")
	}
}

func TestIntroDBCooldownAvoidsRepeatedRequests(t *testing.T) {
	var calls atomic.Int32
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			return &http.Response{StatusCode: http.StatusInternalServerError, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":"fixture"}`))}, nil
		}
		body := `{"imdb_id":"tt0903747","media_type":"tv","season":1,"episode":1,"intro":{"start_ms":1500,"end_ms":58000}}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	service := newIntroDBService(Config{HTTPClient: client})
	service.now = func() time.Time { return now }
	if _, _, err := service.fetch(context.Background(), "tt0903747", 1, 1); err == nil {
		t.Fatal("500 response did not fail")
	}
	if _, _, err := service.fetch(context.Background(), "tt0903747", 1, 1); err == nil || !strings.Contains(err.Error(), "cooldown") {
		t.Fatalf("expected cooldown error, got %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("requests during cooldown = %d, want 1", calls.Load())
	}
	now = now.Add(introDBCooldown + time.Second)
	segments, _, err := service.fetch(context.Background(), "tt0903747", 1, 1)
	if err != nil || segments.Intro == nil || calls.Load() != 2 {
		t.Fatalf("request after cooldown failed: segments=%+v calls=%d err=%v", segments, calls.Load(), err)
	}
}

func TestIntroDBSingleflightSharesConcurrentRequest(t *testing.T) {
	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		close(started)
		<-release
		body := `{"imdb_id":"tt0903747","media_type":"tv","season":1,"episode":1,"intro":{"start_ms":1500,"end_ms":58000}}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	service := newIntroDBService(Config{HTTPClient: client})
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			segments, _, err := service.fetch(context.Background(), "tt0903747", 1, 1)
			if err == nil && segments.Intro == nil {
				err = context.Canceled
			}
			results <- err
		}()
	}
	<-started
	time.Sleep(30 * time.Millisecond)
	close(release)
	for i := 0; i < 2; i++ {
		if err := <-results; err != nil {
			t.Fatalf("concurrent fetch failed: %v", err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("concurrent requests = %d, want 1", calls.Load())
	}
}

func TestIntroDBDoesNotFollowRedirects(t *testing.T) {
	var calls atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.Host != "api.introdb.app" {
			t.Fatalf("followed redirect to %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"https://evil.example/steal"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	service := newIntroDBService(Config{HTTPClient: client})
	if _, _, err := service.fetch(context.Background(), "tt0903747", 1, 1); err == nil {
		t.Fatal("redirect response was accepted")
	}
	if calls.Load() != 1 {
		t.Fatalf("redirect was followed: %d requests", calls.Load())
	}
}

func TestEpisodeSegmentsEndpointValidatesCachesAndDegrades(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-segments-introdb"
	seedProgressTestCatalog(t, f, sourceID)
	registerFixtureSource(f, sourceID)
	seriesID, episodeID := "32849", "1375357"
	seriesTitle := "ES - Dexter (2006) (US)"
	year, tmdb := 2006, int64(1405)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,1,'series',$2,$3,'es dexter 2006 us','cat','es-es','',$4,2006,1405)`, sourceID, seriesID, seriesTitle, strings.Repeat("d", 64)); err != nil {
		t.Fatal(err)
	}
	fingerprint := metadataFingerprint(seriesTitle, &year, &tmdb, nil)
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,imdb_id,canonical_year,search_key,external_ids_checked)
		VALUES($1,$2,'series',$3,$4,'resolved',1405,now(),now()+interval '1 hour','tt0773262',2006,'',true)`, f.userID, sourceID, seriesID, fingerprint); err != nil {
		t.Fatal(err)
	}
	episodes := catalogData{expires: time.Now().Add(time.Hour), episodes: map[string][]Episode{
		seriesID: {{ID: episodeID, Title: "Piloto", Season: 1, Episode: 1, ContainerExtension: "mkv", ContentKey: strings.Repeat("e", 64)}},
	}}
	if err := f.api.private.saveCatalog(ctx, &source{ID: sourceID, UserID: f.userID, AccountKey: "fixture-account"}, episodesStoreKey(seriesID), episodes); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.Host != "api.introdb.app" || r.URL.Query().Get("imdb_id") != "tt0773262" || r.URL.Query().Get("season") != "1" || r.URL.Query().Get("episode") != "1" {
			t.Fatalf("unexpected IntroDB request: %s", r.URL)
		}
		body := `{"imdb_id":"tt0773262","media_type":"tv","season":1,"episode":1,"intro":{"start_ms":5000,"end_ms":58000},"outro":{"start_ms":2600000,"end_ms":2700000}}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	f.api.segments = newIntroDBService(Config{HTTPClient: client})
	request := func(userID, series, episode string) *httptest.ResponseRecorder {
		r := sessionRequest(http.MethodGet, "/api/v1/sources/"+sourceID+"/series/"+series+"/episodes/"+episode+"/segments", userID, nil)
		r.SetPathValue("id", sourceID)
		r.SetPathValue("seriesId", series)
		r.SetPathValue("episodeId", episode)
		w := httptest.NewRecorder()
		f.api.getEpisodeSegments(w, r)
		return w
	}
	first := request(f.userID, seriesID, episodeID)
	if first.Code != http.StatusOK || first.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("segments response: %d cache=%q body=%s", first.Code, first.Header().Get("Cache-Control"), first.Body.String())
	}
	var body EpisodeSegments
	if err := json.Unmarshal(first.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ready" || body.Intro == nil || body.Intro.StartSeconds != 5 || body.Outro == nil || body.Outro.StartSeconds != 2600 {
		t.Fatalf("unexpected segments body: %+v", body)
	}
	second := request(f.userID, seriesID, episodeID)
	if second.Code != http.StatusOK || calls.Load() != 1 {
		t.Fatalf("cache was not reused: code=%d calls=%d", second.Code, calls.Load())
	}
	var payload string
	if err := f.pool.QueryRow(ctx, `SELECT payload::text FROM introdb_segment_cache WHERE imdb_id='tt0773262' AND season=1 AND episode=1`).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(payload, sourceID) || strings.Contains(payload, f.userID) || strings.Contains(payload, "fixture-account") {
		t.Fatalf("segment cache stored private data: %s", payload)
	}
	if foreign := request("another-user", seriesID, episodeID); foreign.Code != http.StatusNotFound {
		t.Fatalf("foreign source returned %d: %s", foreign.Code, foreign.Body.String())
	}
	if missing := request(f.userID, seriesID, "999999"); missing.Code != http.StatusNotFound {
		t.Fatalf("missing episode returned %d: %s", missing.Code, missing.Body.String())
	}
	if _, err := f.pool.Exec(ctx, `DELETE FROM tmdb_item_resolutions WHERE user_id=$1 AND source_id=$2 AND kind='series' AND item_id=$3`, f.userID, sourceID, seriesID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `DELETE FROM introdb_segment_cache WHERE imdb_id='tt0773262'`); err != nil {
		t.Fatal(err)
	}
	unidentified := request(f.userID, seriesID, episodeID)
	if unidentified.Code != http.StatusOK || !strings.Contains(unidentified.Body.String(), `"status":"unavailable"`) {
		t.Fatalf("unidentified series response: %d %s", unidentified.Code, unidentified.Body.String())
	}
	if calls.Load() != 1 {
		t.Fatalf("unidentified series called IntroDB: calls=%d", calls.Load())
	}
}

func TestEpisodeSegmentsEndpointReturnsUnavailableOnProviderFailure(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-segments-failure"
	seedProgressTestCatalog(t, f, sourceID)
	registerFixtureSource(f, sourceID)
	seriesID, episodeID := "32850", "1375358"
	seriesTitle := "ES - Otra Serie (2020)"
	year, tmdb := 2020, int64(1406)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,1,'series',$2,$3,'es otra serie 2020','cat','es-es','',$4,2020,1406)`, sourceID, seriesID, seriesTitle, strings.Repeat("f", 64)); err != nil {
		t.Fatal(err)
	}
	fingerprint := metadataFingerprint(seriesTitle, &year, &tmdb, nil)
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,imdb_id,canonical_year,search_key,external_ids_checked)
		VALUES($1,$2,'series',$3,$4,'resolved',1406,now(),now()+interval '1 hour','tt1234567',2020,'',true)`, f.userID, sourceID, seriesID, fingerprint); err != nil {
		t.Fatal(err)
	}
	episodes := catalogData{expires: time.Now().Add(time.Hour), episodes: map[string][]Episode{
		seriesID: {{ID: episodeID, Title: "Inicio", Season: 1, Episode: 2, ContainerExtension: "mp4", ContentKey: strings.Repeat("1", 64)}},
	}}
	if err := f.api.private.saveCatalog(ctx, &source{ID: sourceID, UserID: f.userID, AccountKey: "fixture-account"}, episodesStoreKey(seriesID), episodes); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return &http.Response{StatusCode: http.StatusBadGateway, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":"upstream-secret-body"}`))}, nil
	})}
	f.api.segments = newIntroDBService(Config{HTTPClient: client})
	r := sessionRequest(http.MethodGet, "/api/v1/sources/"+sourceID+"/series/"+seriesID+"/episodes/"+episodeID+"/segments", f.userID, nil)
	r.SetPathValue("id", sourceID)
	r.SetPathValue("seriesId", seriesID)
	r.SetPathValue("episodeId", episodeID)
	w := httptest.NewRecorder()
	f.api.getEpisodeSegments(w, r)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "upstream-secret-body") {
		t.Fatalf("provider failure leaked or returned wrong status: %d %s", w.Code, w.Body.String())
	}
	var body EpisodeSegments
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Status != "unavailable" {
		t.Fatalf("expected unavailable response, got %+v err=%v", body, err)
	}
	r2 := sessionRequest(http.MethodGet, "/api/v1/sources/"+sourceID+"/series/"+seriesID+"/episodes/"+episodeID+"/segments", f.userID, nil)
	r2.SetPathValue("id", sourceID)
	r2.SetPathValue("seriesId", seriesID)
	r2.SetPathValue("episodeId", episodeID)
	w2 := httptest.NewRecorder()
	f.api.getEpisodeSegments(w2, r2)
	if w2.Code != http.StatusOK || calls.Load() != 1 {
		t.Fatalf("cooldown did not prevent retry: code=%d calls=%d", w2.Code, calls.Load())
	}
	var count int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM introdb_segment_cache WHERE imdb_id='tt1234567'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("provider failure was cached: count=%d err=%v", count, err)
	}
}
