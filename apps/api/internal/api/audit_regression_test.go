package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPutProgressWithoutPlaybackSucceedsAfterOlderLibraryState(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	contentKey := strings.Repeat("7", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO library_item_state(user_id,content_key,kind,last_action,updated_at)
		VALUES($1,$2,'movie','hidden',now()-interval '5 minutes')`, f.userID, contentKey); err != nil {
		t.Fatal(err)
	}
	f.api.private.mu.Lock()
	f.api.private.sources["source-progress"] = &source{ID: "source-progress", UserID: f.userID, ExpiresAt: time.Now().Add(time.Hour)}
	f.api.private.authorized["source-progress"] = map[string]CatalogItem{
		contentKey: {ID: "42", Title: "RAM catalog film", Kind: "movie", ContentKey: contentKey},
	}
	f.api.private.mu.Unlock()
	body := `{"contentKey":"` + contentKey + `","title":"Client title","kind":"movie","positionSeconds":33,"durationSeconds":120}`
	r := sessionRequest(http.MethodPut, "/api/v1/progress", f.userID, strings.NewReader(body))
	w := httptest.NewRecorder()
	f.api.putProgress(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("progress without playback returned %d: %s", w.Code, w.Body.String())
	}
	var result struct {
		SyncStatus string  `json:"syncStatus"`
		Position   float64 `json:"positionSeconds"`
		Title      string  `json:"title"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.SyncStatus == "stale" || result.Position != 33 || result.Title != "RAM catalog film" {
		t.Fatalf("unexpected progress response: %s", w.Body.String())
	}
	var position float64
	if err := f.pool.QueryRow(ctx, `SELECT position_seconds FROM progress WHERE user_id=$1 AND content_key=$2`, f.userID, contentKey).Scan(&position); err != nil {
		t.Fatal(err)
	}
	if position != 33 {
		t.Fatalf("persisted position=%v, want 33", position)
	}
}

func TestEpisodeDestinationIndexReplacesSeriesKeysAndIgnoresExpiry(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-episode-index"
	if _, err := f.pool.Exec(ctx, `INSERT INTO sources(id,user_id,label,account_key,fingerprint,max_connections,secret_ciphertext)
		VALUES($1,$2,'Episode index fixture','fixture-account-2','fixture-fingerprint-2',1,'\\x00'::bytea)`, sourceID, f.userID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_state(source_id,status,counts,active_generation)
		VALUES($1,'ready','{"live":0,"movie":0,"series":1}'::jsonb,1)`, sourceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key)
		VALUES($1,1,'series','100','Serie de prueba','serie de prueba','cat','es-es','',$2)`, sourceID, strings.Repeat("5", 64)); err != nil {
		t.Fatal(err)
	}
	src := &source{ID: sourceID, UserID: f.userID}
	oldKey := strings.Repeat("a", 64)
	newKey := strings.Repeat("c", 64)
	oldEpisode := Episode{ID: "1001", Title: "Uno", Season: 1, Episode: 1, ContentKey: oldKey}
	newEpisode := Episode{ID: "1002", Title: "Dos", Season: 1, Episode: 2, ContentKey: newKey}
	if err := f.api.private.saveEpisodeDestinationIndex(ctx, src, catalogData{episodes: map[string][]Episode{"100": {oldEpisode}}}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := f.api.private.saveEpisodeDestinationIndex(ctx, src, catalogData{episodes: map[string][]Episode{"100": {newEpisode}}}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var oldCount, newCount int
	if err := f.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM source_catalogs WHERE source_id=$1 AND catalog_key=$2),
		(SELECT count(*) FROM source_catalogs WHERE source_id=$1 AND catalog_key=$3)`,
		sourceID, "episode-key:"+oldKey, "episode-key:"+newKey).Scan(&oldCount, &newCount); err != nil {
		t.Fatal(err)
	}
	if oldCount != 0 || newCount != 1 {
		t.Fatalf("episode index rows old=%d new=%d, want 0 and 1", oldCount, newCount)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE source_catalogs SET expires_at=now()-interval '1 hour' WHERE source_id=$1 AND catalog_key=$2`, sourceID, "episode-key:"+newKey); err != nil {
		t.Fatal(err)
	}
	destinations, err := f.api.resolveEpisodeDestinations(ctx, f.userID, []string{newKey})
	if err != nil {
		t.Fatal(err)
	}
	destination := destinations[newKey]
	if destination == nil || destination["sourceId"] != sourceID || destination["seriesId"] != "100" || destination["itemId"] != "1002" || destination["season"] != 1 || destination["episode"] != 2 {
		t.Fatalf("expired episode index did not resolve: %#v", destination)
	}
}

func TestDiscardTraktOutboxClearsPendingProgressStatus(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	contentKey := strings.Repeat("q", 64)
	startedAt := time.Now().UTC().Add(-time.Minute)
	if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,playback_id,playback_started_at,client_sequence,trakt_identity,trakt_sync_status)
		VALUES($1,$2,'Outbox fixture','movie',10,100,'pb-audit',$3,3,true,'pending')`, f.userID, contentKey, startedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO trakt_scrobble_outbox(user_id,playback_id,content_key,playback_started_at,sequence,event,identity,position_seconds,duration_seconds)
		VALUES($1,'pb-audit',$2,$3,3,'pause','{}'::jsonb,0.5,100)`, f.userID, contentKey, startedAt); err != nil {
		t.Fatal(err)
	}
	if err := f.api.discardTraktOutbox(ctx, traktOutboxEntry{UserID: f.userID, Playback: "pb-audit", ContentKey: contentKey, Sequence: 3}); err != nil {
		t.Fatal(err)
	}
	var outboxCount int
	var status string
	if err := f.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM trakt_scrobble_outbox WHERE user_id=$1 AND playback_id='pb-audit'),
		(SELECT trakt_sync_status FROM progress WHERE user_id=$1 AND content_key=$2)`, f.userID, contentKey).Scan(&outboxCount, &status); err != nil {
		t.Fatal(err)
	}
	if outboxCount != 0 || status != "local" {
		t.Fatalf("discard left outbox=%d status=%q, want 0 and local", outboxCount, status)
	}
}

func TestReconcileTraktProgressStatusesClearsOrphansAndKeepsQueued(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	orphanKey := strings.Repeat("r", 64)
	queuedKey := strings.Repeat("s", 64)
	for _, row := range []struct{ key, playback string }{{orphanKey, "pb-orphan"}, {queuedKey, "pb-queued"}} {
		if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,playback_id,playback_started_at,client_sequence,trakt_identity,trakt_sync_status)
			VALUES($1,$2,'Outbox reconcile fixture','movie',10,100,$3,now(),1,true,'pending')`, f.userID, row.key, row.playback); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO trakt_scrobble_outbox(user_id,playback_id,content_key,playback_started_at,sequence,event,identity,position_seconds,duration_seconds)
		VALUES($1,'pb-queued',$2,now(),1,'pause','{}'::jsonb,10,100)`, f.userID, queuedKey); err != nil {
		t.Fatal(err)
	}
	if err := f.api.reconcileTraktProgressStatuses(ctx); err != nil {
		t.Fatal(err)
	}
	var orphanStatus, queuedStatus string
	if err := f.pool.QueryRow(ctx, `SELECT
		(SELECT trakt_sync_status FROM progress WHERE user_id=$1 AND content_key=$2),
		(SELECT trakt_sync_status FROM progress WHERE user_id=$1 AND content_key=$3)`, f.userID, orphanKey, queuedKey).Scan(&orphanStatus, &queuedStatus); err != nil {
		t.Fatal(err)
	}
	if orphanStatus != "local" || queuedStatus != "pending" {
		t.Fatalf("reconciled statuses orphan=%q queued=%q, want local and pending", orphanStatus, queuedStatus)
	}
}

func TestUnwatchedLibraryActionClearsOrphanedPendingProgress(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	contentKey := strings.Repeat("e", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,playback_id,playback_started_at,client_sequence,trakt_identity,trakt_sync_status)
		VALUES($1,$2,'Unwatched fixture','movie',10,100,'pb-unwatched',now()-interval '10 minutes',2,true,'pending')`, f.userID, contentKey); err != nil {
		t.Fatal(err)
	}
	r := sessionRequest(http.MethodPut, "/api/v1/library/items/"+contentKey+"/state", f.userID, strings.NewReader(`{"action":"unwatched","confirmHistoryRemoval":true}`))
	r.SetPathValue("contentKey", contentKey)
	w := httptest.NewRecorder()
	f.api.putLibraryItemState(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("unwatched returned %d: %s", w.Code, w.Body.String())
	}
	var status string
	if err := f.pool.QueryRow(ctx, `SELECT trakt_sync_status FROM progress WHERE user_id=$1 AND content_key=$2`, f.userID, contentKey).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "local" {
		t.Fatalf("orphan progress status=%q, want local", status)
	}
}
