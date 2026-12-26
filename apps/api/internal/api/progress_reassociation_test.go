package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func seedProgressTestCatalog(t *testing.T, f *traktPreferencesFixture, sourceID string) {
	t.Helper()
	ctx := context.Background()
	f.api.cfg.IdentityKey = []byte(strings.Repeat("k", 32))
	if _, err := f.pool.Exec(ctx, `INSERT INTO sources(id,user_id,label,account_key,fingerprint,max_connections,secret_ciphertext)
		VALUES($1,$2,'Fixture source','fixture-account','fixture-fingerprint',1,'\x00'::bytea)`, sourceID, f.userID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_state(source_id,status,active_generation,updated_at)
		VALUES($1,'ready',1,now())`, sourceID); err != nil {
		t.Fatal(err)
	}
}

func TestResolveProgressWorkKeysEpisodeUsesVerifiedResolutionOrProviderFallback(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-episode-keys"
	seedProgressTestCatalog(t, f, sourceID)
	seriesTitle := "ES - Dexter (2006) (US)"
	year := 2006
	seriesFingerprint := metadataFingerprint(seriesTitle, &year, int64Ptr(1405), nil)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,1,'series','32849',$2,'es dexter 2006 us','cat','es-es','',$3,2006,1405)`, sourceID, seriesTitle, strings.Repeat("d", 64)); err != nil {
		t.Fatal(err)
	}
	episodeKey := strings.Repeat("a", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalogs(source_id,catalog_key,payload,expires_at)
		VALUES($1,$2,jsonb_build_object('contentKey',$3::text,'seriesId','32849','itemId','1375357','season',1,'episode',1),now()+interval '1 hour')`, sourceID, "episode-key:"+episodeKey, episodeKey); err != nil {
		t.Fatal(err)
	}
	items := []map[string]any{{
		"contentKey": episodeKey, "kind": "episode", "source": "local",
		"title": "ES - Dexter (2006) (US) - S01E01 - Piloto", "catalogTitle": "ES - Dexter (2006) (US)",
		"updatedAt": time.Now().UTC(), "resolutionStatus": "exact",
	}}
	workKeys, err := f.api.resolveProgressWorkKeys(ctx, f.userID, items)
	if err != nil {
		t.Fatal(err)
	}
	if got := workKeys[0]; len(got) != 1 || got[0] != "tmdb:1405" {
		t.Fatalf("provider fallback work keys = %v, want tmdb:1405", got)
	}
	// An unverified/expired resolution must not leak an IMDb work key.
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,imdb_id,canonical_year,search_key,external_ids_checked)
		VALUES($1,$2,'series','32849',$3,'resolved',1405,now(),now()+interval '1 hour','tt0773262',2006,'',false)`,
		f.userID, sourceID, seriesFingerprint); err != nil {
		t.Fatal(err)
	}
	workKeys, err = f.api.resolveProgressWorkKeys(ctx, f.userID, items)
	if err != nil {
		t.Fatal(err)
	}
	if got := workKeys[0]; len(got) != 1 || got[0] != "tmdb:1405" {
		t.Fatalf("unverified resolution leaked work keys: %v", got)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE tmdb_item_resolutions SET external_ids_checked=true WHERE user_id=$1 AND source_id=$2 AND kind='series' AND item_id='32849'`, f.userID, sourceID); err != nil {
		t.Fatal(err)
	}
	workKeys, err = f.api.resolveProgressWorkKeys(ctx, f.userID, items)
	if err != nil {
		t.Fatal(err)
	}
	got := workKeys[0]
	joined := strings.Join(got, ",")
	if !strings.Contains(joined, "tmdb:1405") || !strings.Contains(joined, "imdb:tt0773262") {
		t.Fatalf("verified resolution work keys = %v", got)
	}
}

func TestEnrichAndDedupeReassociatesStaleLocalProgressKey(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-reassociate-movie"
	seedProgressTestCatalog(t, f, sourceID)
	title := "EN - Absolution  (2024)"
	year := 2024
	tmdb := int64(974453)
	imdb := "tt8337290"
	activeKey := strings.Repeat("b", 64)
	fingerprint := metadataFingerprint(title, &year, &tmdb, nil)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,1,'movie','1196974',$2,'en absolution 2024','cat','en','mp4',$3,2024,974453)`, sourceID, title, activeKey); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,imdb_id,canonical_year,search_key,external_ids_checked)
		VALUES($1,$2,'movie','1196974',$3,'resolved',974453,now(),now()+interval '1 hour',$4,2024,'v2:search',true)`, f.userID, sourceID, fingerprint, imdb); err != nil {
		t.Fatal(err)
	}
	oldKey := strings.Repeat("c", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,trakt_sync_status,updated_at)
		VALUES($1,$2,'Absolution (2024)','movie',120,6000,'local',now())`, f.userID, oldKey); err != nil {
		t.Fatal(err)
	}
	items, err := f.api.localProgress(ctx, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	items, err = f.api.enrichAndDedupeProgress(ctx, f.userID, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("expected one reassociated movie, got %#v", items)
	}
	item := items[0]
	if item["contentKey"] != activeKey || item["resolutionStatus"] != "exact" || item["positionSeconds"] != float64(120) {
		t.Fatalf("unexpected reassociated movie: %#v", item)
	}
	destination, ok := item["destination"].(map[string]any)
	if !ok || destination["sourceId"] != sourceID || destination["itemId"] != "1196974" {
		t.Fatalf("missing exact reassociated destination: %#v", item)
	}
	var countOld, countNew int
	if err := f.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM progress WHERE user_id=$1 AND content_key=$2),
		(SELECT count(*) FROM progress WHERE user_id=$1 AND content_key=$3)`, f.userID, oldKey, activeKey).Scan(&countOld, &countNew); err != nil {
		t.Fatal(err)
	}
	if countOld != 0 || countNew != 1 {
		t.Fatalf("progress keys were not migrated: old=%d new=%d", countOld, countNew)
	}
}

func TestEnrichLocalProgressExposesPlaybackIdentityAcrossVersions(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-playback-identity"
	seedProgressTestCatalog(t, f, sourceID)
	title := "Local Film (2024)"
	year := 2024
	tmdb := int64(974453)
	imdb := "tt8337290"
	fingerprint := metadataFingerprint(title, &year, &tmdb, nil)
	activeKey := strings.Repeat("a", 64)
	otherKey := strings.Repeat("b", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,1,'movie','1196974',$2,'local film 2024','cat','es-es','mp4',$3,2024,974453),
		      ($1,1,'movie','1197498',$2,'local film 2024','cat','en','mp4',$4,2024,974453)`, sourceID, title, activeKey, otherKey); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,imdb_id,canonical_year,search_key,external_ids_checked)
		VALUES($1,$2,'movie','1196974',$3,'resolved',974453,now(),now()+interval '1 hour',$4,2024,'v2:local-film',true)`, f.userID, sourceID, fingerprint, imdb); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,trakt_sync_status,updated_at)
		VALUES($1,$2,$3,'movie',120,6000,'local',now())`, f.userID, activeKey, title); err != nil {
		t.Fatal(err)
	}
	items, err := f.api.localProgress(ctx, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	items, err = f.api.enrichAndDedupeProgress(ctx, f.userID, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("expected one progress item, got %#v", items)
	}
	progressKeys := identityKeysOf(items[0])
	joined := strings.Join(progressKeys, ",")
	if !strings.Contains(joined, "imdb:"+imdb) || !strings.Contains(joined, "tmdb:974453") {
		t.Fatalf("local progress did not expose identity keys: %v", progressKeys)
	}
	identity, err := f.api.resolveTraktPlaybackIdentityChecked(ctx, f.userID, sourceID, "movie", "1197498", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if identity != nil {
		t.Fatalf("unverified variant produced a Trakt scrobble identity: %#v", identity)
	}
	playbackIdentity := f.api.resolvePlaybackIdentity(ctx, f.userID, sourceID, "movie", "1197498", "", nil)
	playbackKeys := traktIdentityKeys(playbackIdentity)
	if len(playbackKeys) != 1 || playbackKeys[0] != "tmdb:974453" {
		t.Fatalf("unverified catalog variant did not expose provider TMDB resume identity: %v", playbackKeys)
	}
	shared := false
	for _, left := range progressKeys {
		for _, right := range playbackKeys {
			if left == right {
				shared = true
			}
		}
	}
	if !shared {
		t.Fatalf("progress %v and playback %v do not share an identity", progressKeys, playbackKeys)
	}
}

func TestEnrichAndDedupeMergesDexterRemoteDuplicateWithLocalExactEpisode(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-dexter-dedupe"
	seedProgressTestCatalog(t, f, sourceID)
	seriesTitle := "ES - Dexter (2006) (US)"
	seriesKey := strings.Repeat("e", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,1,'series','32849',$2,'es dexter 2006 us','cat','es-es','',$3,2006,1405)`, sourceID, seriesTitle, seriesKey); err != nil {
		t.Fatal(err)
	}
	episodeKey := strings.Repeat("f", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalogs(source_id,catalog_key,payload,expires_at)
		VALUES($1,$2,jsonb_build_object('contentKey',$3::text,'seriesId','32849','itemId','1375357','season',1,'episode',1),now()+interval '1 hour')`, sourceID, "episode-key:"+episodeKey, episodeKey); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	localTitle := "ES - Dexter (2006) (US) - S01E01 - Piloto"
	if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,trakt_sync_status,updated_at)
		VALUES($1,$2,$3,'episode',349,3181,'local',$4)`, f.userID, episodeKey, localTitle, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	local, err := f.api.localProgress(ctx, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	remote := map[string]any{
		"progressId": "episode:imdb:tt0773262:s01e01", "contentKey": "", "title": "Dexter · T01E01 · Piloto",
		"catalogTitle": "Dexter", "kind": "episode", "resolutionStatus": "unavailable",
		"updatedAt": now, "_updatedAtKnown": true,
		"identityKeys": []string{"imdb:tt0773262:s01e01", "tmdb:1405:s01e01"},
	}
	items, err := f.api.enrichAndDedupeProgress(ctx, f.userID, append([]map[string]any{remote}, local...))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("Dexter remote duplicate was not merged: %#v", items)
	}
	item := items[0]
	if item["progressId"] != "episode:imdb:tt0773262:s01e01" {
		t.Fatalf("newest remote entry was not kept: %#v", item)
	}
	if item["contentKey"] != episodeKey || item["resolutionStatus"] != "exact" {
		t.Fatalf("exact local destination was not adopted: %#v", item)
	}
	destination, ok := item["destination"].(map[string]any)
	if !ok || destination["seriesId"] != "32849" || destination["itemId"] != "1375357" || destination["season"] != 1 || destination["episode"] != 1 {
		t.Fatalf("unexpected episode destination: %#v", item)
	}
}

func TestResolveEpisodeDestinationsUsesQueuedEpisodeIdentity(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-queued-episode"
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
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_episode_resolutions(user_id,source_id,series_item_id,episode_item_id,fingerprint,parent_fingerprint,generation,tmdb_series_id,season_number,episode_number,imdb_id,state,automatic_content_fingerprint)
		VALUES($1,$2,'13563','778899','ep-fp',$3,1,84958,2,6,'tt1000002','resolved','auto-fp')`, f.userID, sourceID, fingerprint); err != nil {
		t.Fatal(err)
	}
	key := stableContentKey(f.api.cfg.IdentityKey, "fixture-account", "episode", "778899")
	destinations, err := f.api.resolveEpisodeDestinations(ctx, f.userID, []string{key})
	if err != nil {
		t.Fatal(err)
	}
	destination := destinations[key]
	if destination == nil || destination["sourceId"] != sourceID || destination["itemId"] != "778899" || destination["seriesId"] != "13563" || destination["season"] != 2 || destination["episode"] != 6 {
		t.Fatalf("unexpected queued episode destination: %#v", destination)
	}
}

func TestStaleGenerationEpisodeResolutionsStillResumeWhenActiveSeriesMatches(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-stale-episode-generation"
	seedProgressTestCatalog(t, f, sourceID)
	if _, err := f.pool.Exec(ctx, `UPDATE source_catalog_state SET active_generation=2 WHERE source_id=$1`, sourceID); err != nil {
		t.Fatal(err)
	}
	seriesTitle := "ES - Dexter (2006) (US)"
	year := 2006
	tmdb := int64(1405)
	imdb := "tt0773262"
	fingerprint := metadataFingerprint(seriesTitle, &year, &tmdb, nil)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,2,'series','32849',$2,'es dexter 2006 us','cat','es-es','',$3,2006,1405)`, sourceID, seriesTitle, strings.Repeat("e", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,tmdb_id,state,next_attempt_at)
		VALUES($1,'series','32849',2,$2,2006,1405,'complete',now()+interval '1 hour')`, sourceID, seriesTitle); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,imdb_id,canonical_year,search_key,external_ids_checked)
		VALUES($1,$2,'series','32849',$3,'resolved',1405,now(),now()+interval '1 hour',$4,2006,'v2:dexter',true)`, f.userID, sourceID, fingerprint, imdb); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_episode_resolutions(user_id,source_id,series_item_id,episode_item_id,fingerprint,parent_fingerprint,generation,tmdb_series_id,season_number,episode_number,state,automatic_content_fingerprint)
		VALUES($1,$2,'32849','1375358','ep-fp',$3,1,1405,1,2,'resolved','auto-fp')`, f.userID, sourceID, fingerprint); err != nil {
		t.Fatal(err)
	}
	key := stableContentKey(f.api.cfg.IdentityKey, "fixture-account", "episode", "1375358")
	match, err := f.api.matchTraktEpisodeProgress(ctx, f.userID, traktProgressIDs{IMDb: imdb, TMDB: tmdb}, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if match.identity == nil || match.contentKey != key || match.title != seriesTitle {
		t.Fatalf("stale-generation Trakt episode did not match: %#v", match)
	}
	destinations, err := f.api.resolveEpisodeDestinations(ctx, f.userID, []string{key})
	if err != nil {
		t.Fatal(err)
	}
	destination := destinations[key]
	if destination == nil || destination["sourceId"] != sourceID || destination["itemId"] != "1375358" || destination["seriesId"] != "32849" || destination["season"] != 1 || destination["episode"] != 2 {
		t.Fatalf("stale-generation queued episode destination = %#v", destination)
	}
	series := &seriesReassociationCandidate{sourceID: sourceID, seriesID: "32849", generation: 2, fingerprint: fingerprint, accountKey: "fixture-account"}
	reassociated, reassociatedKey, ok := f.api.findReassociatedEpisode(ctx, f.userID, series, progressIdentityTarget{season: 1, episode: 2})
	if !ok || reassociatedKey != key || reassociated["itemId"] != "1375358" {
		t.Fatalf("stale-generation reassociation failed: %#v %q %t", reassociated, reassociatedKey, ok)
	}
	remote := map[string]any{
		"progressId": "episode:imdb:tt0773262:s01e02", "contentKey": match.contentKey,
		"title": "Dexter · T01E02 · Crocodile", "catalogTitle": match.searchTitle, "kind": "episode",
		"resolutionStatus": "exact", "identityKeys": []string{"imdb:tt0773262:s01e02", "tmdb:1405:s01e02"},
		"positionSeconds": 0.0, "durationSeconds": 0.0, "progressPercent": 38.3,
		"updatedAt": time.Now().UTC(), "_updatedAtKnown": true,
	}
	items, err := f.api.enrichAndDedupeProgress(ctx, f.userID, []map[string]any{remote})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0]["resolutionStatus"] != "exact" || items[0]["destination"] == nil {
		t.Fatalf("stale-generation progress did not resolve exact: %#v", items)
	}
	// M3U catalogs persist episodes per generation. Once episode rows exist,
	// a stale mapping is only usable when that episode is still active.
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_episodes(source_id,generation,series_id,id,title,season,episode,extension,content_key)
		VALUES($1,1,'32849','999999','Old episode',1,2,'mp4',$2)`, sourceID, strings.Repeat("f", 64)); err != nil {
		t.Fatal(err)
	}
	match, err = f.api.matchTraktEpisodeProgress(ctx, f.userID, traktProgressIDs{IMDb: imdb, TMDB: tmdb}, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if match.identity != nil {
		t.Fatalf("stale M3U episode mapping matched without an active episode: %#v", match)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_episodes(source_id,generation,series_id,id,title,season,episode,extension,content_key)
		VALUES($1,2,'32849','1375358','Piloto',1,2,'mp4',$2)`, sourceID, key); err != nil {
		t.Fatal(err)
	}
	match, err = f.api.matchTraktEpisodeProgress(ctx, f.userID, traktProgressIDs{IMDb: imdb, TMDB: tmdb}, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if match.identity == nil || match.contentKey != key {
		t.Fatalf("stale M3U episode mapping did not match its active episode: %#v", match)
	}
}

func TestStaleGenerationAutomaticEpisodeClaimAndAttachment(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-stale-auto-episode"
	seedProgressTestCatalog(t, f, sourceID)
	if _, err := f.pool.Exec(ctx, `UPDATE source_catalog_state SET active_generation=2 WHERE source_id=$1`, sourceID); err != nil {
		t.Fatal(err)
	}
	seriesTitle := "ES - Dexter (2006) (US)"
	year := 2006
	tmdb := int64(1405)
	parent := metadataFingerprint(seriesTitle, &year, &tmdb, nil)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,2,'series','32849',$2,'es dexter 2006 us','cat','es-es','',$3,2006,1405)`, sourceID, seriesTitle, strings.Repeat("e", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,tmdb_id,state,next_attempt_at)
		VALUES($1,'series','32849',2,$2,2006,1405,'complete',now()+interval '1 hour')`, sourceID, seriesTitle); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,imdb_id,canonical_year,search_key,external_ids_checked)
		VALUES($1,$2,'series','32849',$3,'resolved',1405,now(),now()+interval '1 hour','tt0773262',2006,'v2:dexter',true)`, f.userID, sourceID, parent); err != nil {
		t.Fatal(err)
	}
	episodeTitle := "Piloto"
	episodeID := "1375358"
	stable := episodeIdentityFingerprint(episodeTitle, parent, episodeID, 0, 1, 2)
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_episode_resolutions(user_id,source_id,series_item_id,episode_item_id,fingerprint,parent_fingerprint,generation,tmdb_series_id,season_number,episode_number,state,automatic_content_fingerprint,automatic_next_attempt_at)
		VALUES($1,$2,'32849',$3,'old-fingerprint',$4,1,1405,1,2,'pending',$5,now())`, f.userID, sourceID, episodeID, parent, stable); err != nil {
		t.Fatal(err)
	}
	f.api.metadata.cfg.TMDBToken = "fixture"
	f.api.metadata.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "api.themoviedb.org" && r.URL.Path == "/3/tv/1405/season/1/episode/2/external_ids" {
			return jsonResponse(200, `{"id":987,"imdb_id":"tt1111111"}`), nil
		}
		return nil, fmt.Errorf("unexpected metadata request: %s", r.URL.Path)
	})}
	claim, err := f.api.claimAutomaticEpisode(ctx)
	if err != nil {
		t.Fatalf("stale-generation automatic episode claim: %v", err)
	}
	if claim.episodeID != episodeID || claim.generation != 2 || claim.fingerprint != "old-fingerprint" {
		t.Fatalf("unexpected claim: %#v", claim)
	}
	if err = f.api.automaticEpisodeGuard(ctx, claim); err != nil {
		t.Fatalf("claim guard rejected active series mapping: %v", err)
	}
	if err = f.api.processAutomaticEpisode(ctx, claim); err != nil {
		t.Fatalf("automatic episode mapping failed across generations: %v", err)
	}
	var state, imdb, fingerprint string
	var generation int64
	if err = f.pool.QueryRow(ctx, `SELECT state,COALESCE(imdb_id,''),fingerprint,generation FROM tmdb_episode_resolutions WHERE user_id=$1 AND source_id=$2 AND series_item_id='32849' AND episode_item_id=$3`, f.userID, sourceID, episodeID).Scan(&state, &imdb, &fingerprint, &generation); err != nil {
		t.Fatal(err)
	}
	if state != "resolved" || imdb != "tt1111111" || fingerprint != "old-fingerprint" || generation != 2 {
		t.Fatalf("unexpected persisted episode identity: state=%s imdb=%s fingerprint=%s generation=%d", state, imdb, fingerprint, generation)
	}
	episodes := []Episode{{ID: episodeID, Title: episodeTitle, Season: 1, Episode: 2}}
	f.api.attachAutomaticEpisodeIdentities(ctx, f.userID, sourceID, "32849", episodes)
	if episodes[0].ExternalID != "tt1111111" {
		t.Fatalf("episode external id was not attached with a generation-independent automatic fingerprint: %q", episodes[0].ExternalID)
	}
}

func TestReconcileProgressIdentityQueueReconsidersChangedNormalizationOnce(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-reconcile-dexter"
	seedProgressTestCatalog(t, f, sourceID)
	seriesTitle := "ES - Dexter (2006) (US)"
	year := 2006
	key := strings.Repeat("1", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,1,'series','32849',$2,'es dexter 2006 us','cat','es-es','',$3,2006,1405)`, sourceID, seriesTitle, key); err != nil {
		t.Fatal(err)
	}
	episodeKey := strings.Repeat("2", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalogs(source_id,catalog_key,payload,expires_at)
		VALUES($1,$2,jsonb_build_object('contentKey',$3::text,'seriesId','32849','itemId','1375357','season',1,'episode',1),now()+interval '1 hour')`, sourceID, "episode-key:"+episodeKey, episodeKey); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,trakt_sync_status,updated_at)
		VALUES($1,$2,'ES - Dexter (2006) (US) - S01E01 - Piloto','episode',10,100,'local',now())`, f.userID, episodeKey); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,tmdb_id,state,next_attempt_at)
		VALUES($1,'series','32849',1,$2,2006,1405,'complete',now()+interval '12 hours')`, sourceID, seriesTitle); err != nil {
		t.Fatal(err)
	}
	fingerprint := metadataFingerprint(seriesTitle, &year, int64Ptr(1405), nil)
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,canonical_year,search_key,external_ids_checked)
		VALUES($1,$2,'series','32849',$3,'unresolved',NULL,now(),now()+interval '12 hours',NULL,'v2:old-normalization',false)`, f.userID, sourceID, fingerprint); err != nil {
		t.Fatal(err)
	}
	f.api.reconcileProgressIdentityQueue(ctx)
	var state string
	if err := f.pool.QueryRow(ctx, `SELECT state FROM source_automatic_identity_queue WHERE source_id=$1 AND kind='series' AND item_id='32849'`, sourceID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "pending" {
		t.Fatalf("changed normalization did not requeue progress series: %s", state)
	}
	prioritized := f.api.prioritizedAutomaticIdentityKeys()
	found := false
	for _, key := range prioritized {
		if key[0] == sourceID && key[1] == "series" && key[2] == "32849" {
			found = true
		}
	}
	if !found {
		t.Fatalf("progress series was not prioritized: %#v", prioritized)
	}
	// A matching negative decision must remain complete and must not loop.
	x := identityCatalogRow{id: "32849", title: seriesTitle, year: &year, tmdb: int64Ptr(1405)}
	x.searchTitle, x.searchYear, x.yearConflict = prepareIdentitySearch(seriesTitle, &year)
	desired := identityNormalizationKey(x)
	if _, err := f.pool.Exec(ctx, `UPDATE source_automatic_identity_queue SET state='complete',next_attempt_at=now()+interval '12 hours' WHERE source_id=$1 AND kind='series' AND item_id='32849'`, sourceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE tmdb_item_resolutions SET search_key=$3 WHERE user_id=$1 AND source_id=$2 AND kind='series' AND item_id='32849'`, f.userID, sourceID, desired); err != nil {
		t.Fatal(err)
	}
	f.api.reconcileProgressIdentityQueue(ctx)
	if err := f.pool.QueryRow(ctx, `SELECT state FROM source_automatic_identity_queue WHERE source_id=$1 AND kind='series' AND item_id='32849'`, sourceID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "complete" {
		t.Fatalf("matching negative resolution was requeued repeatedly: %s", state)
	}
}

func TestClaimAutomaticIdentityPreferredClaimsProgressTargetFirst(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-priority-claim"
	seedProgressTestCatalog(t, f, sourceID)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year)
		VALUES($1,1,'movie','old','Backlog','backlog','cat','en','mp4',$2,2020),
		      ($1,1,'movie','current','ES - Allen (2026)','es allen 2026','cat','es-es','mp4',$3,2026)`,
		sourceID, strings.Repeat("3", 64), strings.Repeat("4", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,state,next_attempt_at)
		VALUES($1,'movie','old',1,'Backlog',2020,'pending',now()-interval '2 hours'),
		      ($1,'movie','current',1,'ES - Allen (2026)',2026,'pending',now()-interval '1 hour')`, sourceID); err != nil {
		t.Fatal(err)
	}
	f.api.rememberAutomaticPriority(sourceID, "movie", "current")
	claim, err := f.api.claimAutomaticIdentityPreferred(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if claim.item.id != "current" {
		t.Fatalf("priority claim chose backlog item %q", claim.item.id)
	}
}

func int64Ptr(v int64) *int64 { return &v }

func TestEnrichAndDedupeReassociatesStaleLocalEpisodeThroughQueuedIdentity(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-reassociate-episode"
	seedProgressTestCatalog(t, f, sourceID)
	seriesTitle := "4K-D+ - Loki (US)"
	year := 2021
	tmdb := int64(84958)
	fingerprint := metadataFingerprint(seriesTitle, &year, &tmdb, nil)
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,1,'series','13563',$2,'4k d loki us','cat','es-es','',$3,2021,84958)`, sourceID, seriesTitle, strings.Repeat("5", 64)); err != nil {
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
	if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_episode_resolutions(user_id,source_id,series_item_id,episode_item_id,fingerprint,parent_fingerprint,generation,tmdb_series_id,season_number,episode_number,imdb_id,state,automatic_content_fingerprint)
		VALUES($1,$2,'13563','778899','ep-fp',$3,1,84958,2,6,'tt1000002','resolved','auto-fp')`, f.userID, sourceID, fingerprint); err != nil {
		t.Fatal(err)
	}
	oldKey := strings.Repeat("6", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,trakt_sync_status,updated_at)
		VALUES($1,$2,'ES - Loki - S02E06 - Glorioso propósito','episode',50,3000,'local',now())`, f.userID, oldKey); err != nil {
		t.Fatal(err)
	}
	items, err := f.api.localProgress(ctx, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	items, err = f.api.enrichAndDedupeProgress(ctx, f.userID, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("encoded reassociation items: %#v", items)
	}
	expectedKey := stableContentKey(f.api.cfg.IdentityKey, "fixture-account", "episode", "778899")
	item := items[0]
	if item["contentKey"] != expectedKey || item["resolutionStatus"] != "exact" {
		t.Fatalf("stale episode was not reassociated: %#v", item)
	}
	destination, ok := item["destination"].(map[string]any)
	if !ok || destination["seriesId"] != "13563" || destination["itemId"] != "778899" || destination["season"] != 2 || destination["episode"] != 6 {
		t.Fatalf("unexpected reassociated episode destination: %#v", item)
	}
	var oldCount, newCount int
	if err := f.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM progress WHERE user_id=$1 AND content_key=$2),
		(SELECT count(*) FROM progress WHERE user_id=$1 AND content_key=$3)`, f.userID, oldKey, expectedKey).Scan(&oldCount, &newCount); err != nil {
		t.Fatal(err)
	}
	if oldCount != 0 || newCount != 1 {
		t.Fatalf("stale episode key was not migrated: old=%d new=%d", oldCount, newCount)
	}
}

func TestPrioritizeAutomaticIdentityMatchesRemoteProgressTitle(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-priority-title"
	seedProgressTestCatalog(t, f, sourceID)
	title := "AR-ANM-S - A Wild Last Boss Appeared! (2025) (JP)"
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year,tmdb_id)
		VALUES($1,1,'series','37964',$2,$3,'cat','es-es','',$4,2025,280042)`, sourceID, title, normalizeCatalogSearch(title), strings.Repeat("7", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,tmdb_id,state,next_attempt_at)
		VALUES($1,'series','37964',1,$2,2025,280042,'pending',now()-interval '1 hour')`, sourceID, title); err != nil {
		t.Fatal(err)
	}
	f.api.prioritizeAutomaticIdentityForProgress(ctx, f.userID, []map[string]any{{
		"progressId": "episode:tmdb:280042:s01e01", "contentKey": "", "title": "A Wild Last Boss Appeared! · T01E01 · Inicio",
		"catalogTitle": "A Wild Last Boss Appeared!", "kind": "episode", "resolutionStatus": "unavailable",
		"_presentationYear": 2025, "updatedAt": time.Now().UTC(),
	}})
	keys := f.api.prioritizedAutomaticIdentityKeys()
	found := false
	for _, key := range keys {
		if key[0] == sourceID && key[1] == "series" && key[2] == "37964" {
			found = true
		}
	}
	if !found {
		t.Fatalf("remote progress title did not prioritize the catalog series: %#v", keys)
	}
	claim, err := f.api.claimAutomaticIdentityPreferred(ctx, "movie")
	if err != nil {
		t.Fatal(err)
	}
	if claim.item.id != "37964" || claim.kind != "series" {
		t.Fatalf("prioritized episode series was not claimed first: %+v", claim)
	}
}
