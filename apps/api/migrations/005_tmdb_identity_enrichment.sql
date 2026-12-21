-- Private, consent-gated TMDB identity enrichment. This migration is additive;
-- it performs no provider requests and does not backfill the IPTV catalog.
ALTER TABLE tmdb_item_resolutions
  ADD COLUMN imdb_id text CHECK (imdb_id IS NULL OR imdb_id ~ '^tt[0-9]{7,10}$'),
  ADD COLUMN canonical_year integer CHECK (canonical_year IS NULL OR canonical_year BETWEEN 1888 AND 2200),
  ADD COLUMN search_key text NOT NULL DEFAULT '',
  ADD COLUMN external_ids_checked boolean NOT NULL DEFAULT false;

CREATE INDEX tmdb_item_resolutions_search_key_idx
  ON tmdb_item_resolutions(user_id, source_id, kind, search_key, expires_at)
  WHERE status = 'resolved' AND canonical_id IS NOT NULL;

CREATE TABLE source_identity_jobs (
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  source_id text NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('movie','series')),
  consented_at timestamptz NOT NULL,
  consent_revoked_at timestamptz,
  state text NOT NULL CHECK (state IN ('queued','running','paused','complete')),
  generation bigint NOT NULL DEFAULT 0 CHECK (generation >= 0),
  checkpoint_item_id text NOT NULL DEFAULT '',
  processed bigint NOT NULL DEFAULT 0 CHECK (processed >= 0),
  linked bigint NOT NULL DEFAULT 0 CHECK (linked >= 0),
  unresolved bigint NOT NULL DEFAULT 0 CHECK (unresolved >= 0),
  ambiguous bigint NOT NULL DEFAULT 0 CHECK (ambiguous >= 0),
  without_imdb bigint NOT NULL DEFAULT 0 CHECK (without_imdb >= 0),
  reason text NOT NULL DEFAULT '',
  retry_after timestamptz,
  run_id text NOT NULL DEFAULT '',
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY(user_id, source_id, kind)
);
CREATE INDEX source_identity_jobs_runnable_idx ON source_identity_jobs(state, updated_at);

CREATE TABLE tmdb_episode_resolutions (
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  source_id text NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  series_item_id text NOT NULL,
  episode_item_id text NOT NULL,
  fingerprint text NOT NULL,
  parent_fingerprint text NOT NULL,
  generation bigint NOT NULL CHECK (generation > 0),
  tmdb_series_id bigint CHECK (tmdb_series_id IS NULL OR tmdb_series_id > 0),
  season_number integer NOT NULL CHECK (season_number >= 0),
  episode_number integer NOT NULL CHECK (episode_number >= 0),
  tmdb_episode_id bigint CHECK (tmdb_episode_id IS NULL OR tmdb_episode_id > 0),
  imdb_id text CHECK (imdb_id IS NULL OR imdb_id ~ '^tt[0-9]{7,10}$'),
  state text NOT NULL CHECK (state IN ('pending','resolved','unresolved','paused')),
  checked_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY(user_id, source_id, series_item_id, episode_item_id),
  FOREIGN KEY(source_id) REFERENCES sources(id) ON DELETE CASCADE
);
CREATE INDEX tmdb_episode_resolutions_pending_idx
  ON tmdb_episode_resolutions(user_id, source_id, state, series_item_id, season_number, episode_number)
  WHERE state IN ('pending','paused');
