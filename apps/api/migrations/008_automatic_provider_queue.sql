-- Additive storage for automatic catalog checks and identity work.
-- No jobs or provider calls are started by the migration.
CREATE TABLE source_automatic_schedule (
  source_id text PRIMARY KEY REFERENCES sources(id) ON DELETE CASCADE,
  next_sync_at timestamptz NOT NULL DEFAULT now(),
  last_started_at timestamptz,
  last_succeeded_at timestamptz,
  last_error text NOT NULL DEFAULT ''
);

CREATE INDEX source_automatic_schedule_due_idx
  ON source_automatic_schedule(next_sync_at, source_id);

-- Verified title-search decisions may be reused across accounts. Only the
-- normalized search hash and public IDs are shared; availability is not.
CREATE TABLE automatic_identity_cache (
  kind text NOT NULL CHECK (kind IN ('movie','series')),
  search_key text NOT NULL,
  status text NOT NULL CHECK (status IN ('resolved','unresolved','ambiguous')),
  canonical_id bigint,
  imdb_id text,
  canonical_year integer,
  expires_at timestamptz NOT NULL,
  PRIMARY KEY(kind,search_key),
  CHECK ((status='resolved' AND canonical_id IS NOT NULL) OR (status<>'resolved' AND canonical_id IS NULL))
);

CREATE TABLE source_automatic_identity_queue (
  source_id text NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('movie','series')),
  item_id text NOT NULL,
  generation bigint NOT NULL CHECK (generation > 0),
  title text NOT NULL,
  release_year integer,
  tmdb_id bigint,
  imdb_id text,
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','running','complete')),
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  lease_token text,
  lease_expires_at timestamptz,
  episode_scan_next_at timestamptz NOT NULL DEFAULT now(),
  episode_scan_token text,
  episode_scan_expires_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (source_id, kind, item_id),
  CHECK ((lease_token IS NULL) = (lease_expires_at IS NULL)),
  CHECK ((episode_scan_token IS NULL) = (episode_scan_expires_at IS NULL)),
  CHECK ((state = 'running') = (lease_token IS NOT NULL))
);

CREATE INDEX source_automatic_identity_due_idx
  ON source_automatic_identity_queue(next_attempt_at, source_id, kind, item_id)
  WHERE state = 'pending';
CREATE INDEX source_automatic_identity_lease_idx
  ON source_automatic_identity_queue(lease_expires_at)
  WHERE state = 'running';
CREATE INDEX source_automatic_identity_refresh_idx
  ON source_automatic_identity_queue(next_attempt_at, source_id, kind, item_id)
  WHERE state = 'complete';
CREATE INDEX source_automatic_series_scan_idx
  ON source_automatic_identity_queue(episode_scan_next_at, source_id, item_id)
  WHERE kind = 'series' AND state = 'complete';

ALTER TABLE tmdb_episode_resolutions
  ADD COLUMN automatic_content_fingerprint text NOT NULL DEFAULT '',
  ADD COLUMN automatic_lease_token text,
  ADD COLUMN automatic_lease_expires_at timestamptz,
  ADD COLUMN automatic_next_attempt_at timestamptz NOT NULL DEFAULT now(),
  ADD CONSTRAINT automatic_episode_lease_pair CHECK ((automatic_lease_token IS NULL) = (automatic_lease_expires_at IS NULL));
CREATE INDEX tmdb_episode_automatic_due_idx
  ON tmdb_episode_resolutions(automatic_next_attempt_at, source_id, series_item_id)
  WHERE automatic_content_fingerprint <> '';
