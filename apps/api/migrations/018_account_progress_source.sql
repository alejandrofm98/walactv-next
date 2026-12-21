ALTER TABLE users
ADD COLUMN progress_source text
CHECK (progress_source IN ('trakt','local'));

UPDATE users u
SET progress_source = CASE
  WHEN EXISTS (SELECT 1 FROM trakt_accounts t WHERE t.user_id=u.id) THEN 'trakt'
  ELSE 'local'
END;

ALTER TABLE users
ALTER COLUMN progress_source SET DEFAULT 'local',
ALTER COLUMN progress_source SET NOT NULL;
