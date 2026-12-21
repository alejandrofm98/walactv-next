package api

import (
	"testing"
	"time"
)

func TestProgressWorkKeyFromIdentityStripsEpisodeButKeepsMovie(t *testing.T) {
	cases := map[string]string{
		"imdb:tt9140554:s01e01": "imdb:tt9140554",
		"tmdb:84958:s02e06":     "tmdb:84958",
		"imdb:tt8337290":        "imdb:tt8337290",
		"tmdb:974453":           "tmdb:974453",
		"title:something":       "",
		"imdb:":                 "",
	}
	for input, want := range cases {
		if got := progressWorkKeyFromIdentity(input); got != want {
			t.Errorf("progressWorkKeyFromIdentity(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSameTraktWorkAllowsFormatVersionsButDetectsConflicts(t *testing.T) {
	tmdbA, tmdbB := int64(603), int64(604)
	base := &traktMediaIdentity{IMDbID: "tt0133093", TMDBID: &tmdbA}
	version := &traktMediaIdentity{IMDbID: "tt0133093", TMDBID: &tmdbA}
	if !sameTraktWork(base, version) {
		t.Fatal("different IPTV versions with the same verified identity must not be ambiguous")
	}
	providerOnly := &traktMediaIdentity{IMDbID: "tt0133093"}
	if !sameTraktWork(base, providerOnly) {
		t.Fatal("provider IMDb match without TMDB must remain compatible")
	}
	if sameTraktWork(base, &traktMediaIdentity{IMDbID: "tt0133093", TMDBID: &tmdbB}) {
		t.Fatal("contradictory TMDB identities must be detected")
	}
	if sameTraktWork(base, &traktMediaIdentity{IMDbID: "tt9999999", TMDBID: &tmdbA}) {
		t.Fatal("contradictory IMDb identities must be detected")
	}
}

func TestMergeDuplicateProgressItemsKeepsNewestAndReusesDisplayMetadata(t *testing.T) {
	now := time.Now().UTC()
	newer := map[string]any{
		"progressId": "episode:imdb:tt9140554:s02e06", "contentKey": "", "title": "Loki · T02E06 · Glorioso propósito",
		"catalogTitle": "Loki · T02E06 · Glorioso propósito", "kind": "episode", "resolutionStatus": "unavailable",
		"updatedAt": now, "identityKeys": []string{"imdb:tt9140554:s02e06", "tmdb:84958:s02e06"},
	}
	older := map[string]any{
		"progressId": "local:abc", "contentKey": "local-key", "title": "ES - Loki - S02E06 - Glorioso propósito",
		"catalogTitle": "ES - Loki", "kind": "episode", "resolutionStatus": "exact",
		"destination": map[string]any{"sourceId": "source", "itemId": "episode", "seriesId": "series", "season": 2, "episode": 6},
		"posterUrl":   "https://image.tmdb.org/loki.jpg", "backdropUrl": "https://image.tmdb.org/loki-bg.jpg",
		"updatedAt": now.Add(-time.Hour),
	}
	other := map[string]any{
		"progressId": "movie:imdb:tt8337290", "contentKey": "", "title": "Absolution", "catalogTitle": "Absolution",
		"kind": "movie", "resolutionStatus": "unavailable", "updatedAt": now.Add(-2 * time.Hour),
		"identityKeys": []string{"imdb:tt8337290", "tmdb:974453"},
	}
	items := []map[string]any{newer, other, older}
	sortProgressItems(items)
	workKeys := map[int][]string{
		0: {"imdb:tt9140554", "tmdb:84958"},
		1: {"imdb:tt9140554", "tmdb:84958"},
		2: {"imdb:tt8337290", "tmdb:974453"},
	}
	got := mergeDuplicateProgressItems(items, workKeys)
	if len(got) != 2 {
		t.Fatalf("expected 2 unique works, got %d: %#v", len(got), got)
	}
	if got[0]["progressId"] != "episode:imdb:tt9140554:s02e06" {
		t.Fatalf("newest progress was not kept: %#v", got[0])
	}
	if got[0]["contentKey"] != "local-key" || got[0]["posterUrl"] != "https://image.tmdb.org/loki.jpg" {
		t.Fatalf("display/action metadata was not merged from duplicate: %#v", got[0])
	}
	if got[0]["resolutionStatus"] != "exact" {
		t.Fatalf("resolved destination status was not merged: %#v", got[0])
	}
	if got[0]["catalogTitle"] != "ES - Loki" {
		t.Fatalf("series title should replace duplicate episode title: %#v", got[0]["catalogTitle"])
	}
	if got[1]["progressId"] != "movie:imdb:tt8337290" {
		t.Fatalf("unrelated work was reordered or removed: %#v", got[1])
	}
}
