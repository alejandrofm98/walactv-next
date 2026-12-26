-- Sube la resolución de las imágenes TMDB ya cacheadas sin tocar los pósters.
UPDATE tmdb_metadata_cache
SET payload = jsonb_set(payload, '{backdropUrl}', to_jsonb(regexp_replace(payload->>'backdropUrl', '/t/p/(w500|w1280)/', '/t/p/original/')))
WHERE payload->>'backdropUrl' LIKE 'https://image.tmdb.org/t/p/w500/%'
   OR payload->>'backdropUrl' LIKE 'https://image.tmdb.org/t/p/w1280/%';

UPDATE tmdb_season_cache
SET payload = jsonb_set(
  payload,
  '{episodes}',
  (
    SELECT COALESCE(jsonb_agg(
      CASE
        WHEN ep->>'stillUrl' LIKE 'https://image.tmdb.org/t/p/w500/%'
          THEN jsonb_set(ep, '{stillUrl}', to_jsonb(replace(ep->>'stillUrl', '/t/p/w500/', '/t/p/w780/')))
        ELSE ep
      END
      ORDER BY ord
    ), '[]'::jsonb)
    FROM jsonb_array_elements(payload->'episodes') WITH ORDINALITY AS t(ep, ord)
  )
)
WHERE jsonb_typeof(payload->'episodes') = 'array'
  AND EXISTS (
    SELECT 1 FROM jsonb_array_elements(payload->'episodes') ep
    WHERE ep->>'stillUrl' LIKE 'https://image.tmdb.org/t/p/w500/%'
  );
