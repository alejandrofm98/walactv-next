-- Optional per-user OpenSubtitles application API key when the server has none configured.
ALTER TABLE opensubtitles_accounts
  ADD COLUMN api_key_ciphertext bytea;
