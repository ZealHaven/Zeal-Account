ALTER TABLE account_auth_methods
    DROP CONSTRAINT IF EXISTS account_auth_methods_provider_check;
ALTER TABLE account_auth_methods
    ADD CONSTRAINT account_auth_methods_provider_check
    CHECK (provider IN ('password', 'google'));
