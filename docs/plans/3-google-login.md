# Plan 3 — Account-first identity + Google sign-in

**Status:** ✅ SHIPPED (2026-12-01). Phase 1 = Google sign-in foundation.
Phase 1.1 = account-scoped identity management, canonical identity values,
FK-authoritative persona identity, password/recovery parity for Google-only
accounts, persona editor, and provider-link removal (below). **Decision
(2026-12-05):** a deleted identity is never re-created by a later Google
sign-in; deleting a provider-backed identity unlinks that provider.

## Why

`identity` currently lives on `persona` as a freeform string; `account_identities`
already owns claim-then-verify. That splits one concept in two: a Google login
is simultaneously an **authentication method** (`sub`) and **PII** (verified
email). Identity must be **account-owned first**; a persona only points at one
of the account's identities.

`sub` in issued OIDC tokens stays the **persona UUID** (hard rule, unchanged).

## Decisions (confirmed 2026-12-01)

1. **Google signup username:** derived from the email local part (sanitized,
   numeric suffix on collision); editable later in Settings.
2. **Google email:** `email_verified=true` ⇒ verified account identity, no OTP.
   Exclusivity + eviction use the existing atomic path (`verified_by='provider'`).
3. **Verified-email collision:** sign in to the **existing** account (attach the
   Google auth method to it), never create a second account. Only verified
   emails trigger this; unverified claims collide freely as before.
4. **Persona storage:** `personas.identity_id` FK → `account_identities(id)`;
   `personas.identity` text kept as a derived snapshot so OIDC claims, API
   responses, and existing tests keep working.

## Phase 1.1 — identity is account-scoped (2026-12-01)

- Account-level identity management: `POST /api/me/identities`,
  `DELETE /api/me/identities/{id}`, `POST /api/me/identities/{id}/verify|confirm`.
  Adding an identity is independent of personas; pending claims still collide,
  verified identities stay exclusive.
- The persona OTP endpoints remain and delegate through
  `personas.identity_id`, so verification is account-level even when started
  from a persona.
- Identities are canonical: lowercased + trimmed on write, every lookup uses
  the canonical form, and migration 000011 merges case-variant duplicates,
  resolves cross-account verified collisions (earliest verification wins,
  losers are demoted + notified), and adds a DB CHECK.
- `personas.identity_id` is the only stored link; the text value is derived
  from the account identity row on read. Migration 000012 drops the old
  `personas.identity` snapshot column. Deleting an identity unlinks its
  personas through `ON DELETE SET NULL`.
- Password stays an implicit method (hash on `accounts`); migration 000010
  narrows `account_auth_methods.provider` to external providers only.
- Google-only accounts can set a password (`POST /api/me/password` with no
  `current_password`); this also issues their first recovery codes. Google
  sign-up issues codes too and hands them to onboarding once through a
  Redis-backed flash (`GET /api/me/recovery-codes/initial`).
- Settings gained add/verify/remove identity controls, the set-password UI, and
  the Google-link path is the only way to add a Google identity (no typing its
  email). Personas (dedicated portal pages) pick from account identities via a
  dropdown; they cannot create or verify one.
- **Google identities come from Google:** an unverified Google email creates
  no identity row, `mode=link` refuses an email Google did not verify, and
  `source='google'` identities cannot be verified by email OTP. Manual
  identities keep the OTP path.
- **Deletion is final:** removing a provider-backed identity (e.g. the Google
  email) also deletes the linked `account_auth_methods` row, severing the
  Google login. A later Google sign-in starts over instead of resurrecting the
  deleted identity. The same applies when another account wins an identity via
  verification: the losing account's provider link is removed with the claim.
  The account's only remaining sign-in method cannot be removed — set a
  password first (`ErrLastAuthMethod`).

## Data model (migration 000009, additive)

- `account_auth_methods`: `id`, `account_id`, `provider`
  (`password` implicit — hash stays on `accounts`; `google` explicit),
  `provider_subject`, `email`, `email_verified`, `last_used_at`.
  Unique `(provider, provider_subject)` where subject is present.
- `account_identities` gains `id` (stable pointer target), `source`
  (`manual` | `google`), `auth_method_id`, `verified_by` (`otp` | `provider`).
- `personas` gains `identity_id`; existing rows backfilled from
  `personas.identity` + `account_id`.
- `accounts.password_hash` becomes nullable (Google-only accounts have none).

## Google sign-in flow (Account acts as an OIDC relying party)

- `GET /api/auth/google/status` → `{ enabled }` (UI hides button when no creds).
- `GET /api/auth/google/start?next=…&mode=login|link` → 302 to Google.
  State + PKCE S256 verifier + nonce + sanitized `next` stored in a short-lived
  httpOnly SameSite=Lax cookie (`google_state`).
- `GET /api/auth/google/callback` → state check, code exchange, id_token verify
  (iss/aud/exp/nonce), then:
  - known `(google, sub)` → session → `next` (login);
  - unknown sub + verified email matching an existing verified identity →
    attach method + session → `next` (login, decision 3);
  - unknown sub, no match → create account + recovery codes + auth method +
    verified identity → session → `/onboarding?next=…`;
  - `mode=link` requires an active session, attaches method to that account.
- `GET /api/me/identities` → account-owned identities (value, source, status,
  verified_by) for the portal. Included in `/api/me` too.
- Persona create/update accepts only `identity_id` (an account identity the
  caller owns; an empty string clears it). Raw `identity` strings are rejected:
  identities are created and verified in Settings, never from a persona. The
  old `/api/personas/{id}/identity/verify|confirm` routes are gone; OTP lives
  under `/api/me/identities/{id}/verify|confirm`.

Security: state cookie double-submit, PKCE S256 mandatory, nonce checked,
`email_verified` required for provider verification and for decision 3,
`next` restricted to same-origin absolute paths (no `//` open redirects),
rate limits on start/callback, no email-based auto-merge on unverified email.

## Config

`GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GOOGLE_REDIRECT_URL`
(default `<issuer>/api/auth/google/callback`). Disabled when creds absent —
password registration/login keeps working unchanged.

## Verification

- `just check`, `go test ./...`; integration `go test -tags=integration ./...`
  against `just up` + `just migrate-up` + `just seed`.
- Frontend: `just check` + browser smoke (login → Google button visibility →
  persona picker), then `just publish-frontend` (standing rule) and verify live.
- Real Google approval needs credentials in the deployment environment; tests
  use a fake verifier injected through `server.Deps.GoogleProvider`.
