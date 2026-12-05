DROP INDEX IF EXISTS personas_identity_id_idx;
ALTER TABLE personas DROP COLUMN IF EXISTS identity_id;

ALTER TABLE account_identities DROP COLUMN IF EXISTS verified_by;
ALTER TABLE account_identities DROP COLUMN IF EXISTS auth_method_id;
ALTER TABLE account_identities DROP COLUMN IF EXISTS source;
ALTER TABLE account_identities DROP COLUMN IF EXISTS id;

UPDATE accounts SET password_hash = '' WHERE password_hash IS NULL;
ALTER TABLE accounts ALTER COLUMN password_hash SET NOT NULL;

DROP TABLE IF EXISTS account_auth_methods;
