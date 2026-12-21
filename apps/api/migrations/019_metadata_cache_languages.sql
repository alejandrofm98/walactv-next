-- Account preferences support es-ES, es-MX and en-US; the localized metadata
-- cache must accept every supported account locale.
ALTER TABLE tmdb_metadata_cache DROP CONSTRAINT IF EXISTS tmdb_metadata_cache_language_check;
ALTER TABLE tmdb_metadata_cache ADD CONSTRAINT tmdb_metadata_cache_language_check
  CHECK (language IN ('es-ES','es-MX','en-US'));

ALTER TABLE tmdb_season_cache DROP CONSTRAINT IF EXISTS tmdb_season_cache_language_check;
ALTER TABLE tmdb_season_cache ADD CONSTRAINT tmdb_season_cache_language_check
  CHECK (language IN ('es-ES','es-MX','en-US'));
