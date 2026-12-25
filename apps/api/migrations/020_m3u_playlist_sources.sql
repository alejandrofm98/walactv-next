-- Private M3U/M3U8 playlist sources. Stream URLs remain encrypted and are
-- never copied into public catalog snapshots or responses. Existing Xtream
-- entries keep stream_ciphertext NULL.
ALTER TABLE source_catalog_entries
  ADD COLUMN stream_ciphertext bytea;

CREATE TABLE source_catalog_episodes (
  source_id text NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  generation bigint NOT NULL,
  series_id text NOT NULL,
  id text NOT NULL,
  title text NOT NULL,
  season integer NOT NULL CHECK (season >= 0),
  episode integer NOT NULL CHECK (episode >= 0),
  extension text NOT NULL DEFAULT '',
  content_key text NOT NULL,
  stream_ciphertext bytea,
  PRIMARY KEY (source_id, generation, series_id, id)
);

CREATE INDEX source_catalog_episodes_series_idx
  ON source_catalog_episodes(source_id, generation, series_id, season, episode);
