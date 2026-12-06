-- Required (master) data: rows the app cannot work without.
--
-- Migrations are schema-only; this file owns the master rows. It is
-- idempotent (ON CONFLICT DO NOTHING), so run it after every
-- `migrate-up` and on every deploy:  just seed-required

\set ON_ERROR_STOP on
BEGIN;

-- First-party confidential client for Zeal Connect (moved from
-- migration 000006). secret_hash is bcrypt — fosite's default
-- GetSecretsHasher compares with bcrypt.CompareHashAndPassword — NOT
-- the argon2 hash used for user passwords. The plaintext secret lives
-- only in Connect's .env; never commit it. Redirect URIs are matched
-- exactly by fosite (dev + prod).

-- Organization that owns the first-party app configuration (fixed id so
-- seeds stay idempotent even if other "Zeal Haven" orgs exist).
INSERT INTO organizations (id, name)
VALUES ('00000000-0000-0000-0000-000000000001', 'Zeal Haven')
ON CONFLICT (id) DO NOTHING;

INSERT INTO oauth_clients (id, secret_hash, name, scopes, is_public, organization_id)
VALUES (
    'connect',
    '$2a$12$YiH10WxQ2G0i0vKxZjyjvOfTMNIdCh0o2H2NHIPw50IO0Zq/GbAse',
    'Zeal Connect',
    '{openid,profile}',
    false,
    '00000000-0000-0000-0000-000000000001'
)
ON CONFLICT (id) DO NOTHING;

-- Backfill organization_id for pre-existing rows.
UPDATE oauth_clients
SET organization_id = '00000000-0000-0000-0000-000000000001'
WHERE id = 'connect' AND organization_id IS NULL;

INSERT INTO oauth_client_redirect_uris (client_id, redirect_uri)
VALUES ('connect', 'http://localhost:8190/auth/callback'),
       ('connect', 'https://connect.zealhaven.net/auth/callback'),
       ('connect', 'https://connect.zealhaven.id/auth/callback')
ON CONFLICT (client_id, redirect_uri) DO NOTHING;

-- First-party confidential client for the ReceiptParser web companion.
-- secret_hash is bcrypt (fosite's default hasher); the plaintext secret
-- lives only in ReceiptParser's .env, never in this repo. Owned by the
-- same Zeal Haven org as connect. Redirect URIs are matched exactly.
INSERT INTO oauth_clients (id, secret_hash, name, scopes, is_public, organization_id)
VALUES (
    'receiptparser',
    '$2a$12$p0VKLo6tufofkcYSUE71quEMn.GbJ66AKsxAo9THlzpobvTFVaS16',
    'ReceiptParser',
    '{openid,profile}',
    false,
    '00000000-0000-0000-0000-000000000001'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO oauth_client_redirect_uris (client_id, redirect_uri)
VALUES ('receiptparser', 'http://localhost:8084/auth/callback'),
       ('receiptparser', 'https://receipts.zealhaven.net/auth/callback')
ON CONFLICT (client_id, redirect_uri) DO NOTHING;

-- First-party confidential client for Zeal JobHunt. secret_hash is
-- bcrypt (fosite's default hasher); the plaintext secret lives only in
-- JobHunt's .env, never in this repo. Owned by the same Zeal Haven org
-- as connect. Redirect URIs are matched exactly by fosite (dev + the
-- domain-routed staging/prod hosts).
INSERT INTO oauth_clients (id, secret_hash, name, scopes, is_public, organization_id)
VALUES (
    'jobhunt',
    '$2a$12$i2BIXA0A/qnpSiffN1MUG.OsNncSP.ronb6lUTgKgvOY4zXuaBPZy',
    'Zeal JobHunt',
    '{openid,profile}',
    false,
    '00000000-0000-0000-0000-000000000001'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO oauth_client_redirect_uris (client_id, redirect_uri)
VALUES ('jobhunt', 'http://localhost:5101/auth/callback'),
       ('jobhunt', 'http://127.0.0.1:5101/auth/callback'),
       ('jobhunt', 'http://jobhunt.localhost/auth/callback'),
       ('jobhunt', 'https://jobhunt.zealhaven.net/auth/callback'),
       ('jobhunt', 'https://jobs.zealhaven.net/auth/callback'),
       ('jobhunt', 'https://jobs.zealhaven.id/auth/callback')
ON CONFLICT (client_id, redirect_uri) DO NOTHING;

COMMIT;
