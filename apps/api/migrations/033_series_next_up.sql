-- Persist the next authorized episode after a completed episode so Seguir
-- viendo can offer it without creating fake playback progress or querying
-- providers on every home load.
CREATE TABLE series_next_up (
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  source_id text NOT NULL,
  series_id text NOT NULL CHECK (series_id ~ '^[0-9]{1,32}$'),
  previous_content_key text NOT NULL CHECK (length(previous_content_key)=64),
  content_key text NOT NULL CHECK (length(content_key)=64),
  episode_id text NOT NULL CHECK (episode_id ~ '^[0-9]{1,32}$'),
  title text NOT NULL CHECK (octet_length(title) BETWEEN 1 AND 500),
  season integer NOT NULL CHECK (season > 0),
  episode integer NOT NULL CHECK (episode > 0),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, source_id, series_id),
  FOREIGN KEY (source_id, user_id) REFERENCES sources(id, user_id) ON DELETE CASCADE
);

CREATE INDEX series_next_up_user_updated_idx
  ON series_next_up(user_id, updated_at DESC);

CREATE INDEX series_next_up_content_idx
  ON series_next_up(user_id, content_key);
