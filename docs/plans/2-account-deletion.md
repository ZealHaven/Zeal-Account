# Account deletion — soft delete, then purge

**Status:** implemented (2026-11-30). Supersedes the "no hard deletes" MVP rule in
[`archived/1-mvp.md`](archived/1-mvp.md) §2/§8 without changing it as a historical record.

## Decision

An account deletion request is **two phases**:

1. **Request (soft delete, immediate).** `DELETE /api/me` requires the exact current
   username as confirmation. The account is marked `deleted_at`/`purge_at`, every
   login session is destroyed, the current cookie is cleared, and every fosite
   request/access token for the account is revoked. Login, `/api/me` and
   `/authorize` then treat the account as nonexistent.
2. **Purge (hard delete, after grace).** A background worker in `accountd` deletes
   accounts whose `purge_at <= now()` (default **30 days**, `ACCOUNT_DELETE_GRACE`),
   checking every `ACCOUNT_PURGE_INTERVAL` (default 1h; `0` disables the worker).
   The purge runs in one transaction: personas are removed first (`account_id` is
   `ON DELETE RESTRICT`), then the account row. Recovery codes, identity claims,
   notifications, persona defaults and org memberships cascade; `organizations.created_by`
   is set to NULL.

### Why two phases

Persona IDs are the OIDC `sub` and a contract with downstream products. A hard
delete would orphan authorization data in every product that keyed off those IDs
and would make the username reusable immediately. Soft delete stops all access
at once while leaving a recovery window and preserving foreign-key integrity.
The UI states plainly that deletion **does not cascade to products** — they keep
whatever data they stored under the persona IDs.

## API

| Method | Path | Body | Success |
|---|---|---|---|
| `DELETE` | `/api/me` | `{"confirmation":"<exact username>"}` | `200 {"purge_at":"<RFC3339>"}` |

Wrong confirmation → 400. Already-deleted account → 404/401. Rate limited
(5/hour, Redis). Cleanup failures (Redis/OIDC revocation) are logged but never
block the request; the account-status check in the OIDC storage rejects any
token that survived.

## Frontend

`/settings` gains a Danger zone card and a confirmation modal explaining the
four impacts above, with a type-the-username gate (exact match). After success
the page shows the scheduled purge date and a link back to `/login`; it makes no
further API calls because the session is already gone.

## Config

| Env | Default | Meaning |
|---|---|---|
| `ACCOUNT_DELETE_GRACE` | `720h` | Time from request to permanent purge |
| `ACCOUNT_PURGE_INTERVAL` | `1h` | Worker tick; `0` disables purging |

## Follow-ups (not in this change)

- Admin/self-service undo during the grace window (currently requires a DB update).
- Notification to the account before purge (no email exists; in-app only, but the
  account cannot log in to read it).
- Grace-period analytics / hard-purge audit log.
