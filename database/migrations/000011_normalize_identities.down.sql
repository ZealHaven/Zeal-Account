ALTER TABLE account_identities
    DROP CONSTRAINT IF EXISTS account_identities_normalized_check;
-- Case restoration is not possible; the normalization itself is one-way.
