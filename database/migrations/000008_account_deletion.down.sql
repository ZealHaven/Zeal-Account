DROP INDEX IF EXISTS accounts_purge_at_idx;
ALTER TABLE accounts
    DROP COLUMN IF EXISTS purge_at,
    DROP COLUMN IF EXISTS deleted_at;
