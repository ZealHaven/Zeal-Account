-- Personas point at account identities; the text value is derived on read, so
-- the denormalized snapshot column is no longer needed.
ALTER TABLE personas DROP COLUMN IF EXISTS identity;
