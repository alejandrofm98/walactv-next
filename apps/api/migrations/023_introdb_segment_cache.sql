-- Shared cache of public episode segment timestamps from IntroDB.
-- Keys contain only public identifiers (series IMDb id and episode
-- coordinates); no user, source, URL or credentials are stored.
CREATE TABLE introdb_segment_cache (
  imdb_id text NOT NULL CHECK (imdb_id ~ '^tt[0-9]{7,8}$'),
  season integer NOT NULL CHECK (season BETWEEN 1 AND 9999),
  episode integer NOT NULL CHECK (episode BETWEEN 1 AND 99999),
  status text NOT NULL CHECK (status IN ('ready','empty')),
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  fetched_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL,
  PRIMARY KEY (imdb_id, season, episode)
);

CREATE INDEX introdb_segment_cache_expires_idx
  ON introdb_segment_cache(expires_at);
