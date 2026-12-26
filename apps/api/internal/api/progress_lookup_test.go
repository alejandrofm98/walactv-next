package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestResolveEpisodeDestinationsUsesStoredContentKeyWithoutHMACFallback(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-stored-episode-key"
	seedProgressTestCatalog(t, f, sourceID)
	seriesTitle := "4K-D+ - Loki (US)"
	year := 2021
	tmdb := int64(84958)
	fingerprint := metadataFingerprint(seriesTitle, &year, &tmdb, nil)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,1,'series','13563',$2,'4k d loki us','cat','es-es','',$3,2021,84958)`, sourceID, seriesTitle, strings.Repeat("9", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,canonical_year,search_key,external_ids_checked)
		VALUES($1,$2,'series','13563',$3,'resolved',84958,now(),now()+interval '1 hour',2021,'v2:loki',true)`, f.userID, sourceID, fingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,tmdb_id,state,next_attempt_at)
		VALUES($1,'series','13563',1,$2,2021,84958,'complete',now()+interval '1 hour')`, sourceID, seriesTitle); err != nil {
		t.Fatal(err)
	}
	key := stableContentKey(f.api.cfg.IdentityKey, "fixture-account", "episode", "778899")
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_episode_resolutions(user_id,source_id,series_item_id,episode_item_id,fingerprint,parent_fingerprint,generation,tmdb_series_id,season_number,episode_number,imdb_id,state,automatic_content_fingerprint,content_key)
		VALUES($1,$2,'13563','778899','ep-fp',$3,1,84958,2,6,'tt1000002','resolved','auto-fp',$4)`, f.userID, sourceID, fingerprint, key); err != nil {
		t.Fatal(err)
	}
	f.api.cfg.IdentityKey = nil
	destinations, err := f.api.resolveEpisodeDestinations(ctx, f.userID, []string{key, strings.Repeat("0", 64)})
	if err != nil {
		t.Fatal(err)
	}
	destination := destinations[key]
	if destination == nil || destination["sourceId"] != sourceID || destination["itemId"] != "778899" || destination["seriesId"] != "13563" || destination["season"] != 2 || destination["episode"] != 6 {
		t.Fatalf("stored episode content key did not resolve: %#v", destination)
	}
	if len(destinations) != 1 {
		t.Fatalf("unexpected destinations for unknown key: %#v", destinations)
	}
}

func TestBackfillEpisodeContentKeysFillsLegacyRows(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-backfill-episode-key"
	seedProgressTestCatalog(t, f, sourceID)
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_episode_resolutions(user_id,source_id,series_item_id,episode_item_id,fingerprint,parent_fingerprint,generation,tmdb_series_id,season_number,episode_number,state)
		VALUES($1,$2,'13563','778899','ep-fp','parent-fp',1,84958,2,6,'resolved')`, f.userID, sourceID); err != nil {
		t.Fatal(err)
	}
	f.api.backfillEpisodeContentKeys(ctx)
	want := stableContentKey(f.api.cfg.IdentityKey, "fixture-account", "episode", "778899")
	var got string
	if err := f.pool.QueryRow(ctx, `SELECT content_key FROM tmdb_episode_resolutions WHERE user_id=$1 AND source_id=$2 AND series_item_id='13563' AND episode_item_id='778899'`, f.userID, sourceID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("backfilled content_key=%q, want %q", got, want)
	}
}

func TestMatchTraktMovieProgressUsesVerifiedResolutionAndProviderFallback(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-trakt-movie-match"
	seedProgressTestCatalog(t, f, sourceID)
	title := "EN - Absolution (2024)"
	year := 2024
	tmdb := int64(974453)
	fingerprint := metadataFingerprint(title, &year, &tmdb, nil)
	resolvedKey := strings.Repeat("a", 64)
	providerKey := strings.Repeat("b", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id,imdb_id)
		VALUES
		($1,1,'movie','1196974',$2,'en absolution 2024','cat','en','mp4',$3,2024,974453,NULL),
		($1,1,'movie','1196975','Provider Film','provider film','cat','en','mp4',$4,2020,NULL,'tt1234567')`,
		sourceID, title, resolvedKey, providerKey); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,imdb_id,canonical_year,search_key,external_ids_checked)
		VALUES($1,$2,'movie','1196974',$3,'resolved',974453,now(),now()+interval '1 hour','tt8337290',2024,'v2:absolution',true)`, f.userID, sourceID, fingerprint); err != nil {
		t.Fatal(err)
	}
	resolved, err := f.api.matchTraktMovieProgress(ctx, f.userID, traktProgressIDs{IMDb: "tt8337290", TMDB: 974453})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.contentKey != resolvedKey || resolved.identity == nil || resolved.identity.IMDbID != "tt8337290" || resolved.identity.TMDBID == nil || *resolved.identity.TMDBID != 974453 {
		t.Fatalf("verified movie resolution did not match: %#v", resolved)
	}
	provider, err := f.api.matchTraktMovieProgress(ctx, f.userID, traktProgressIDs{IMDb: "tt1234567"})
	if err != nil {
		t.Fatal(err)
	}
	if provider.contentKey != providerKey || provider.identity == nil || provider.identity.IMDbID != "tt1234567" || provider.identity.TMDBID != nil {
		t.Fatalf("provider IMDb movie fallback did not match: %#v", provider)
	}
}

func TestLookupIdentityArtworkSchedulesMissingTMDBWithoutBlocking(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	var releaseOnce sync.Once
	releaseTMDB := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseTMDB()
	client := &http.Client{Transport: metadataRoundTripper(func(req *http.Request) (*http.Response, error) {
		startOnce.Do(func() { close(started) })
		<-release
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"id":603,"title":"Matrix","original_title":"The Matrix","release_date":"1999-03-30","poster_path":"/matrix.jpg"}`))}, nil
	})}
	f.api.cfg.TMDBToken = "fixture"
	service := newMetadataService(Config{DB: f.pool, TMDBToken: "fixture", HTTPClient: client})
	f.api.metadata = service
	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cleanupCancel()
	defer func() { _ = service.shutdown(cleanupCtx) }()
	done := make(chan map[string]mediaArtwork, 1)
	go func() {
		done <- f.api.lookupIdentityArtwork(context.Background(), []string{"movie"}, []int64{603})
	}()
	select {
	case art := <-done:
		if len(art) != 0 {
			t.Fatalf("missing artwork was fetched synchronously: %#v", art)
		}
	case <-time.After(time.Second):
		t.Fatal("lookupIdentityArtwork blocked on TMDB")
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("background artwork fetch did not start")
	}
	releaseTMDB()
	deadline := time.Now().Add(3 * time.Second)
	for {
		var cached bool
		if err := f.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM tmdb_metadata_cache WHERE kind='movie' AND canonical_id=603 AND language='es-ES')`).Scan(&cached); err != nil {
			t.Fatal(err)
		}
		if cached {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background artwork fetch did not populate the metadata cache")
		}
		time.Sleep(20 * time.Millisecond)
	}
	art := f.api.lookupIdentityArtwork(context.Background(), []string{"movie"}, []int64{603})
	if got := art[identityArtworkKey("movie", 603)].posterURL; got != "https://image.tmdb.org/t/p/w500/matrix.jpg" {
		t.Fatalf("cached artwork poster=%q", got)
	}
}
