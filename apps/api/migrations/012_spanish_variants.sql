-- Reclassify only existing Spanish/unknown rows with explicit regional labels.
-- Unlabelled Spanish remains "es"; existing other-language decisions are kept.
WITH labelled AS (
 SELECT e.source_id,e.generation,e.kind,e.id,
 CASE
  WHEN lower(e.title) ~ '(^|[^[:alnum:]])(lat|latino|latina|latam)([^[:alnum:]]|$)' OR lower(e.title) ~ '(^|[^[:alnum:]])es[-_](419|la)([^[:alnum:]]|$)' THEN 'es-419'
  WHEN lower(e.title) ~ '(^|[^[:alnum:]])(castellano|castellana|spain|españa)([^[:alnum:]]|$)' OR lower(e.title) ~ '(^|[^[:alnum:]])es[-_]es([^[:alnum:]]|$)' OR lower(e.title) ~ '(^es[[:space:]]*[|:_-]|\[[[:space:]]*es[[:space:]]*\]|\([[:space:]]*es[[:space:]]*\))' THEN 'es-es'
  WHEN lower(COALESCE(c.name,'')) ~ '(^|[^[:alnum:]])(lat|latino|latina|latam)([^[:alnum:]]|$)' OR lower(COALESCE(c.name,'')) ~ '(^|[^[:alnum:]])es[-_](419|la)([^[:alnum:]]|$)' THEN 'es-419'
  WHEN lower(COALESCE(c.name,'')) ~ '(^|[^[:alnum:]])(castellano|castellana|spain|españa)([^[:alnum:]]|$)' OR lower(COALESCE(c.name,'')) ~ '(^|[^[:alnum:]])es[-_]es([^[:alnum:]]|$)' OR lower(COALESCE(c.name,'')) ~ '(^es[[:space:]]*[|:_-]|\[[[:space:]]*es[[:space:]]*\]|\([[:space:]]*es[[:space:]]*\))' THEN 'es-es'
 END AS regional
 FROM source_catalog_entries e
 JOIN source_catalog_state s ON s.source_id=e.source_id AND s.active_generation=e.generation
 LEFT JOIN source_catalog_categories c ON c.source_id=e.source_id AND c.generation=e.generation AND c.kind=e.kind AND c.id=e.category_id
 WHERE e.language IN ('es','und')
)
UPDATE source_catalog_entries e SET language=l.regional
FROM labelled l WHERE e.source_id=l.source_id AND e.generation=l.generation AND e.kind=l.kind AND e.id=l.id
 AND l.regional IS NOT NULL AND e.language<>l.regional;

DELETE FROM source_catalog_languages l
WHERE l.id IN ('es','es-es','es-419','und') AND NOT EXISTS (
 SELECT 1 FROM source_catalog_entries e WHERE e.source_id=l.source_id AND e.generation=l.generation AND e.kind=l.kind AND e.language=l.id
);
INSERT INTO source_catalog_languages(source_id,generation,kind,id,name)
SELECT DISTINCT e.source_id,e.generation,e.kind,e.language,
 CASE e.language WHEN 'es' THEN 'Español (sin especificar)' WHEN 'es-es' THEN 'Castellano' WHEN 'es-419' THEN 'Español latino' ELSE 'Desconocido' END
FROM source_catalog_entries e JOIN source_catalog_state s ON s.source_id=e.source_id AND s.active_generation=e.generation
WHERE e.language IN ('es','es-es','es-419','und')
ON CONFLICT (source_id,generation,kind,id) DO UPDATE SET name=EXCLUDED.name;
