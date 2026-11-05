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

INSERT INTO oauth_clients (id, name, scopes, is_public)
VALUES ('zeal-test', 'Zeal Test App', '{openid,profile,email}', true)
ON CONFLICT (id) DO NOTHING;

INSERT INTO oauth_client_redirect_uris (client_id, redirect_uri)
VALUES ('zeal-test', 'http://127.0.0.1:9999/callback'),
       ('zeal-test', 'http://localhost:9999/callback')
ON CONFLICT (client_id, redirect_uri) DO NOTHING;


COMMIT;
