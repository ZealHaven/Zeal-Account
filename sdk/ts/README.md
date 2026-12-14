# @zeal-haven/account — browser SDK

Thin browser client for [Zeal Account](../../README.md) using the **BFF
model**: your Go backend mounts the Account BFF Handler (see
[`sdk/go`](../go)) and holds all tokens; this SDK only redirects to
`/login` and reads the Persona from `/me` over an HttpOnly session
cookie. **No token ever touches the browser**, so there is no XSS token
theft surface.

`sub` on the Persona is the **Persona ID** — key your data on it.

## Install

```bash
npm install @zeal-haven/account
```

## Usage

```ts
import { createZealAuth } from "@zeal-haven/account";

const auth = createZealAuth({ apiBase: "/auth" }); // matches the Go mount

// Subscribe once (fires immediately with the cached Persona, then on change).
auth.onAuthStateChanged((persona) => {
  if (persona) console.log("logged in as", persona.name ?? persona.sub);
});

// Start login → full page navigation to GET /auth/login → Account /authorize.
auth.login();                 // or auth.login("/dashboard") to return there

// Read the current session (GET /auth/me); null when logged out.
const persona = await auth.getSession();

// Log out (POST /auth/logout) and clear local state.
await auth.logout();
```

The SDK re-validates the session when the tab regains focus, so a session
ended in another tab is picked up automatically.

## API

| Method | Description |
|---|---|
| `login(next?)` | Navigate to `${apiBase}/login` (optional `?next=` return path). |
| `getSession()` | `Promise<Persona \| null>` — cached; fetches `/me` on first call. |
| `refresh()` | Force re-fetch of `/me` and notify subscribers. |
| `logout()` | `POST ${apiBase}/logout`, then clear local Persona. |
| `onAuthStateChanged(cb)` | Subscribe to Persona changes; returns an unsubscribe fn. |

## Config

```ts
createZealAuth({
  apiBase: "/auth",          // where the Go Handler is mounted (default "/auth")
  onUnauthenticated: () => {}, // called on 401
});
```

## Persona contract

```ts
interface Persona {
  sub: string;               // PERSONA ID — primary key
  accountId?: string;        // owning login account (grouping only)
  name?: string;
  identity?: string | null;
  identityVerified?: boolean; // trust only verified identities
}
```

See [`docs/integration.md`](../../docs/integration.md) §6 for the full
claim contract.

## Build

```bash
npm run check   # type-check
npm run build   # emit dist/
```
