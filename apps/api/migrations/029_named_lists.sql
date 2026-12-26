-- Named private lists per account (items resolved against the active source on read).
CREATE TABLE user_lists (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  title text NOT NULL CHECK (octet_length(title) BETWEEN 1 AND 240),
  note text NOT NULL DEFAULT '' CHECK (octet_length(note) <= 360),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX user_lists_user_created_idx
  ON user_lists(user_id, created_at DESC, id);

CREATE TABLE user_list_items (
  id text PRIMARY KEY,
  list_id text NOT NULL REFERENCES user_lists(id) ON DELETE CASCADE,
  content_key text NOT NULL CHECK (length(content_key) = 64),
  kind text NOT NULL CHECK (kind IN ('live','movie','series','episode')),
  title text NOT NULL CHECK (octet_length(title) BETWEEN 1 AND 500),
  added_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (list_id, content_key)
);

CREATE INDEX user_list_items_list_added_idx
  ON user_list_items(list_id, added_at DESC, id);
