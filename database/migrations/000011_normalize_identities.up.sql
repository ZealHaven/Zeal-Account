-- Identities are canonical: lowercase + trimmed, both in storage and in every
-- lookup. This migration fixes rows written before normalization and resolves
-- the collisions that normalization can create.
--
-- 1. Duplicate values within one account (case/whitespace variants) merge into
--    a single survivor; personas follow the survivor.
-- 2. A verified identity may exist in only one account. If two accounts hold
--    case-variants of the same verified value, the earliest verification wins;
--    the other is demoted, its personas unlinked, and its account notified.
-- 3. Every remaining value is lowercased/trimmed.
-- 4. A CHECK makes unnormalized writes impossible going forward.

-- 1. Point personas at the surviving row for their account.
WITH ranked AS (
    SELECT id, account_id, lower(btrim(identity)) AS norm,
           row_number() OVER (
               PARTITION BY account_id, lower(btrim(identity))
               ORDER BY (status = 'verified') DESC, created_at, id
           ) AS rn
    FROM account_identities
),
survivor AS (SELECT id, account_id, norm FROM ranked WHERE rn = 1),
dupe AS (SELECT id, account_id, norm FROM ranked WHERE rn > 1)
UPDATE personas p
SET identity_id = s.id
FROM dupe d
JOIN survivor s ON s.account_id = d.account_id AND s.norm = d.norm
WHERE p.identity_id = d.id;

-- 1b. Delete the duplicate claim rows.
WITH ranked AS (
    SELECT id, account_id,
           row_number() OVER (
               PARTITION BY account_id, lower(btrim(identity))
               ORDER BY (status = 'verified') DESC, created_at, id
           ) AS rn
    FROM account_identities
)
DELETE FROM account_identities ai
USING ranked r
WHERE ai.id = r.id AND r.rn > 1;

-- 2a. Unlink personas that point at a verified row about to be demoted.
WITH ranked AS (
    SELECT id,
           row_number() OVER (
               PARTITION BY lower(btrim(identity))
               ORDER BY verified_at NULLS LAST, created_at, id
           ) AS rn
    FROM account_identities
    WHERE status = 'verified'
)
UPDATE personas p
SET identity_id = NULL
FROM ranked r
WHERE p.identity_id = r.id AND r.rn > 1;

-- 2b. Notify the losing accounts.
WITH ranked AS (
    SELECT id, account_id, lower(btrim(identity)) AS norm,
           row_number() OVER (
               PARTITION BY lower(btrim(identity))
               ORDER BY verified_at NULLS LAST, created_at, id
           ) AS rn
    FROM account_identities
    WHERE status = 'verified'
),
demoted AS (SELECT account_id, norm FROM ranked WHERE rn > 1)
INSERT INTO notifications (account_id, type, title, body, data)
SELECT account_id, 'identity_claim_removed', 'Identity removed',
       format('The identity %s was verified by another account and removed from your account.', norm),
       jsonb_build_object('identity', norm, 'persona_ids', '[]'::jsonb)
FROM demoted;

-- 2c. Demote the losing verified rows back to pending.
WITH ranked AS (
    SELECT id,
           row_number() OVER (
               PARTITION BY lower(btrim(identity))
               ORDER BY verified_at NULLS LAST, created_at, id
           ) AS rn
    FROM account_identities
    WHERE status = 'verified'
)
UPDATE account_identities ai
SET status = 'pending',
    verified_at = NULL,
    verified_by = NULL,
    otp_hash = NULL,
    otp_expires_at = NULL,
    otp_attempts = 0
FROM ranked r
WHERE ai.id = r.id AND r.rn > 1;

-- 3. Drop effectively-empty claims, then canonicalize the rest.
DELETE FROM account_identities WHERE btrim(identity) = '';
UPDATE account_identities
SET identity = lower(btrim(identity))
WHERE identity <> lower(btrim(identity));
UPDATE account_auth_methods
SET email = lower(btrim(email))
WHERE email IS NOT NULL AND email <> lower(btrim(email));

-- 4. Enforce the canonical form at the database boundary too.
ALTER TABLE account_identities
    ADD CONSTRAINT account_identities_normalized_check
    CHECK (identity = lower(btrim(identity)) AND btrim(identity) <> '');
