-- Allow playback speeds from 0.5x to 2x in 0.25x steps.
ALTER TABLE user_playback_preferences
  DROP CONSTRAINT IF EXISTS user_playback_preferences_playback_speed_check;
ALTER TABLE user_playback_preferences
  ADD CONSTRAINT user_playback_preferences_playback_speed_check
  CHECK (playback_speed IN (0.5, 0.75, 1.0, 1.25, 1.5, 1.75, 2.0));
