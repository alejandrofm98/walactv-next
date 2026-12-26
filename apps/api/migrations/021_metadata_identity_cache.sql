-- Shared canonical external identities avoid repeating TMDB detail requests for
-- every IPTV variant of the same work. The additions are additive: an image
-- without this migration ignores the new tables/columns and keeps working.

CREATE TABLE IF NOT EXISTS tmdb_canonical_identities (
  kind text NOT NULL CHECK (kind IN ('movie','series')),
  canonical_id bigint NOT NULL CHECK (canonical_id > 0),
  imdb_id text CHECK (imdb_id IS NULL OR imdb_id ~ '^tt[0-9]{7,10}$'),
  canonical_year integer CHECK (canonical_year IS NULL OR canonical_year BETWEEN 1888 AND 2200),
  external_ids_checked_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (kind, canonical_id)
);

CREATE TABLE IF NOT EXISTS tmdb_imdb_lookup_cache (
  kind text NOT NULL CHECK (kind IN ('movie','series')),
  imdb_id text NOT NULL CHECK (imdb_id ~ '^tt[0-9]{7,10}$'),
  canonical_id bigint NOT NULL CHECK (canonical_id > 0),
  canonical_year integer CHECK (canonical_year IS NULL OR canonical_year BETWEEN 1888 AND 2200),
  checked_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  PRIMARY KEY (kind, imdb_id)
);

-- The metadata worker keeps a row scheduled for the next refresh instead of
-- deleting it after the first fetch. Track failures so transient TMDB errors
-- use bounded exponential backoff rather than a fixed one-minute retry loop.
ALTER TABLE tmdb_catalog_metadata_queue
  ADD COLUMN IF NOT EXISTS failures integer NOT NULL DEFAULT 0 CHECK (failures >= 0);

CREATE INDEX IF NOT EXISTS tmdb_provider_cooldowns_retry_after_idx
  ON tmdb_provider_cooldowns(retry_after);

-- Seed every verified resolved work already present, scheduling the next check
-- when its localized metadata expires (or immediately when it is missing or
-- already expired). Existing active leases and earlier schedules are preserved.
INSERT INTO tmdb_catalog_metadata_queue(kind,canonical_id,next_attempt_at)
SELECT DISTINCT r.kind, r.canonical_id, COALESCE(m.expires_at, now())
FROM tmdb_item_resolutions r
LEFT JOIN LATERAL (
  SELECT mc.expires_at
  FROM tmdb_metadata_cache mc
  WHERE mc.kind=r.kind AND mc.canonical_id=r.canonical_id AND mc.language='es-ES'
  LIMIT 1
) m ON true
WHERE r.status='resolved'
  AND r.external_ids_checked
  AND r.canonical_id IS NOT NULL
  AND r.expires_at>now()
ON CONFLICT(kind,canonical_id) DO UPDATE
SET next_attempt_at=LEAST(tmdb_catalog_metadata_queue.next_attempt_at, EXCLUDED.next_attempt_at)
WHERE tmdb_catalog_metadata_queue.lease_until IS NULL
   OR tmdb_catalog_metadata_queue.lease_until<=now();

CREATE OR REPLACE FUNCTION enqueue_vod_metadata() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.status='resolved' AND NEW.external_ids_checked AND NEW.canonical_id IS NOT NULL THEN
    INSERT INTO tmdb_catalog_metadata_queue(kind,canonical_id,next_attempt_at)
    SELECT NEW.kind, NEW.canonical_id, COALESCE(
      (SELECT m.expires_at
       FROM tmdb_metadata_cache m
       WHERE m.kind=NEW.kind AND m.canonical_id=NEW.canonical_id AND m.language='es-ES'
       LIMIT 1), now())
    ON CONFLICT(kind,canonical_id) DO NOTHING;
  END IF;
  RETURN NEW;
END $$;
