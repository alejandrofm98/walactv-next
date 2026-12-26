package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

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

func configureSubtitles(a *API, baseURL, key string) {
	a.cfg.OpenSubtitlesBaseURL = baseURL
	a.cfg.OpenSubtitlesAPIKey = key
	a.subtitles = newOpenSubtitlesService(a.cfg)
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
				t.Fatalf("anonymous search unexpectedly sent Authorization")
			}
			q := r.URL.Query()
			if q.Get("type") != "episode" || q.Get("parent_imdb_id") != "123456" || q.Get("season_number") != "2" || q.Get("episode_number") != "3" || q.Get("languages") != "en,es" {
				t.Fatalf("unexpected search query: %s", r.URL.RawQuery)
			}
			return jsonResponse(http.StatusOK, `{"data":[{"attributes":{"language":"spa","download_count":42,"hearing_impaired":false,"foreign_parts_only":false,"release":"Serie S02E03 [1080p]","files":[{"file_id":456,"file_name":"serie.s02e03.srt"}]}},{"attributes":{"language":"eng","release":"Other","files":[]}}]}`), nil
		case "/api/v1/download":
			downloadSeen.Add(1)
			if r.Method != http.MethodPost || r.Header.Get("Api-Key") != "test-key" {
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
	configureSubtitles(a, "https://open.subtitles.test", "test-key")
	p := subtitleTestPlayback("playback-ext", "owner")
	a.private.playbacks[p.ID] = p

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

func TestExternalSubtitleDownloadLogsInAndRetriesAuthentication(t *testing.T) {
	var loginCalls, downloadCalls atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v1/login":
			call := loginCalls.Add(1)
			raw, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(raw), `"username":"usuario"`) || r.Header.Get("Api-Key") != "key" {
				t.Fatalf("unexpected login request: %s %v", raw, r.Header)
			}
			return jsonResponse(http.StatusOK, `{"token":"jwt-`+strconv.Itoa(int(call))+`","base_url":"open.subtitles.test"}`), nil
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
	service := newOpenSubtitlesService(Config{OpenSubtitlesAPIKey: "key", OpenSubtitlesUsername: "usuario", OpenSubtitlesPassword: "secreto", OpenSubtitlesBaseURL: "https://open.subtitles.test", HTTPClient: client})
	data, name, err := service.download(context.Background(), 77)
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
		case "/api/v1/subtitles":
			return jsonResponse(http.StatusOK, `{"data":[]}`), nil
		case "/api/v1/download":
			return jsonResponse(http.StatusNotAcceptable, `{"message":"quota"}`), nil
		}
		return nil, nil
	})}
	a := testAPI(client)
	configureSubtitles(a, "https://open.subtitles.test", "key")
	p := subtitleTestPlayback("playback-owner", "owner")
	a.private.playbacks[p.ID] = p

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

func TestExternalSubtitleDisabledAndParserValidation(t *testing.T) {
	a := testAPI(nil)
	p := subtitleTestPlayback("playback-disabled", "owner")
	a.private.playbacks[p.ID] = p
	req := sessionRequest(http.MethodPost, "/api/v1/playbacks/"+p.ID+"/subtitles/search", "owner", strings.NewReader(`{"languages":["es"]}`))
	req.SetPathValue("id", p.ID)
	response := httptest.NewRecorder()
	a.searchExternalSubtitles(response, req)
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "SUBTITLES_DISABLED") {
		t.Fatalf("disabled search returned %d %s", response.Code, response.Body.String())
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
