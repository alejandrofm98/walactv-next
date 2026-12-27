package api

import (
	"bytes"
	"context"
	"encoding/json"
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
	mu       sync.Mutex
	accounts map[string][3][]byte
}

func newMemoryOpenSubtitlesAccounts() *memoryOpenSubtitlesAccounts {
	return &memoryOpenSubtitlesAccounts{accounts: map[string][3][]byte{}}
}

func (m *memoryOpenSubtitlesAccounts) Connected(_ context.Context, userID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.accounts[userID]
	return ok, nil
}

func (m *memoryOpenSubtitlesAccounts) Save(_ context.Context, userID string, usernameCiphertext, passwordCiphertext, apiKeyCiphertext []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.accounts[userID] = [3][]byte{append([]byte(nil), usernameCiphertext...), append([]byte(nil), passwordCiphertext...), append([]byte(nil), apiKeyCiphertext...)}
	return nil
}

func (m *memoryOpenSubtitlesAccounts) Load(_ context.Context, userID string) ([]byte, []byte, []byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.accounts[userID]
	if !ok {
		return nil, nil, nil, false, nil
	}
	return append([]byte(nil), entry[0]...), append([]byte(nil), entry[1]...), append([]byte(nil), entry[2]...), true, nil
}

func (m *memoryOpenSubtitlesAccounts) Delete(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.accounts, userID)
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

func configureSubtitles(a *API, baseURL string) {
	a.cfg.OpenSubtitlesBaseURL = baseURL
	a.subtitles = newOpenSubtitlesService(a.cfg)
}

func addSubtitleTestPlayback(a *API, p *playback) {
	a.private.mu.Lock()
	a.private.playbacks[p.ID] = p
	a.private.mu.Unlock()
}

func seedOpenSubtitlesAccount(t *testing.T, a *API, store *memoryOpenSubtitlesAccounts, userID, username, password string, apiKey ...string) {
	t.Helper()
	usernameCipher, err := encryptOpenSubtitlesCredential(a.cfg.EncryptionKey, userID, "username", []byte(username))
	if err != nil {
		t.Fatal(err)
	}
	passwordCipher, err := encryptOpenSubtitlesCredential(a.cfg.EncryptionKey, userID, "password", []byte(password))
	if err != nil {
		t.Fatal(err)
	}
	var apiKeyCipher []byte
	if len(apiKey) > 0 && apiKey[0] != "" {
		apiKeyCipher, err = encryptOpenSubtitlesCredential(a.cfg.EncryptionKey, userID, "apiKey", []byte(apiKey[0]))
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Save(context.Background(), userID, usernameCipher, passwordCipher, apiKeyCipher); err != nil {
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
		case "/api/v1/login":
			raw, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(raw), `"username":"usuario"`) || !strings.Contains(string(raw), `"password":"secreto"`) {
				t.Fatalf("unexpected login payload")
			}
			return jsonResponse(http.StatusOK, `{"token":"jwt-1","base_url":"open.subtitles.test"}`), nil
		case "/api/v1/subtitles":
			searchSeen.Add(1)
			if r.Header.Get("Authorization") != "Bearer jwt-1" {
				t.Fatalf("search did not use the user's OpenSubtitles token")
			}
			q := r.URL.Query()
			if q.Get("type") != "episode" || q.Get("parent_imdb_id") != "123456" || q.Get("season_number") != "2" || q.Get("episode_number") != "3" || q.Get("languages") != "en,es" {
				t.Fatalf("unexpected search query: %s", r.URL.RawQuery)
			}
			return jsonResponse(http.StatusOK, `{"data":[{"attributes":{"language":"spa","download_count":42,"hearing_impaired":false,"foreign_parts_only":false,"release":"Serie S02E03 [1080p]","files":[{"file_id":456,"file_name":"serie.s02e03.srt"}]}},{"attributes":{"language":"eng","release":"Other","files":[]}}]}`), nil
		case "/api/v1/download":
			downloadSeen.Add(1)
			if r.Method != http.MethodPost || r.Header.Get("Api-Key") != "test-key" || r.Header.Get("Authorization") != "Bearer jwt-1" {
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
	seedOpenSubtitlesAccount(t, a, accounts, "owner", "usuario", "secreto", "test-key")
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
		if r.URL.Path == "/api/v1/login" {
			raw, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(raw), `"username":"usuario"`) || r.Header.Get("Api-Key") != "test-api-key" {
				t.Fatalf("unexpected login request: %s %v", raw, r.Header)
			}
			return jsonResponse(http.StatusOK, `{"token":"jwt-1","base_url":"open.subtitles.test"}`), nil
		}
		return nil, nil
	})}
	a := testAPI(client)
	accounts := newMemoryOpenSubtitlesAccounts()
	a.openSubtitlesAccounts = accounts
	configureSubtitles(a, "https://open.subtitles.test")

	connect := sessionRequest(http.MethodPost, "/api/v1/integrations/opensubtitles", "owner", strings.NewReader(`{"username":" usuario ","password":"secreto","apiKey":"test-api-key"}`))
	connectResponse := httptest.NewRecorder()
	a.connectOpenSubtitles(connectResponse, connect)
	if connectResponse.Code != http.StatusOK || !strings.Contains(connectResponse.Body.String(), `"connected":true`) {
		t.Fatalf("connect returned %d: %s", connectResponse.Code, connectResponse.Body.String())
	}
	usernameCipher, passwordCipher, apiKeyCipher, ok, err := accounts.Load(context.Background(), "owner")
	if err != nil || !ok {
		t.Fatalf("credentials were not stored: ok=%v err=%v", ok, err)
	}
	if bytes.Contains(usernameCipher, []byte("usuario")) || bytes.Contains(passwordCipher, []byte("secreto")) || len(apiKeyCipher) == 0 {
		t.Fatal("stored credentials were not encrypted or personal API key missing")
	}
	statusResponse := httptest.NewRecorder()
	a.openSubtitlesStatus(statusResponse, sessionRequest(http.MethodGet, "/api/v1/integrations/opensubtitles", "owner", nil))
	if statusResponse.Code != http.StatusOK || !strings.Contains(statusResponse.Body.String(), `"state":"connected"`) || strings.Contains(statusResponse.Body.String(), "usuario") {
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

func TestOpenSubtitlesInvalidCredentialsDoNotExpireWebSession(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/login" {
			return jsonResponse(http.StatusUnauthorized, `{"message":"invalid"}`), nil
		}
		return nil, nil
	})}
	a := testAPI(client)
	a.openSubtitlesAccounts = newMemoryOpenSubtitlesAccounts()
	configureSubtitles(a, "https://open.subtitles.test")
	req := sessionRequest(http.MethodPost, "/api/v1/integrations/opensubtitles", "owner", strings.NewReader(`{"username":"usuario","password":"mal","apiKey":"test-api-key"}`))
	rec := httptest.NewRecorder()
	a.connectOpenSubtitles(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "OPENSUBTITLES_INVALID_CREDENTIALS") {
		t.Fatalf("unexpected invalid-credentials response: %d %s", rec.Code, rec.Body.String())
	}
}

func TestExternalSubtitleDownloadRetriesAuthenticationWithFreshLogin(t *testing.T) {
	var loginCalls, downloadCalls atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v1/login":
			call := loginCalls.Add(1)
			return jsonResponse(http.StatusOK, `{"token":"jwt-`+string(rune('0'+int(call)))+`","base_url":"open.subtitles.test"}`), nil
		case "/api/v1/download":
			call := downloadCalls.Add(1)
			if call == 1 {
				return jsonResponse(http.StatusUnauthorized, `{"message":"unauthorized"}`), nil
			}
			if r.Header.Get("Authorization") != "Bearer jwt-2" {
				t.Fatalf("retry did not use refreshed token: %q", r.Header.Get("Authorization"))
			}
			return jsonResponse(http.StatusOK, `{"link":"https://open.subtitles.test/sub.srt","file_name":"sub.srt"}`), nil
		case "/sub.srt":
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("1\n00:00:01,000 --> 00:00:02,000\nHola\n")), Request: r}, nil
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		return nil, nil
	})}
	a := testAPI(client)
	accounts := newMemoryOpenSubtitlesAccounts()
	a.openSubtitlesAccounts = accounts
	configureSubtitles(a, "https://open.subtitles.test")
	seedOpenSubtitlesAccount(t, a, accounts, "owner", "usuario", "secreto", "key")
	data, name, err := a.downloadOpenSubtitlesAsUser(context.Background(), "owner", 77)
	if err != nil {
		t.Fatal(err)
	}
	if name != "sub.srt" || !strings.Contains(string(data), "Hola") || loginCalls.Load() != 2 || downloadCalls.Load() != 2 {
		t.Fatalf("unexpected login/download result: name=%q data=%q login=%d download=%d", name, data, loginCalls.Load(), downloadCalls.Load())
	}
}

func TestExternalSubtitleEndpointsAuthorizeOwnershipAndMapLimits(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v1/login":
			return jsonResponse(http.StatusOK, `{"token":"jwt-1","base_url":"open.subtitles.test"}`), nil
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
	seedOpenSubtitlesAccount(t, a, accounts, "owner", "usuario", "secreto", "key")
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

	// A user without a connected account receives an actionable conflict, not a session error.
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
		case "/api/v1/login":
			return jsonResponse(http.StatusOK, `{"token":"jwt-1","base_url":"open.subtitles.test"}`), nil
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
	seedOpenSubtitlesAccount(t, a, accounts, "owner", "usuario", "secreto", "key")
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

func TestOpenSubtitlesConnectAndSearchUsePersonalKeyWhenServerKeyMissing(t *testing.T) {
	var searchSeen atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Api-Key") != "personal-key-123" {
			t.Fatalf("expected personal API key, got %q on %s", r.Header.Get("Api-Key"), r.URL.Path)
		}
		switch r.URL.Path {
		case "/api/v1/login":
			return jsonResponse(http.StatusOK, `{"token":"jwt-personal","base_url":"open.subtitles.test"}`), nil
		case "/api/v1/subtitles":
			searchSeen.Add(1)
			return jsonResponse(http.StatusOK, `{"data":[]}`), nil
		}
		return nil, nil
	})}
	a := testAPI(client)
	accounts := newMemoryOpenSubtitlesAccounts()
	a.openSubtitlesAccounts = accounts
	configureSubtitles(a, "https://open.subtitles.test")
	connect := sessionRequest(http.MethodPost, "/api/v1/integrations/opensubtitles", "owner", strings.NewReader(`{"username":"usuario","password":"secreto","apiKey":"personal-key-123"}`))
	connectResponse := httptest.NewRecorder()
	a.connectOpenSubtitles(connectResponse, connect)
	if connectResponse.Code != http.StatusOK || !strings.Contains(connectResponse.Body.String(), `"connected":true`) {
		t.Fatalf("personal-key connect returned %d: %s", connectResponse.Code, connectResponse.Body.String())
	}
	_, _, apiKeyCipher, ok, err := accounts.Load(context.Background(), "owner")
	if err != nil || !ok || len(apiKeyCipher) == 0 || bytes.Contains(apiKeyCipher, []byte("personal-key-123")) {
		t.Fatalf("personal API key was not stored encrypted: ok=%v len=%d err=%v", ok, len(apiKeyCipher), err)
	}
	p := subtitleTestPlayback("playback-personal", "owner")
	addSubtitleTestPlayback(a, p)
	search := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/search", "owner", strings.NewReader(`{"languages":["es"]}`))
	search.SetPathValue("id", p.ID)
	searchResponse := httptest.NewRecorder()
	a.searchExternalSubtitles(searchResponse, search)
	if searchResponse.Code != http.StatusOK || searchSeen.Load() != 1 {
		t.Fatalf("personal-key search returned %d %s", searchResponse.Code, searchResponse.Body.String())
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
	if values.Get("imdb_id") != "137523" || values.Get("type") != "movie" || values.Get("languages") != "en,es" {
		t.Fatalf("unexpected movie query: %v", values)
	}
	fallback := buildOpenSubtitlesSearchQuery(openSubtitlesIdentity{Kind: "movie", Title: "  Mi Película  ", Year: 2020}, []string{"es"})
	if fallback.Get("query") != "mi película" || fallback.Get("year") != "2020" || fallback.Get("imdb_id") != "" {
		t.Fatalf("unexpected fallback query: %v", fallback)
	}
}
