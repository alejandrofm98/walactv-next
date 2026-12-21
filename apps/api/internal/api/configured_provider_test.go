package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConfiguredProviderPlaylist(t *testing.T) {
	playlist, err := configuredProviderPlaylist("https://iptv.example", "user+name", "p&=word")
	if err != nil {
		t.Fatal(err)
	}
	base, username, password, _, err := parsePlaylistURL(playlist)
	if err != nil || base != "https://iptv.example" || username != "user+name" || password != "p&=word" {
		t.Fatal("configured provider did not preserve credentials")
	}
	for _, invalid := range []string{"", "https://user:pass@iptv.example", "https://iptv.example/path", "https://iptv.example/?key=value", "ftp://iptv.example"} {
		if _, err := configuredProviderPlaylist(invalid, "user", "password"); err == nil {
			t.Fatalf("accepted invalid provider URL %q", invalid)
		}
	}
}

func TestCreateSourceWithConfiguredProvider(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "provider.example" || r.URL.Query().Get("username") != "user+name" || r.URL.Query().Get("password") != "p&=word" {
			t.Fatal("provider request did not contain the expected account")
		}
		return jsonResponse(http.StatusOK, `{"user_info":{"auth":1,"status":"Active","max_connections":"1"}}`), nil
	})}
	a := testAPI(client)
	a.cfg.ProviderURL = "https://provider.example"
	r := sessionRequest(http.MethodPost, "/api/v1/sources", "member-a", strings.NewReader(`{"username":"user+name","password":"p&=word"}`))
	w := httptest.NewRecorder()
	a.createSource(w, r)
	if w.Code != http.StatusCreated || strings.Contains(w.Body.String(), "user+name") || strings.Contains(w.Body.String(), "p&=word") {
		t.Fatalf("unexpected response status or credential exposure: %d", w.Code)
	}
}

func TestCreateSourceNeedsConfiguredProvider(t *testing.T) {
	a := testAPI(nil)
	r := sessionRequest(http.MethodPost, "/api/v1/sources", "member-a", strings.NewReader(`{"username":"user","password":"password"}`))
	w := httptest.NewRecorder()
	a.createSource(w, r)
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "PROVIDER_NOT_CONFIGURED") {
		t.Fatalf("unexpected response status: %d", w.Code)
	}
}
