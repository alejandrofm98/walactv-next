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

func seedNextUpCatalog(t *testing.T, f *traktPreferencesFixture) (string, Episode, Episode) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `UPDATE users SET progress_source='local' WHERE id=$1`, f.userID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `DELETE FROM trakt_accounts WHERE user_id=$1`, f.userID); err != nil {
		t.Fatal(err)
	}
	sourceID := "source-next-up"
	if _, err := f.pool.Exec(ctx, `INSERT INTO sources(id,user_id,label,account_key,fingerprint,max_connections,secret_ciphertext)
		VALUES($1,$2,'Next up fixture','next-up-account','next-up-fingerprint',1,'\\x00'::bytea)`, sourceID, f.userID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_state(source_id,status,counts,active_generation)
		VALUES($1,'ready','{"live":0,"movie":0,"series":1}'::jsonb,1)`, sourceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key)
		VALUES($1,1,'series','100','Serie Next Up','serie next up','cat','es-es','',$2)`, sourceID, strings.Repeat("5", 64)); err != nil {
		t.Fatal(err)
	}
	first := Episode{ID: "1001", Title: "Piloto", Season: 1, Episode: 1, ContentKey: strings.Repeat("1", 64)}
	second := Episode{ID: "1002", Title: "Segundo", Season: 1, Episode: 2, ContentKey: strings.Repeat("2", 64)}
	src := &source{ID: sourceID, UserID: f.userID}
	if err := f.api.private.saveEpisodeDestinationIndex(ctx, src, catalogData{episodes: map[string][]Episode{"100": {first, second}}}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return sourceID, first, second
}

func TestProgressCompletionThresholdAndNextUpSuppression(t *testing.T) {
	if !progressCompleted(95, 100) || progressCompleted(94.9, 100) || progressCompleted(10, 0) {
		t.Fatal("unexpected 95% completion decisions")
	}
	now := time.Now().UTC()
	nextUp := map[string]any{
		"kind": "episode", "contentKey": strings.Repeat("2", 64), "nextUp": true, "resolutionStatus": "exact",
		"destination": map[string]any{"sourceId": "source", "seriesId": "100", "itemId": "1002", "season": 1, "episode": 2}, "updatedAt": now,
	}
	real := map[string]any{
		"kind": "episode", "contentKey": strings.Repeat("3", 64), "resolutionStatus": "exact",
		"destination": map[string]any{"sourceId": "source", "seriesId": "100", "itemId": "1003", "season": 1, "episode": 3}, "updatedAt": now.Add(-time.Minute),
	}
	items := []map[string]any{nextUp, real}
	workKeys := map[int][]string{0: {"tmdb:1"}, 1: {"tmdb:1"}}
	filtered, keys := filterNextUpProgress(items, workKeys)
	if len(filtered) != 1 || isNextUpProgressItem(filtered[0]) || len(keys[0]) != 1 {
		t.Fatalf("real series progress did not suppress next-up: %#v keys=%#v", filtered, keys)
	}
	unavailable := map[string]any{
		"kind": "episode", "contentKey": strings.Repeat("4", 64), "nextUp": true, "resolutionStatus": "unavailable",
		"destination": map[string]any{"sourceId": "source", "seriesId": "200", "itemId": "2002", "season": 1, "episode": 2},
	}
	filtered, _ = filterNextUpProgress([]map[string]any{unavailable}, map[int][]string{0: {"tmdb:2"}})
	if len(filtered) != 0 {
		t.Fatalf("unresolved next-up was kept: %#v", filtered)
	}
}

func TestPutNextUpValidatesAndAppearsInContinueWatching(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	_, first, second := seedNextUpCatalog(t, f)

	put := func(previous string, body string) *httptest.ResponseRecorder {
		r := sessionRequest(http.MethodPut, "/api/v1/library/items/"+previous+"/next-up", f.userID, strings.NewReader(body))
		r.SetPathValue("contentKey", previous)
		w := httptest.NewRecorder()
		f.api.putLibraryNextUp(w, r)
		return w
	}
	invalidEqual := `{"contentKey":"` + first.ContentKey + `","title":"Piloto","season":1,"episode":1}`
	if w := put(first.ContentKey, invalidEqual); w.Code != http.StatusBadRequest {
		t.Fatalf("equal/previous next-up returned %d: %s", w.Code, w.Body.String())
	}
	invalidPrevious := `{"contentKey":"` + first.ContentKey + `","title":"Piloto","season":1,"episode":1}`
	if w := put(second.ContentKey, invalidPrevious); w.Code != http.StatusBadRequest {
		t.Fatalf("regressing next-up returned %d: %s", w.Code, w.Body.String())
	}
	body := `{"contentKey":"` + second.ContentKey + `","title":"Segundo","season":1,"episode":2}`
	if w := put(first.ContentKey, body); w.Code != http.StatusOK {
		t.Fatalf("valid next-up returned %d: %s", w.Code, w.Body.String())
	}

	r := sessionRequest(http.MethodGet, "/api/v1/progress", f.userID, nil)
	w := httptest.NewRecorder()
	f.api.listProgress(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("progress returned %d: %s", w.Code, w.Body.String())
	}
	var payload struct {
		Progress []struct {
			ContentKey       string         `json:"contentKey"`
			Title            string         `json:"title"`
			CatalogTitle     string         `json:"catalogTitle"`
			Kind             string         `json:"kind"`
			PositionSeconds  float64        `json:"positionSeconds"`
			DurationSeconds  float64        `json:"durationSeconds"`
			NextUp           bool           `json:"nextUp"`
			ResolutionStatus string         `json:"resolutionStatus"`
			Destination      map[string]any `json:"destination"`
		} `json:"progress"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Progress) != 1 {
		t.Fatalf("expected one next-up entry, got %d: %s", len(payload.Progress), w.Body.String())
	}
	entry := payload.Progress[0]
	if !entry.NextUp || entry.ContentKey != second.ContentKey || entry.Kind != "episode" || entry.PositionSeconds != 0 || entry.DurationSeconds != 0 {
		t.Fatalf("unexpected next-up entry: %+v", entry)
	}
	if entry.CatalogTitle != "Serie Next Up" || entry.Title != "Serie Next Up · T01 E02 · Segundo" || entry.ResolutionStatus != "exact" {
		t.Fatalf("unexpected next-up presentation: %+v", entry)
	}
	if entry.Destination["seriesId"] != "100" || entry.Destination["itemId"] != "1002" || entry.Destination["season"] != float64(1) || entry.Destination["episode"] != float64(2) {
		t.Fatalf("unexpected next-up destination: %+v", entry.Destination)
	}

	// A real progress row for the same series suppresses the synthetic card.
	playbackID := "next-up-playback"
	f.api.private.mu.Lock()
	f.api.private.playbacks[playbackID] = &playback{
		ID: playbackID, UserID: f.userID, ContentKey: second.ContentKey, Kind: "episode", Title: "Serie Next Up · T01 E02 · Segundo",
		StartedAt: time.Now().UTC(), ExpiresAt: time.Now().Add(time.Minute),
	}
	f.api.private.mu.Unlock()
	progressBody := `{"contentKey":"` + second.ContentKey + `","title":"Serie Next Up","kind":"episode","positionSeconds":8,"durationSeconds":100,"playbackId":"` + playbackID + `","sequence":1}`
	pr := sessionRequest(http.MethodPut, "/api/v1/progress", f.userID, strings.NewReader(progressBody))
	pw := httptest.NewRecorder()
	f.api.putProgress(pw, pr)
	if pw.Code != http.StatusOK {
		t.Fatalf("progress save returned %d: %s", pw.Code, pw.Body.String())
	}
	var nextUpRows int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM series_next_up WHERE user_id=$1`, f.userID).Scan(&nextUpRows); err != nil || nextUpRows != 0 {
		t.Fatalf("next-up was not cleared on real progress: rows=%d err=%v", nextUpRows, err)
	}
}

func TestNextUpInvalidatesOnLibraryActionsAndSeriesContinuation(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID, first, second := seedNextUpCatalog(t, f)
	upsert := func() {
		if _, err := f.pool.Exec(ctx, `INSERT INTO series_next_up(user_id,source_id,series_id,previous_content_key,content_key,episode_id,title,season,episode)
			VALUES($1,$2,'100',$3,$4,'1002','Segundo',1,2)
			ON CONFLICT(user_id,source_id,series_id) DO UPDATE SET previous_content_key=EXCLUDED.previous_content_key,content_key=EXCLUDED.content_key,episode_id=EXCLUDED.episode_id,title=EXCLUDED.title,season=EXCLUDED.season,episode=EXCLUDED.episode,updated_at=now()`,
			f.userID, sourceID, first.ContentKey, second.ContentKey); err != nil {
			t.Fatal(err)
		}
	}
	upsert()
	episodes := []Episode{first, second}
	result, err := resolveAuthorizedSeriesContinuation(ctx, f.pool, f.userID, episodes, "")
	if err != nil || result.Status != "ready" || result.Reason != "next_up" || result.Episode == nil || result.Episode.ID != second.ID {
		t.Fatalf("next-up continuation = %+v err=%v", result, err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds)
		VALUES($1,$2,'Serie Next Up · T01 E01 · Piloto','episode',96,100)`, f.userID, first.ContentKey); err != nil {
		t.Fatal(err)
	}
	result, err = resolveAuthorizedSeriesContinuation(ctx, f.pool, f.userID, episodes, "")
	if err != nil || result.Status != "ready" || result.Reason != "next_regular_episode" || result.Episode == nil || result.Episode.ID != second.ID {
		t.Fatalf("95%% continuation = %+v err=%v", result, err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE progress SET position_seconds=90 WHERE user_id=$1 AND content_key=$2`, f.userID, first.ContentKey); err != nil {
		t.Fatal(err)
	}
	result, err = resolveAuthorizedSeriesContinuation(ctx, f.pool, f.userID, episodes, "")
	if err != nil || result.Status != "ready" || result.Reason != "in_progress" || result.Episode == nil || result.Episode.ID != first.ID {
		t.Fatalf("in-progress continuation = %+v err=%v", result, err)
	}
	upsert()
	// Hiding the offered episode invalidates the synthetic next-up too.
	stateReq := sessionRequest(http.MethodPut, "/api/v1/library/items/"+second.ContentKey+"/state", f.userID, strings.NewReader(`{"action":"hidden"}`))
	stateReq.SetPathValue("contentKey", second.ContentKey)
	stateRec := httptest.NewRecorder()
	f.api.putLibraryItemState(stateRec, stateReq)
	if stateRec.Code != http.StatusOK {
		t.Fatalf("hidden action returned %d: %s", stateRec.Code, stateRec.Body.String())
	}
	var rows int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM series_next_up WHERE user_id=$1`, f.userID).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("hidden action left next-up rows=%d err=%v", rows, err)
	}
}
