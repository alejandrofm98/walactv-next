-- Playback, subtitle style and binge preferences persisted per account.
CREATE TABLE user_playback_preferences (
  user_id text PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  audio_language text NOT NULL DEFAULT 'es' CHECK (audio_language IN ('es','en','original')),
  subtitle_language text NOT NULL DEFAULT 'es' CHECK (subtitle_language IN ('es','en','off')),
  forced_subtitles boolean NOT NULL DEFAULT true,
  only_preferred_tracks boolean NOT NULL DEFAULT false,
  subtitle_style jsonb NOT NULL DEFAULT '{"size":"M","color":"white","background":"dark","bold":false,"outline":true,"position":"down"}'::jsonb
    CHECK (jsonb_typeof(subtitle_style) = 'object'),
  playback_speed double precision NOT NULL DEFAULT 1.0 CHECK (playback_speed IN (0.75,1.0,1.25,1.5)),
  remember_tracks boolean NOT NULL DEFAULT true,
  auto_skip_intro boolean NOT NULL DEFAULT false,
  auto_skip_recap boolean NOT NULL DEFAULT false,
  autoplay_next boolean NOT NULL DEFAULT false,
  next_episode_trigger text NOT NULL DEFAULT 'credits' CHECK (next_episode_trigger IN ('credits','end')),
  still_watching boolean NOT NULL DEFAULT true,
  still_watching_every integer NOT NULL DEFAULT 3 CHECK (still_watching_every BETWEEN 2 AND 10),
  blur_unwatched boolean NOT NULL DEFAULT true,
  updated_at timestamptz NOT NULL DEFAULT now()
);
