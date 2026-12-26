package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSafeGuideDescriptionCollapsesWhitespaceAndDropsControls(t *testing.T) {
	if got := safeGuideDescription("  Hola\u0000   mundo\n\tdesde  "); got != "Hola mundo desde" {
		t.Fatalf("safeGuideDescription = %q", got)
	}
	long := strings.Repeat("á", guideDescriptionRuneLimit+10)
	if got := safeGuideDescription(long); len([]rune(got)) != guideDescriptionRuneLimit {
		t.Fatalf("description not capped: %d", len([]rune(got)))
	}
}

func TestParseLiveGuideAcceptsOversizedPanelResponseAndTrimsPrograms(t *testing.T) {
	base := time.Now().Add(-time.Hour).Truncate(time.Minute)
	list := make([]any, 0, 60)
	for index := 0; index < 60; index++ {
		start := base.Add(time.Duration(index) * 10 * time.Minute).Unix()
		list = append(list, map[string]any{
			"title":           fmt.Sprintf("Programa %d", index),
			"start_timestamp": fmt.Sprint(start),
			"stop_timestamp":  fmt.Sprint(start + 600),
		})
	}
	guide := parseLiveGuide(map[string]any{"epg_listings": list}, time.Now())
	if guide.Status != "ready" || guide.Current == nil {
		t.Fatalf("oversized guide was rejected instead of trimmed: %#v", guide)
	}
	if len(guide.Programs) == 0 || len(guide.Programs) > guideMaxEntries {
		t.Fatalf("oversized guide programs not capped: %d", len(guide.Programs))
	}
	tooMany := make([]any, guideParseHardLimit+1)
	for index := range tooMany {
		tooMany[index] = list[0]
	}
	if rejected := parseLiveGuide(map[string]any{"epg_listings": tooMany}, time.Now()); rejected.Status != "unavailable" {
		t.Fatalf("abusive guide size was not rejected: %#v", rejected.Status)
	}
}

func TestLiveGuideFallsBackToSimpleDataTableAndCapsPrograms(t *testing.T) {
	var shortCalls, tableCalls atomic.Int32
	base := time.Now().Add(-2 * time.Hour).Truncate(time.Hour)
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Query().Get("action") {
		case "get_short_epg":
			shortCalls.Add(1)
			return jsonResponse(200, `{"epg_listings":[]}`), nil
		case "get_simple_data_table":
			tableCalls.Add(1)
			entries := make([]string, 0, 40)
			for index := 0; index < 40; index++ {
				start := base.Add(time.Duration(index) * 30 * time.Minute).Unix()
				entries = append(entries, fmt.Sprintf(`{"title":"Programa %d","start_timestamp":"%d","stop_timestamp":"%d"}`, index, start, start+1800))
			}
			return jsonResponse(200, `{"epg_listings":[`+strings.Join(entries, ",")+`]}`), nil
		default:
			t.Fatalf("unexpected provider action %q", r.URL.Query().Get("action"))
			return nil, nil
		}
	})}
	a := testAPI(client)
	src := &source{ID: "source-table", UserID: "member", AccountKey: "acct-table", Base: "https://provider.example", Username: "u", Password: "p", ExpiresAt: time.Now().Add(time.Hour)}
	a.private.sources[src.ID] = src
	a.private.authorized[src.ID] = map[string]CatalogItem{"live:200": {ID: "200", Kind: "live", Title: "Canal"}}
	r := sessionRequest(http.MethodGet, "/api/v1/sources/source-table/live/200/guide", "member", nil)
	r.SetPathValue("id", "source-table")
	r.SetPathValue("itemId", "200")
	w := httptest.NewRecorder()
	a.getLiveGuide(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("guide fallback failed: %d %s", w.Code, w.Body.String())
	}
	var payload liveGuide
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode guide: %v", err)
	}
	if payload.Status != "ready" || payload.Current == nil || payload.Next == nil {
		t.Fatalf("fallback did not resolve current/next: %#v", payload)
	}
	if len(payload.Programs) == 0 || len(payload.Programs) > guideMaxEntries {
		t.Fatalf("fallback programs were not capped near now: %d", len(payload.Programs))
	}
	if shortCalls.Load() != 1 || tableCalls.Load() != 1 {
		t.Fatalf("unexpected provider call counts short=%d table=%d", shortCalls.Load(), tableCalls.Load())
	}
}

func TestLiveGuideBatchReturnsCachedGuidesAndBoundsProviderCalls(t *testing.T) {
	var calls atomic.Int32
	start := time.Now().Add(-10 * time.Minute).Unix()
	end := time.Now().Add(50 * time.Minute).Unix()
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("action") != "get_short_epg" {
			t.Fatalf("unexpected provider action %q", r.URL.Query().Get("action"))
		}
		calls.Add(1)
		channel := r.URL.Query().Get("stream_id")
		return jsonResponse(200, fmt.Sprintf(`{"epg_listings":[{"title":"Programa %s","start_timestamp":"%d","stop_timestamp":"%d"},{"title":"Siguiente %s","start_timestamp":"%d","stop_timestamp":"%d"}]}`, channel, start, end, channel, end, end+3600)), nil
	})}
	a := testAPI(client)
	src := &source{ID: "source-guides", UserID: "member", AccountKey: "acct", Base: "https://provider.example", Username: "u", Password: "p", ExpiresAt: time.Now().Add(time.Hour)}
	a.private.sources[src.ID] = src
	a.private.authorized[src.ID] = map[string]CatalogItem{
		"live:101": {ID: "101", Kind: "live", Title: "Uno"},
		"live:102": {ID: "102", Kind: "live", Title: "Dos"},
		"live:103": {ID: "103", Kind: "live", Title: "Tres"},
	}
	request := func(ids string) *httptest.ResponseRecorder {
		r := sessionRequest(http.MethodGet, "/api/v1/sources/source-guides/live/guides?ids="+ids, "member", nil)
		r.SetPathValue("id", "source-guides")
		w := httptest.NewRecorder()
		a.getLiveGuidesBatch(w, r)
		return w
	}

	first := request("101,102,102")
	if first.Code != http.StatusOK {
		t.Fatalf("batch guide failed: %d %s", first.Code, first.Body.String())
	}
	var payload liveGuideBatch
	if err := json.Unmarshal(first.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode batch guide: %v", err)
	}
	if len(payload.Guides) != 2 || payload.Guides["101"].Status != "ready" || payload.Guides["102"].Current == nil || len(payload.Guides["101"].Programs) != 2 || payload.Guides["101"].Next == nil {
		t.Fatalf("unexpected batch guide payload: %#v", payload)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected two provider lookups after deduplicating ids, got %d", calls.Load())
	}

	second := request("101,102")
	if second.Code != http.StatusOK {
		t.Fatalf("cached batch guide failed: %d", second.Code)
	}
	var cached liveGuideBatch
	if err := json.Unmarshal(second.Body.Bytes(), &cached); err != nil || len(cached.Guides) != 2 {
		t.Fatalf("cached batch guide was not served: %v %#v", err, cached)
	}
	if calls.Load() != 2 {
		t.Fatalf("cached guides triggered provider lookups: %d", calls.Load())
	}

	for _, invalid := range []string{"", "abc", "101,abc", "101,,102", "101;102"} {
		if response := request(invalid); response.Code != http.StatusBadRequest {
			t.Fatalf("invalid ids %q were accepted: %d %s", invalid, response.Code, response.Body.String())
		}
	}

	// A channel that is not authorized for the active source is omitted.
	partial := request("101,999,103")
	var partialPayload liveGuideBatch
	if partial.Code != http.StatusOK || json.Unmarshal(partial.Body.Bytes(), &partialPayload) != nil || len(partialPayload.Guides) != 2 || partialPayload.Guides["999"].Status != "" {
		t.Fatalf("unexpected partial batch: %d %#v", partial.Code, partialPayload)
	}
}
