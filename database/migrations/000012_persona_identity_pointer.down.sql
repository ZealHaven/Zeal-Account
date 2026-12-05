ALTER TABLE personas ADD COLUMN IF NOT EXISTS identity text;
UPDATE personas p
SET identity = ai.identity
FROM account_identities ai
WHERE ai.id = p.identity_id;
