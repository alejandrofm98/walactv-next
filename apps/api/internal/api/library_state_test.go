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

func TestPutLibraryItemStatePersistsViewingActions(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	for index, tc := range []struct {
		action string
		body   string
	}{
		{"hidden", `{"action":"hidden"}`},
		{"watched", `{"action":"watched"}`},
		{"unwatched", `{"action":"unwatched","confirmHistoryRemoval":true}`},
		{"restart", `{"action":"restart"}`},
	} {
		contentKey := strings.Repeat(string(rune('b'+index)), 64)
		if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,playback_id,trakt_sync_status)
			VALUES($1,$2,'Viewing state fixture','movie',20,100,'fixture-playback','local')`, f.userID, contentKey); err != nil {
			t.Fatal(err)
		}
		r := sessionRequest(http.MethodPut, "/api/v1/library/items/"+contentKey+"/state", f.userID, strings.NewReader(tc.body))
		r.SetPathValue("contentKey", contentKey)
		w := httptest.NewRecorder()
		f.api.putLibraryItemState(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%s returned %d: %s", tc.action, w.Code, w.Body.String())
		}
		var result struct {
			Action  string `json:"action"`
			Hidden  bool   `json:"hidden"`
			Watched bool   `json:"watched"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Action != tc.action {
			t.Fatalf("%s response: %s (%v)", tc.action, w.Body.String(), err)
		}
		if tc.action == "hidden" && !result.Hidden {
			t.Fatalf("hidden action did not hide: %s", w.Body.String())
		}
		if tc.action == "watched" && !result.Watched {
			t.Fatalf("watched action did not mark watched: %s", w.Body.String())
		}
		var rows int
		if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM library_item_state WHERE user_id=$1 AND content_key=$2 AND last_action=$3`, f.userID, contentKey, tc.action).Scan(&rows); err != nil || rows != 1 {
			t.Fatalf("%s persisted rows=%d err=%v", tc.action, rows, err)
		}
	}
}

func TestPutLibraryItemStatePersistsSeriesMarker(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	contentKey := strings.Repeat("9", 64)
	f.api.private.mu.Lock()
	f.api.private.sources["series-source"] = &source{ID: "series-source", UserID: f.userID, ExpiresAt: time.Now().Add(time.Hour)}
	f.api.private.authorized["series-source"] = map[string]CatalogItem{contentKey: {ID: "1", Title: "Serie", Kind: "series", ContentKey: contentKey}}
	f.api.private.mu.Unlock()
	r := sessionRequest(http.MethodPut, "/api/v1/library/items/"+contentKey+"/state", f.userID, strings.NewReader(`{"action":"watched"}`))
	r.SetPathValue("contentKey", contentKey)
	w := httptest.NewRecorder()
	f.api.putLibraryItemState(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("series watched returned %d: %s", w.Code, w.Body.String())
	}
	var result struct {
		Kind       string `json:"kind"`
		Watched    bool   `json:"watched"`
		SyncStatus string `json:"syncStatus"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Kind != "series" || !result.Watched || result.SyncStatus != "not_applicable" {
		t.Fatalf("series watched response: %s (%v)", w.Body.String(), err)
	}
	r = sessionRequest(http.MethodGet, "/api/v1/library/watched?kind=series", f.userID, nil)
	w = httptest.NewRecorder()
	f.api.getLibraryWatched(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), contentKey) {
		t.Fatalf("series watched lookup returned %d: %s", w.Code, w.Body.String())
	}
	r = sessionRequest(http.MethodPut, "/api/v1/library/items/"+contentKey+"/state", f.userID, strings.NewReader(`{"action":"hidden"}`))
	r.SetPathValue("contentKey", contentKey)
	w = httptest.NewRecorder()
	f.api.putLibraryItemState(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("series hidden action returned %d: %s", w.Code, w.Body.String())
	}
	if _, err := f.pool.Exec(ctx, `SELECT 1`); err != nil {
		t.Fatal(err)
	}
}

func TestPutLibraryItemsStateMarksWatchedAtomically(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	first := strings.Repeat("a", 64)
	second := strings.Repeat("b", 64)
	for _, key := range []string{first, second} {
		if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,playback_id,trakt_sync_status)
			VALUES($1,$2,'Bulk viewing fixture','episode',20,100,'fixture-playback','local')`, f.userID, key); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO library_item_state(user_id,content_key,kind,watched,hidden,action_sequence,last_action,trakt_sync_status)
		VALUES($1,$2,'episode',false,true,2,'hidden','not_applicable')`, f.userID, first); err != nil {
		t.Fatal(err)
	}
	body := `{"action":"watched","contentKeys":["` + first + `","` + second + `","` + first + `"]}`
	r := sessionRequest(http.MethodPut, "/api/v1/library/items/bulk-state", f.userID, strings.NewReader(body))
	w := httptest.NewRecorder()
	f.api.putLibraryItemsState(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("bulk watched returned %d: %s", w.Code, w.Body.String())
	}
	var result struct {
		Action string `json:"action"`
		States []struct {
			ContentKey string `json:"contentKey"`
			Watched    bool   `json:"watched"`
			Hidden     bool   `json:"hidden"`
			Sequence   int64  `json:"sequence"`
			SyncStatus string `json:"syncStatus"`
		} `json:"states"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Action != "watched" || len(result.States) != 2 {
		t.Fatalf("bulk response: %s (%v)", w.Body.String(), err)
	}
	for _, state := range result.States {
		if !state.Watched || state.Hidden || state.SyncStatus != "not_applicable" {
			t.Fatalf("unexpected bulk state: %+v", state)
		}
		if state.ContentKey == first && state.Sequence != 3 {
			t.Fatalf("existing state sequence = %d, want 3", state.Sequence)
		}
		if state.ContentKey == second && state.Sequence != 1 {
			t.Fatalf("new state sequence = %d, want 1", state.Sequence)
		}
	}
	var progressRows, watchedRows, hiddenRows int
	if err := f.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM progress WHERE user_id=$1 AND content_key=ANY($2::text[])),
		(SELECT count(*) FROM library_item_state WHERE user_id=$1 AND content_key=ANY($2::text[]) AND watched),
		(SELECT count(*) FROM library_item_state WHERE user_id=$1 AND content_key=ANY($2::text[]) AND hidden)`,
		f.userID, []string{first, second}).Scan(&progressRows, &watchedRows, &hiddenRows); err != nil {
		t.Fatal(err)
	}
	if progressRows != 0 || watchedRows != 2 || hiddenRows != 0 {
		t.Fatalf("bulk persistence progress=%d watched=%d hidden=%d", progressRows, watchedRows, hiddenRows)
	}
	states, err := f.api.libraryItemStatesForKeys(ctx, f.userID, []string{first, second})
	if err != nil || len(states) != 2 || states[first]["watched"] != true || states[second]["watched"] != true {
		t.Fatalf("library states lookup = %#v (%v)", states, err)
	}
}

func TestPutLibraryItemsStateRejectsForeignKeysWithoutChanges(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	owned := strings.Repeat("c", 64)
	foreign := strings.Repeat("d", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,playback_id,trakt_sync_status)
		VALUES($1,$2,'Owned episode','episode',20,100,'owned-playback','local')`, f.userID, owned); err != nil {
		t.Fatal(err)
	}
	body := `{"action":"watched","contentKeys":["` + owned + `","` + foreign + `"]}`
	r := sessionRequest(http.MethodPut, "/api/v1/library/items/bulk-state", f.userID, strings.NewReader(body))
	w := httptest.NewRecorder()
	f.api.putLibraryItemsState(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("foreign bulk action returned %d: %s", w.Code, w.Body.String())
	}
	var progressRows, stateRows int
	if err := f.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM progress WHERE user_id=$1 AND content_key=$2),
		(SELECT count(*) FROM library_item_state WHERE user_id=$1 AND content_key=ANY($3::text[]))`,
		f.userID, owned, []string{owned, foreign}).Scan(&progressRows, &stateRows); err != nil {
		t.Fatal(err)
	}
	if progressRows != 1 || stateRows != 0 {
		t.Fatalf("rejected bulk action changed rows progress=%d states=%d", progressRows, stateRows)
	}
	r = sessionRequest(http.MethodPut, "/api/v1/library/items/bulk-state", f.userID, strings.NewReader(`{"action":"unwatched","contentKeys":["`+owned+`"]}`))
	w = httptest.NewRecorder()
	f.api.putLibraryItemsState(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("unsupported bulk action returned %d: %s", w.Code, w.Body.String())
	}
}

func TestGetLibraryWatchedReturnsCompletedMoviesAndRespectsUnwatched(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	stateWatched := strings.Repeat("1", 64)
	progressWatched := strings.Repeat("2", 64)
	explicitUnwatched := strings.Repeat("3", 64)
	episodeWatched := strings.Repeat("4", 64)
	seriesWatched := strings.Repeat("5", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO library_item_state(user_id,content_key,kind,watched,updated_at)
		VALUES($1,$2,'movie',true,now()),($1,$3,'episode',true,now()),($1,$4,'series',true,now())`, f.userID, stateWatched, episodeWatched, seriesWatched); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO progress(user_id,content_key,title,kind,position_seconds,duration_seconds,updated_at,trakt_sync_status)
		VALUES($1,$2,'Completed movie','movie',96,100,now()-interval '1 hour','local'),
		      ($1,$3,'Explicit unwatched','movie',96,100,now()-interval '1 hour','local')`, f.userID, progressWatched, explicitUnwatched); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO library_item_state(user_id,content_key,kind,watched,updated_at)
		VALUES($1,$2,'movie',false,now())`, f.userID, explicitUnwatched); err != nil {
		t.Fatal(err)
	}
	r := sessionRequest(http.MethodGet, "/api/v1/library/watched?kind=movie", f.userID, nil)
	w := httptest.NewRecorder()
	f.api.getLibraryWatched(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("watched lookup returned %d: %s", w.Code, w.Body.String())
	}
	var result struct {
		Kind        string   `json:"kind"`
		ContentKeys []string `json:"contentKeys"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Kind != "movie" {
		t.Fatalf("watched response: %s (%v)", w.Body.String(), err)
	}
	found := map[string]bool{}
	for _, key := range result.ContentKeys {
		found[key] = true
	}
	if !found[stateWatched] || !found[progressWatched] || found[explicitUnwatched] || found[episodeWatched] || len(found) != 2 {
		t.Fatalf("watched movie keys = %#v", result.ContentKeys)
	}
	r = sessionRequest(http.MethodGet, "/api/v1/library/watched?kind=series", f.userID, nil)
	w = httptest.NewRecorder()
	f.api.getLibraryWatched(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("series watched lookup returned %d: %s", w.Code, w.Body.String())
	}
	var seriesResult struct {
		Kind        string   `json:"kind"`
		ContentKeys []string `json:"contentKeys"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &seriesResult); err != nil || seriesResult.Kind != "series" || len(seriesResult.ContentKeys) != 1 || seriesResult.ContentKeys[0] != seriesWatched {
		t.Fatalf("series watched response: %s (%v)", w.Body.String(), err)
	}
	r = sessionRequest(http.MethodGet, "/api/v1/library/watched?kind=live", f.userID, nil)
	w = httptest.NewRecorder()
	f.api.getLibraryWatched(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid watched kind returned %d", w.Code)
	}
}

func TestPutProgressAcceptsActivePlaybackWithoutRAMCatalogEntry(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	contentKey := strings.Repeat("d", 64)
	f.api.private.mu.Lock()
	f.api.private.playbacks["fixture-playback"] = &playback{
		ID: "fixture-playback", UserID: f.userID, ContentKey: contentKey, Kind: "movie",
		Title: "Direct playback film", StartedAt: time.Now().UTC(), ExpiresAt: time.Now().Add(time.Minute),
	}
	f.api.private.mu.Unlock()
	body := `{"contentKey":"` + contentKey + `","title":"Client title","kind":"movie","positionSeconds":42,"durationSeconds":100,"playbackId":"fixture-playback","sequence":1}`
	r := sessionRequest(http.MethodPut, "/api/v1/progress", f.userID, strings.NewReader(body))
	w := httptest.NewRecorder()
	f.api.putProgress(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("direct playback progress returned %d: %s", w.Code, w.Body.String())
	}
	var title string
	var position float64
	if err := f.pool.QueryRow(context.Background(), `SELECT title,position_seconds FROM progress WHERE user_id=$1 AND content_key=$2`, f.userID, contentKey).Scan(&title, &position); err != nil {
		t.Fatal(err)
	}
	if title != "Direct playback film" || position != 42 {
		t.Fatalf("saved progress title=%q position=%v", title, position)
	}
}
