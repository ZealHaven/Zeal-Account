-- Account-first identity: authentication methods + account-owned PII claims.
-- Personas keep their identity text as a derived snapshot but gain a pointer
-- to the account's identity row. Forward-only; see the .down file for parity.

-- One row per sign-in method. Password is implicit (its hash stays on
-- accounts); Google rows are keyed by the provider's stable `sub`.
CREATE TABLE account_auth_methods (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id       uuid NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    provider         text NOT NULL CHECK (provider IN ('password', 'google')),
    provider_subject text,
    email            text,
    email_verified   boolean NOT NULL DEFAULT false,
    created_at       timestamptz NOT NULL DEFAULT now(),
    last_used_at     timestamptz
);

CREATE UNIQUE INDEX account_auth_methods_provider_subject_idx
    ON account_auth_methods (provider, provider_subject)
    WHERE provider_subject IS NOT NULL;
CREATE INDEX account_auth_methods_account_id_idx ON account_auth_methods (account_id);

-- Google-only accounts have no password.
ALTER TABLE accounts ALTER COLUMN password_hash DROP NOT NULL;

-- Turn identity claims into full account-owned identities. The existing
-- (identity, account_id) PK stays; `id` is the stable persona pointer target.
ALTER TABLE account_identities
    ADD COLUMN id uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    ADD COLUMN source text NOT NULL DEFAULT 'manual'
        CHECK (source IN ('manual', 'google')),
    ADD COLUMN auth_method_id uuid REFERENCES account_auth_methods (id) ON DELETE SET NULL,
    ADD COLUMN verified_by text CHECK (verified_by IN ('otp', 'provider'));

-- Personas point at one of their account's identities; keep the text column
-- as a snapshot so OIDC claims and existing API consumers keep working.
ALTER TABLE personas
    ADD COLUMN identity_id uuid REFERENCES account_identities (id) ON DELETE SET NULL;

-- Backfill: make sure every persona identity has an account claim to point at.
INSERT INTO account_identities (identity, account_id, source)
SELECT DISTINCT p.identity, p.account_id, 'manual'
FROM personas p
WHERE p.identity IS NOT NULL
  AND NOT EXISTS (
      SELECT 1 FROM account_identities ai
      WHERE ai.account_id = p.account_id AND ai.identity = p.identity
  );

UPDATE personas p
SET identity_id = ai.id
FROM account_identities ai
WHERE ai.account_id = p.account_id AND ai.identity = p.identity;

CREATE INDEX personas_identity_id_idx ON personas (identity_id);
