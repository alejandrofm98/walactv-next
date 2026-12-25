package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestParseProviderPorts(t *testing.T) {
	for _, raw := range []string{"", "  ", ","} {
		ports, err := ParseProviderPorts(raw)
		if err != nil || len(ports) != 0 {
			t.Fatalf("empty port configuration rejected: %q %v %v", raw, ports, err)
		}
	}
	ports, err := ParseProviderPorts(" 8080, 8443,8080 ")
	if err != nil || len(ports) != 2 || ports[0] != "8080" || ports[1] != "8443" {
		t.Fatalf("valid port list was not normalized: %v %v", ports, err)
	}
	for _, raw := range []string{"80", "443", "1023", "65536", "abc", "08080", "8080;8443"} {
		if _, err := ParseProviderPorts(raw); err == nil {
			t.Errorf("invalid provider port configuration was accepted: %q", raw)
		}
	}
}

func TestProviderServerOriginWithOptionalPorts(t *testing.T) {
	playlist, err := configuredProviderPlaylistWithPorts("https://provider.example:8443/", "alice", "p&=word", []string{"8443"})
	if err != nil {
		t.Fatalf("configured provider with extra port rejected: %v", err)
	}
	base, username, password, host, err := parsePlaylistURLWithPorts(playlist, []string{"8443"})
	if err != nil || base != "https://provider.example:8443" || username != "alice" || password != "p&=word" || host != "provider.example" {
		t.Fatalf("unexpected provider parse result: %q %q %q %q %v", base, username, password, host, err)
	}
	if _, err := configuredProviderPlaylistWithPorts("https://provider.example:8443", "alice", "secret", nil); err == nil {
		t.Fatal("nonstandard provider port was accepted without configuration")
	}
	if _, _, _, _, err := parsePlaylistURL("https://provider.example:8443/get.php?username=a&password=b"); err == nil {
		t.Fatal("default playlist parser accepted an unconfigured port")
	}
	for _, raw := range []string{
		"https://user:pass@provider.example",
		"https://provider.example/player_api.php",
		"https://provider.example?username=a",
		"https://provider.example#fragment",
		"ftp://provider.example",
		"provider.example",
	} {
		if _, err := configuredProviderPlaylistWithPorts(raw, "alice", "secret", []string{"8443"}); err == nil {
			t.Errorf("unsafe provider origin was accepted: %q", raw)
		}
	}
}

func TestCreateSourceWithServerURLFromWeb(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "http" || r.URL.Host != "provider.example:8080" || r.URL.Path != "/player_api.php" {
			t.Fatalf("unexpected provider request origin: %s %s", r.URL.Scheme, r.URL.Host)
		}
		if r.URL.Query().Get("username") != "user+name" || r.URL.Query().Get("password") != "p&=word" {
			t.Fatal("provider request did not preserve credentials")
		}
		return jsonResponse(http.StatusOK, `{"user_info":{"auth":1,"status":"Active","max_connections":"1"}}`), nil
	})}
	a := New(Config{Origin: "https://app.example", SessionSecret: []byte(strings.Repeat("s", 32)), IdentityKey: []byte(strings.Repeat("k", 32)), EncryptionKey: []byte(strings.Repeat("e", 32)), AllowedHosts: []string{"provider.example"}, ProviderPorts: []string{"8080"}, HTTPClient: client})
	r := sessionRequest(http.MethodPost, "/api/v1/sources", "member-a", strings.NewReader(`{"serverUrl":"http://provider.example:8080","username":"user+name","password":"p&=word"}`))
	w := httptest.NewRecorder()
	a.createSource(w, r)
	if w.Code != http.StatusCreated {
		t.Fatalf("unexpected response status: %d %s", w.Code, w.Body.String())
	}
	for _, private := range []string{"provider.example", "user+name", "p&=word"} {
		if strings.Contains(w.Body.String(), private) {
			t.Fatalf("source response exposed private provider data %q", private)
		}
	}
}

func TestCreateSourceRejectsUnsafeServerURLWithoutEchoingSecrets(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("unsafe provider origin attempted a connection")
		return nil, errors.New("fixture stopped")
	})}
	a := New(Config{Origin: "https://app.example", SessionSecret: []byte(strings.Repeat("s", 32)), IdentityKey: []byte(strings.Repeat("k", 32)), EncryptionKey: []byte(strings.Repeat("e", 32)), AllowedHosts: []string{"provider.example"}, HTTPClient: client})
	for _, body := range []string{
		`{"serverUrl":"http://private-user:private-password@provider.example","username":"u","password":"private-password"}`,
		`{"serverUrl":"http://provider.example:9000","username":"u","password":"private-password"}`,
		`{"serverUrl":"https://provider.example/path","username":"u","password":"private-password"}`,
		`{"serverUrl":"https://provider.example","username":"u","password":"private-password","playlistUrl":"https://provider.example/get.php?username=u&password=p"}`,
		`{"serverUrl":"   ","username":"u","password":"private-password"}`,
	} {
		r := sessionRequest(http.MethodPost, "/api/v1/sources", "member-a", strings.NewReader(body))
		w := httptest.NewRecorder()
		a.createSource(w, r)
		if w.Code != http.StatusBadRequest && w.Code != http.StatusServiceUnavailable {
			t.Fatalf("unsafe server input returned unexpected status %d: %s", w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "private-password") || strings.Contains(w.Body.String(), "provider.example") {
			t.Fatalf("rejection exposed provider data: %s", w.Body.String())
		}
	}
}

func TestEncryptedSourceSecretRestoresConfiguredProviderPort(t *testing.T) {
	ports := []string{"9000"}
	playlist, err := configuredProviderPlaylistWithPorts("http://provider.example:9000", "alice", "secret", ports)
	if err != nil {
		t.Fatalf("custom-port playlist rejected: %v", err)
	}
	base, username, password, _, err := parsePlaylistURLWithPorts(playlist, ports)
	if err != nil {
		t.Fatalf("custom-port playlist parse failed: %v", err)
	}
	key := []byte(strings.Repeat("e", 32))
	sealed, err := encryptSourceSecret(key, "owner", "source", sourceSecret{OriginalURL: playlist, Base: base, Username: username, Password: password})
	if err != nil {
		t.Fatal("custom-port source secret was not encrypted")
	}
	opened, err := decryptSourceSecret(key, "owner", "source", sealed)
	if err != nil {
		t.Fatalf("custom-port source secret was not decrypted: %v", err)
	}
	restoredBase, restoredUser, restoredPassword, host, err := parsePlaylistURLWithPorts(opened.OriginalURL, ports)
	if err != nil || restoredBase != base || restoredUser != username || restoredPassword != password || host != "provider.example" {
		t.Fatalf("custom-port source did not restore: %q %q %q %v", restoredBase, restoredUser, host, err)
	}
	if _, _, _, _, err := parsePlaylistURLWithPorts(opened.OriginalURL, nil); err == nil {
		t.Fatal("custom-port source restored without configured port")
	}
}

func TestCredentialRenewalTreatsDifferentProviderServerAsAccountChange(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("account change attempted to validate the other provider")
		return nil, errors.New("fixture stopped")
	})}
	a := New(Config{DB: &pgxpool.Pool{}, Origin: "https://app.example", SessionSecret: []byte(strings.Repeat("s", 32)), IdentityKey: []byte(strings.Repeat("k", 32)), EncryptionKey: []byte(strings.Repeat("e", 32)), HTTPClient: client, DisableBackgroundWorkers: true})
	src := &source{ID: "source-a", UserID: "member-a", Base: "https://old-provider.example", Username: "alice", Password: "old", ExpiresAt: time.Now().Add(time.Hour)}
	a.private.sources[src.ID] = src
	for _, body := range []string{
		`{"serverUrl":"https://new-provider.example","username":"alice","password":"new"}`,
		`{"serverUrl":"https://old-provider.example","username":"other","password":"new"}`,
	} {
		r := sessionRequest(http.MethodPut, "/api/v1/sources/source-a/credentials", "member-a", strings.NewReader(body))
		r.SetPathValue("id", src.ID)
		w := httptest.NewRecorder()
		a.updateSourceCredentials(w, r)
		if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "SOURCE_ACCOUNT_CHANGED") {
			t.Fatalf("different account was not rejected explicitly: %d %s", w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "new-provider.example") || strings.Contains(w.Body.String(), "new") {
			t.Fatalf("account change response exposed private data: %s", w.Body.String())
		}
	}
}

func TestOptionalProviderPortsExtendMediaAndImagePolicies(t *testing.T) {
	mediaURL, _ := url.Parse("http://provider.example:9000/video/1.mp4")
	imageURL, _ := url.Parse("http://provider.example:9000/poster.jpg")
	if validMediaURL(mediaURL) || validImageURL(imageURL) {
		t.Fatal("default policy accepted an additional provider port")
	}
	configured := newPrivateState(Config{ProviderPorts: []string{"9000"}})
	if !configured.validMediaURL(mediaURL) || !configured.validImageURL(imageURL) {
		t.Fatal("configured provider port was rejected for media or images")
	}
	var dialed bool
	_, err := dialMediaHostWithPorts(context.Background(), "tcp", "provider.example", "9000", configured.cfg.ProviderPorts, func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}, func(_ context.Context, network, address string) (net.Conn, error) {
		dialed = true
		if address != "8.8.8.8:9000" {
			t.Errorf("dial did not pin the validated public address: %s", address)
		}
		return nil, errors.New("simulated connect failure")
	})
	if err == nil || !dialed {
		t.Fatalf("configured media port did not reach the validated dial: err=%v dialed=%v", err, dialed)
	}
	if _, err := dialMediaHostWithPorts(context.Background(), "tcp", "provider.example", "9000", nil, func(context.Context, string) ([]netip.Addr, error) {
		t.Fatal("unconfigured media port performed a DNS lookup")
		return nil, nil
	}, func(context.Context, string, string) (net.Conn, error) { return nil, nil }); err == nil {
		t.Fatal("unconfigured media port was accepted")
	}
	dialed = false
	_, err = dialPublicHostWithPorts(context.Background(), "tcp", "provider.example", "9000", configured.cfg.ProviderPorts, func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}, func(_ context.Context, network, address string) (net.Conn, error) {
		dialed = true
		if address != "1.1.1.1:9000" {
			t.Errorf("control dial did not pin the validated public address: %s", address)
		}
		return nil, errors.New("simulated connect failure")
	})
	if err == nil || !dialed {
		t.Fatalf("configured control port did not reach the validated dial: err=%v dialed=%v", err, dialed)
	}
}
