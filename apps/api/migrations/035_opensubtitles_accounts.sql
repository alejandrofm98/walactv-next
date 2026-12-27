-- Per-user OpenSubtitles credentials stored encrypted with IPTV_ENCRYPTION_KEY.
CREATE TABLE opensubtitles_accounts (
  user_id text PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  username_ciphertext bytea NOT NULL,
  password_ciphertext bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
