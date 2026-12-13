-- Required (master) data: rows the app cannot work without.
--
-- Migrations are schema-only; this file owns the master rows. It is
-- idempotent (ON CONFLICT DO NOTHING), so run it after every
-- `migrate-up` and on every deploy:  just seed-required

\set ON_ERROR_STOP on
BEGIN;

-- Organization that owns the first-party app configuration (fixed id so
-- seeds stay idempotent even if other "Zeal Haven" orgs exist).
INSERT INTO organizations (id, name)
VALUES ('00000000-0000-0000-0000-000000000001', 'Zeal Haven')
ON CONFLICT (id) DO NOTHING;

-- First-party confidential OAuth clients (e.g. a product's BFF) are
-- intentionally NOT seeded from version control: their bcrypt secret
-- hashes and production redirect URIs are deployment-specific.
--
-- To register one:
--   1. Mint a secret pair:  just client-secret
--      (plaintext goes to the product's .env, never committed)
--   2. Copy the template below into database/seeds/required.local.sql
--      (git-ignored; `just seed-required` applies it when present, and
--       deploys exclude it) with the bcrypt hash + redirect URIs filled in:
--
-- INSERT INTO oauth_clients (id, secret_hash, name, scopes, is_public, organization_id)
-- VALUES ('myapp', '<bcrypt-hash>', 'My App', '{openid,profile}', false,
--         '00000000-0000-0000-0000-000000000001')
-- ON CONFLICT (id) DO NOTHING;
--
-- INSERT INTO oauth_client_redirect_uris (client_id, redirect_uri)
-- VALUES ('myapp', 'https://app.example.com/auth/callback')
-- ON CONFLICT (client_id, redirect_uri) DO NOTHING;
--
-- secret_hash is bcrypt — fosite's GetSecretsHasher compares with
-- bcrypt.CompareHashAndPassword (not the argon2id used for user passwords).
-- The example client ids `connect`, `receiptparser`, `jobhunt` and `hq`
-- are pre-registered that way in the first-party deployment.

COMMIT;
