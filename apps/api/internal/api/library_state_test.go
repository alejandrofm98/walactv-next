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
