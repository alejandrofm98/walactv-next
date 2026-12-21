-- Public canonical metadata is shared, while source availability remains private.
-- Existing verified resolutions are queued once; work starts only in the API.
CREATE TABLE tmdb_catalog_metadata_queue (
  kind text NOT NULL CHECK (kind IN ('movie','series')),
  canonical_id bigint NOT NULL CHECK (canonical_id > 0),
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  lease_until timestamptz,
  PRIMARY KEY (kind,canonical_id)
);

INSERT INTO tmdb_catalog_metadata_queue(kind,canonical_id)
SELECT DISTINCT r.kind,r.canonical_id FROM tmdb_item_resolutions r
WHERE r.status='resolved' AND r.external_ids_checked AND r.canonical_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM tmdb_metadata_cache m WHERE m.kind=r.kind AND m.canonical_id=r.canonical_id AND m.language='es-ES')
ON CONFLICT DO NOTHING;

CREATE INDEX tmdb_catalog_metadata_due_idx ON tmdb_catalog_metadata_queue(next_attempt_at,kind,canonical_id);

CREATE FUNCTION enqueue_vod_metadata() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.status='resolved' AND NEW.external_ids_checked AND NEW.canonical_id IS NOT NULL
     AND NOT EXISTS (SELECT 1 FROM tmdb_metadata_cache m WHERE m.kind=NEW.kind AND m.canonical_id=NEW.canonical_id AND m.language='es-ES') THEN
    INSERT INTO tmdb_catalog_metadata_queue(kind,canonical_id) VALUES(NEW.kind,NEW.canonical_id)
    ON CONFLICT DO NOTHING;
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER enqueue_vod_metadata_on_resolution
AFTER INSERT OR UPDATE OF status,external_ids_checked,canonical_id ON tmdb_item_resolutions
FOR EACH ROW EXECUTE FUNCTION enqueue_vod_metadata();
