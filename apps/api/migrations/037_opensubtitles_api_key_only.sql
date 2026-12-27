-- Allow connecting OpenSubtitles with only the personal application API key (anonymous quota).
ALTER TABLE opensubtitles_accounts
  ALTER COLUMN username_ciphertext DROP NOT NULL,
  ALTER COLUMN password_ciphertext DROP NOT NULL;
