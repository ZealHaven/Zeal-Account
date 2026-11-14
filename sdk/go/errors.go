package account

import "errors"

// Sentinel errors the SDK returns. Use errors.Is to branch.
var (
	// ErrInvalidGrant is returned when the token endpoint rejects a code or
	// refresh token (RFC 6749 `invalid_grant`). This includes a replayed
	// auth code (single-use; a replay revokes the whole token family) and a
	// reused rotated refresh token (treated as theft). On this error the
	// caller MUST drop all stored tokens and send the user through
	// /auth/login again — never retry with the same credential.
	ErrInvalidGrant = errors.New("account: invalid_grant")

	// ErrUnauthorized is returned when a bearer token is rejected by
	// /userinfo (expired, malformed, or unknown).
	ErrUnauthorized = errors.New("account: unauthorized")

	// ErrNoSession is returned by RequireAuth when no valid session cookie
	// is present.
	ErrNoSession = errors.New("account: no session")

	// ErrStateMismatch is returned when the callback `state` does not match
	// the one stored for this login (CSRF / replay protection).
	ErrStateMismatch = errors.New("account: state mismatch")

	// ErrNonceMismatch is returned when the ID token nonce does not match
	// the one sent at /authorize (replay protection).
	ErrNonceMismatch = errors.New("account: nonce mismatch")
)
