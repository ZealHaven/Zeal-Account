DROP INDEX IF EXISTS oauth_clients_org_idx;
ALTER TABLE oauth_clients
    DROP COLUMN IF EXISTS organization_id,
    DROP COLUMN IF EXISTS updated_at;
DROP INDEX IF EXISTS organization_members_account_idx;
DROP TABLE IF EXISTS organization_members;
DROP INDEX IF EXISTS organizations_created_by_idx;
DROP TABLE IF EXISTS organizations;
