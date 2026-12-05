-- Account deletion is two-phase: soft-delete now, hard-purge later.
--
-- A deleted account is hidden from every read path immediately (login,
-- /api/me, /authorize) while its row remains until a background worker
-- purges it after the configurable grace period. Schema only — no INSERTs.

ALTER TABLE accounts
    ADD COLUMN deleted_at timestamptz,
    ADD COLUMN purge_at   timestamptz;

-- The purge worker scans only accounts with a scheduled purge time.
CREATE INDEX accounts_purge_at_idx ON accounts (purge_at) WHERE purge_at IS NOT NULL;
