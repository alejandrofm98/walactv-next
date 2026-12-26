-- Home row personalization and explicit recommendation feedback.
CREATE TABLE user_home_preferences (
  user_id text PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  rows jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(rows) = 'array'),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_content_feedback (
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  content_key text NOT NULL CHECK (length(content_key) = 64),
  liked boolean NOT NULL DEFAULT false,
  disliked boolean NOT NULL DEFAULT false,
  seen boolean NOT NULL DEFAULT false,
  dismissed boolean NOT NULL DEFAULT false,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, content_key)
);

CREATE INDEX user_content_feedback_user_updated_idx
  ON user_content_feedback(user_id, updated_at DESC);
