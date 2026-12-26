package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPlaybackPreferencesDefaultsAndRoundTrip(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	get := sessionRequest(http.MethodGet, "/api/v1/account/playback-preferences", f.userID, nil)
	getResponse := httptest.NewRecorder()
	f.api.getPlaybackPreferences(getResponse, get)
	if getResponse.Code != http.StatusOK {
		t.Fatalf("default get returned %d: %s", getResponse.Code, getResponse.Body.String())
	}
	var defaults playbackPreferences
	if err := json.Unmarshal(getResponse.Body.Bytes(), &defaults); err != nil {
		t.Fatal(err)
	}
	if defaults.AutoplayNext || defaults.AutoSkipIntro || defaults.PlaybackSpeed != 1 || defaults.SubtitleStyle.Size != "M" {
		t.Fatalf("unexpected defaults: %+v", defaults)
	}

	input := playbackPreferences{
		AudioLanguage: "en", SubtitleLanguage: "es", ForcedSubtitles: false, OnlyPreferredTracks: true,
		SubtitleStyle: subtitleStyle{Size: "L", Color: "menta", Background: "soft", Bold: true, Outline: false, Position: "up"},
		PlaybackSpeed: 1.25, RememberTracks: false, AutoSkipIntro: true, AutoSkipRecap: true,
		AutoplayNext: true, NextEpisodeTrigger: "end", StillWatching: false, StillWatchingEvery: 4, BlurUnwatched: false,
	}
	body, _ := json.Marshal(input)
	put := sessionRequest(http.MethodPut, "/api/v1/account/playback-preferences", f.userID, strings.NewReader(string(body)))
	putResponse := httptest.NewRecorder()
	f.api.putPlaybackPreferences(putResponse, put)
	if putResponse.Code != http.StatusOK {
		t.Fatalf("put returned %d: %s", putResponse.Code, putResponse.Body.String())
	}
	get = sessionRequest(http.MethodGet, "/api/v1/account/playback-preferences", f.userID, nil)
	getResponse = httptest.NewRecorder()
	f.api.getPlaybackPreferences(getResponse, get)
	var loaded playbackPreferences
	if err := json.Unmarshal(getResponse.Body.Bytes(), &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded != input {
		t.Fatalf("loaded %+v want %+v", loaded, input)
	}
}

func TestPlaybackPreferencesAcceptSpeedsFromHalfToDouble(t *testing.T) {
	for _, speed := range []float64{0.5, 0.75, 1, 1.25, 1.5, 1.75, 2} {
		prefs := defaultPlaybackPreferences()
		prefs.PlaybackSpeed = speed
		if !validPlaybackPreferences(prefs) {
			t.Errorf("speed %v should be accepted", speed)
		}
	}
	for _, speed := range []float64{0.25, 2.25} {
		prefs := defaultPlaybackPreferences()
		prefs.PlaybackSpeed = speed
		if validPlaybackPreferences(prefs) {
			t.Errorf("speed %v should be rejected", speed)
		}
	}
}

func TestPlaybackPreferencesRejectInvalidInput(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	valid := defaultPlaybackPreferences()
	cases := []struct {
		name   string
		mutate func(*playbackPreferences)
	}{
		{"audio", func(p *playbackPreferences) { p.AudioLanguage = "fr" }},
		{"subtitle", func(p *playbackPreferences) { p.SubtitleLanguage = "xx" }},
		{"styleSize", func(p *playbackPreferences) { p.SubtitleStyle.Size = "XL" }},
		{"styleColor", func(p *playbackPreferences) { p.SubtitleStyle.Color = "pink" }},
		{"styleBg", func(p *playbackPreferences) { p.SubtitleStyle.Background = "white" }},
		{"stylePos", func(p *playbackPreferences) { p.SubtitleStyle.Position = "left" }},
		{"speed", func(p *playbackPreferences) { p.PlaybackSpeed = 2.25 }},
		{"trigger", func(p *playbackPreferences) { p.NextEpisodeTrigger = "somewhere" }},
		{"every", func(p *playbackPreferences) { p.StillWatchingEvery = 1 }},
	}
	for _, tc := range cases {
		input := valid
		tc.mutate(&input)
		body, _ := json.Marshal(input)
		r := sessionRequest(http.MethodPut, "/api/v1/account/playback-preferences", f.userID, strings.NewReader(string(body)))
		w := httptest.NewRecorder()
		f.api.putPlaybackPreferences(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s returned %d: %s", tc.name, w.Code, w.Body.String())
		}
	}
	unknown := sessionRequest(http.MethodPut, "/api/v1/account/playback-preferences", f.userID, strings.NewReader(`{"unknown":true}`))
	w := httptest.NewRecorder()
	f.api.putPlaybackPreferences(w, unknown)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("unknown field returned %d: %s", w.Code, w.Body.String())
	}
}

func TestPlaybackPreferencesAreIsolatedPerUser(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	otherUser := "other-user"
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO users(id,username,password_hash,role) VALUES($1,'other','hash','admin')`, otherUser); err != nil {
		t.Fatal(err)
	}
	input := defaultPlaybackPreferences()
	input.SubtitleLanguage = "en"
	input.SubtitleStyle.Size = "L"
	body, _ := json.Marshal(input)
	put := sessionRequest(http.MethodPut, "/api/v1/account/playback-preferences", f.userID, strings.NewReader(string(body)))
	putResponse := httptest.NewRecorder()
	f.api.putPlaybackPreferences(putResponse, put)
	if putResponse.Code != http.StatusOK {
		t.Fatalf("put returned %d: %s", putResponse.Code, putResponse.Body.String())
	}
	get := sessionRequest(http.MethodGet, "/api/v1/account/playback-preferences", otherUser, nil)
	getResponse := httptest.NewRecorder()
	f.api.getPlaybackPreferences(getResponse, get)
	var loaded playbackPreferences
	if err := json.Unmarshal(getResponse.Body.Bytes(), &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.SubtitleLanguage != "es" || loaded.SubtitleStyle.Size != "M" {
		t.Fatalf("other user saw shared preferences: %+v", loaded)
	}
}
