package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMediaProxyRenewsPlaybackLeaseOnAuthorizedMediaRequest(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"video/mp2t"}},
			Body:       io.NopCloser(strings.NewReader("segment-bytes")),
			Request:    r,
		}, nil
	})}
	a := testAPI(client)
	now := time.Now()
	src := &source{ID: "s", UserID: "member", ExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(time.Hour)}
	p := &playback{
		ID: "p", UserID: "member", SourceID: src.ID, Kind: "live", ItemID: "1",
		Format: "file", RootAsset: "asset", ExpiresAt: now.Add(5 * time.Second),
		Assets: map[string]string{"asset": "https://provider.example/live/user/pass/1.ts"},
		Ctx:    context.Background(),
	}
	a.private.sources[src.ID], a.private.playbacks[p.ID] = src, p
	req := sessionRequest(http.MethodGet, "/api/v1/media/p/asset", "member", nil)
	req.SetPathValue("playback", p.ID)
	req.SetPathValue("asset", "asset")
	resp := httptest.NewRecorder()
	a.proxyMedia(resp, req)
	if resp.Code != http.StatusOK || resp.Body.String() != "segment-bytes" {
		t.Fatalf("media request failed: %d %q", resp.Code, resp.Body.String())
	}
	if !p.ExpiresAt.After(now.Add(playbackLeaseDuration - time.Second)) {
		t.Fatalf("media request did not renew playback lease: %s", p.ExpiresAt)
	}
}

func TestLiveHealthTrackerCoalescesHidesRecoversAndSuppressesGlobalOutage(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	tracker := newLiveHealthTracker()
	tracker.now = func() time.Time { return now }
	tracker.recordFailure("source", "1", diagnosticTimeout)
	tracker.recordFailure("source", "1", diagnosticTimeout)
	if _, hidden := tracker.hiddenSet("source")["1"]; hidden {
		t.Fatal("a single burst of failures hid the channel")
	}
	now = now.Add(liveHealthFailureCoalesce + time.Second)
	tracker.recordFailure("source", "1", diagnosticTimeout)
	if _, hidden := tracker.hiddenSet("source")["1"]; !hidden {
		t.Fatal("second separated failure did not quarantine the channel")
	}
	tracker.recordSuccess("source", "1")
	if _, hidden := tracker.hiddenSet("source")["1"]; hidden {
		t.Fatal("successful media segment did not clear quarantine")
	}

	now = now.Add(time.Minute)
	for i := 0; i < liveHealthOutageDistinct; i++ {
		tracker.recordFailure("outage", "c"+string(rune('a'+i)), diagnosticUpstreamStatus)
	}
	now = now.Add(liveHealthFailureCoalesce + time.Second)
	for i := 0; i < liveHealthOutageDistinct; i++ {
		tracker.recordFailure("outage", "c"+string(rune('a'+i)), diagnosticUpstreamStatus)
	}
	if hidden := tracker.hiddenSet("outage"); len(hidden) != 0 {
		t.Fatalf("global outage hid individual channels: %v", hidden)
	}
}

func TestLiveHealthProxyCountsConfirmedFailuresAndOnlySegmentSuccessClears(t *testing.T) {
	status := http.StatusBadGateway
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, ".m3u8") {
			if status == http.StatusOK {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/vnd.apple.mpegurl"}},
					Body:       io.NopCloser(strings.NewReader("#EXTM3U\n#EXTINF:4,\nseg.ts\n")),
					Request:    r,
				}, nil
			}
			return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("down")), Request: r}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"video/mp2t"}},
			Body:       io.NopCloser(strings.NewReader("segment")),
			Request:    r,
		}, nil
	})}
	now := time.Now().UTC().Add(time.Minute)
	a := testAPI(client)
	a.private.liveHealth.now = func() time.Time { return now }
	src := &source{ID: "s", UserID: "member", ExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(time.Hour)}
	p := &playback{
		ID: "p", UserID: "member", SourceID: src.ID, Kind: "live", ItemID: "7",
		Format: "hls", RootAsset: "manifest", ExpiresAt: now.Add(time.Hour),
		Assets: map[string]string{
			"manifest": "https://provider.example/live/u/p/7.m3u8",
			"segment":  "https://provider.example/live/u/p/seg.ts",
		},
		AssetByURL: map[string]string{}, AssetUsed: map[string]time.Time{}, Ctx: context.Background(),
	}
	a.private.sources[src.ID], a.private.playbacks[p.ID] = src, p
	request := func(asset string) *httptest.ResponseRecorder {
		req := sessionRequest(http.MethodGet, "/api/v1/media/p/"+asset, "member", nil)
		req.SetPathValue("playback", p.ID)
		req.SetPathValue("asset", asset)
		w := httptest.NewRecorder()
		a.proxyMedia(w, req)
		return w
	}
	if failed := request("manifest"); failed.Code != http.StatusBadGateway {
		t.Fatalf("expected upstream failure, got %d %q", failed.Code, failed.Body.String())
	}
	now = now.Add(liveHealthFailureCoalesce + time.Second)
	if failed := request("manifest"); failed.Code != http.StatusBadGateway {
		t.Fatalf("expected second upstream failure, got %d %q", failed.Code, failed.Body.String())
	}
	if _, hidden := a.private.liveHealth.hiddenSet(src.ID)["7"]; !hidden {
		t.Fatal("repeated confirmed upstream failures did not hide the live channel")
	}
	status = http.StatusOK
	if manifest := request("manifest"); manifest.Code != http.StatusOK {
		t.Fatalf("manifest fetch failed: %d %q", manifest.Code, manifest.Body.String())
	}
	if _, hidden := a.private.liveHealth.hiddenSet(src.ID)["7"]; !hidden {
		t.Fatal("a manifest-only success cleared the quarantine before a segment played")
	}
	if segment := request("segment"); segment.Code != http.StatusOK || segment.Body.String() != "segment" {
		t.Fatalf("segment fetch failed: %d %q", segment.Code, segment.Body.String())
	}
	if _, hidden := a.private.liveHealth.hiddenSet(src.ID)["7"]; hidden {
		t.Fatal("successful segment did not clear the live channel quarantine")
	}
}

func TestApplyLiveItemHealthFiltersAndMarksVariants(t *testing.T) {
	items := []CatalogItem{
		{ID: "1", Kind: "live", Title: "Uno"},
		{ID: "2", Kind: "live", Title: "Dos", Variants: []CatalogItem{{ID: "2", Kind: "live"}, {ID: "3", Kind: "live"}}},
		{ID: "3", Kind: "live", Title: "Tres"},
	}
	hidden := map[string]struct{}{"1": {}, "3": {}}
	filtered := applyLiveItemHealth(append([]CatalogItem(nil), items...), hidden, false)
	if len(filtered) != 1 || filtered[0].ID != "2" || len(filtered[0].Variants) != 1 || filtered[0].Variants[0].ID != "2" {
		t.Fatalf("hidden live items were not excluded: %+v", filtered)
	}
	marked := applyLiveItemHealth(append([]CatalogItem(nil), items...), hidden, true)
	if len(marked) != 3 || marked[0].Health != "degraded" || marked[1].Health != "" || marked[1].Variants[1].Health != "degraded" {
		t.Fatalf("degraded live items were not marked: %+v", marked)
	}
}
