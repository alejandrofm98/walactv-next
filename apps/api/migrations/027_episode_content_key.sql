-- Store the stable episode content key with each resolved episode identity so
-- Seguir viendo can resolve missing destinations by indexed key instead of
-- recomputing HMACs over every episode row on each request.
ALTER TABLE tmdb_episode_resolutions
  ADD COLUMN content_key text NOT NULL DEFAULT '';

CREATE INDEX tmdb_episode_resolutions_content_key_idx
  ON tmdb_episode_resolutions(user_id,content_key)
  WHERE content_key<>'' AND state<>'paused';

CREATE INDEX tmdb_episode_resolutions_unkeyed_idx
  ON tmdb_episode_resolutions(user_id,source_id)
  WHERE content_key='';
