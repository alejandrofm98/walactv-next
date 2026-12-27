-- OpenSubtitles integration now uses only the user's API key.
ALTER TABLE opensubtitles_accounts
  DROP COLUMN username_ciphertext,
  DROP COLUMN password_ciphertext;
