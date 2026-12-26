-- Sinopsis opcional del feed XMLTV. Aditiva: las filas existentes conservan
-- cadena vacía hasta la siguiente sincronización del feed.
ALTER TABLE external_epg_programs
  ADD COLUMN description text NOT NULL DEFAULT '';
