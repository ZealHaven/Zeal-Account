package repository

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// ErrIdentityVerified means another account already owns a verified claim
// for this identity (partial unique index on verified rows).
var ErrIdentityVerified = errors.New("identity is already verified by another account")

// ErrLastAuthMethod blocks removing the identity backing the account's only
// way to sign in (no password, no other provider). Set a password first.
var ErrLastAuthMethod = errors.New("set a password before removing the identity linked to your only sign-in method")

// isUniqueViolation reports whether err is a Postgres unique_violation (23505).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
