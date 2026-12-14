# Zeal Account — Go SDK

An opinionated OIDC client for [Zeal Account](../../README.md). It wraps
the authorization-code + PKCE (S256) flow, ID-token validation, refresh
rotation, and the BFF session layer so a Go product integrates in a few
lines instead of re-reading `docs/integration.md`.

OIDC (fosite) stays the protocol underneath — this SDK just hides the
plumbing. `sub` in every token is the **Persona ID**; key your data on it.

## Install

```bash
go get github.com/ZealHaven/Zeal-Account/sdk/go
```

## Quick start (BFF)

The recommended model: your backend holds the tokens, the browser only
gets an HttpOnly session cookie.

```go
package main

import (
	"context"
	"net/http"
	"os"

	account "github.com/ZealHaven/Zeal-Account/sdk/go"
)

func main() {
	client, err := account.New(context.Background(), account.Config{
		Issuer:       os.Getenv("OIDC_ISSUER"),        // e.g. http://localhost:8082
		ClientID:     os.Getenv("OIDC_CLIENT_ID"),     // e.g. connect
		ClientSecret: os.Getenv("OIDC_CLIENT_SECRET"), // empty for public clients
		RedirectURI:  "http://localhost:8190/auth/callback",
	})
	if err != nil {
		panic(err)
	}

	h := account.NewHandler(client, account.HandlerConfig{
		CookieSecure: false, // plain-HTTP local dev; true in production
	})

	mux := http.NewServeMux()
	mux.Handle("/auth/", h) // login, callback, logout, me

	// Guard API routes: Persona is in the request context.
	mux.Handle("/api/", h.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := account.PersonaFrom(r.Context())
		_, _ = w.Write([]byte("hello " + p.Name))
	})))

	http.ListenAndServe(":8190", mux)
}
```

Point the frontend at it:

```ts
import { createZealAuth } from "@zeal-haven/account"; // see sdk/ts
const auth = createZealAuth({ apiBase: "/auth" });
auth.login();                    // → GET /auth/login → 302 to Account
const persona = await auth.getSession(); // → GET /auth/me
```

### Constructing the client

- **`account.New(ctx, cfg)`** — performs OIDC discovery eagerly and fails
  fast, so misconfiguration surfaces at boot.
- **`account.NewLazy(cfg)`** — validates config but defers discovery to
  first use, so your service can start even while Zeal Account is down
  (discovery errors retry on the next call). Use this when boot-time
  resilience matters — Connect does.

### Routes the Handler serves (mount at any prefix)

| Route | Purpose |
|---|---|
| `GET {mount}/login?next=/path` | start login → redirect to `/authorize` |
| `GET {mount}/callback` | finish login → set session cookie → redirect to `next` |
| `ANY {mount}/logout` | clear session, revoke refresh token, clear cookie |
| `GET {mount}/me` | current Persona JSON (401 when logged out) |

### Guards

```go
mux.Handle("/api/", h.RequireAuth(next))   // 401 without a session
p, err := account.PersonaFrom(r.Context()) // Persona inside a guarded handler
```

## Lower-level API

Use these if you drive the flow yourself (no BFF):

```go
// Start a login: returns the /authorize URL + a Flow to persist server-side.
authURL, flow, _ := client.LoginURL(ctx)   // add account.SelectAccount() to force the picker

// On the callback, exchange + validate (state, nonce, JWKS):
sess, err := client.HandleCallback(ctx, code, state, flow)
//   sess.Persona.Sub == persona ID (the contract)

// Validate a bearer access token via /userinfo:
persona, err := client.ValidateAccessToken(ctx, accessToken)

// Refresh (atomic replace; single-flight is the caller's/store's job):
sess, err := client.Refresh(ctx, sess)
```

## Errors

Branch with `errors.Is`:

| Sentinel | Meaning / what to do |
|---|---|
| `ErrInvalidGrant` | code or refresh token rejected (expired, replayed, or revoked). **Drop tokens and re-login** — never retry. |
| `ErrStateMismatch` / `ErrNonceMismatch` | CSRF or replay attempt. Drop the Flow. |
| `ErrNoSession` | no valid session cookie. |
| `ErrUnauthorized` | bearer token rejected by `/userinfo`. |

## Sessions & stores

`HandlerConfig.Store` persists Flows and Sessions:

- **`MemoryStore`** (default) — in-process; dev / single instance only.
- **`RedisStore`** — production. Shared across instances, survives
  restarts, and consumes Flows atomically (`GETDEL`) so a callback race
  can't redeem the same code twice:

  ```go
  rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
  h := account.NewHandler(client, account.HandlerConfig{
      Store:          account.NewRedisStore(rdb), // or NewRedisStore(rdb, "myapp:auth:")
      CookieSecure:   true,
  })
  ```

For any other backend, implement `account.Store` and serialize sessions
with `Session.MarshalForStore` / `account.UnmarshalFromStore` (the
Session's own JSON tags hide tokens so they never leak to a client or a
log).

Refresh tokens rotate on every use; the Handler serializes refreshes per
session (single-flight) so concurrent requests can't invalidate each
other.

## Gotchas baked in

- PKCE **S256 only**, exact `redirect_uri` matching, single-use `state`/`nonce`.
- `?next=` return-to is validated against open redirects (same-origin paths only).
- Access tokens are **opaque** (not JWTs) → validated via `/userinfo`, never parsed locally.
- ID tokens **are** RS256 JWTs → validated locally via JWKS (cached, re-fetched on unknown `kid`).

## Tests

```bash
just test-sdk      # from the repo root
# or: cd sdk/go && go test ./...
```
