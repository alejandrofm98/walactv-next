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

func TestMergeDuplicateProgressItemsDoesNotMergeDistinctEpisodes(t *testing.T) {
	now := time.Now().UTC()
	newer := map[string]any{
		"progressId": "episode:imdb:tt9140554:s02e06", "contentKey": "", "title": "Loki · T02E06 · Glorioso propósito",
		"catalogTitle": "ES - Loki (2021)", "kind": "episode", "resolutionStatus": "unavailable",
		"updatedAt": now, "identityKeys": []string{"imdb:tt9140554:s02e06", "tmdb:84958:s02e06"},
	}
	older := map[string]any{
		"progressId": "local:s01e01", "contentKey": "local-key-s01e01", "title": "ES - Loki - S01E01 - Glorioso propósito",
		"catalogTitle": "ES - Loki (2021)", "kind": "episode", "resolutionStatus": "exact",
		"destination": map[string]any{"sourceId": "source", "itemId": "episode-1", "seriesId": "series", "season": 1, "episode": 1},
		"updatedAt":   now.Add(-time.Hour),
	}
	items := []map[string]any{newer, older}
	sortProgressItems(items)
	workKeys := map[int][]string{0: {"imdb:tt9140554", "tmdb:84958"}, 1: {"imdb:tt9140554", "tmdb:84958"}}
	got := mergeDuplicateProgressItems(items, workKeys)
	if len(got) != 2 {
		t.Fatalf("different episodes of the same series were merged: %#v", got)
	}
	if got[0]["progressId"] != "episode:imdb:tt9140554:s02e06" || got[1]["contentKey"] != "local-key-s01e01" {
		t.Fatalf("unexpected episode items: %#v", got)
	}
}

func TestMergeDuplicateProgressItemsUsesExactPresentationIdentityFallback(t *testing.T) {
	now := time.Now().UTC()
	remote := map[string]any{
		"progressId": "movie:imdb:tt8337290", "contentKey": "", "title": "Absolution",
		"catalogTitle": "EN - Absolution  (2024)", "kind": "movie", "resolutionStatus": "unavailable",
		"updatedAt": now, "identityKeys": []string{"imdb:tt8337290", "tmdb:974453"},
	}
	local := map[string]any{
		"progressId": "local:stale", "contentKey": "stale-key", "title": "Absolution (2024)",
		"catalogTitle": "Absolution (2024)", "kind": "movie", "resolutionStatus": "exact",
		"destination": map[string]any{"sourceId": "source", "itemId": "movie-1"},
		"updatedAt":   now.Add(-time.Hour),
	}
	items := []map[string]any{remote, local}
	sortProgressItems(items)
	got := mergeDuplicateProgressItems(items, map[int][]string{})
	if len(got) != 1 {
		t.Fatalf("exact title/year duplicate was not merged: %#v", got)
	}
	if got[0]["progressId"] != "movie:imdb:tt8337290" {
		t.Fatalf("newest progress was not kept: %#v", got[0])
	}
	if got[0]["contentKey"] != "stale-key" || got[0]["resolutionStatus"] != "exact" {
		t.Fatalf("exact destination/action data was not adopted: %#v", got[0])
	}
	if _, ok := got[0]["destination"].(map[string]any); !ok {
		t.Fatalf("exact destination was not preserved: %#v", got[0])
	}
}

func TestMergeDuplicateProgressItemsKeepsRemakesAndUnknownYearsSeparate(t *testing.T) {
	now := time.Now().UTC()
	first := map[string]any{
		"progressId": "movie:imdb:tt0087182", "contentKey": "", "title": "Dune",
		"catalogTitle": "ES - Dune (1984)", "kind": "movie", "resolutionStatus": "unavailable", "updatedAt": now,
	}
	second := map[string]any{
		"progressId": "movie:imdb:tt1160419", "contentKey": "", "title": "Dune",
		"catalogTitle": "ES - Dune (2021)", "kind": "movie", "resolutionStatus": "unavailable", "updatedAt": now.Add(-time.Hour),
	}
	unknown := map[string]any{
		"progressId": "movie:unknown", "contentKey": "", "title": "Dune", "catalogTitle": "Dune",
		"kind": "movie", "resolutionStatus": "unavailable", "updatedAt": now.Add(-2 * time.Hour),
	}
	items := []map[string]any{first, second, unknown}
	sortProgressItems(items)
	got := mergeDuplicateProgressItems(items, map[int][]string{})
	if len(got) != 3 {
		t.Fatalf("remakes or yearless entries were collapsed: %#v", got)
	}
}

func TestIdentityResolutionStaleDetectsNormalizationChangeWithoutLoop(t *testing.T) {
	title := "ES - Dexter (2006) (US)"
	year := 2006
	x := identityCatalogRow{id: "32849", title: title, year: &year}
	x.searchTitle, x.searchYear, x.yearConflict = prepareIdentitySearch(title, &year)
	fingerprint := metadataFingerprint(title, &year, nil, nil)
	desired := identityNormalizationKey(x)
	now := time.Now()
	future := now.Add(time.Hour)
	externalTrue, externalFalse := true, false
	unresolved := "unresolved"
	resolved := "resolved"
	oldKey := "v2:old-normalization"
	if !identityResolutionStale(true, &fingerprint, &unresolved, &oldKey, &future, &externalFalse, x, now) {
		t.Fatal("changed normalization key did not invalidate a cached unresolved decision")
	}
	if identityResolutionStale(true, &fingerprint, &unresolved, &desired, &future, &externalFalse, x, now) {
		t.Fatal("matching negative decision would retry in a loop")
	}
	if !identityResolutionStale(false, nil, nil, nil, nil, nil, x, now) {
		t.Fatal("missing resolution was not considered stale")
	}
	if !identityResolutionStale(true, &fingerprint, &resolved, &desired, &future, &externalFalse, x, now) {
		t.Fatal("resolved row without external verification was not reconsidered")
	}
	if identityResolutionStale(true, &fingerprint, &resolved, &desired, &future, &externalTrue, x, now) {
		t.Fatal("verified resolved row was incorrectly invalidated")
	}
	expired := now.Add(-time.Hour)
	if !identityResolutionStale(true, &fingerprint, &resolved, &desired, &expired, &externalTrue, x, now) {
		t.Fatal("expired resolution was not considered stale")
	}
	otherFingerprint := "different"
	if !identityResolutionStale(true, &otherFingerprint, &resolved, &desired, &future, &externalTrue, x, now) {
		t.Fatal("catalog fingerprint change was not considered stale")
	}
}

func TestAttachProgressIdentityKeysAddsMovieAndExactEpisodeAliases(t *testing.T) {
	movie := map[string]any{"kind": "movie"}
	attachProgressIdentityKeys([]map[string]any{movie}, map[int][]string{0: {"imdb:tt8337290", "tmdb:974453"}})
	movieKeys := identityKeysOf(movie)
	if len(movieKeys) != 2 || movieKeys[0] != "imdb:tt8337290" || movieKeys[1] != "tmdb:974453" {
		t.Fatalf("movie identity keys = %v", movieKeys)
	}

	episode := map[string]any{
		"kind": "episode", "identityKeys": []string{"imdb:tt0773262:s01e01"},
		"destination": map[string]any{"season": 2, "episode": 6},
	}
	attachProgressIdentityKeys([]map[string]any{episode}, map[int][]string{0: {"imdb:tt0773262", "tmdb:1405"}})
	episodeKeys := identityKeysOf(episode)
	want := []string{"imdb:tt0773262:s01e01", "imdb:tt0773262:s02e06", "tmdb:1405:s02e06"}
	if len(episodeKeys) != len(want) {
		t.Fatalf("episode identity keys = %v, want %v", episodeKeys, want)
	}
	for i := range want {
		if episodeKeys[i] != want[i] {
			t.Fatalf("episode identity keys = %v, want %v", episodeKeys, want)
		}
	}
	if episode["contentKey"] != nil {
		t.Fatalf("identity attachment changed unrelated fields: %#v", episode)
	}
}

func TestProgressIdentityTargetUsesRegionalTitleAndEpisodeCoordinates(t *testing.T) {
	movie := map[string]any{"kind": "movie", "title": "ES - Allen (2026)", "source": "local"}
	target, ok := progressIdentityTargetFor(movie)
	if !ok || target.kind != "movie" || target.title != "allen" || target.year == nil || *target.year != 2026 {
		t.Fatalf("movie target = %+v ok=%v", target, ok)
	}
	episode := map[string]any{"kind": "episode", "title": "ES - Dexter (2006) (US) - S01E01 - Piloto", "source": "local"}
	target, ok = progressIdentityTargetFor(episode)
	if !ok || target.kind != "series" || target.title != "dexter" || target.year == nil || *target.year != 2006 || target.season != 1 || target.episode != 1 {
		t.Fatalf("episode target = %+v ok=%v", target, ok)
	}
	remoteEpisode := map[string]any{"kind": "episode", "title": "A Wild Last Boss Appeared! · T01E01 · Inicio", "catalogTitle": "A Wild Last Boss Appeared!"}
	target, ok = progressIdentityTargetFor(remoteEpisode)
	if !ok || target.kind != "series" || target.title != "a wild last boss appeared!" || target.season != 1 || target.episode != 1 {
		t.Fatalf("remote episode target = %+v ok=%v", target, ok)
	}
}
