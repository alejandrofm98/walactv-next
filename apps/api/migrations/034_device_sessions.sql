ALTER TABLE sessions
  ADD COLUMN id text NOT NULL DEFAULT gen_random_uuid()::text,
  ADD COLUMN session_kind text NOT NULL DEFAULT 'web',
  ADD COLUMN device_name text NOT NULL DEFAULT '';

ALTER TABLE sessions
  ADD CONSTRAINT sessions_session_kind_check CHECK (session_kind IN ('web', 'device')),
  ADD CONSTRAINT sessions_device_name_check CHECK (
    (session_kind = 'web' AND device_name = '')
    OR (session_kind = 'device' AND char_length(btrim(device_name)) BETWEEN 1 AND 80)
  );

CREATE UNIQUE INDEX sessions_id_key ON sessions(id);
CREATE INDEX sessions_user_active_idx ON sessions(user_id, idle_expires_at, absolute_expires_at);
