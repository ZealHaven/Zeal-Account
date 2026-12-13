package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/model"
)

// AuthMethod persists the ways an account can sign in. A password is implicit
// (its hash lives on accounts); external providers get a row keyed by the
// provider's stable subject.
type AuthMethod struct {
	pool *pgxpool.Pool
}

func NewAuthMethod(pool *pgxpool.Pool) *AuthMethod { return &AuthMethod{pool: pool} }

const authMethodColumns = `id, account_id, provider, provider_subject, email,
	email_verified, created_at, last_used_at`

func scanAuthMethod(row scanner) (model.AuthMethod, error) {
	var m model.AuthMethod
	err := row.Scan(&m.ID, &m.AccountID, &m.Provider, &m.ProviderSubject, &m.Email,
		&m.EmailVerified, &m.CreatedAt, &m.LastUsedAt)
	return m, err
}

// Create attaches a sign-in method to an account. A subject may belong to
// exactly one account (enforced by a partial unique index).
func (r *AuthMethod) Create(ctx context.Context, accountID uuid.UUID, provider, subject string, email *string, emailVerified bool) (model.AuthMethod, error) {
	m, err := scanAuthMethod(r.pool.QueryRow(ctx, `
		INSERT INTO account_auth_methods
			(account_id, provider, provider_subject, email, email_verified)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+authMethodColumns,
		accountID, provider, subject, email, emailVerified))
	if err != nil {
		if isUniqueViolation(err) {
			return model.AuthMethod{}, ErrConflict
		}
		return model.AuthMethod{}, fmt.Errorf("auth method create: %w", err)
	}
	return m, nil
}

// FindBySubject resolves a provider subject to its account.
func (r *AuthMethod) FindBySubject(ctx context.Context, provider, subject string) (model.AuthMethod, error) {
	m, err := scanAuthMethod(r.pool.QueryRow(ctx, `
		SELECT `+authMethodColumns+` FROM account_auth_methods
		WHERE provider = $1 AND provider_subject = $2
	`, provider, subject))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.AuthMethod{}, ErrNotFound
	}
	if err != nil {
		return model.AuthMethod{}, fmt.Errorf("auth method find: %w", err)
	}
	return m, nil
}

// ListByAccount returns every sign-in method of an account.
func (r *AuthMethod) ListByAccount(ctx context.Context, accountID uuid.UUID) ([]model.AuthMethod, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+authMethodColumns+` FROM account_auth_methods
		WHERE account_id = $1 ORDER BY created_at
	`, accountID)
	if err != nil {
		return nil, fmt.Errorf("auth method list: %w", err)
	}
	defer rows.Close()
	var out []model.AuthMethod
	for rows.Next() {
		m, err := scanAuthMethod(rows)
		if err != nil {
			return nil, fmt.Errorf("auth method scan: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// HasProvider reports whether the account already has a method for provider.
func (r *AuthMethod) HasProvider(ctx context.Context, accountID uuid.UUID, provider string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM account_auth_methods WHERE account_id = $1 AND provider = $2
		)
	`, accountID, provider).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("auth method has provider: %w", err)
	}
	return exists, nil
}

// Touch records the most recent successful use of a method.
func (r *AuthMethod) Touch(ctx context.Context, id uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE account_auth_methods SET last_used_at = $2 WHERE id = $1
	`, id, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("auth method touch: %w", err)
	}
	return nil
}
