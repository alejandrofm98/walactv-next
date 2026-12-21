ALTER TABLE users
  ADD COLUMN preferred_language text NOT NULL DEFAULT 'es-ES'
  CHECK (preferred_language IN ('es-ES','es-MX','en-US'));
