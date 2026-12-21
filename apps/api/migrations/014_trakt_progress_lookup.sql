-- Bound Trakt progress mapping by verified TMDB identity and episode coordinates.
CREATE INDEX tmdb_item_resolutions_canonical_lookup_idx
  ON tmdb_item_resolutions(user_id,source_id,kind,canonical_id,item_id)
  WHERE status='resolved' AND external_ids_checked=true AND canonical_id IS NOT NULL;

CREATE INDEX tmdb_episode_resolutions_progress_lookup_idx
  ON tmdb_episode_resolutions(user_id,source_id,tmdb_series_id,generation,season_number,episode_number,series_item_id,episode_item_id)
  WHERE tmdb_series_id IS NOT NULL AND state<>'paused';
