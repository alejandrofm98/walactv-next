-- Cover stable live channel ordering for keyset previous/next navigation.
CREATE INDEX source_catalog_entries_live_navigation_idx
  ON source_catalog_entries(source_id, generation, kind, title_search, id)
  WHERE kind = 'live';
