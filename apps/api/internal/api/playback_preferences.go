package api

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type subtitleStyle struct {
	Size       string `json:"size"`
	Color      string `json:"color"`
	Background string `json:"background"`
	Bold       bool   `json:"bold"`
	Outline    bool   `json:"outline"`
	Position   string `json:"position"`
}

type playbackPreferences struct {
	AudioLanguage       string        `json:"audioLanguage"`
	SubtitleLanguage    string        `json:"subtitleLanguage"`
	ForcedSubtitles     bool          `json:"forcedSubtitles"`
	OnlyPreferredTracks bool          `json:"onlyPreferredTracks"`
	SubtitleStyle       subtitleStyle `json:"subtitleStyle"`
	PlaybackSpeed       float64       `json:"playbackSpeed"`
	RememberTracks      bool          `json:"rememberTracks"`
	AutoSkipIntro       bool          `json:"autoSkipIntro"`
	AutoSkipRecap       bool          `json:"autoSkipRecap"`
	AutoplayNext        bool          `json:"autoplayNext"`
	NextEpisodeTrigger  string        `json:"nextEpisodeTrigger"`
	StillWatching       bool          `json:"stillWatching"`
	StillWatchingEvery  int           `json:"stillWatchingEvery"`
	BlurUnwatched       bool          `json:"blurUnwatched"`
}

func defaultPlaybackPreferences() playbackPreferences {
	return playbackPreferences{
		AudioLanguage:      "es",
		SubtitleLanguage:   "es",
		ForcedSubtitles:    true,
		SubtitleStyle:      subtitleStyle{Size: "M", Color: "white", Background: "dark", Outline: true, Position: "down"},
		PlaybackSpeed:      1,
		RememberTracks:     true,
		NextEpisodeTrigger: "credits",
		StillWatching:      true,
		StillWatchingEvery: 3,
		BlurUnwatched:      true,
	}
}

func validSubtitleStyle(style subtitleStyle) bool {
	switch style.Size {
	case "S", "M", "L":
	default:
		return false
	}
	switch style.Color {
	case "white", "menta", "amber":
	default:
		return false
	}
	switch style.Background {
	case "dark", "soft", "none":
	default:
		return false
	}
	switch style.Position {
	case "down", "center", "up":
	default:
		return false
	}
	return true
}

func validPlaybackPreferences(prefs playbackPreferences) bool {
	switch prefs.AudioLanguage {
	case "es", "en", "original":
	default:
		return false
	}
	switch prefs.SubtitleLanguage {
	case "es", "en", "off":
	default:
		return false
	}
	if !validSubtitleStyle(prefs.SubtitleStyle) {
		return false
	}
	switch prefs.PlaybackSpeed {
	case 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2:
	default:
		return false
	}
	switch prefs.NextEpisodeTrigger {
	case "credits", "end":
	default:
		return false
	}
	return prefs.StillWatchingEvery >= 2 && prefs.StillWatchingEvery <= 10
}

func (a *API) loadPlaybackPreferences(ctx context.Context, userID string) (playbackPreferences, error) {
	prefs := defaultPlaybackPreferences()
	var style []byte
	err := a.cfg.DB.QueryRow(ctx, `SELECT audio_language,subtitle_language,forced_subtitles,only_preferred_tracks,subtitle_style::text,
		playback_speed,remember_tracks,auto_skip_intro,auto_skip_recap,autoplay_next,next_episode_trigger,still_watching,still_watching_every,blur_unwatched
		FROM user_playback_preferences WHERE user_id=$1`, userID).Scan(
		&prefs.AudioLanguage, &prefs.SubtitleLanguage, &prefs.ForcedSubtitles, &prefs.OnlyPreferredTracks, &style,
		&prefs.PlaybackSpeed, &prefs.RememberTracks, &prefs.AutoSkipIntro, &prefs.AutoSkipRecap, &prefs.AutoplayNext,
		&prefs.NextEpisodeTrigger, &prefs.StillWatching, &prefs.StillWatchingEvery, &prefs.BlurUnwatched)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultPlaybackPreferences(), nil
	}
	if err != nil {
		return prefs, err
	}
	var parsed subtitleStyle
	if err := json.Unmarshal(style, &parsed); err != nil || !validSubtitleStyle(parsed) {
		// A row written before stricter validation must not break playback.
		parsed = defaultPlaybackPreferences().SubtitleStyle
	}
	prefs.SubtitleStyle = parsed
	if math.IsNaN(prefs.PlaybackSpeed) || math.IsInf(prefs.PlaybackSpeed, 0) || !validPlaybackPreferences(prefs) {
		prefs = defaultPlaybackPreferences()
	}
	return prefs, nil
}

func (a *API) getPlaybackPreferences(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "PLAYBACK_PREFERENCES_UNAVAILABLE", "No se pudieron cargar las preferencias de reproducción.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	prefs, err := a.loadPlaybackPreferences(ctx, requestSession(r).User.ID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "PLAYBACK_PREFERENCES_UNAVAILABLE", "No se pudieron cargar las preferencias de reproducción.")
		return
	}
	writeJSON(w, http.StatusOK, prefs)
}

func (a *API) putPlaybackPreferences(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "PLAYBACK_PREFERENCES_UNAVAILABLE", "No se pudieron guardar las preferencias de reproducción.")
		return
	}
	var input playbackPreferences
	if decodeJSON(w, r, &input) != nil || !validPlaybackPreferences(input) {
		writeError(w, http.StatusBadRequest, "INVALID_PREFERENCES", "Revisa las preferencias de reproducción.")
		return
	}
	style, err := json.Marshal(input.SubtitleStyle)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudieron guardar las preferencias de reproducción.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	_, err = a.cfg.DB.Exec(ctx, `INSERT INTO user_playback_preferences(
		user_id,audio_language,subtitle_language,forced_subtitles,only_preferred_tracks,subtitle_style,
		playback_speed,remember_tracks,auto_skip_intro,auto_skip_recap,autoplay_next,next_episode_trigger,
		still_watching,still_watching_every,blur_unwatched,updated_at)
		VALUES($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9,$10,$11,$12,$13,$14,$15,now())
		ON CONFLICT (user_id) DO UPDATE SET
		audio_language=EXCLUDED.audio_language,subtitle_language=EXCLUDED.subtitle_language,
		forced_subtitles=EXCLUDED.forced_subtitles,only_preferred_tracks=EXCLUDED.only_preferred_tracks,
		subtitle_style=EXCLUDED.subtitle_style,playback_speed=EXCLUDED.playback_speed,
		remember_tracks=EXCLUDED.remember_tracks,auto_skip_intro=EXCLUDED.auto_skip_intro,
		auto_skip_recap=EXCLUDED.auto_skip_recap,autoplay_next=EXCLUDED.autoplay_next,
		next_episode_trigger=EXCLUDED.next_episode_trigger,still_watching=EXCLUDED.still_watching,
		still_watching_every=EXCLUDED.still_watching_every,blur_unwatched=EXCLUDED.blur_unwatched,
		updated_at=now()`,
		requestSession(r).User.ID, input.AudioLanguage, input.SubtitleLanguage, input.ForcedSubtitles,
		input.OnlyPreferredTracks, string(style), input.PlaybackSpeed, input.RememberTracks,
		input.AutoSkipIntro, input.AutoSkipRecap, input.AutoplayNext, input.NextEpisodeTrigger,
		input.StillWatching, input.StillWatchingEvery, input.BlurUnwatched)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "PLAYBACK_PREFERENCES_UNAVAILABLE", "No se pudieron guardar las preferencias de reproducción.")
		return
	}
	writeJSON(w, http.StatusOK, input)
}
