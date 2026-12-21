-- Exact title-query negative results are reused privately within one
-- user/source/type. Keep the lookup indexed without indexing empty provenance
-- keys or direct-ID resolutions.
CREATE INDEX tmdb_item_resolutions_search_negative_idx
  ON tmdb_item_resolutions(user_id, source_id, kind, search_key, expires_at)
  WHERE status IN ('ambiguous','unresolved') AND search_key <> '';
