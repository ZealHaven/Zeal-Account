-- Demo / test data: never required by the app — safe to skip in
-- production. Idempotent (ON CONFLICT DO NOTHING).
--
-- Local dev + integration tests:  just seed-demo
-- Everything at once:             just seed

\set ON_ERROR_STOP on
BEGIN;

-- Public SPA test client (PKCE-only), moved from migration 000005.
-- Used by the OIDC integration tests (phase 3) and manual experiments
-- against a local callback on :9999.

INSERT INTO oauth_clients (id, name, scopes, is_public, organization_id)
VALUES ('zeal-test', 'Zeal Test App', '{openid,profile,email}', true,
        '00000000-0000-0000-0000-000000000001')
ON CONFLICT (id) DO NOTHING;

UPDATE oauth_clients
SET organization_id = '00000000-0000-0000-0000-000000000001'
WHERE id = 'zeal-test' AND organization_id IS NULL;

-- Demo login account: deliberately NOT seeded from version control.
-- Copy database/seeds/demo-account.local.sql.example to
-- database/seeds/demo-account.local.sql (git-ignored), fill in an
-- argon2id password hash, and `just seed-demo` will apply it when
-- present. DEMO CREDENTIAL ONLY: never seed production with it.

INSERT INTO oauth_client_redirect_uris (client_id, redirect_uri)
VALUES ('zeal-test', 'http://127.0.0.1:9999/callback'),
       ('zeal-test', 'http://localhost:9999/callback')
ON CONFLICT (client_id, redirect_uri) DO NOTHING;

COMMIT;
