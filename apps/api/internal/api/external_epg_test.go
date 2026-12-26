package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEPGChannelKeyCanonicalizationAndAliases(t *testing.T) {
	for _, tc := range []struct {
		left, right string
	}{
		{"LA1.es", "La.1.es"},
		{"laSexta.es", "LaSexta.es"},
		{"24horas.es", "24Horas.es"},
		{"MPlusAccion.es", "M+Accion.es"},
		{"MPlusDeportes1.es", "M+Deportes1.es"},
		{"MovistarPlus.es", "MovistarPlus+.es"},
		{"MovistarAcción.es", "movistaraccion.es"},
	} {
		if got, want := canonicalEPGChannelID(tc.left), canonicalEPGChannelID(tc.right); got == "" || got != want {
			t.Errorf("canonical(%q)=%q does not match canonical(%q)=%q", tc.left, got, tc.right, want)
		}
	}
	for _, tc := range []struct{ from, to string }{
		{"mlaligahypermotion.es", "laligatvhypermotion.es"},
		{"MovistarDeportes1.es", "M+Deportes1.es"},
		{"MovistarAccion.es", "M+Accion.es"},
		{"MovistarDrama.es", "M+Drama.es"},
		{"MovistarComedia.es", "M+Comedia.es"},
		{"MovistarCineEspanol.es", "M+CineEspanol.es"},
		{"movistardcine.es", "M+CineEspanol.es"},
		{"MovistarCine.es", "M+Estrenos.es"},
		{"movistarestrenos.es", "M+Estrenos.es"},
		{"movistarestrenos2.es", "M+Estrenos.es"},
		{"mlaliga1.es", "mlaliga.es"},
		{"MPlusLaligaTV2.es", "mlaliga2.es"},
		{"DAZNF14K.es", "DAZNF1.es"},
		{"movistardeportes.es", "mdeportes1.es"},
		{"CastillalaManchaTV.es", "CMM.es"},
		{"ClanTVE.es", "Clan.es"},
		{"canalhollywood.es", "Hollywood.es"},
		{"NationalGeographic.es", "NatGeo.es"},
		{"CanalAndalucia.es", "CanalSurAndalucia.es"},
		{"mplusorginales.es", "M+Originales.es"},
	} {
		if got, want := externalEPGLookupKey(tc.from), canonicalEPGChannelID(tc.to); got == "" || got != want {
			t.Errorf("alias %q -> %q, want %q", tc.from, got, want)
		}
	}
	if got := externalEPGLookupKey(""); got != "" {
		t.Fatalf("empty EPG id produced key %q", got)
	}
	if got := normalizeEPGChannelID("  LA1.es  "); got != "LA1.es" {
		t.Fatalf("unexpected normalized EPG id %q", got)
	}
	for _, invalid := range []string{"", "a\x00b", "a\nb", strings.Repeat("x", externalEPGChannelIDByteLimit+1)} {
		if got := normalizeEPGChannelID(invalid); got != "" {
			t.Errorf("normalizeEPGChannelID(%q)=%q, want empty", invalid, got)
		}
	}
}

func TestParseExternalEPGXMLTVExtractsSanitizedDescription(t *testing.T) {
	now := time.Date(2026, 12, 26, 11, 30, 0, 0, time.UTC)
	raw := []byte(`<tv>
  <programme start="20261226110000 +0000" stop="20261226120000 +0000" channel="LA1.es">
    <title>Programa</title>
    <desc>  Una   sinopsis
    con espacios y &lt;etiquetas&gt;  </desc>
  </programme>
</tv>`)
	parsed, err := parseExternalEPGXMLTV(context.Background(), raw, now)
	if err != nil || len(parsed.Programs) != 1 {
		t.Fatalf("parse failed: %v len=%d", err, len(parsed.Programs))
	}
	if got := parsed.Programs[0].Description; got != "Una sinopsis con espacios y <etiquetas>" {
		t.Fatalf("unexpected description %q", got)
	}
	long := strings.Repeat("x", externalEPGDescriptionRuneLimit+200)
	if got := sanitizeExternalEPGDescription(long); len([]rune(got)) != externalEPGDescriptionRuneLimit {
		t.Fatalf("description not capped: %d", len([]rune(got)))
	}
}

func TestEPGTitleFallbackMapsOnlySpanishProviders(t *testing.T) {
	for _, tc := range []struct{ title, want string }{
		{"ES: 24H TVE ᴴᴰ", "24horases"},
		{"AV: CLAN ᴿᴬᵂ", "clanes"},
		{"M+: CLAN TVE ᴿᴬᵂ", "clanes"},
		{"VO: CLAN TV ᴴᴰ", "clanes"},
		{"PRIME: CANAL HOLLYWOOD ᴿᴬᵂ", "hollywoodes"},
		{"TV: NATIONAL GEOGRAPHIC ᴿᴬᵂ", "natgeoes"},
		{"ES: GOL PLAY HD", "golplayes"},
		{"ES: LA 1 ᵁᴴᴰ ³⁸⁴⁰ᴾ", "la1es"},
		{"ES: CANAL SUR ANDALUCIA 2 ᴴᴰ", "canalsur2es"},
		{"4K: LA 1 ᵁᴴᴰ ³⁸⁴⁰ᴾ", "la1es"},
		{"ES: TV3 CATALUÑA HD", "tv3cates"},
		{"ES: TELECINCO SD", "telecincoes"},
		{"TV: TRECE TV RAW", "13tves"},
		{"ES: LA SÉPTIMA HD", "laseptimaes"},
		{"ES: U-BEAT UHD", "ubeates"},
		{"GO: M+ ACCIÓN ᴿᴬᵂ", "macciones"},
		{"ES: MOVISTAR ACCION ᴴᴰ", "macciones"},
		{"VO: M+ DEPORTES ᴴᴰ", "mdeportes1es"},
		{"M+: M.DRAMA ᴿᴬᵂ", "mdramaes"},
		{"TV: M+ DRAMA ᴿᴬᵂ", "mdramaes"},
		{"ES: MOVISTAR CINE ESPAÑOL ᴴᴰ", "mcineespanoles"},
		{"M+: M.CINE Ñ ᴿᴬᵂ", "mcineespanoles"},
		{"ES: MOVISTAR ESTRENOS SD", "mestrenoses"},
		{"VO: M.ESTRENOS ᴴᴰ", "mestrenoses"},
		{"TV: M+ LALIGA TV 2 ᴿᴬᵂ", "mlaliga2es"},
		{"GO: DAZN LA LIGA 1 ᴿᴬᵂ", "daznlaligaes"},
		{"TV: DAZN F1 ᴿᴬᵂ", "daznf1es"},
		{"GO: M+ LALIGA DE CAMPEONES 3 ᴿᴬᵂ", "mligadecampeones3es"},
		{"VO: GOL TV ᴴᴰ", "golplayes"},
		{"VO: SYFY ᴴᴰ", "syfyes"},
		{"GO: SYFY ᴿᴬᵂ", "syfyes"},
		{"TV: CASTILLA LA MANCHA TV ᴿᴬᵂ", "cmmes"},
		{"CH: RSI La 1 HD", ""},
		{"US: ANTENA 3 INTERNACIONAL", ""},
		{"ES: ANTENA 3 INTERNACIONAL", ""},
		{"RO: Antena 3 HD", ""},
		{"ES: CANAL DESCONOCIDO HD", ""},
		{"", ""},
	} {
		if got := externalEPGTitleLookupKey(tc.title); got != tc.want {
			t.Errorf("externalEPGTitleLookupKey(%q)=%q, want %q", tc.title, got, tc.want)
		}
	}
	for _, tc := range []struct{ title, epgID, want string }{
		{"GO: M+ ACCIÓN ᴿᴬᵂ", "movistaraccion.es", "macciones"},
		{"TV: M+ ACCIÓN ᴿᴬᵂ", "MPlusAccion.es", "macciones"},
		{"GO: SYFY ᴿᴬᵂ", "24horas.es", "syfyes"},
		{"ES: MOVISTAR ESTRENOS SD", "MovistarCineEspanol.es", "mestrenoses"},
		{"TV: DAZN F1 ᴿᴬᵂ", "daznf14k.es", "daznf1es"},
		{"ES: CANAL DESCONOCIDO HD", "canaldesconocido.es", "canaldesconocidoes"},
		{"ES: CANAL DESCONOCIDO HD", "", ""},
	} {
		if got := externalEPGChannelKey(tc.title, tc.epgID); got != tc.want {
			t.Errorf("externalEPGChannelKey(%q, %q)=%q, want %q", tc.title, tc.epgID, got, tc.want)
		}
	}
}

func TestParseEPGURLsValidatesPublicStyleHTTPURLs(t *testing.T) {
	urls, err := ParseEPGURLs(" https://iptv-epg.org/files/epg-es.xml.gz , https://example.com/guide.xml?token=fixture , https://iptv-epg.org/files/epg-es.xml.gz ")
	if err != nil || len(urls) != 2 || urls[0] != "https://iptv-epg.org/files/epg-es.xml.gz" || urls[1] != "https://example.com/guide.xml?token=fixture" {
		t.Fatalf("unexpected parsed URLs: %v err=%v", urls, err)
	}
	if urls, err := ParseEPGURLs("  "); err != nil || urls != nil {
		t.Fatalf("empty EPG URLs should be disabled: %v err=%v", urls, err)
	}
	for _, invalid := range []string{
		"ftp://example.com/guide.xml",
		"https://user:pass@example.com/guide.xml",
		"https://example.com:8443/guide.xml",
		"https://example.com/guide.xml#fragment",
		"https://[fe80::1%25eth0]/guide.xml",
		"file:///etc/passwd",
	} {
		if _, err := ParseEPGURLs(invalid); err == nil {
			t.Errorf("invalid EPG URL %q was accepted", invalid)
		}
	}
	many := make([]string, 0, externalEPGMaxFeeds+1)
	for i := 0; i <= externalEPGMaxFeeds; i++ {
		many = append(many, fmt.Sprintf("https://example.com/guide-%d.xml", i))
	}
	if _, err := ParseEPGURLs(strings.Join(many, ",")); err == nil {
		t.Fatal("too many EPG URLs were accepted")
	}
}

func TestParseExternalEPGXMLTVHandlesGzipFiltersAndSanitizes(t *testing.T) {
	now := time.Date(2026, 12, 25, 23, 30, 0, 0, time.UTC)
	document := `<?xml version="1.0" encoding="utf-8"?>
<tv>
  <channel id="LA1.es"><display-name>La 1</display-name></channel>
  <channel id="M+Accion.es"><display-name>M+ Acción</display-name></channel>
  <programme start="20261225230000 +0000" stop="20261226000000 +0000" channel="LA1.es"><title>Programa actual</title></programme>
  <programme start="20261226000000 +0000" stop="20261226010000 +0000" channel="La.1.es"><title>  Siguiente
  programa  </title></programme>
  <programme start="20261225230000 +0000" stop="20261226000000 +0000" channel="M+Accion.es"><title>Acción</title></programme>
  <programme start="bad" stop="bad" channel="LA1.es"><title>Ignorado</title></programme>
  <programme start="20261225230000 +0000" stop="20261225220000 +0000" channel="LA1.es"><title>Invertido</title></programme>
  <programme start="20261223000000 +0000" stop="20261223010000 +0000" channel="LA1.es"><title>Antiguo</title></programme>
  <programme start="20261225230000 +0000" stop="20261227030000 +0000" channel="LA1.es"><title>Demasiado largo</title></programme>
  <programme start="20261225230000 +0000" stop="20261226000000 +0000" channel="LA1.es"><title>   </title></programme>
</tv>`
	for _, compressed := range []bool{false, true} {
		raw := []byte(document)
		if compressed {
			var buf bytes.Buffer
			gz := gzip.NewWriter(&buf)
			if _, err := gz.Write(raw); err != nil {
				t.Fatal(err)
			}
			if err := gz.Close(); err != nil {
				t.Fatal(err)
			}
			raw = buf.Bytes()
		}
		parsed, err := parseExternalEPGXMLTV(context.Background(), raw, now)
		if err != nil {
			t.Fatalf("compressed=%v parse failed: %v", compressed, err)
		}
		if parsed.ChannelCount != 2 || len(parsed.Programs) != 3 {
			t.Fatalf("compressed=%v unexpected document: channels=%d programs=%+v", compressed, parsed.ChannelCount, parsed.Programs)
		}
		programs := make([]guideProgram, 0, len(parsed.Programs))
		for _, program := range parsed.Programs {
			if program.ChannelKey == "" || !program.StartsAt.Equal(program.StartsAt.UTC()) || !program.EndsAt.After(program.StartsAt) {
				t.Fatalf("invalid parsed programme: %+v", program)
			}
			if program.ChannelKey == canonicalEPGChannelID("M+Accion.es") && program.Title != "Acción" {
				t.Fatalf("unexpected title for M+ Acción: %q", program.Title)
			}
			if program.Title == "Siguiente programa" && (program.ChannelKey != canonicalEPGChannelID("LA1.es") || program.StartsAt.Format(time.RFC3339) != "2026-12-26T00:00:00Z") {
				t.Fatalf("canonicalized La1 programme is wrong: %+v", program)
			}
			if program.ChannelKey == canonicalEPGChannelID("LA1.es") {
				programs = append(programs, guideProgram{Title: program.Title, StartsAt: program.StartsAt, EndsAt: program.EndsAt})
			}
		}
		guide := resolveLiveGuide(programs, now)
		if guide.Status != "ready" || guide.Current == nil || guide.Current.Title != "Programa actual" || guide.Next == nil || guide.Next.Title != "Siguiente programa" || len(guide.Programs) != 2 {
			t.Fatalf("compressed=%v unexpected resolved guide: %+v", compressed, guide)
		}
	}
	if _, err := parseExternalEPGXMLTV(context.Background(), []byte(""), now); err == nil {
		t.Fatal("empty XMLTV was accepted")
	}
	if _, err := parseExternalEPGXMLTV(context.Background(), []byte("<tv><programme"), now); err == nil {
		t.Fatal("malformed XMLTV was accepted")
	}
	if _, err := parseExternalEPGXMLTV(context.Background(), []byte{0x1f, 0x8b, 0x00}, now); err == nil {
		t.Fatal("malformed gzip was accepted")
	}
	if got := sanitizeExternalEPGTitle("a\n\tb " + strings.Repeat("x", 400)); len([]rune(got)) > externalEPGTitleRuneLimit || strings.ContainsAny(got, "\n\t") {
		t.Fatalf("title was not bounded/sanitized: len=%d", len([]rune(got)))
	}
}

func TestExternalEPGHTTPRedirectPolicyStaysOnSameOrigin(t *testing.T) {
	first, _ := http.NewRequest(http.MethodGet, "https://epg.example/files/guide.xml.gz", nil)
	for _, target := range []string{
		"https://epg.example/files/hash/guide.xml.gz",
	} {
		req, _ := http.NewRequest(http.MethodGet, target, nil)
		if err := externalEPGCheckRedirect(req, []*http.Request{first}); err != nil {
			t.Errorf("same-origin redirect %q rejected: %v", target, err)
		}
	}
	for _, target := range []string{
		"https://evil.example/guide.xml.gz",
		"http://epg.example/files/guide.xml.gz",
		"https://epg.example:8443/files/guide.xml.gz",
		"https://user@epg.example/files/guide.xml.gz",
	} {
		req, _ := http.NewRequest(http.MethodGet, target, nil)
		if err := externalEPGCheckRedirect(req, []*http.Request{first}); err == nil {
			t.Errorf("unsafe redirect %q was accepted", target)
		}
	}
	post, _ := http.NewRequest(http.MethodPost, "https://epg.example/files/guide.xml.gz", nil)
	if err := externalEPGCheckRedirect(post, []*http.Request{first}); err == nil {
		t.Error("redirected POST was accepted")
	}
	for hops := 1; hops <= 4; hops++ {
		req, _ := http.NewRequest(http.MethodGet, "https://epg.example/files/guide.xml.gz", nil)
		via := make([]*http.Request, hops)
		for i := range via {
			via[i] = first
		}
		if err := externalEPGCheckRedirect(req, via); (hops > 3) != (err != nil) {
			t.Errorf("redirect hops=%d result err=%v", hops, err)
		}
	}
}

func TestExternalEPGProviderFallbackWhenFeedDoesNotMap(t *testing.T) {
	var providerCalls atomic.Int32
	now := time.Now().UTC()
	start := now.Add(-10 * time.Minute).Unix()
	end := now.Add(50 * time.Minute).Unix()
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "provider.example" || r.URL.Query().Get("action") != "get_short_epg" {
			t.Fatalf("unexpected request %s?%s", r.URL.Host, r.URL.RawQuery)
		}
		providerCalls.Add(1)
		return jsonResponse(http.StatusOK, fmt.Sprintf(`{"epg_listings":[{"title":"Proveedor","start_timestamp":"%d","stop_timestamp":"%d"}]}`, start, end)), nil
	})}
	a := testAPI(client)
	a.cfg.EPGURLs = []string{"https://epg.example/guide.xml.gz"}
	src := &source{ID: "source-fallback", UserID: "member", AccountKey: "acct", Base: "https://provider.example", Username: "u", Password: "p", ExpiresAt: time.Now().Add(time.Hour)}
	a.private.sources[src.ID] = src
	a.private.authorized[src.ID] = map[string]CatalogItem{"live:200": {ID: "200", Kind: "live", Title: "Canal"}}
	r := sessionRequest(http.MethodGet, "/api/v1/sources/source-fallback/live/200/guide", "member", nil)
	r.SetPathValue("id", src.ID)
	r.SetPathValue("itemId", "200")
	w := httptest.NewRecorder()
	a.getLiveGuide(w, r)
	if w.Code != http.StatusOK || providerCalls.Load() != 1 {
		t.Fatalf("fallback status=%d providerCalls=%d body=%s", w.Code, providerCalls.Load(), w.Body.String())
	}
	var payload liveGuide
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil || payload.Status != "ready" || payload.Current == nil || payload.Current.Title != "Proveedor" {
		t.Fatalf("unexpected fallback guide: %v %+v", err, payload)
	}
}

func gzipFixture(t *testing.T, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func xmlTVProgramme(channel, title string, start, stop time.Time) string {
	return fmt.Sprintf(`<programme start="%s" stop="%s" channel="%s"><title>%s</title></programme>`,
		start.UTC().Format("20060102150405 -0700"), stop.UTC().Format("20060102150405 -0700"), channel, title)
}
