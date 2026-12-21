-- Bound duplicate-version lookup by verified IMDb without scanning a full
-- source catalog. Provider IDs take precedence; private resolutions are used
-- only when the catalog row has no structured IMDb ID.
CREATE INDEX source_catalog_entries_imdb_lookup_idx
  ON source_catalog_entries(source_id,generation,kind,imdb_id,id)
  WHERE imdb_id IS NOT NULL;

CREATE INDEX tmdb_item_resolutions_imdb_lookup_idx
  ON tmdb_item_resolutions(user_id,source_id,kind,imdb_id,item_id)
  WHERE status='resolved' AND external_ids_checked=true AND imdb_id IS NOT NULL;
