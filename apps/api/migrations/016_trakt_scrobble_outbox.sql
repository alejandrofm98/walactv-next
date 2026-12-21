ALTER TABLE progress
  ADD COLUMN playback_id text NOT NULL DEFAULT '',
  ADD COLUMN playback_started_at timestamptz NOT NULL DEFAULT to_timestamp(0),
  ADD COLUMN client_sequence bigint NOT NULL DEFAULT 0,
  ADD COLUMN trakt_identity boolean NOT NULL DEFAULT false,
  ADD COLUMN trakt_sync_status text NOT NULL DEFAULT 'local'
    CHECK (trakt_sync_status IN ('local','pending','sent','failed'));

CREATE INDEX progress_trakt_pending_idx
  ON progress(user_id,updated_at DESC)
  WHERE trakt_sync_status IN ('pending','failed') OR trakt_identity=false;

CREATE TABLE trakt_scrobble_outbox (
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  playback_id text NOT NULL,
  content_key text NOT NULL,
  playback_started_at timestamptz NOT NULL,
  sequence bigint NOT NULL CHECK (sequence >= 0),
  event text NOT NULL CHECK (event IN ('start','pause','stop')),
  identity jsonb NOT NULL,
  position_seconds double precision NOT NULL CHECK (position_seconds >= 0),
  duration_seconds double precision NOT NULL CHECK (duration_seconds >= 0),
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','failed')),
  attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  lease_until timestamptz,
  last_error_code text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY(user_id,playback_id)
);

CREATE INDEX trakt_scrobble_outbox_due_idx
  ON trakt_scrobble_outbox(next_attempt_at,created_at)
  WHERE state='pending';

CREATE INDEX trakt_scrobble_outbox_content_idx
  ON trakt_scrobble_outbox(user_id,content_key,playback_started_at DESC);
