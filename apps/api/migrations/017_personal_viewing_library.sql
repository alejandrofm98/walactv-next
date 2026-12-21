-- Durable local viewing decisions and exact series follows.
ALTER TABLE sources
  ADD CONSTRAINT sources_id_user_id_unique UNIQUE (id,user_id);

CREATE TABLE library_item_state (
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  content_key text NOT NULL CHECK (length(content_key)=64),
  kind text NOT NULL CHECK (kind IN ('movie','episode')),
  watched boolean NOT NULL DEFAULT false,
  hidden boolean NOT NULL DEFAULT false,
  action_sequence bigint NOT NULL DEFAULT 0 CHECK (action_sequence>=0),
  trakt_sync_status text NOT NULL DEFAULT 'not_applicable'
    CHECK (trakt_sync_status IN ('not_applicable','pending','synced','failed')),
  trakt_error_code text NOT NULL DEFAULT '',
  last_action text NOT NULL DEFAULT ''
    CHECK (last_action IN ('','watched','unwatched','hidden','restart')),
  restart_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id,content_key)
);

CREATE INDEX library_item_state_user_updated_idx
  ON library_item_state(user_id,updated_at DESC);

CREATE TABLE series_follows (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  source_id text NOT NULL,
  series_id text NOT NULL CHECK (series_id ~ '^[0-9]{1,32}$'),
  content_key text NOT NULL CHECK (length(content_key)=64),
  title text NOT NULL CHECK (octet_length(title) BETWEEN 1 AND 500),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (source_id,user_id) REFERENCES sources(id,user_id) ON DELETE CASCADE,
  UNIQUE (user_id,source_id,series_id)
);

CREATE INDEX series_follows_user_created_idx
  ON series_follows(user_id,created_at DESC,id);

CREATE TABLE trakt_library_action_outbox (
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  content_key text NOT NULL CHECK (length(content_key)=64),
  action_sequence bigint NOT NULL CHECK (action_sequence>=1),
  action text NOT NULL CHECK (action IN ('watched','unwatched','hidden','restart')),
  identity jsonb NOT NULL CHECK (jsonb_typeof(identity)='object'),
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','failed')),
  attempts integer NOT NULL DEFAULT 0 CHECK (attempts>=0),
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  lease_until timestamptz,
  last_error_code text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id,content_key)
);

CREATE INDEX trakt_library_action_outbox_due_idx
  ON trakt_library_action_outbox(next_attempt_at,created_at)
  WHERE state='pending';

CREATE INDEX trakt_library_action_outbox_user_updated_idx
  ON trakt_library_action_outbox(user_id,updated_at DESC);
