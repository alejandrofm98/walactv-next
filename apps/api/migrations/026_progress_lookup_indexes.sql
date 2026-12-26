-- Index the read paths used while resolving Seguir viendo and Trakt playback.
-- Lookup by verified external IDs must not traverse a whole user's resolutions
-- index when source_id is unknown, and catalog destination lookups must not
-- scan every VOD entry on each progress request.
DROP INDEX IF EXISTS tmdb_item_resolutions_imdb_lookup_idx;
DROP INDEX IF EXISTS tmdb_item_resolutions_canonical_lookup_idx;

CREATE INDEX tmdb_item_resolutions_imdb_lookup_idx
  ON tmdb_item_resolutions(user_id,kind,imdb_id,source_id,item_id)
  WHERE status='resolved' AND external_ids_checked=true AND imdb_id IS NOT NULL;

CREATE INDEX tmdb_item_resolutions_canonical_lookup_idx
  ON tmdb_item_resolutions(user_id,kind,canonical_id,source_id,item_id)
  WHERE status='resolved' AND external_ids_checked=true AND canonical_id IS NOT NULL;

CREATE INDEX source_catalog_entries_content_key_idx
  ON source_catalog_entries(content_key,kind,source_id,generation);

CREATE INDEX source_catalog_episodes_content_key_idx
  ON source_catalog_episodes(content_key,source_id,generation);
