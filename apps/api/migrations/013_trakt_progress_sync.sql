CREATE TABLE trakt_accounts (
  user_id text PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  access_token_ciphertext bytea NOT NULL,
  refresh_token_ciphertext bytea NOT NULL,
  expires_at timestamptz NOT NULL,
  connected_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE trakt_device_authorizations (
  user_id text PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  device_code_ciphertext bytea NOT NULL,
  expires_at timestamptz NOT NULL,
  interval_seconds integer NOT NULL CHECK (interval_seconds BETWEEN 1 AND 300),
  next_poll_at timestamptz NOT NULL
);
