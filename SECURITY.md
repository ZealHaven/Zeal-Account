# Security policy

Zeal Account is an authentication service, so vulnerabilities are treated
as urgent. Please report them privately — never in a public issue.

## Reporting a vulnerability

Use GitHub's private vulnerability reporting for this repository:

<https://github.com/ZealHaven/Zeal-Account/security/advisories/new>

Include, if you can: affected component/version, a minimal reproduction,
and the impact you believe it has (e.g. account takeover, token forgery,
authorization bypass). You will get an acknowledgement; fixes are shipped
as commits to `main` with a coordinated disclosure once a patched release
is available.

## Scope notes for reporters

- `sub` in issued tokens is the Persona ID; a report showing an account ID
  (or any non-persona value) in `sub` is in scope.
- PKCE S256 is mandatory for every client; downgrade paths are in scope.
- Production secrets (`KEY_ENC_HEX`, `GLOBAL_SECRET`) must never default to
  the development fallbacks when `COOKIE_SECURE=true`; the server refuses
  to start in that configuration.

## Supported versions

Only the latest `main` is supported with security fixes.
