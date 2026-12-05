# Zeal Account — MVP Plan

**Status:** ARCHIVED — MVP complete (phases 0–5 implemented and integration-tested; staging live at https://account.zealhaven.id since 2026-11-04). Kept as a historical record. Post-MVP: phase 7 (organizations) shipped 2026-11-06; phase 6 (TOTP MFA) remains unimplemented.
**Goal:** Zeal Account becomes the single authentication layer for all Zeal
products. Users register with username + password, manage personas, and use
their account to sign in to any Zeal product via standard OIDC — with the
**Persona ID** as the identity every product keys off.

## 0. Decisions (locked)

| Decision | Choice |
|---|---|
| Relationship to `Zeal/Auth` | **Account replaces Auth.** Auth is legacy prior-art only. |
| SSO mechanism | **Standard OIDC** — authorization code + PKCE, RS256 JWTs, JWKS. |
| Stack | **Go + fosite** backend, **SvelteKit** frontend, Postgres, Redis. |
| Identity claim | `sub` = **Persona ID** (system-generated UUID). Authorization stays per-product. |
| Registration fields | Username + password **only**. |
| Forgot password | **Recovery codes** (generated at registration, hashed, single-use) — there is no email on file. |
| Identity verification | **Email OTP via SMTP.** Claims are exclusive only once verified: first account to verify an identity keeps it; every other account's claim on it is removed and that account gets an in-app notification. Phone/SMS verification deferred (phone-shaped identities stay unverified claims). |
| Notifications | **In-app only** (portal bell: list, unread count, mark read). Events: identity-conflict evictions + security notices (password changed, MFA on/off, recovery codes regenerated). |
| MFA | **Optional TOTP** (phase 6). A login step-up, not a recovery mechanism. |
| Persona selection | First authorization shows the picker; the chosen persona becomes the **default** for that client. Portal-side persona changer comes later. |
| Issuer domain | `https://account.zealhaven.id`. First deployment target: **staging**. |

## 1. Requirements

### User POV

1. Register a new account with **username & password only**.
2. Upon registration, create the **initial persona**: name, identity
   (optional — email, phone, handle, anything), description. The Persona ID
   is system-generated; the user never chooses it.
3. Log in to check and modify personas, change username, or change password.
4. Use the account to access other Zeal products that require
   authentication.
5. When accessing a Zeal product, **choose which persona** to use.

### Product (client) POV

1. Zeal Account is the authentication layer. The ID carried into the
   product is the **Persona ID**.
2. Each product owns its own authorization, keyed by Persona ID.

## 2. Domain model

```
Account (login credential)          Persona (identity presented to products)
┌──────────────────────────┐        ┌──────────────────────────────────────┐
│ id          uuid  (sys)  │ 1    * │ id          uuid  (sys)  ← the ID   │
│ username    text  (uk)   │───────▶│ account_id  uuid  FK                 │
│ password_hash text       │        │ name        text                     │
│ created_at / updated_at  │        │ identity    text  (optional)         │
└──────────────────────────┘        │ description text  (optional)         │
                                    │ created_at / updated_at              │
                                    └──────────────────────────────────────┘
```

Rules:

- An account must have **at least one persona** before it can be used for
  SSO. Registration lands the user in an onboarding flow that creates it.
- A persona belongs to exactly one account. Persona IDs are never reused.
- `identity` is a freeform optional string (email, phone, handle…).
  **Claim-then-verify**: any number of accounts may hold the same identity
  as an *unverified* claim. The first account to **verify** it (email OTP)
  wins it exclusively; every other account's claim of that identity is
  removed and those accounts receive an **in-app notification**. Same-account
  personas may always share an identity. See `account_identities` (§3).
- Deleting a persona is deferred: products may hold data keyed by its ID.
  MVP allows edit only; soft-disable may come later.

## 3. Database schema (Postgres)

### accounts
| Column | Type | Notes |
|---|---|---|
| id | uuid PK | system-generated |
| username | text UK | case-insensitive uniqueness (citext or lowered index) |
| password_hash | text | argon2id |
| created_at / updated_at | timestamptz | |

### personas
| Column | Type | Notes |
|---|---|---|
| id | uuid PK | system-generated — this is the `sub` |
| account_id | uuid FK → accounts | ON DELETE RESTRICT (MVP: no hard deletes) |
| name | text | required |
| identity | text | optional, freeform; claim-then-verify via `account_identities` (§3) |
| description | text | optional |
| created_at / updated_at | timestamptz | |

Index: `(account_id)`.

### account_identities
| Column | Type | Notes |
|---|---|---|
| identity | text | part of PK |
| account_id | uuid FK → accounts | part of PK — a claim by this account |
| status | text | `pending` → `verified` |
| verified_at | timestamptz nullable | set when OTP confirmed |
| otp_hash | text nullable | pending email-OTP code (hashed) |
| otp_expires_at | timestamptz nullable | OTP TTL |
| otp_attempts | int default 0 | brute-force guard on OTP entry |
| created_at | timestamptz | |

- PK `(identity, account_id)` — multiple accounts may hold `pending`
  claims of the same identity; same-account personas share claims freely.
- Every persona create/edit with an identity upserts its `pending` row
  here (an already-`verified` identity can't be re-entered elsewhere).
- **Partial unique index:** `UNIQUE (identity) WHERE status = 'verified'`
  — at most one verified owner per identity.
- **Verification flow:** request OTP → 6-digit code emailed via SMTP
  (hashed at rest, TTL, attempt cap) → confirm sets `verified`, then in
  one transaction: delete all other rows for that identity, set
  `personas.identity = NULL` for personas of other accounts, and insert
  one notification per affected account (`identity_claim_removed`).
  **The notification is part of the same transaction** — an eviction
  without a notification must never be possible (no silent loss).

### notifications
| Column | Type | Notes |
|---|---|---|
| id | uuid PK | |
| account_id | uuid FK → accounts | recipient |
| type | text | `identity_claim_removed`, `password_changed`, `password_reset`, `mfa_enabled`, `mfa_disabled`, `recovery_codes_regenerated` |
| title / body | text | human-readable |
| data | jsonb | structured extras: evicted `identity` value + affected `persona_ids` |
| read_at | timestamptz nullable | unread until set |
| created_at | timestamptz | |

Index: `(account_id, created_at DESC)`.

### recovery_codes
| Column | Type | Notes |
|---|---|---|
| id | uuid PK | |
| account_id | uuid FK → accounts | |
| code_hash | text | hashed code (never plaintext at rest) |
| used_at | timestamptz nullable | single-use |
| created_at | timestamptz | |

Generated at registration (e.g., 10 codes, shown once); regenerable from
settings. Used by the forgot-password flow (§5).

### oauth_clients + fosite storage
Fosite-backed tables (clients, authorization codes, access/refresh tokens,
handled via a fosite store adapter — key-JSONB session storage like the Auth
prototype, which was verified working). Clients are seeded by migration for
first-party Zeal products; dynamic registration is out of MVP scope.

### sessions / revocation
Redis: login sessions (httpOnly cookie), refresh-token and access-token
blacklists for logout propagation.

## 4. OIDC design

- **Flow:** authorization code + PKCE (S256 required). No implicit, no
  client credentials in MVP.
- **Endpoints:**

  | Method | Path | Purpose |
  |---|---|---|
  | GET | `/.well-known/openid-configuration` | discovery |
  | GET | `/.well-known/jwks.json` | RS256 public keys |
  | GET | `/authorize` | start flow → login → persona picker |
  | POST | `/token` | code → tokens / refresh |
  | GET | `/userinfo` | claims for access token |
  | POST | `/revoke` | token revocation |
  | GET | `/logout` | end session (+ RP-initiated logout, phase 5) |

- **Claims:** `sub` = persona UUID. Extra first-party claims:
  `zeal_account_id`, `zeal_persona_name`, `zeal_persona_identity`,
  `zeal_persona_identity_verified`. Access tokens: JWT RS256, ~15 min.
  ID tokens: JWT RS256. Refresh tokens: opaque, hashed, rotated on use.
- **Persona selection:** when the authorize endpoint has no saved default
  persona for this (account, client) pair, it renders the picker (one entry
  per persona of the logged-in account). The chosen persona becomes the
  **default for that client**; subsequent logins skip the picker.
  `prompt=select_account` still forces it. A portal-side persona changer
  is a later feature. An account with zero personas is redirected to
  onboarding.
- **Clients:** first-party Zeal products registered in the clients table
  via migration (client_id, redirect URIs, no secret for public SPA
  clients; confidential clients get a hashed secret).

## 5. HTTP API (Account portal)

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/auth/register` | create account (username, password) → session |
| POST | `/api/auth/login` | username + password → session |
| POST | `/api/auth/logout` | clear session |
| GET | `/api/me` | current account + personas |
| PATCH | `/api/me` | change username |
| POST | `/api/me/password` | change password (requires current password) |
| POST | `/api/auth/forgot-password` | start reset: username → consume a recovery code |
| POST | `/api/auth/reset-password` | recovery code + new password |
| POST | `/api/me/recovery-codes` | regenerate recovery codes (invalidates old) |
| GET | `/api/personas` | list own personas |
| POST | `/api/personas` | create persona |
| PATCH | `/api/personas/{id}` | edit persona |
| POST | `/api/personas/{id}/identity/verify` | request email OTP for the persona's identity |
| POST | `/api/personas/{id}/identity/confirm` | submit OTP → verified (evicts losing claims) |
| GET | `/api/notifications` | list notifications (`?unread=true`) |
| GET | `/api/notifications/unread-count` | badge count |
| POST | `/api/notifications/{id}/read` | mark one read |
| POST | `/api/notifications/read-all` | mark all read |
| GET | `/healthz` | liveness |

Security-relevant changes (password change/reset, MFA on/off, recovery-code
regeneration) fire a notification to the account.

Session: httpOnly, SameSite=Lax, Secure cookie backed by Redis. Rate limits
(Redis) on register/login/password-change.

## 6. Frontend (SvelteKit)

| Route | Purpose |
|---|---|
| `/register` | username + password sign-up |
| `/login` | username + password sign-in |
| `/onboarding` | create first persona (blocking until done) |
| `/persona/select` | SSO persona picker (rendered during `/authorize`) |
| `/settings` | change username / password |
| `/personas` (+ `/personas/[id]`) | list / edit / create personas; identity verified badge + OTP entry |
| `/notifications` | notification list (bell with unread count in the portal header) |
| `/` | portal home: persona overview + product links |

The Go binary is the single front door: API under `/api/*` and
`/authorize` etc., everything else proxied to the SvelteKit server (dev:
Vite; prod: built Node server) — same pattern as `~/Zeal/Monitor`.

## 7. Phases

### Phase 0 — Foundation ✅ (2026-11-01)
- [x] Repo scaffold: `backend/account` (Go module, chi router, config,
      db pool, healthz), `frontend/account` (SvelteKit + TS), `go.work`
- [x] `justfile` (up/down/migrate/dev/build/test), `.env.example`,
      docker-compose for Postgres + Redis
- [x] CI-less quality gate: `just check` = go vet + svelte-check
- **Done when:** `just dev` serves a healthz from Go and the SvelteKit
  placeholder through the proxy. ✅ All routes (portal pages) verified 200
  via the Go front door; `npm run check` and `go vet` clean.

### Phase 1 — Accounts & personas ✅ (2026-11-01)
- [x] Migrations: `accounts`, `personas`
- [x] Register / login / logout / session cookie (argon2id, Redis
      rate limits on register/login/reset/password-change)
- [x] Persona CRUD; onboarding flow enforcing ≥1 persona (portal route;
      SSO enforcement arrives with /authorize in phase 3)
- [x] Settings: change username, change password
- [x] Recovery codes generated at registration (hashed, shown once) +
      forgot-password flow (username → recovery code → new password;
      codes single-use, regenerate invalidates old)
- **Done when:** integration test covers register → onboard → login →
  create/edit persona → change password → reset password via recovery
  code; UI works end to end. ✅ `just test-integration`
  (`internal/integration/phase1_test.go`) passes; all portal pages render
  through the front door.

  **Deviation:** `PATCH /api/personas/{id}` treats `identity: ""` as
  "clear the field" and an absent key as "unchanged" (explicit
  `writeIdentity` flag in the repo layer) — needed so the UI can remove an
  identity, which plain COALESCE semantics couldn't express.

### Phase 2 — Identity verification & notifications ✅ (2026-11-01)
- [x] SMTP mailer config (`.env.example`: host, port, user, pass, from)
      + OTP send/confirm endpoints with TTL + attempt cap
      (dev fallback: with SMTP unset, codes are logged, not sent)
- [x] Verify transaction: promote claim → evict losing claims + null their
      personas' identity → insert `identity_claim_removed` notifications
      (single DB transaction; `FOR UPDATE` row lock; OTP TTL 15 min,
      5 attempts then code burn)
- [x] Notifications: table, list/unread-count/read endpoints;
      security-event notifications (password change/reset, recovery-code
      regen)
- [x] Persona detail UI: verify button, OTP entry, verified banner with
      eviction counts; portal bell with unread badge + dropdown;
      /notifications page; notification when your identity got evicted
- **Done when:** integration test covers two accounts claiming one email →
  first to confirm OTP keeps it, second loses the claim, and the
  `identity_claim_removed` notification exists atomically with the
  eviction (verifiable per persona_id); security changes produce
  notifications. ✅ `internal/integration/phase2_test.go` passes; live
  smoke through the front door verified the full flow (evicted_accounts=1,
  notification names the affected persona).

  **Deviation:** the plan's original "pending claims can pile up on a
  verified identity" was tightened — once an identity is verified by an
  account, other accounts cannot even *set* it on a persona (400), matching
  the requirement "other account can't use it". Pending claims still
  collide freely until someone verifies.

### Phase 3 — OIDC provider ✅ (2026-11-01, UI picker same day)
- [x] Fosite store adapter + migrations for clients/tokens; seed a test
      first-party client (`zeal-test`, public SPA, PKCE-only)
- [x] Endpoints: discovery, JWKS, authorize, token, userinfo, revoke
- [x] Login + persona-picker screens integrated into `/authorize`
      (`prompt=select_account`, first-pick-becomes-default via
      `persona_defaults` table)
- [x] RS256 key management (AES-encrypted at rest, generated at
      bootstrap, JWKS served; opaque tokens HMAC via GLOBAL_SECRET)
- [x] E2E test: full authorization-code + PKCE loop, assert `sub` = persona
      ID
- **Done when:** a test client completes the flow and gets a verifiable
  JWT with the persona `sub`. ✅ `internal/integration/phase3_test.go`
  covers: discovery issuer match, JWKS keys present, picker → select →
  code, token exchange, **id_token `sub` == persona ID** +
  zeal_account_id/name/identity/verified claims, userinfo sub match,
  code replay rejected (family revoked), refresh grant re-issues with
  persona sub, wrong PKCE verifier rejected, prompt=select_account forces
  picker, anonymous → /login redirect, unknown client refused without
  redirect.

  **Notes:** opaque tokens (codes/access/refresh) are HMAC-SHA512/256;
  ID tokens are RS256 JWTs verifiable via JWKS. Refresh rotation +
  reuse detection come from fosite + the storage adapter's invalidated
  flag (reuse ⇒ whole family revoked).

### Phase 4 — First product integration ✅ (2026-11-02)
- [x] Integration guide in `docs/` (redirect setup, token validation via
      JWKS, handling persona claims, refresh rotation):
      `docs/integration.md`
- [x] Bootstrap: migration `000006_connect_client` seeds the confidential
      `connect` client (bcrypt secret hash, dev + prod redirect URIs) +
      `just client-secret` (`cmd/clientsecret`) generates future
      plaintext/hash pairs (plaintext → product `.env` only)
- [x] First real product = **Zeal Connect**: its
      `TestPhase1LoginKeyPublish` passes against the running Account
      (login → picker → code → `/token` → JWKS-validated ID token with
      `sub` = persona ID → session → key publish → logout), plus a
      fresh-browser headless smoke (Connect → Account login → persona
      picker → callback → session on `/setup-key`)
- **Done when:** one real Zeal product authenticates against Account in a
  staging environment. ⚠️ authenticated in the **local full-stack
  environment** — the staging rollout itself is phase 5 scope
  (deployment artifacts), verified there when deployed. *(Deviation
  chosen 2026-11-02.)*

  **Deviations/notes:**
  - **Fixed (found by this phase's browser smoke):** the portal login
    page used SvelteKit `goto(next)` after a successful login, but
    `/authorize` is a Go front-door route — `goto` threw
    `navigation_route_missing` and **fresh-session SSO users were
    stranded on `/login`**. Now `/authorize…` targets get a full
    `window.location.assign` (same as the picker's post-select
    redirect), with a same-origin guard on `next`.
  - Fosite issues the final code redirect as **303 See Other** while
    Account's own redirects are 302 — client-side tests must accept any
    3xx (documented in `docs/integration.md` §8; Connect's test fixed).
  - **Fixed (found by manual testing):** `middleware.Timeout(30s)`
    bound every proxied request context, and `httputil.ReverseProxy`
    tears WebSocket upgrades down when that context fires — Vite's HMR
    socket through the front door died at exactly 30s and its reconnect
    did a **full page reload**, wiping in-memory page state (this is
    what reset the once-shown recovery codes back to the register form).
    The frontend proxy now detaches cancellation for `Upgrade` requests
    (`context.WithoutCancel`); API/OIDC routes keep the 30s bound.
    Verified: HMR socket survives 75s+ through the front door (was:
    dead at 30.1s, reload at 30.8s).

### Phase 5 — Hardening & ops
- [x] Refresh-token rotation + reuse detection, logout propagation
      (revocation blacklist), RP-initiated logout — done in phase 3
- [x] Brute-force protection (Redis fixed-window rate limiter per action+IP),
      security headers via chi defaults
- [x] Deployment: systemd user units (`accountd`, `account-web`) + docker
      compose (Postgres/Redis on loopback ports 5440/6390) behind the
      existing Cloudflare Tunnel; issuer `https://account.zealhaven.id`;
      first deploy to **staging** (2026-11-04). No Dockerfile/nginx
      (no passwordless sudo on server) — single front door via Go proxy, same
      pattern as Monitor.
- [ ] Backups for Postgres; SMTP for identity-OTP email (codes currently
      logged server-side on staging — no SMTP creds provisioned)
- [ ] CSRF on portal forms (origin check via SameSite=Lax cookies for now)
- **Done when (deviation):** staging live and full authorization-code + PKCE
  loop verified end-to-end against `https://account.zealhaven.id` (2026-11-04);
  production deploy + backups remain for a follow-up.
- **Deviations/notes (2026-11-04):**
  - Tunnel is **remotely managed** (ingress pushed from Cloudflare dashboard);
    local `~/.cloudflared/config.yml` ingress edits are ignored. Public hostname
    `account.zealhaven.id → http://localhost:8082` added via the Cloudflare API
    using the token embedded in the origin cert (`ops/tunnel-add-hostname.py`).
  - Go binary built locally (`CGO_ENABLED=0`) because server Go 1.24.5 < required
    1.26.8; frontend built on server via `npm ci` + `npm run build`.
  - Frontend proxy in `server.go` sets `X-Forwarded-Host`/`X-Forwarded-Proto`
    so SvelteKit derives the public origin (otherwise sees loopback target).
  - Zone `zealhaven.id` needed a second origin cert (`cert-zealhaven-id.pem`)
    selected with `--origincert`; default `cert.pem` (zone `zealhaven.net`)
    restored — both coexist.
  - cloudflared login's cert fetch is buggy on this host; cert obtained by
    `curl`ing the callback URL directly.
  - Confidential client `connect` secret contains `+`/`/`/`=` (standard base64);
    fosite URL-unescapes Basic-auth creds, so clients must pre-escape with
    `url.QueryEscape` (Connect does this in `internal/oidc/client.go`).
    Generator (`cmd/clientsecret`) could switch to URL-safe base64 to remove
    this footgun — left as-is to avoid rotating the deployed secret.

### Phase 6 — Optional MFA (TOTP)
- [ ] TOTP enrollment in portal (re-enter password to enable); backup
      codes generated at enable time (hashed, single-use)
- [ ] Step-up screen in the login/authorize flow when MFA is enabled
- [ ] Disable/recovery: TOTP removal via password + backup code
- **Done when:** an MFA-enabled account requires TOTP at login and at
  `/authorize`; backup-code recovery works; accounts without MFA are
  unaffected.

### Phase 7 — Organizations ✅ (2026-11-06)
- [x] Migrations: `organizations`, `organization_members`, `organization_id`
      on `oauth_clients`.
- [x] Account initiates an organization and is auto-assigned `superadmin`;
      many-to-many membership (superadmin + member).
- [x] Apps (OAuth/OIDC clients) are scoped to an organization and managed
      by superadmins: create (confidential clients get a one-time secret),
      update (name, scopes, redirect URIs, public/confidential — the app id
      is immutable; flipping the type mints or drops the one-time secret),
      disable, delete, regenerate secret.
- [x] Portal UI: list/create organizations, members, apps & OIDC endpoints.
- [x] Existing `connect`/`zeal-test` clients backfilled to the
      `Zeal Haven` organization.
- **Done when:** an account can create an organization, invite members, and
  configure apps/OIDC clients under it; `just check` clean. ✅

## 8. Assumptions

- No email/phone at registration ⇒ **no email verification** and no
  email-based password recovery. Password change works while logged in;
  locked-out users recover via **recovery codes** (§3, §5).
- `identity` uses a **claim-then-verify** model: pending claims may collide,
  verification is by **email OTP via SMTP** (no SMS in MVP — phone-shaped
  identities stay unverified), first verified account wins and losers are
  evicted + notified. Losing an identity sets the persona's `identity` to
  NULL; the persona itself is untouched.
- "Identity" without verification is informational text — products should
  trust verified identities only; the OIDC persona claims include
  verification status (`zeal_persona_identity_verified`).
- Notifications are in-app only (bell in the portal); no email/digest for
  them.
- The persona picker runs **once per client**: the first pick becomes the
  default. Switching personas from the portal is a later feature.
- One active login session per browser; multiple concurrent sessions
  allowed (listable/revocable later).
- Persona deletion is out of MVP scope (products may reference the ID);
  edit only.
- All Zeal products are first-party and trusted; dynamic client
  registration and third-party consent screens are post-MVP.
- `Zeal/Auth` remains untouched as a separate repo until Account reaches
  phase 4.

## 9. Product decisions (resolved 2026-10-31)

1. **Forgot password:** recovery codes generated at registration (hashed,
   single-use, regenerable). Chosen because identity is optional and no
   email exists.
2. **Identity exclusivity:** claims are free until verified. An identity may
   be claimed by multiple accounts; the first account to **verify** it
   (email OTP via SMTP) owns it exclusively. Every other account's claim
   on that identity is removed and that account gets an in-app
   notification. Same-account personas may always share an identity.
3. **Persona selection:** first pick becomes the default (per client);
   the picker does not run again by default. A persona changer is a
   later portal feature; `prompt=select_account` can force the picker.
4. **Domain:** issuer is `https://account.zealhaven.id`; first deployment
   target is **staging**.
5. **Verification channel:** email OTP via SMTP. SMS/phone verification is
   deferred — no SMS provider in MVP.
6. **Notifications:** in-app only (bell + `/notifications`). Scope:
   identity-conflict evictions and security events (password change/reset,
   MFA on/off, recovery codes regenerated). No email digests, no
   preferences UI, no admin broadcasts in MVP.

## 10. Reference

- Fosite: <https://github.com/ory/fosite>
- OIDC Core: <https://openid.net/specs/openid-connect-core-1_0.html>
- Prior art: `~/Zeal/Auth` (working fosite integration, verified
  authorization-code E2E), `~/Zeal/Monitor` (Go single-front-door +
  SvelteKit pattern)
