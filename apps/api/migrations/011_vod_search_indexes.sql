-- Substring searches are common in provider titles. These indexes are
-- additive and can remain in place if the application image is rolled back.
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX source_catalog_vod_trigram_idx ON source_catalog_entries
  USING gin(title_search gin_trgm_ops) WHERE kind IN ('movie','series');
CREATE INDEX source_catalog_vod_order_idx ON source_catalog_entries
  (source_id,generation,kind,title_search,id) WHERE kind IN ('movie','series');
