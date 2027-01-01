package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type memoryOpenSubtitlesAccounts struct {
	mu      sync.Mutex
	entries map[string][]byte
}

func newMemoryOpenSubtitlesAccounts() *memoryOpenSubtitlesAccounts {
	return &memoryOpenSubtitlesAccounts{entries: map[string][]byte{}}
}

func (m *memoryOpenSubtitlesAccounts) Connected(_ context.Context, userID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.entries[userID]
	return ok, nil
}

func (m *memoryOpenSubtitlesAccounts) Save(_ context.Context, userID string, apiKeyCiphertext []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[userID] = append([]byte(nil), apiKeyCiphertext...)
	return nil
}

func (m *memoryOpenSubtitlesAccounts) Load(_ context.Context, userID string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.entries[userID]
	if !ok {
		return nil, false, nil
	}
	return append([]byte(nil), entry...), true, nil
}

func (m *memoryOpenSubtitlesAccounts) Delete(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.entries, userID)
	return nil
}

func subtitleTestPlayback(id, owner string) *playback {
	tmdb := int64(999)
	return &playback{
		ID: id, UserID: owner, SourceID: "source", Fingerprint: "account",
		Kind: "episode", Title: "Episodio", Format: "file", RootAsset: "root",
		Assets:    map[string]string{"root": "https://provider.example/movie.mkv"},
		ExpiresAt: time.Now().Add(time.Hour), Ctx: context.Background(), Done: make(chan struct{}),
		MediaIdentity: &traktMediaIdentity{Kind: "episode", Title: "Serie", IMDbID: "tt0123456", TMDBID: &tmdb, Season: 2, Episode: 3},
	}
}

func addSubtitleTestPlayback(a *API, p *playback) {
	a.private.mu.Lock()
	a.private.playbacks[p.ID] = p
	a.private.mu.Unlock()
}

func configureSubtitles(a *API, baseURL string) {
	a.cfg.OpenSubtitlesBaseURL = baseURL
	a.subtitles = newOpenSubtitlesService(a.cfg)
}

func seedOpenSubtitlesAccount(t *testing.T, a *API, store *memoryOpenSubtitlesAccounts, userID, apiKey string) {
	t.Helper()
	apiKeyCipher, err := encryptOpenSubtitlesCredential(a.cfg.EncryptionKey, userID, "apiKey", []byte(apiKey))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), userID, apiKeyCipher); err != nil {
		t.Fatal(err)
	}
}

func TestExternalSubtitleSearchAndDownloadUseSanitizedContract(t *testing.T) {
	var searchSeen, downloadSeen, fileSeen atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "open.subtitles.test" {
			t.Fatalf("unexpected host %s", r.URL.Host)
		}
		if r.URL.Path != "/files/abc.srt" && (r.Header.Get("Api-Key") != "test-key" || r.Header.Get("User-Agent") == "") {
			t.Fatalf("missing OpenSubtitles headers: %v", r.Header)
		}
		switch r.URL.Path {
		case "/api/v1/subtitles":
			searchSeen.Add(1)
			if r.Header.Get("Authorization") != "" {
				t.Fatalf("API-key-only search sent Authorization")
			}
			q := r.URL.Query()
			if q.Get("type") != "episode" || q.Get("parent_imdb_id") != "123456" || q.Get("season_number") != "2" || q.Get("episode_number") != "3" || q.Get("languages") != "en,es" {
				t.Fatalf("unexpected search query: %s", r.URL.RawQuery)
			}
			return jsonResponse(http.StatusOK, `{"data":[{"attributes":{"language":"spa","download_count":42,"hearing_impaired":false,"foreign_parts_only":false,"release":"Serie S02E03 [1080p]","files":[{"file_id":456,"file_name":"serie.s02e03.srt"}]}},{"attributes":{"language":"eng","release":"Other","files":[]}}]}`), nil
		case "/api/v1/download":
			downloadSeen.Add(1)
			if r.Method != http.MethodPost || r.Header.Get("Api-Key") != "test-key" || r.Header.Get("Authorization") != "" {
				t.Fatalf("unexpected download request: %s %v", r.Method, r.Header)
			}
			raw, _ := io.ReadAll(r.Body)
			if string(raw) != `{"file_id":456}` {
				t.Fatalf("unexpected download body %q", raw)
			}
			return jsonResponse(http.StatusOK, `{"link":"https://open.subtitles.test/files/abc.srt","file_name":"serie.s02e03.srt"}`), nil
		case "/files/abc.srt":
			fileSeen.Add(1)
			if r.Header.Get("Api-Key") != "" || r.Header.Get("Authorization") != "" {
				t.Fatalf("subtitle file request leaked API credentials")
			}
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/plain"}}, Body: io.NopCloser(strings.NewReader("1\r\n00:00:00,500 --> 00:00:02,000\r\n<i>Hola</i> &amp; adiós\r\n\r\n2\r\n00:00:03,000 --> 00:00:04,000\r\n{\\an8}Arriba\r\n")), Request: r}, nil
		default:
			t.Fatalf("unexpected OpenSubtitles path %s", r.URL.Path)
		}
		return nil, nil
	})}
	a := testAPI(client)
	accounts := newMemoryOpenSubtitlesAccounts()
	a.openSubtitlesAccounts = accounts
	configureSubtitles(a, "https://open.subtitles.test")
	seedOpenSubtitlesAccount(t, a, accounts, "owner", "test-key")
	p := subtitleTestPlayback("playback-ext", "owner")
	addSubtitleTestPlayback(a, p)

	search := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/search", "owner", strings.NewReader(`{"languages":["es","en"]}`))
	search.SetPathValue("id", p.ID)
	response := httptest.NewRecorder()
	a.searchExternalSubtitles(response, search)
	if response.Code != http.StatusOK {
		t.Fatalf("search returned %d: %s", response.Code, response.Body.String())
	}
	var searchBody externalSubtitleSearchResponse
	if err := json.Unmarshal(response.Body.Bytes(), &searchBody); err != nil {
		t.Fatal(err)
	}
	if searchBody.Status != "ready" || len(searchBody.Results) != 1 {
		t.Fatalf("unexpected search response: %#v", searchBody)
	}
	candidate := searchBody.Results[0]
	if candidate.Language != "es" || candidate.Label != "Serie S02E03 [1080p]" || len(candidate.ID) != 36 || candidate.DownloadCount != 42 {
		t.Fatalf("unexpected candidate: %#v", candidate)
	}
	if strings.Contains(response.Body.String(), "456") {
		t.Fatalf("search response leaked provider file id: %s", response.Body.String())
	}
	// The cached search is reused without a second upstream request.
	second := httptest.NewRecorder()
	replay := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/search", "owner", strings.NewReader(`{"languages":["en","es"]}`))
	replay.SetPathValue("id", p.ID)
	a.searchExternalSubtitles(second, replay)
	if second.Code != http.StatusOK || searchSeen.Load() != 1 {
		t.Fatalf("cached search was not reused: status=%d calls=%d", second.Code, searchSeen.Load())
	}

	download := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/download", "owner", strings.NewReader(`{"candidateId":"`+candidate.ID+`"}`))
	download.SetPathValue("id", p.ID)
	downloadResponse := httptest.NewRecorder()
	a.downloadExternalSubtitle(downloadResponse, download)
	if downloadResponse.Code != http.StatusOK {
		t.Fatalf("download returned %d: %s", downloadResponse.Code, downloadResponse.Body.String())
	}
	if downloadResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("download response is cacheable")
	}
	var downloaded externalSubtitleDownloadResponse
	if err := json.Unmarshal(downloadResponse.Body.Bytes(), &downloaded); err != nil {
		t.Fatal(err)
	}
	if downloaded.CueCount != 2 || downloaded.Language != "es" || !strings.HasPrefix(downloaded.VTT, "WEBVTT\n\n") {
		t.Fatalf("unexpected download result: %#v", downloaded)
	}
	if !strings.Contains(downloaded.VTT, "00:00:00.500 --> 00:00:02.000\nHola &amp; adiós") || !strings.Contains(downloaded.VTT, "Arriba") {
		t.Fatalf("subtitle text was not normalized safely: %q", downloaded.VTT)
	}
	if downloadSeen.Load() != 1 || fileSeen.Load() != 1 {
		t.Fatalf("unexpected upstream counts download=%d file=%d", downloadSeen.Load(), fileSeen.Load())
	}
}

func TestOpenSubtitlesAccountConnectionIsPerUserAndEncrypted(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/infos/formats" {
			if r.Header.Get("Api-Key") != "test-api-key" || r.Header.Get("Authorization") != "" {
				t.Fatalf("unexpected key verification headers: %v", r.Header)
			}
			return jsonResponse(http.StatusOK, `{"data":{}}`), nil
		}
		return nil, nil
	})}
	a := testAPI(client)
	accounts := newMemoryOpenSubtitlesAccounts()
	a.openSubtitlesAccounts = accounts
	configureSubtitles(a, "https://open.subtitles.test")

	connect := sessionRequest(http.MethodPost, "/api/v1/integrations/opensubtitles", "owner", strings.NewReader(`{"apiKey":"test-api-key"}`))
	connectResponse := httptest.NewRecorder()
	a.connectOpenSubtitles(connectResponse, connect)
	if connectResponse.Code != http.StatusOK || !strings.Contains(connectResponse.Body.String(), `"connected":true`) {
		t.Fatalf("connect returned %d: %s", connectResponse.Code, connectResponse.Body.String())
	}
	apiKeyCipher, ok, err := accounts.Load(context.Background(), "owner")
	if err != nil || !ok || len(apiKeyCipher) == 0 {
		t.Fatalf("API key was not stored: ok=%v err=%v", ok, err)
	}
	if bytes.Contains(apiKeyCipher, []byte("test-api-key")) {
		t.Fatal("stored API key was not encrypted")
	}
	statusResponse := httptest.NewRecorder()
	a.openSubtitlesStatus(statusResponse, sessionRequest(http.MethodGet, "/api/v1/integrations/opensubtitles", "owner", nil))
	if statusResponse.Code != http.StatusOK || !strings.Contains(statusResponse.Body.String(), `"state":"connected"`) || strings.Contains(statusResponse.Body.String(), "test-api-key") {
		t.Fatalf("unexpected status: %d %s", statusResponse.Code, statusResponse.Body.String())
	}
	otherStatus := httptest.NewRecorder()
	a.openSubtitlesStatus(otherStatus, sessionRequest(http.MethodGet, "/api/v1/integrations/opensubtitles", "other", nil))
	if otherStatus.Code != http.StatusOK || !strings.Contains(otherStatus.Body.String(), `"connected":false`) {
		t.Fatalf("another user shared the OpenSubtitles connection: %d %s", otherStatus.Code, otherStatus.Body.String())
	}

	disconnect := httptest.NewRecorder()
	a.disconnectOpenSubtitles(disconnect, sessionRequest(http.MethodDelete, "/api/v1/integrations/opensubtitles", "owner", nil))
	if disconnect.Code != http.StatusNoContent {
		t.Fatalf("disconnect returned %d", disconnect.Code)
	}
	afterDisconnect := httptest.NewRecorder()
	a.openSubtitlesStatus(afterDisconnect, sessionRequest(http.MethodGet, "/api/v1/integrations/opensubtitles", "owner", nil))
	if !strings.Contains(afterDisconnect.Body.String(), `"state":"disconnected"`) {
		t.Fatalf("unexpected post-disconnect status: %s", afterDisconnect.Body.String())
	}
}

func TestOpenSubtitlesInvalidAPIKeyDoesNotExpireWebSession(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/infos/formats" {
			return jsonResponse(http.StatusUnauthorized, `{"message":"invalid"}`), nil
		}
		return nil, nil
	})}
	a := testAPI(client)
	accounts := newMemoryOpenSubtitlesAccounts()
	a.openSubtitlesAccounts = accounts
	configureSubtitles(a, "https://open.subtitles.test")
	req := sessionRequest(http.MethodPost, "/api/v1/integrations/opensubtitles", "owner", strings.NewReader(`{"apiKey":"bad-api-key"}`))
	rec := httptest.NewRecorder()
	a.connectOpenSubtitles(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "OPENSUBTITLES_INVALID_CREDENTIALS") {
		t.Fatalf("unexpected invalid-key response: %d %s", rec.Code, rec.Body.String())
	}
	connected, _ := accounts.Connected(context.Background(), "owner")
	if connected {
		t.Fatal("invalid API key was stored")
	}
}

func TestExternalSubtitleEndpointsAuthorizeOwnershipAndMapLimits(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v1/subtitles":
			return jsonResponse(http.StatusOK, `{"data":[]}`), nil
		case "/api/v1/download":
			return jsonResponse(http.StatusNotAcceptable, `{"message":"quota"}`), nil
		}
		return nil, nil
	})}
	a := testAPI(client)
	accounts := newMemoryOpenSubtitlesAccounts()
	a.openSubtitlesAccounts = accounts
	configureSubtitles(a, "https://open.subtitles.test")
	seedOpenSubtitlesAccount(t, a, accounts, "owner", "test-api-key")
	p := subtitleTestPlayback("playback-owner", "owner")
	addSubtitleTestPlayback(a, p)

	foreign := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/search", "other", strings.NewReader(`{"languages":["es"]}`))
	foreign.SetPathValue("id", p.ID)
	foreignResponse := httptest.NewRecorder()
	a.searchExternalSubtitles(foreignResponse, foreign)
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign search returned %d", foreignResponse.Code)
	}

	badLang := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/search", "owner", strings.NewReader(`{"languages":["xx-invalid"]}`))
	badLang.SetPathValue("id", p.ID)
	badResponse := httptest.NewRecorder()
	a.searchExternalSubtitles(badResponse, badLang)
	if badResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid language returned %d", badResponse.Code)
	}

	empty := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/search", "owner", strings.NewReader(`{"languages":["es"]}`))
	empty.SetPathValue("id", p.ID)
	emptyResponse := httptest.NewRecorder()
	a.searchExternalSubtitles(emptyResponse, empty)
	if emptyResponse.Code != http.StatusOK || !strings.Contains(emptyResponse.Body.String(), `"status":"empty"`) {
		t.Fatalf("empty search returned %d: %s", emptyResponse.Code, emptyResponse.Body.String())
	}

	// A user without a connected API key receives an actionable conflict, not a session error.
	p2 := subtitleTestPlayback("playback-unconnected", "other")
	addSubtitleTestPlayback(a, p2)
	unconnected := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p2.ID+"/subtitles/search", "other", strings.NewReader(`{"languages":["es"]}`))
	unconnected.SetPathValue("id", p2.ID)
	unconnectedResponse := httptest.NewRecorder()
	a.searchExternalSubtitles(unconnectedResponse, unconnected)
	if unconnectedResponse.Code != http.StatusConflict || !strings.Contains(unconnectedResponse.Body.String(), "OPENSUBTITLES_NOT_CONNECTED") {
		t.Fatalf("unconnected search returned %d %s", unconnectedResponse.Code, unconnectedResponse.Body.String())
	}

	p.SubtitleCandidates = map[string]externalSubtitleCandidate{"opaque-candidate-1234567890": {FileID: 9, Label: "Sub", Language: "es"}}
	p.SubtitleCandidatesAt = time.Now()
	quota := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/download", "owner", strings.NewReader(`{"candidateId":"opaque-candidate-1234567890"}`))
	quota.SetPathValue("id", p.ID)
	quotaResponse := httptest.NewRecorder()
	a.downloadExternalSubtitle(quotaResponse, quota)
	if quotaResponse.Code != http.StatusTooManyRequests || !strings.Contains(quotaResponse.Body.String(), "SUBTITLES_QUOTA") {
		t.Fatalf("quota response = %d %s", quotaResponse.Code, quotaResponse.Body.String())
	}

	p.SubtitleCandidatesAt = time.Now().Add(-3 * time.Minute)
	expired := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/download", "owner", strings.NewReader(`{"candidateId":"opaque-candidate-1234567890"}`))
	expired.SetPathValue("id", p.ID)
	expiredResponse := httptest.NewRecorder()
	a.downloadExternalSubtitle(expiredResponse, expired)
	if expiredResponse.Code != http.StatusGone || !strings.Contains(expiredResponse.Body.String(), "SUBTITLE_CANDIDATE_EXPIRED") {
		t.Fatalf("expired response = %d %s", expiredResponse.Code, expiredResponse.Body.String())
	}
}

func TestExternalSubtitleAutoReusesEpisodeSubtitleAcrossPlaybacks(t *testing.T) {
	var downloads, searches atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v1/subtitles":
			searches.Add(1)
			if r.URL.Query().Get("languages") != "es" || r.URL.Query().Get("parent_imdb_id") != "123456" || r.URL.Query().Get("season_number") != "2" || r.URL.Query().Get("episode_number") != "3" {
				t.Fatalf("unexpected auto query: %s", r.URL.RawQuery)
			}
			return jsonResponse(http.StatusOK, `{"data":[{"attributes":{"language":"es","download_count":120,"release":"Serie S02E03 Full","files":[{"file_id":321,"file_name":"sub.srt"}]}}]}`), nil
		case "/api/v1/download":
			downloads.Add(1)
			return jsonResponse(http.StatusOK, `{"link":"https://open.subtitles.test/sub.srt","file_name":"sub.srt"}`), nil
		case "/sub.srt":
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("1\n00:00:01,000 --> 00:00:02,000\nHola\n")), Request: r}, nil
		}
		return nil, nil
	})}
	a := testAPI(client)
	accounts := newMemoryOpenSubtitlesAccounts()
	a.openSubtitlesAccounts = accounts
	configureSubtitles(a, "https://open.subtitles.test")
	seedOpenSubtitlesAccount(t, a, accounts, "owner", "test-api-key")
	p1 := subtitleTestPlayback("playback-version-1", "owner")
	p1.Assets = map[string]string{"root": "https://provider.example/movie-1.mkv"}
	p2 := subtitleTestPlayback("playback-version-2", "owner")
	p2.Assets = map[string]string{"root": "https://provider.example/movie-2.mkv"}
	addSubtitleTestPlayback(a, p1)
	addSubtitleTestPlayback(a, p2)

	auto := func(playbackID string) externalSubtitleAutoResponse {
		req := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+playbackID+"/subtitles/auto", "owner", strings.NewReader(`{}`))
		req.SetPathValue("id", playbackID)
		rec := httptest.NewRecorder()
		a.autoExternalSubtitle(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("auto returned %d: %s", rec.Code, rec.Body.String())
		}
		var body externalSubtitleAutoResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	first := auto(p1.ID)
	second := auto(p2.ID)
	if first.Status != "ready" || !strings.HasPrefix(first.VTT, "WEBVTT") || first.Language != "es" {
		t.Fatalf("unexpected auto response: %#v", first)
	}
	if second.Status != "ready" || second.VTT != first.VTT || second.ID != first.ID {
		t.Fatalf("cache did not reuse the same episode subtitle across versions: %#v %#v", first, second)
	}
	if searches.Load() != 1 || downloads.Load() != 1 {
		t.Fatalf("expected one search/download, got searches=%d downloads=%d", searches.Load(), downloads.Load())
	}
}

func TestExternalSubtitleAutoDetectsMultipleLanguagesAndKeepsAlternatives(t *testing.T) {
	var searches, downloads atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v1/subtitles":
			searches.Add(1)
			if r.URL.Query().Get("languages") != "en,es" || r.URL.Query().Get("per_page") != "100" {
				t.Fatalf("unexpected auto multi-language query: %s", r.URL.RawQuery)
			}
			return jsonResponse(http.StatusOK, `{"data":[
				{"attributes":{"language":"spa","download_count":30,"release":"Peli ES Full","files":[{"file_id":101,"file_name":"es-full.srt"}]}},
				{"attributes":{"language":"spa","download_count":10,"foreign_parts_only":true,"release":"Peli ES Forced","files":[{"file_id":102,"file_name":"es-forced.srt"}]}},
				{"attributes":{"language":"eng","download_count":500,"release":"Movie EN","files":[{"file_id":201,"file_name":"en.srt"}]}}
			]}`), nil
		case "/api/v1/download":
			downloads.Add(1)
			var body struct {
				FileID int64 `json:"file_id"`
			}
			raw, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatal(err)
			}
			fileName := fmt.Sprintf("file-%d.srt", body.FileID)
			return jsonResponse(http.StatusOK, fmt.Sprintf(`{"link":"https://open.subtitles.test/%s","file_name":"%s"}`, fileName, fileName)), nil
		case "/file-102.srt":
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("1\n00:00:01,000 --> 00:00:02,000\nForzado\n")), Request: r}, nil
		case "/file-201.srt":
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("1\n00:00:01,000 --> 00:00:02,000\nEnglish\n")), Request: r}, nil
		}
		return nil, nil
	})}
	a := testAPI(client)
	accounts := newMemoryOpenSubtitlesAccounts()
	a.openSubtitlesAccounts = accounts
	configureSubtitles(a, "https://open.subtitles.test")
	seedOpenSubtitlesAccount(t, a, accounts, "owner", "test-api-key")
	p := subtitleTestPlayback("playback-auto-multi", "owner")
	addSubtitleTestPlayback(a, p)
	req := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/auto", "owner", strings.NewReader(`{"languages":["es","en"]}`))
	req.SetPathValue("id", p.ID)
	rec := httptest.NewRecorder()
	a.autoExternalSubtitle(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("auto multi returned %d: %s", rec.Code, rec.Body.String())
	}
	var body externalSubtitleAutoResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ready" || body.Language != "es" || body.Label != "Peli ES Forced" || len(body.Results) != 3 {
		t.Fatalf("unexpected automatic multi-language result: %#v", body)
	}
	counts := map[string]int{}
	englishID := ""
	for _, candidate := range body.Results {
		counts[candidate.Language]++
		if candidate.Language == "en" && candidate.ID != "" {
			englishID = candidate.ID
		}
	}
	if counts["es"] != 2 || counts["en"] != 1 || englishID == "" {
		t.Fatalf("automatic detection did not expose all languages: %#v", body.Results)
	}
	if searches.Load() != 1 || downloads.Load() != 1 {
		t.Fatalf("unexpected upstream calls searches=%d downloads=%d", searches.Load(), downloads.Load())
	}
	// Alternatives discovered automatically must be downloadable without a new search.
	download := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/download", "owner", strings.NewReader(`{"candidateId":"`+englishID+`"}`))
	download.SetPathValue("id", p.ID)
	downloadRec := httptest.NewRecorder()
	a.downloadExternalSubtitle(downloadRec, download)
	if downloadRec.Code != http.StatusOK || !strings.Contains(downloadRec.Body.String(), "English") {
		t.Fatalf("automatic alternative download failed: %d %s", downloadRec.Code, downloadRec.Body.String())
	}
	if searches.Load() != 1 || downloads.Load() != 2 {
		t.Fatalf("downloading an automatic alternative searched again: searches=%d downloads=%d", searches.Load(), downloads.Load())
	}
}

func TestOpenSubtitlesCandidateSelectionPrefersRequestedVariant(t *testing.T) {
	candidates := []externalSubtitleCandidate{
		{Label: "Full popular", Language: "es", DownloadCount: 100, Forced: false},
		{Label: "Forced", Language: "es", DownloadCount: 5, Forced: true},
		{Label: "English", Language: "en", DownloadCount: 999, Forced: false},
	}
	if got := chooseOpenSubtitlesCandidate(candidates, "es", true); got == nil || got.Label != "Forced" {
		t.Fatalf("forced preference chose %#v", got)
	}
	if got := chooseOpenSubtitlesCandidate(candidates, "es", false); got == nil || got.Label != "Full popular" {
		t.Fatalf("non-forced preference chose %#v", got)
	}
	if got := chooseOpenSubtitlesCandidate(candidates, "fr", false); got != nil {
		t.Fatalf("language mismatch chose %#v", got)
	}
}

func TestOpenSubtitlesAPIKeyOnlyConnectionSearchesAndDownloadsAnonymously(t *testing.T) {
	var verifyCalls, searchCalls, downloadCalls atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/s01e01.srt" && r.Header.Get("Api-Key") != "only-key-123" {
			t.Fatalf("unexpected API key on %s: %q", r.URL.Path, r.Header.Get("Api-Key"))
		}
		if r.Header.Get("Authorization") != "" {
			t.Fatalf("unexpected Authorization on %s", r.URL.Path)
		}
		switch r.URL.Path {
		case "/api/v1/infos/formats":
			verifyCalls.Add(1)
			return jsonResponse(http.StatusOK, `{"data":{}}`), nil
		case "/api/v1/subtitles":
			searchCalls.Add(1)
			return jsonResponse(http.StatusOK, `{"data":[{"attributes":{"language":"es","download_count":10,"release":"S01E01","files":[{"file_id":99,"file_name":"s01e01.srt"}]}}]}`), nil
		case "/api/v1/download":
			downloadCalls.Add(1)
			return jsonResponse(http.StatusOK, `{"link":"https://open.subtitles.test/s01e01.srt","file_name":"s01e01.srt"}`), nil
		case "/s01e01.srt":
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("1\n00:00:01,000 --> 00:00:02,000\nHola\n")), Request: r}, nil
		}
		return nil, nil
	})}
	a := testAPI(client)
	accounts := newMemoryOpenSubtitlesAccounts()
	a.openSubtitlesAccounts = accounts
	configureSubtitles(a, "https://open.subtitles.test")
	connect := sessionRequest(http.MethodPost, "/api/v1/integrations/opensubtitles", "owner", strings.NewReader(`{"apiKey":"only-key-123"}`))
	connectResponse := httptest.NewRecorder()
	a.connectOpenSubtitles(connectResponse, connect)
	if connectResponse.Code != http.StatusOK || !strings.Contains(connectResponse.Body.String(), `"connected":true`) {
		t.Fatalf("api-key-only connect returned %d: %s", connectResponse.Code, connectResponse.Body.String())
	}
	apiKeyCipher, ok, err := accounts.Load(context.Background(), "owner")
	if err != nil || !ok || len(apiKeyCipher) == 0 || bytes.Contains(apiKeyCipher, []byte("only-key-123")) {
		t.Fatalf("unexpected stored key-only credentials: ok=%v len=%d err=%v", ok, len(apiKeyCipher), err)
	}
	if verifyCalls.Load() != 1 {
		t.Fatalf("API key was not verified")
	}
	p := subtitleTestPlayback("playback-key-only", "owner")
	addSubtitleTestPlayback(a, p)
	search := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/search", "owner", strings.NewReader(`{"languages":["es"]}`))
	search.SetPathValue("id", p.ID)
	searchResponse := httptest.NewRecorder()
	a.searchExternalSubtitles(searchResponse, search)
	if searchResponse.Code != http.StatusOK || searchCalls.Load() != 1 {
		t.Fatalf("key-only search returned %d %s", searchResponse.Code, searchResponse.Body.String())
	}
	var body externalSubtitleSearchResponse
	if err := json.Unmarshal(searchResponse.Body.Bytes(), &body); err != nil || len(body.Results) != 1 {
		t.Fatalf("unexpected key-only search body: %s (%v)", searchResponse.Body.String(), err)
	}
	download := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/download", "owner", strings.NewReader(`{"candidateId":"`+body.Results[0].ID+`"}`))
	download.SetPathValue("id", p.ID)
	downloadResponse := httptest.NewRecorder()
	a.downloadExternalSubtitle(downloadResponse, download)
	if downloadResponse.Code != http.StatusOK || downloadCalls.Load() != 1 {
		t.Fatalf("key-only download returned %d %s", downloadResponse.Code, downloadResponse.Body.String())
	}
}

func TestExternalSubtitleDisabledAndParserValidation(t *testing.T) {
	a := testAPI(nil)
	a.openSubtitlesAccounts = newMemoryOpenSubtitlesAccounts()
	configureSubtitles(a, "https://open.subtitles.test")
	p := subtitleTestPlayback("playback-disabled", "owner")
	addSubtitleTestPlayback(a, p)
	req := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/search", "owner", strings.NewReader(`{"languages":["es"]}`))
	req.SetPathValue("id", p.ID)
	response := httptest.NewRecorder()
	a.searchExternalSubtitles(response, req)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "OPENSUBTITLES_NOT_CONNECTED") {
		t.Fatalf("unconnected search returned %d %s", response.Code, response.Body.String())
	}
	autoReq := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/auto", "owner", strings.NewReader(`{}`))
	autoReq.SetPathValue("id", p.ID)
	autoResponse := httptest.NewRecorder()
	a.autoExternalSubtitle(autoResponse, autoReq)
	if autoResponse.Code != http.StatusOK || !strings.Contains(autoResponse.Body.String(), `"status":"disabled"`) {
		t.Fatalf("disabled auto returned %d %s", autoResponse.Code, autoResponse.Body.String())
	}

	cases := []struct {
		name    string
		input   string
		wantErr bool
		wantVTT string
	}{
		{"srt", "1\n00:00:01,250 --> 00:00:03,500\nHola\nmundo\n", false, "00:00:01.250 --> 00:00:03.500\nHola\nmundo"},
		{"vtt", "WEBVTT\n\n00:01.000 --> 00:02.000\nTexto\n", false, "00:00:01.000 --> 00:00:02.000\nTexto"},
		{"empty", "", true, ""},
		{"bad-time", "1\n00:00:05,000 --> 00:00:04,000\nMal\n", true, ""},
		{"only-style", "WEBVTT\n\nSTYLE\n::cue { color: red }\n", true, ""},
	}
	for _, tc := range cases {
		cues, err := parseExternalSubtitle([]byte(tc.input))
		if tc.wantErr {
			if err == nil {
				t.Errorf("%s: expected error", tc.name)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		vtt, err := buildExternalVTT(cues)
		if err != nil || !strings.Contains(vtt, tc.wantVTT) {
			t.Errorf("%s: unexpected VTT %q (%v)", tc.name, vtt, err)
		}
	}

	if langs, ok := normalizeExternalSubtitleLanguages([]string{"spa", "en"}); !ok || strings.Join(langs, ",") != "en,es" {
		t.Fatalf("language normalization failed: %v %v", langs, ok)
	}
	identity := openSubtitlesIdentity{Kind: "movie", IMDbID: "tt0137523", Title: "Fight Club", Year: 1999}
	query := buildOpenSubtitlesSearchQuery(identity, []string{"en", "es"})
	values, _ := url.ParseQuery(query.Encode())
	if values.Get("imdb_id") != "137523" || values.Get("type") != "movie" || values.Get("languages") != "en,es" || values.Get("page") != "1" || values.Get("per_page") != "100" || values.Get("order_by") != "download_count" || values.Get("order_direction") != "desc" {
		t.Fatalf("unexpected movie query: %v", values)
	}
	fallback := buildOpenSubtitlesSearchQuery(openSubtitlesIdentity{Kind: "movie", Title: "  Mi Película  ", Year: 2020}, []string{"es"})
	if fallback.Get("query") != "mi película" || fallback.Get("year") != "2020" || fallback.Get("imdb_id") != "" || fallback.Get("per_page") != "100" {
		t.Fatalf("unexpected fallback query: %v", fallback)
	}
	if languages, ok := normalizeExternalSubtitleLanguages([]string{"es", "en", "fr", "de", "ja", "zh-CN", "pt-BR", "it", "ru", "ko", "ar", "sv"}); !ok || len(languages) != 12 {
		t.Fatalf("expected twelve normalized languages: %v %v", languages, ok)
	}
	if _, ok := normalizeExternalSubtitleLanguages([]string{"es", "en", "fr", "de", "ja", "pt", "it", "ru", "ko", "ar", "sv", "tr", "nl"}); ok {
		t.Fatal("accepted more than the external subtitle language limit")
	}
	if normalized := normalizeSubtitleLanguageCode("pt-BR"); normalized != "pt-br" {
		t.Fatalf("normalizeSubtitleLanguageCode(pt-BR) = %q", normalized)
	}
}

func TestExternalSubtitleParserDecodesLegacyEncodings(t *testing.T) {
	cp1252 := []byte("1\r\n00:00:01,000 --> 00:00:02,000\r\nCanci\xf3n\r\n")
	cues, err := parseExternalSubtitle(cp1252)
	if err != nil || len(cues) != 1 || cues[0].Text != "Canción" {
		t.Fatalf("windows-1252 subtitle was not decoded: %#v (%v)", cues, err)
	}
	utf16le := []byte{0xFF, 0xFE}
	for _, r := range "1\n00:00:01,000 --> 00:00:02,000\nHola\n" {
		utf16le = append(utf16le, byte(r), byte(r>>8))
	}
	cues, err = parseExternalSubtitle(utf16le)
	if err != nil || len(cues) != 1 || cues[0].Text != "Hola" {
		t.Fatalf("utf-16le subtitle was not decoded: %#v (%v)", cues, err)
	}
	utf16be := []byte{0xFE, 0xFF}
	for _, r := range "1\n00:00:01,000 --> 00:00:02,000\nAdiós\n" {
		utf16be = append(utf16be, byte(r>>8), byte(r))
	}
	cues, err = parseExternalSubtitle(utf16be)
	if err != nil || len(cues) != 1 || cues[0].Text != "Adiós" {
		t.Fatalf("utf-16be subtitle was not decoded: %#v (%v)", cues, err)
	}
	if _, err := parseExternalSubtitle([]byte{0x00, 0x01, 0x02, 0x00, 0x03}); err == nil {
		t.Fatal("accepted a binary subtitle payload")
	}
}

func TestOpenSubtitlesSearchReturnsAllFilesAndLanguages(t *testing.T) {
	var querySeen url.Values
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "open.subtitles.test" || r.URL.Path != "/api/v1/subtitles" {
			t.Fatalf("unexpected OpenSubtitles request: %s", r.URL.String())
		}
		querySeen = r.URL.Query()
		return jsonResponse(http.StatusOK, `{"data":[
			{"attributes":{"language":"spa","download_count":80,"release":"Peli ES","files":[{"file_id":101,"file_name":"es1.srt"},{"file_id":102,"file_name":"es2.srt"}]}},
			{"attributes":{"language":"eng","download_count":90,"release":"Movie EN","files":[{"file_id":201,"file_name":"en1.srt"}]}},
			{"attributes":{"language":"fre","download_count":70,"release":"Film FR","files":[{"file_id":301,"file_name":"fr1.srt"}]}},
			{"attributes":{"language":"eng","download_count":60,"release":"Duplicate","files":[{"file_id":201,"file_name":"en1-dup.srt"}]}},
			{"attributes":{"language":"xx","download_count":999,"release":"Invalid","files":[{"file_id":401,"file_name":"xx.srt"}]}},
			{"attributes":{"language":"eng","download_count":50,"release":"No files","files":[]}}
		]}`), nil
	})}
	a := testAPI(client)
	accounts := newMemoryOpenSubtitlesAccounts()
	a.openSubtitlesAccounts = accounts
	configureSubtitles(a, "https://open.subtitles.test")
	seedOpenSubtitlesAccount(t, a, accounts, "owner", "test-key")
	p := subtitleTestPlayback("playback-multi", "owner")
	addSubtitleTestPlayback(a, p)
	req := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/search", "owner", strings.NewReader(`{"languages":["es","en","fr","xx-invalid"]}`))
	req.SetPathValue("id", p.ID)
	rec := httptest.NewRecorder()
	a.searchExternalSubtitles(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("multi search returned %d: %s", rec.Code, rec.Body.String())
	}
	var body externalSubtitleSearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ready" || len(body.Results) != 4 {
		t.Fatalf("expected four candidates across languages: %#v", body)
	}
	counts := map[string]int{}
	for _, candidate := range body.Results {
		counts[candidate.Language]++
	}
	if counts["es"] != 2 || counts["en"] != 1 || counts["fr"] != 1 {
		t.Fatalf("unexpected language distribution: %v", counts)
	}
	if body.Results[0].Language != "en" || body.Results[0].DownloadCount != 90 || body.Results[3].Language != "fr" {
		t.Fatalf("candidates were not ordered by downloads: %#v", body.Results)
	}
	if querySeen.Get("per_page") != "100" || querySeen.Get("page") != "1" || querySeen.Get("order_by") != "download_count" || querySeen.Get("order_direction") != "desc" || querySeen.Get("languages") != "en,es,fr" {
		t.Fatalf("unexpected upstream query: %v", querySeen)
	}
}
