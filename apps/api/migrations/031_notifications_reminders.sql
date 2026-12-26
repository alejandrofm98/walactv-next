-- Private in-app notifications and event/series reminders.
CREATE TABLE user_reminders (
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('series','event')),
  reminder_key text NOT NULL CHECK (length(reminder_key) BETWEEN 1 AND 100),
  title text NOT NULL CHECK (octet_length(title) BETWEEN 1 AND 500),
  detail text NOT NULL DEFAULT '' CHECK (octet_length(detail) <= 1000),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, kind, reminder_key)
);

CREATE TABLE user_notifications (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  type text NOT NULL CHECK (type IN ('series','event','release')),
  title text NOT NULL CHECK (octet_length(title) BETWEEN 1 AND 300),
  body text NOT NULL DEFAULT '' CHECK (octet_length(body) <= 1000),
  action_label text NOT NULL DEFAULT '',
  target_kind text NOT NULL DEFAULT '',
  target_key text NOT NULL DEFAULT '',
  dedupe_key text NOT NULL,
  read_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (user_id, dedupe_key)
);

CREATE INDEX user_notifications_user_created_idx
  ON user_notifications(user_id, created_at DESC, id);
