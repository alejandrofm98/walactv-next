package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const m3uFixture = `#EXTM3U
#EXTINF:-1 tvg-id="news.es" tvg-logo="https://provider.example/logo.png" group-title="Noticias",Canal 24 Horas
https://provider.example/live/24.m3u8
#EXTINF:-1 tvg-id="sports.es" group-title="Deportes",Canal Deportes
#EXTGRP:Deportes
https://provider.example/live/sports.ts
#EXTINF:-1 group-title="Películas | Acción",Matrix (1999)
https://provider.example/movie/matrix.mp4
#EXTINF:-1 group-title="Series",Mi Serie S01E01 (2020)
https://provider.example/series/mi-serie/t1e1.mp4
#EXTINF:-1 group-title="Series",Mi Serie S01E02 (2020)
https://provider.example/series/mi-serie/t1e2.mkv
#EXTINF:-1 group-title="Series",Otra Serie 2x03
https://provider.example/series/otra/2x3.mp4
#EXTINF:-1 group-title="Directo",Canal Inválido
http://private-user:private-password@provider.example/live/bad.m3u8
`

func m3uResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"audio/x-mpegurl"}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestParseM3UPlaylistAndClassification(t *testing.T) {
	var entries []m3uEntry
	err := parseM3UPlaylist(context.Background(), strings.NewReader(m3uFixture), maxCatalogItems, func(entry m3uEntry) error {
		entries = append(entries, entry)
		return nil
	})
	if err != nil {
		t.Fatalf("fixture parse failed: %v", err)
	}
	if len(entries) != 7 {
		t.Fatalf("unexpected entry count: %d", len(entries))
	}
	if entries[0].Title != "Canal 24 Horas" || entries[0].Group != "Noticias" || entries[0].TvgID != "news.es" || entries[0].Logo == "" {
		t.Fatalf("unexpected first entry: %+v", entries[0])
	}
	if entries[1].Group != "Deportes" {
		t.Fatalf("EXTGRP did not override group: %+v", entries[1])
	}
	cases := []struct {
		title, kind, ext, series string
		season, episode          int
	}{
		{"Canal 24 Horas", "live", "m3u8", "", 0, 0},
		{"Canal Deportes", "live", "ts", "", 0, 0},
		{"Matrix (1999)", "movie", "mp4", "", 0, 0},
		{"Mi Serie S01E01 (2020)", "series", "mp4", "Mi Serie (2020)", 1, 1},
		{"Mi Serie S01E02 (2020)", "series", "mkv", "Mi Serie (2020)", 1, 2},
		{"Otra Serie 2x03", "series", "mp4", "Otra Serie", 2, 3},
	}
	for i, want := range cases {
		got, ok := classifyM3UEntry(entries[i])
		if !ok {
			t.Fatalf("entry %d was not classified: %+v", i, entries[i])
		}
		if got.Kind != want.kind || got.Extension != want.ext || got.SeriesTitle != want.series || got.Season != want.season || got.Episode != want.episode || got.Title != want.title {
			t.Errorf("classification %d = %+v, want %+v", i, got, want)
		}
	}
	movie, _ := classifyM3UEntry(entries[2])
	if movie.Year == nil || *movie.Year != 1999 {
		t.Fatalf("movie year was not extracted: %+v", movie)
	}
}

func TestParseM3UStructuredIdentityAttributes(t *testing.T) {
	playlist := `#EXTM3U
#EXTINF:-1 tvg-id="tt0133093" tmdb_id="603" group-title="Películas",Matrix (1999)
https://provider.example/movie/matrix.mp4
#EXTINF:-1 tvg-id="channel-id" tmdb="1405" group-title="Series",Mi Serie S01E01 (2020)
https://provider.example/series/mi-serie/t1e1.mp4
`
	var entries []m3uEntry
	if err := parseM3UPlaylist(context.Background(), strings.NewReader(playlist), 10, func(entry m3uEntry) error {
		entries = append(entries, entry)
		return nil
	}); err != nil {
		t.Fatalf("parse structured M3U fixture: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries=%d", len(entries))
	}
	movieTMDB, movieIMDb := m3uStructuredIDs(entries[0])
	if movieTMDB == nil || *movieTMDB != 603 || movieIMDb == nil || *movieIMDb != "tt0133093" {
		t.Fatalf("movie IDs = %v %v", movieTMDB, movieIMDb)
	}
	seriesTMDB, seriesIMDb := m3uStructuredIDs(entries[1])
	if seriesTMDB == nil || *seriesTMDB != 1405 || seriesIMDb != nil {
		t.Fatalf("series IDs = %v %v", seriesTMDB, seriesIMDb)
	}
}

func TestParseM3URejectsMissingHeaderAndOversizedInput(t *testing.T) {
	if err := parseM3UPlaylist(context.Background(), strings.NewReader("#EXTINF:-1,Channel\nhttps://provider.example/x.m3u8\n"), 100, func(m3uEntry) error { return nil }); !errors.Is(err, errCatalogMalformed) {
		t.Fatalf("missing header was not rejected: %v", err)
	}
	if err := parseM3UPlaylist(context.Background(), strings.NewReader(m3uFixture), 2, func(m3uEntry) error { return nil }); !errors.Is(err, errTooLarge) {
		t.Fatalf("entry limit was not enforced: %v", err)
	}
	longLine := "#EXTM3U\n#EXTINF:-1," + strings.Repeat("x", m3uMaxLineBytes+10) + "\nhttps://provider.example/x.m3u8\n"
	if err := parseM3UPlaylist(context.Background(), strings.NewReader(longLine), 100, func(m3uEntry) error { return nil }); !errors.Is(err, errCatalogMalformed) {
		t.Fatalf("oversized line was not rejected: %v", err)
	}
}

func TestParseM3USourceURLAndExtraPorts(t *testing.T) {
	parsed, err := parseM3USourceURL("HTTPS://Provider.Example:443/list/path.m3u8?token=private-token#frag", nil)
	if err == nil {
		t.Fatal("fragment-bearing M3U URL was accepted")
	}
	parsed, err = parseM3USourceURL("HTTPS://Provider.Example:443/list/path.m3u8?token=private-token", nil)
	if err != nil || parsed.URL != "https://provider.example/list/path.m3u8?token=private-token" || parsed.Base != "https://provider.example" || parsed.Host != "provider.example" {
		t.Fatalf("unexpected normalized M3U URL: %+v %v", parsed, err)
	}
	if _, err := parseM3USourceURL("http://provider.example:9000/list.m3u8", nil); err == nil {
		t.Fatal("custom M3U port was accepted without configuration")
	}
	if _, err := parseM3USourceURL("http://provider.example:9000/list.m3u8", []string{"9000"}); err != nil {
		t.Fatalf("configured M3U port was rejected: %v", err)
	}
	for _, raw := range []string{"file:///etc/passwd", "https://user:pass@provider.example/list.m3u8", "http://provider.example:443/list.m3u8", "https://provider.example:80/list.m3u8"} {
		if _, err := parseM3USourceURL(raw, nil); err == nil {
			t.Errorf("unsafe M3U URL accepted: %q", raw)
		}
	}
	if _, err := parseM3USourceURL("https://provider.example/", nil); err != nil {
		t.Errorf("valid root M3U URL rejected: %v", err)
	}
}

func TestCreateM3USourceValidatesPlaylistAndHidesURL(t *testing.T) {
	requests := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.URL.Host != "provider.example" || r.URL.Path != "/list.m3u8" {
			t.Fatalf("unexpected playlist request target")
		}
		return m3uResponse(m3uFixture), nil
	})}
	a := New(Config{Origin: "https://app.example", SessionSecret: []byte(strings.Repeat("s", 32)), IdentityKey: []byte(strings.Repeat("k", 32)), EncryptionKey: []byte(strings.Repeat("e", 32)), AllowedHosts: []string{"provider.example"}, HTTPClient: client})
	r := sessionRequest(http.MethodPost, "/api/v1/sources", "member-a", strings.NewReader(`{"sourceType":"m3u","playlistUrl":"https://provider.example/list.m3u8?token=private-token"}`))
	w := httptest.NewRecorder()
	a.createSource(w, r)
	if w.Code != http.StatusCreated || requests != 1 {
		t.Fatalf("M3U source creation failed: status=%d requests=%d body=%s", w.Code, requests, w.Body.String())
	}
	for _, private := range []string{"provider.example", "private-token", "list.m3u8"} {
		if strings.Contains(w.Body.String(), private) {
			t.Fatalf("M3U source response exposed private playlist data %q", private)
		}
	}
	if !strings.Contains(w.Body.String(), `"label":"Lista M3U"`) {
		t.Fatalf("M3U source label was not returned: %s", w.Body.String())
	}
	var sourceID string
	a.private.mu.Lock()
	for id, src := range a.private.sources {
		sourceID = id
		if !src.isM3U() || src.PlaylistURL == "" || src.Username != "" || src.Password != "" {
			t.Fatalf("M3U source was not stored correctly: %+v", src)
		}
	}
	a.private.mu.Unlock()
	if sourceID == "" {
		t.Fatal("M3U source was not registered")
	}

	badClient := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return m3uResponse("#NOT A PLAYLIST\nhttps://provider.example/x.m3u8\n"), nil
	})}
	bad := New(Config{Origin: "https://app.example", SessionSecret: []byte(strings.Repeat("s", 32)), IdentityKey: []byte(strings.Repeat("k", 32)), EncryptionKey: []byte(strings.Repeat("e", 32)), HTTPClient: badClient})
	badReq := sessionRequest(http.MethodPost, "/api/v1/sources", "member-a", strings.NewReader(`{"sourceType":"m3u","playlistUrl":"https://provider.example/list.m3u8?token=private-token"}`))
	badW := httptest.NewRecorder()
	bad.createSource(badW, badReq)
	if badW.Code != http.StatusBadGateway || strings.Contains(badW.Body.String(), "private-token") || strings.Contains(badW.Body.String(), "provider.example") {
		t.Fatalf("invalid M3U source response was not sanitized: %d %s", badW.Code, badW.Body.String())
	}
}

func TestM3UMaxConnectionsCreateAndUpdate(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "provider.example" {
			t.Fatalf("unexpected playlist request host")
		}
		return m3uResponse(m3uFixture), nil
	})}
	a := New(Config{Origin: "https://app.example", SessionSecret: []byte(strings.Repeat("s", 32)), IdentityKey: []byte(strings.Repeat("k", 32)), EncryptionKey: []byte(strings.Repeat("e", 32)), AllowedHosts: []string{"provider.example"}, HTTPClient: client, DisableBackgroundWorkers: true})

	create := sessionRequest(http.MethodPost, "/api/v1/sources", "member-a", strings.NewReader(`{"sourceType":"m3u","playlistUrl":"https://provider.example/list.m3u8","maxConnections":4}`))
	created := httptest.NewRecorder()
	a.createSource(created, create)
	if created.Code != http.StatusCreated {
		t.Fatalf("M3U creation with maxConnections failed: %d %s", created.Code, created.Body.String())
	}
	var view SourceView
	if err := json.Unmarshal(created.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Kind != sourceKindM3U || view.MaxConnections != 4 {
		t.Fatalf("unexpected M3U source view: %+v", view)
	}
	a.private.mu.Lock()
	stored := a.private.sources[view.ID]
	storedMax := 0
	if stored != nil {
		storedMax = stored.MaxConnections
	}
	a.private.mu.Unlock()
	if storedMax != 4 {
		t.Fatalf("M3U maxConnections was not stored: %d", storedMax)
	}

	invalidCreate := sessionRequest(http.MethodPost, "/api/v1/sources", "member-a", strings.NewReader(`{"sourceType":"m3u","playlistUrl":"https://provider.example/list.m3u8","maxConnections":65}`))
	invalidCreated := httptest.NewRecorder()
	a.createSource(invalidCreated, invalidCreate)
	if invalidCreated.Code != http.StatusBadRequest {
		t.Fatalf("out-of-range M3U maxConnections was accepted: %d %s", invalidCreated.Code, invalidCreated.Body.String())
	}

	update := sessionRequest(http.MethodPut, "/api/v1/sources/"+view.ID+"/max-connections", "member-a", strings.NewReader(`{"maxConnections":2}`))
	update.SetPathValue("id", view.ID)
	updated := httptest.NewRecorder()
	a.updateSourceMaxConnections(updated, update)
	if updated.Code != http.StatusOK {
		t.Fatalf("M3U maxConnections update failed: %d %s", updated.Code, updated.Body.String())
	}
	if err := json.Unmarshal(updated.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.MaxConnections != 2 {
		t.Fatalf("update did not return new maxConnections: %+v", view)
	}
	a.private.mu.Lock()
	storedMax = a.private.sources[view.ID].MaxConnections
	a.private.mu.Unlock()
	if storedMax != 2 {
		t.Fatalf("update was not applied in memory: %d", storedMax)
	}

	invalidUpdate := sessionRequest(http.MethodPut, "/api/v1/sources/"+view.ID+"/max-connections", "member-a", strings.NewReader(`{"maxConnections":0}`))
	invalidUpdate.SetPathValue("id", view.ID)
	invalidUpdated := httptest.NewRecorder()
	a.updateSourceMaxConnections(invalidUpdated, invalidUpdate)
	if invalidUpdated.Code != http.StatusBadRequest {
		t.Fatalf("invalid maxConnections update was accepted: %d %s", invalidUpdated.Code, invalidUpdated.Body.String())
	}

	foreign := sessionRequest(http.MethodPut, "/api/v1/sources/"+view.ID+"/max-connections", "member-b", strings.NewReader(`{"maxConnections":3}`))
	foreign.SetPathValue("id", view.ID)
	foreignUpdated := httptest.NewRecorder()
	a.updateSourceMaxConnections(foreignUpdated, foreign)
	if foreignUpdated.Code != http.StatusNotFound {
		t.Fatalf("foreign M3U maxConnections update was not hidden: %d %s", foreignUpdated.Code, foreignUpdated.Body.String())
	}
}

func TestXtreamMaxConnectionsRemainProviderControlled(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(http.StatusOK, `{"user_info":{"auth":1,"status":"Active","max_connections":"2"}}`), nil
	})}
	a := testAPI(client)
	create := sessionRequest(http.MethodPost, "/api/v1/sources", "member-a", strings.NewReader(`{"sourceType":"xtream","serverUrl":"https://provider.example","username":"alice","password":"secret"}`))
	created := httptest.NewRecorder()
	a.createSource(created, create)
	if created.Code != http.StatusCreated {
		t.Fatalf("Xtream source creation failed: %d %s", created.Code, created.Body.String())
	}
	var view SourceView
	if err := json.Unmarshal(created.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Kind != sourceKindXtream || view.MaxConnections != 2 {
		t.Fatalf("unexpected Xtream source view: %+v", view)
	}
	update := sessionRequest(http.MethodPut, "/api/v1/sources/"+view.ID+"/max-connections", "member-a", strings.NewReader(`{"maxConnections":4}`))
	update.SetPathValue("id", view.ID)
	updated := httptest.NewRecorder()
	a.updateSourceMaxConnections(updated, update)
	if updated.Code != http.StatusBadRequest {
		t.Fatalf("Xtream maxConnections override was accepted: %d %s", updated.Code, updated.Body.String())
	}
	override := sessionRequest(http.MethodPost, "/api/v1/sources", "member-a", strings.NewReader(`{"sourceType":"xtream","serverUrl":"https://provider.example","username":"alice","password":"secret","maxConnections":4}`))
	overrideW := httptest.NewRecorder()
	a.createSource(overrideW, override)
	if overrideW.Code != http.StatusBadRequest {
		t.Fatalf("Xtream create maxConnections override was accepted: %d %s", overrideW.Code, overrideW.Body.String())
	}
}

func TestParseM3UDataMemoryAndPlaybackRoot(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "provider.example" {
			t.Fatalf("unexpected request host: %s", r.URL.Host)
		}
		return m3uResponse(m3uFixture), nil
	})}
	a := New(Config{Origin: "https://app.example", SessionSecret: []byte(strings.Repeat("s", 32)), IdentityKey: []byte(strings.Repeat("k", 32)), EncryptionKey: []byte(strings.Repeat("e", 32)), AllowedHosts: []string{"provider.example"}, HTTPClient: client})
	parsed, err := parseM3USourceURL("https://provider.example/list.m3u8", nil)
	if err != nil {
		t.Fatal(err)
	}
	accountKey, fingerprint := a.private.sourceIdentity(sourceKindM3U, parsed.Base, "", parsed.URL)
	src := &source{ID: "source-m3u", UserID: "member-a", Label: "Lista M3U", Kind: sourceKindM3U, AccountKey: accountKey, Fingerprint: fingerprint, PlaylistURL: parsed.URL, Base: parsed.Base, ExpiresAt: time.Now().Add(time.Hour), MaxConnections: 1}
	data, err := a.private.parseM3UData(context.Background(), src)
	if err != nil {
		t.Fatalf("memory M3U parse failed: %v", err)
	}
	if len(data.categories["live"]) != 2 || len(data.categories["movie"]) != 1 || len(data.categories["series"]) != 1 {
		t.Fatalf("unexpected M3U categories: %+v", data.categories)
	}
	seriesCount := 0
	for catID, items := range data.items {
		if strings.HasPrefix(catID, "series:") {
			seriesCount = len(items)
		}
	}
	if seriesCount != 2 {
		t.Fatalf("expected two parsed series, got %d", seriesCount)
	}
	var movieItem CatalogItem
	for catID, items := range data.items {
		if strings.HasPrefix(catID, "movie:") && len(items) == 1 {
			movieItem = items[0]
		}
	}
	if movieItem.ID == "" || movieItem.URL == "" || movieItem.Kind != "movie" {
		t.Fatalf("movie item or private URL missing in memory: %+v", movieItem)
	}
	a.private.mu.Lock()
	a.private.sources[src.ID] = src
	a.private.authorized[src.ID] = map[string]CatalogItem{}
	for _, items := range data.items {
		for _, item := range items {
			a.private.authorized[src.ID][item.ContentKey] = item
		}
	}
	a.private.mu.Unlock()
	r := sessionRequest(http.MethodPost, "/api/v1/playbacks", "member-a", strings.NewReader(`{"sourceId":"`+src.ID+`","kind":"movie","itemId":"`+movieItem.ID+`"}`))
	w := httptest.NewRecorder()
	a.createPlayback(w, r)
	if w.Code != http.StatusCreated {
		t.Fatalf("M3U playback failed: %d %s", w.Code, w.Body.String())
	}
	for _, private := range []string{"provider.example", "matrix.mp4"} {
		if strings.Contains(w.Body.String(), private) {
			t.Fatalf("M3U playback response exposed upstream data %q", private)
		}
	}
	a.private.mu.Lock()
	for _, p := range a.private.playbacks {
		if !strings.Contains(p.Assets[p.RootAsset], "provider.example/movie/matrix.mp4") {
			t.Fatalf("playback did not use the M3U entry URL: %+v", p.Assets)
		}
	}
	a.private.mu.Unlock()
}

func TestEncryptedM3UStreamRoundTripAndAAD(t *testing.T) {
	key := []byte(strings.Repeat("e", 32))
	sealed, err := encryptCatalogStream(key, "owner", "source", "movie", "42", "https://provider.example/video.mp4?token=secret")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sealed), "provider.example") || strings.Contains(string(sealed), "secret") {
		t.Fatal("encrypted stream URL contains plaintext")
	}
	opened, err := decryptCatalogStream(key, "owner", "source", "movie", "42", sealed)
	if err != nil || !strings.Contains(opened, "provider.example") {
		t.Fatalf("stream URL did not round trip: %q %v", opened, err)
	}
	if _, err := decryptCatalogStream(key, "other-owner", "source", "movie", "42", sealed); err == nil {
		t.Fatal("stream ciphertext was not bound to its owner")
	}
	if _, err := decryptCatalogStream(key, "owner", "source", "movie", "43", sealed); err == nil {
		t.Fatal("stream ciphertext was not bound to its item")
	}
}
