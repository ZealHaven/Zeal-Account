-- Password is an implicit sign-in method: its hash lives on accounts and the
-- portal reads accounts.has_password. account_auth_methods only records
-- external providers, so drop the unused 'password' value from the CHECK.
ALTER TABLE account_auth_methods
    DROP CONSTRAINT IF EXISTS account_auth_methods_provider_check;
ALTER TABLE account_auth_methods
    ADD CONSTRAINT account_auth_methods_provider_check
    CHECK (provider IN ('google'));
