-- Organization support (phase 7).
--
-- An organization groups accounts (members) and owns the OAuth/OIDC
-- client configuration (apps) for a Zeal product family tenant. The
-- account that initiates an organization is automatically assigned
-- the `superadmin` role.

CREATE TABLE organizations (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text NOT NULL,
    created_by  uuid REFERENCES accounts (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX organizations_created_by_idx ON organizations (created_by);

CREATE TABLE organization_members (
    org_id      uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    account_id  uuid NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    role        text NOT NULL CHECK (role IN ('superadmin', 'member')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, account_id)
);

CREATE INDEX organization_members_account_idx ON organization_members (account_id);

-- Scope OAuth clients (apps) to an organization. NULL keeps legacy/global
-- clients working (e.g. before an org claims them).
ALTER TABLE oauth_clients
    ADD COLUMN organization_id uuid REFERENCES organizations (id) ON DELETE SET NULL,
    ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();

CREATE INDEX oauth_clients_org_idx ON oauth_clients (organization_id);
