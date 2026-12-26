package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const eventsFixtureHTML = `<!DOCTYPE html>
<html lang="es"><body>
<table class="tablaPrincipal detalleVacio">
<tbody>
<tr class="cabeceraTabla"><td colspan="5">Partidos de hoy sábado, 26/12/2026</td></tr>
<tr>
  <td class="hora "> 13:30 </td>
  <td class="detalles ">
    <ul><li><div class="contenedorImgCompeticion">
      <a href="/deporte/futbol"><img src="/img/futbol.webp" alt="Fútbol" title="Fútbol"/></a>
      <span class="ajusteDoslineas">
        <a class="internalLink" href="/deporte/futbol/competicion/premier"><label title="Premier League">Premier League</label></a>
        <span title="Jornada 18">Jornada 18</span>
      </span>
    </div></li></ul>
  </td>
  <td class="local"><span title="Aston Villa">Aston Villa</span><img src="/img/aston.webp" alt="Aston Villa" title="Aston Villa"/></td>
  <td class="visitante"><img src="/img/leeds.webp" alt="Leeds Utd" title="Leeds Utd"/><span title="Leeds Utd">Leeds Utd</span></td>
  <td class="canales">
    <ul class="listaCanales">
      <li class="" title="DAZN (Ver en directo)"><a href="#">DAZN (Ver en directo)</a></li>
      <li class="canal-sin-enlace " title="M+ LALIGA (M54 O110)">M+ LALIGA (M54 O110)</li>
      <li class="canal-sin-enlace " title="LALIGA TV Hypermotion (M56 O120): VER PARTIDO">LALIGA TV Hypermotion (M56 O120): VER PARTIDO</li>
      <li class="canal-sin-enlace " title="M+ LALIGA (backup)">M+ LALIGA (backup)</li>
      <li class="canal-sin-enlace " title="Teledeporte">Teledeporte</li>
      <li class="colorRojo" title="DAZN App Gratis (Ver gratis)">DAZN App Gratis (Ver gratis)</li>
    </ul>
  </td>
</tr>
<tr>
  <td class="hora "> 15:00 </td>
  <td class="detalles ">
    <ul><li><div class="contenedorImgCompeticion">
      <img src="/img/ciclismo.webp" alt="Ciclismo" title="Ciclismo"/>
      <span class="ajusteDoslineas" title="Copa del Mundo Ciclocross">
        <a class="internalLink" href="#"><label title="Copa del Mundo Ciclocross">Copa del Mundo Ciclocross</label></a>
        <span title="Carrera femenina">Carrera femenina</span>
      </span>
    </div></li></ul>
  </td>
  <td class="eventoUnaColumna" colspan="2"><span class="eventoUnico">Gavere (Bélgica) <br/>Carrera femenina</span></td>
  <td class="canales"><ul class="listaCanales">
    <li class="canal-sin-enlace " title="M+ GOLF">M+ GOLF</li>
    <li class="canal-sin-enlace " title="Eurosport 1">Eurosport 1</li>
  </ul></td>
</tr>
<tr>
  <td class="hora "> 21:00 </td>
  <td class="detalles ">
    <ul><li><div class="contenedorImgCompeticion">
      <img src="/img/mma.webp" alt="Artes marciales" title="Artes marciales"/>
      <span class="ajusteDoslineas"><label title="UFC 300">UFC 300</label><span title="Prelims">Prelims</span></span>
    </div></li></ul>
  </td>
  <td class="local"><span title="Peleador Uno">Peleador Uno</span></td>
  <td class="visitante"><span title="Peleador Dos">Peleador Dos</span></td>
  <td class="canales"><ul class="listaCanales">
    <li class="canal-sin-enlace " title="MAX">MAX</li>
  </ul></td>
</tr>
<tr>
  <td class="hora "> 02:00 </td>
  <td class="detalles "><ul><li><div class="contenedorImgCompeticion">
    <img src="/img/baloncesto.webp" alt="Baloncesto" title="Baloncesto"/>
    <span class="ajusteDoslineas"><label title="NBA">NBA</label><span title="Liga Regular">Liga Regular</span></span>
  </div></li></ul></td>
  <td class="local"><span title="Minnesota Timberwolves">Minnesota Timberwolves</span></td>
  <td class="visitante"><span title="Oklahoma C. Thunder">Oklahoma C. Thunder</span></td>
  <td class="canales"><ul class="listaCanales">
    <li class="canal-sin-enlace " title="NBA League Pass">NBA League Pass</li>
  </ul></td>
</tr>
</tbody>
</table>
<table class="tablaPrincipal detalleVacio">
<tbody>
<tr class="cabeceraTabla"><td colspan="5">Mañana domingo, 27/12/2026</td></tr>
<tr>
  <td class="hora "> 16:00 </td>
  <td class="detalles "><ul><li><div class="contenedorImgCompeticion">
    <img src="/img/futbol.webp" alt="Fútbol" title="Fútbol"/>
    <span class="ajusteDoslineas"><label title="Premier League">Premier League</label><span title="Jornada 19">Jornada 19</span></span>
  </div></li></ul></td>
  <td class="local"><span title="Tottenham">Tottenham</span></td>
  <td class="visitante"><span title="Bournemouth">Bournemouth</span></td>
  <td class="canales"><ul class="listaCanales">
    <li class="canal-sin-enlace " title="DAZN 2 (M73)">DAZN 2 (M73)</li>
  </ul></td>
</tr>
</tbody>
</table>
</body></html>`

func TestEmbeddedLegacyEventChannelCatalogMapsCurrentSourceNames(t *testing.T) {
	catalog := eventChannelCatalogInstance()
	for _, tc := range []struct {
		raw, name string
		ok        bool
	}{
		{"M+ LALIGA (M54 O110)", "M+ LALIGA", true},
		{"M+ LALIGA HDR", "M+ LALIGA", true},
		{"M+ Deportes (63)", "M+ DEPORTES", true},
		{"M+ Liga de Campeones (M60 O115)", "M+ LIGA DE CAMPEONES", true},
		{"Movistar Plus+ (M8): VER PARTIDO", "M+ PLUS", true},
		{"DAZN LaLiga (M55 O113)", "DAZN LALIGA", true},
		{"LALIGA TV Hypermotion (M56 O120): VER PARTIDO", "LALIGA TV HYPERMOTION", true},
		{"LaLiga TV Bar", "LALIGA TV BAR", true},
		{"M+ Vamos (11 y 50)", "M+ VAMOS", true},
		{"DAZN 1 Bar (M148)", "DAZN 1 BAR", true},
		{"DAZN (Ver en directo)", "", false},
		{"NBA League Pass", "", false},
	} {
		channel, ok := catalog.mapSourceChannel(tc.raw)
		if ok != tc.ok || ok && channel.Name != tc.name {
			t.Errorf("mapSourceChannel(%q) = (%q, %v), want (%q, %v)", tc.raw, channel.Name, ok, tc.name, tc.ok)
		}
	}
	if len(catalog.sourceAliases) < 50 || len(catalog.groupNames) < 50 || len(catalog.providerPatterns) == 0 {
		t.Fatalf("embedded legacy catalog was not loaded: sources=%d groups=%d patterns=%d", len(catalog.sourceAliases), len(catalog.groupNames), len(catalog.providerPatterns))
	}
	if len(catalog.patterns) != 6 {
		t.Fatalf("legacy pattern variants = %d, want 6", len(catalog.patterns))
	}
}

func TestEventChannelKeyFoldsProviderPrefixesQualityAndAccents(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"ES| DAZN 1 FHD", "dazn 1"},
		{"ES: M+ LIGA DE CAMPEONES 1 HD RAW", "m liga de campeones 1"},
		{"ES - LALIGA TV Hypermotion UHD", "laliga tv hypermotion"},
		{"ES| M+ LALIGA TV 4K UHD RAW", "m laliga tv"},
		{"ES| M. LIGA DE CAMPEONES 1 ᴴᴰ", "m liga de campeones 1"},
		{"UK| TNT SPORTS 1 FHD", "tnt sports 1"},
		{"ES| LA 1 FHD", "la 1"},
		{"ES| M+ LALIGA HD [LIVEEVENT]", "m laliga"},
	} {
		if got := eventChannelKey(tc.raw); got != tc.want {
			t.Errorf("eventChannelKey(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestResolveEventProviderChannelsUsesLegacyAliasesAndProviderQuality(t *testing.T) {
	catalog := eventChannelCatalogInstance()
	candidate := func(id, title, category string) eventProviderCandidate {
		return eventProviderCandidate{item: CatalogItem{ID: id, Title: title, Kind: "live"}, categoryName: category}
	}
	resolvedVariants := catalog.resolveProviderChannelVariants([]eventProviderCandidate{
		candidate("10", "ES| DAZN 1 FHD", "ES Deportes"),
		candidate("11", "ES| DAZN 1 HD", "ES Deportes"),
		candidate("12", "ES| DAZN 1 SD", "ES Deportes"),
		candidate("21", "ES| M.LALIGA 1 FHD", "ES Deportes"),
		candidate("22", "ES| M+ LALIGA TV 4K UHD RAW", "ES Deportes"),
		candidate("30", "ES| M. LIGA DE CAMPEONES 1 HD", "ES Deportes"),
		candidate("31", "ES| M+ LIGA DE CAMPEONES 2 FHD", "ES Deportes"),
		candidate("40", "ES| LALIGA TV HYPERMOTION HD", "ES Deportes"),
		candidate("51", "ES| M.PLUS+ FHD", "ES Deportes"),
		candidate("50", "ES| MOVISTAR PLUS+ RAW", "ES Deportes"),
		candidate("60", "ES| M.DEPORTES 1 FHD [LIVEEVENT]", "ES Deportes"),
		candidate("70", "ES| M.GOLF FHD", "ES Deportes"),
		candidate("80", "ES| DAZN LALIGA HD", "ES Deportes"),
		candidate("110", "UK| TNT SPORTS 1 FHD", "UK Sports"),
		candidate("130", "Paramount+ UFC 300 PRELIMS EN ESPAÑOL", "PARAMOUNT+ PPV VIP"),
	})
	resolved := make(map[string]CatalogItem, len(resolvedVariants))
	for group, items := range resolvedVariants {
		if len(items) > 0 {
			resolved[group] = items[0]
		}
	}
	assertID := func(group, id string) {
		t.Helper()
		item, ok := resolved[eventChannelKey(group)]
		if !ok || item.ID != id {
			t.Errorf("resolved[%q] = (%q, %v), want id %q", group, item.ID, ok, id)
		}
	}
	assertVariantIDs := func(group string, ids ...string) {
		t.Helper()
		items := resolvedVariants[eventChannelKey(group)]
		if len(items) != len(ids) {
			t.Fatalf("variants[%q] count = %d, want %d: %+v", group, len(items), len(ids), items)
		}
		for index, id := range ids {
			if items[index].ID != id {
				t.Errorf("variants[%q][%d] = %q, want %q", group, index, items[index].ID, id)
			}
		}
	}
	assertID("DAZN 1", "10")
	assertVariantIDs("DAZN 1", "10", "11", "12")
	assertVariantIDs("M+ LALIGA", "22", "21")
	assertVariantIDs("M+ PLUS", "51", "50")
	assertID("M+ LALIGA", "22")
	assertID("M+ LIGA DE CAMPEONES", "30")
	assertID("M+ LIGA DE CAMPEONES 2", "31")
	assertID("LALIGA TV HYPERMOTION", "40")
	assertID("M+ PLUS", "51")
	assertID("M+ DEPORTES", "60")
	assertID("M+ GOLF", "70")
	assertID("DAZN LALIGA", "80")
	assertID("TNT SPORTS", "110")
	assertID("PARAMOUNT PRELIMS ES", "130")

	onlyHD := catalog.resolveProviderChannels([]eventProviderCandidate{candidate("11", "ES| DAZN 1 HD", "ES Deportes")})
	if item := onlyHD[eventChannelKey("DAZN 1")]; item.ID != "11" {
		t.Fatalf("single provider variant was not resolved: %+v", onlyHD)
	}
	duplicates := catalog.resolveProviderChannelVariants([]eventProviderCandidate{
		candidate("70", "ES| DAZN 1 FHD", "ES Deportes"),
		candidate("71", "ES| DAZN 1 FHD", "ES Deportes"),
	})
	if items := duplicates[eventChannelKey("DAZN 1")]; len(items) != 2 || items[0].ID != "70" || items[1].ID != "71" {
		t.Fatalf("duplicate provider entries were not preserved as selectable variants: %+v", items)
	}
}

func TestParseFutbolEnLaTVHTMLMapsEventsChannelsAndSkipsUnmappedRows(t *testing.T) {
	feed, err := parseFutbolEnLaTVHTML([]byte(eventsFixtureHTML))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if feed.Source != "futbolenlatv" || len(feed.Days) != 2 {
		t.Fatalf("unexpected feed header/days: source=%q days=%d", feed.Source, len(feed.Days))
	}
	first, second := feed.Days[0], feed.Days[1]
	if first.Date != "2026-12-26" || second.Date != "2026-12-27" || len(first.Events) != 3 || len(second.Events) != 1 {
		t.Fatalf("unexpected days/events: %#v", feed.Days)
	}
	match := first.Events[0]
	if match.Time != "13:30" || match.Sport != "Fútbol" || match.Competition != "Premier League" || match.CompetitionStage != "Jornada 18" || match.Teams != "Aston Villa vs Leeds Utd" {
		t.Fatalf("unexpected match event: %#v", match)
	}
	if len(match.Channels) != 2 || match.Channels[0].Name != "M+ LALIGA" || match.Channels[1].Name != "LALIGA TV HYPERMOTION" {
		t.Fatalf("unexpected match channels: %#v", match.Channels)
	}
	if match.ID == "" || len(match.ID) != 24 {
		t.Fatalf("unexpected event id %q", match.ID)
	}
	cycling := first.Events[1]
	if cycling.Time != "15:00" || cycling.Sport != "Ciclismo" || cycling.Competition != "Copa del Mundo Ciclocross" || cycling.Teams != "Gavere (Bélgica) Carrera femenina" {
		t.Fatalf("unexpected single-column event: %#v", cycling)
	}
	if len(cycling.Channels) != 1 || cycling.Channels[0].Name != "M+ GOLF" {
		t.Fatalf("unexpected cycling channels: %#v", cycling.Channels)
	}
	ufc := first.Events[2]
	if ufc.Competition != "UFC 300" || ufc.CompetitionStage != "Prelims" || len(ufc.Channels) < 3 {
		t.Fatalf("unexpected UFC event: %#v", ufc)
	}
	ufcGroups := map[string]bool{}
	for _, channel := range ufc.Channels {
		ufcGroups[channel.Name] = true
	}
	for _, required := range []string{"TNT SPORTS", "PARAMOUNT PRELIMS ES", "PARAMOUNT PRELIMS EN"} {
		if !ufcGroups[required] {
			t.Errorf("UFC manual channels missing %q: %#v", required, ufc.Channels)
		}
	}
	if second.Events[0].Teams != "Tottenham vs Bournemouth" || len(second.Events[0].Channels) != 1 || second.Events[0].Channels[0].Name != "DAZN 2" {
		t.Fatalf("unexpected second day event: %#v", second.Events[0])
	}
	for _, bucket := range []string{"DAZN (Ver en directo)", "DAZN App Gratis (Ver gratis)", "Teledeporte", "Eurosport 1", "MAX", "NBA League Pass"} {
		serialized, _ := json.Marshal(feed)
		if strings.Contains(string(serialized), bucket) {
			t.Errorf("unmapped/ad channel %q leaked into feed", bucket)
		}
	}
	if _, err := parseFutbolEnLaTVHTML([]byte("<html><body>sin tabla</body></html>")); !errors.Is(err, errEventsMalformed) {
		t.Fatalf("page without date table error = %v, want malformed", err)
	}
}

func TestSportsEventsEndpointResolvesProviderChannelsAndCachesFeed(t *testing.T) {
	// Use a fresh API with an in-memory source and provider catalog.
	var requestCount atomic.Int32
	a := New(Config{
		Origin:        "https://app.example",
		SessionSecret: []byte(strings.Repeat("s", 32)),
		IdentityKey:   []byte(strings.Repeat("k", 32)),
		EncryptionKey: []byte(strings.Repeat("e", 32)),
		AllowedHosts:  []string{"provider.example"},
		EventsURL:     "https://events.example/deporte",
		HTTPClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			requestCount.Add(1)
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/html; charset=utf-8"}}, Body: io.NopCloser(strings.NewReader(eventsFixtureHTML)), Request: r}, nil
		})},
		DisableBackgroundWorkers: true,
	})
	src := &source{ID: "events-source", UserID: "member", Kind: sourceKindXtream, Label: "Fuente de prueba", ExpiresAt: time.Now().Add(time.Hour)}
	a.private.mu.Lock()
	a.private.sources[src.ID] = src
	a.private.authorized[src.ID] = map[string]CatalogItem{
		"live:101": {ID: "101", Title: "ES| M+ LALIGA FHD", Kind: "live", CategoryID: "1", ContentKey: "key-101"},
		"live:104": {ID: "104", Title: "ES| M+ LALIGA HD", Kind: "live", CategoryID: "1", ContentKey: "key-104"},
		"live:102": {ID: "102", Title: "ES| LALIGA TV HYPERMOTION HD", Kind: "live", CategoryID: "1", ContentKey: "key-102"},
		"live:103": {ID: "103", Title: "ES| DAZN 2 FHD", Kind: "live", CategoryID: "1", ContentKey: "key-103"},
	}
	a.private.mu.Unlock()
	request := func() *httptest.ResponseRecorder {
		r := sessionRequest(http.MethodGet, "/api/v1/sources/events-source/events", "member", nil)
		r.SetPathValue("id", "events-source")
		w := httptest.NewRecorder()
		a.getSportsEvents(w, r)
		return w
	}
	first := request()
	if first.Code != http.StatusOK || first.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("events endpoint failed: %d %q %s", first.Code, first.Header().Get("Cache-Control"), first.Body.String())
	}
	var payload sportsEventsResponse
	if err := json.Unmarshal(first.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode events response: %v", err)
	}
	if payload.Source != "futbolenlatv" || len(payload.Days) != 2 || payload.FetchedAt.IsZero() || payload.ExpiresAt.IsZero() {
		t.Fatalf("unexpected events response: %#v", payload)
	}
	matchChannels := payload.Days[0].Events[0].Channels
	if len(matchChannels) != 2 || matchChannels[0].Provider == nil || matchChannels[0].Provider.ID != "101" || matchChannels[1].Provider == nil || matchChannels[1].Provider.ID != "102" {
		t.Fatalf("provider mapping failed for football event: %#v", matchChannels)
	}
	if variants := matchChannels[0].Variants; len(variants) != 2 || variants[0].ID != "101" || variants[1].ID != "104" {
		t.Fatalf("provider channel variants were not returned sorted: %#v", variants)
	}
	unresolved := payload.Days[0].Events[1].Channels
	if len(unresolved) != 1 || unresolved[0].Provider != nil || unresolved[0].Name != "M+ GOLF" {
		t.Fatalf("unexpected unresolved channel: %#v", unresolved)
	}
	if payload.Days[1].Events[0].Channels[0].Provider == nil || payload.Days[1].Events[0].Channels[0].Provider.ID != "103" {
		t.Fatalf("day two provider mapping failed: %#v", payload.Days[1].Events[0].Channels)
	}
	second := request()
	if second.Code != http.StatusOK {
		t.Fatalf("cached events request failed: %d %s", second.Code, second.Body.String())
	}
	if requestCount.Load() != 1 {
		t.Fatalf("events feed fetched %d times, want 1 while cache is fresh", requestCount.Load())
	}
}

func TestEventsServiceKeepsStaleFeedOnUpstreamFailure(t *testing.T) {
	var fail atomic.Bool
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if fail.Load() {
			return nil, errors.New("upstream down")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/html; charset=utf-8"}}, Body: io.NopCloser(strings.NewReader(eventsFixtureHTML)), Request: r}, nil
	})}
	service := newEventsService(Config{EventsURL: "https://events.example/deporte", HTTPClient: client})
	feed, fetchedAt, _, stale, err := service.get(context.Background())
	if err != nil || stale || len(feed.Days) != 2 || fetchedAt.IsZero() {
		t.Fatalf("initial events get: feed=%+v stale=%v err=%v", feed, stale, err)
	}
	service.mu.Lock()
	service.cached.expiresAt = time.Now().Add(-time.Second)
	service.mu.Unlock()
	fail.Store(true)
	feed, fetchedAt, _, stale, err = service.get(context.Background())
	if err != nil || !stale || len(feed.Days) != 2 || !fetchedAt.Equal(service.cached.fetchedAt) {
		t.Fatalf("stale fallback failed: stale=%v feed-days=%d err=%v", stale, len(feed.Days), err)
	}
	service.mu.Lock()
	service.cached.staleUntil = time.Now().Add(-time.Second)
	service.failureUntil = time.Time{}
	service.mu.Unlock()
	if _, _, _, _, err = service.get(context.Background()); !errors.Is(err, errEventsUnavailable) {
		t.Fatalf("expired stale feed error = %v, want unavailable", err)
	}
}
