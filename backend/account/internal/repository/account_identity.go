package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/model"
)

const accountIdentityColumns = `id, account_id, identity, source, status,
	verified_by, verified_at, auth_method_id, created_at`

func scanAccountIdentity(row scanner) (model.AccountIdentity, error) {
	var i model.AccountIdentity
	err := row.Scan(&i.ID, &i.AccountID, &i.Value, &i.Source, &i.Status,
		&i.VerifiedBy, &i.VerifiedAt, &i.AuthMethodID, &i.CreatedAt)
	return i, err
}

// ListByAccount returns all identities owned by an account.
func (r *IdentityClaim) ListByAccount(ctx context.Context, accountID uuid.UUID) ([]model.AccountIdentity, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+accountIdentityColumns+` FROM account_identities
		WHERE account_id = $1 ORDER BY created_at, identity
	`, accountID)
	if err != nil {
		return nil, fmt.Errorf("identity list: %w", err)
	}
	defer rows.Close()
	var out []model.AccountIdentity
	for rows.Next() {
		i, err := scanAccountIdentity(rows)
		if err != nil {
			return nil, fmt.Errorf("identity list scan: %w", err)
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// GetForAccount returns one identity the account owns.
func (r *IdentityClaim) GetForAccount(ctx context.Context, id, accountID uuid.UUID) (model.AccountIdentity, error) {
	i, err := scanAccountIdentity(r.pool.QueryRow(ctx, `
		SELECT `+accountIdentityColumns+` FROM account_identities
		WHERE id = $1 AND account_id = $2
	`, id, accountID))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.AccountIdentity{}, ErrNotFound
	}
	if err != nil {
		return model.AccountIdentity{}, fmt.Errorf("identity get: %w", err)
	}
	return i, nil
}

// FindByValueForAccount returns this account's claim for value (any status).
func (r *IdentityClaim) FindByValueForAccount(ctx context.Context, value string, accountID uuid.UUID) (model.AccountIdentity, error) {
	value = NormalizeIdentity(value)
	i, err := scanAccountIdentity(r.pool.QueryRow(ctx, `
		SELECT `+accountIdentityColumns+` FROM account_identities
		WHERE identity = $1 AND account_id = $2
	`, value, accountID))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.AccountIdentity{}, ErrNotFound
	}
	if err != nil {
		return model.AccountIdentity{}, fmt.Errorf("identity find by value: %w", err)
	}
	return i, nil
}

// FindVerifiedByValue resolves a VERIFIED identity to its owning account.
func (r *IdentityClaim) FindVerifiedByValue(ctx context.Context, value string) (model.AccountIdentity, error) {
	value = NormalizeIdentity(value)
	i, err := scanAccountIdentity(r.pool.QueryRow(ctx, `
		SELECT `+accountIdentityColumns+` FROM account_identities
		WHERE identity = $1 AND status = 'verified'
	`, value))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.AccountIdentity{}, ErrNotFound
	}
	if err != nil {
		return model.AccountIdentity{}, fmt.Errorf("identity find verified: %w", err)
	}
	return i, nil
}

// ClaimManual records a pending, account-owned identity. An existing row is
// returned unchanged, so re-adding a value never downgrades a verified claim.
func (r *IdentityClaim) ClaimManual(ctx context.Context, value string, accountID uuid.UUID) (model.AccountIdentity, error) {
	value = NormalizeIdentity(value)
	i, err := scanAccountIdentity(r.pool.QueryRow(ctx, `
		INSERT INTO account_identities (identity, account_id)
		VALUES ($1, $2)
		ON CONFLICT (identity, account_id) DO UPDATE SET identity = EXCLUDED.identity
		RETURNING `+accountIdentityColumns,
		value, accountID))
	if err != nil {
		return model.AccountIdentity{}, fmt.Errorf("identity claim manual: %w", err)
	}
	return i, nil
}

// DeleteForAccount removes one identity the account owns. An identity backed by
// a third-party sign-in method (e.g. Google) removes that method too: deleting
// the PII severs the provider link, and a later provider sign-in starts over
// rather than resurrecting the deleted identity. The account's last remaining
// way to sign in cannot be removed.
func (r *IdentityClaim) DeleteForAccount(ctx context.Context, id, accountID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("identity delete begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	var authMethodID *uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT auth_method_id FROM account_identities
		WHERE id = $1 AND account_id = $2
		FOR UPDATE
	`, id, accountID).Scan(&authMethodID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("identity delete lock: %w", err)
	}
	if authMethodID != nil {
		var hasPassword, hasOther bool
		err = tx.QueryRow(ctx, `
			SELECT COALESCE(a.password_hash IS NOT NULL AND a.password_hash <> '', false),
			       EXISTS (
			           SELECT 1 FROM account_auth_methods m
			           WHERE m.account_id = a.id AND m.id <> $2
			       )
			FROM accounts a WHERE a.id = $1
		`, accountID, *authMethodID).Scan(&hasPassword, &hasOther)
		if err != nil {
			return fmt.Errorf("identity delete credentials: %w", err)
		}
		if !hasPassword && !hasOther {
			return ErrLastAuthMethod
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM account_auth_methods WHERE id = $1 AND account_id = $2
		`, *authMethodID, accountID); err != nil {
			return fmt.Errorf("identity delete auth method: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM account_identities WHERE id = $1 AND account_id = $2
	`, id, accountID); err != nil {
		return fmt.Errorf("identity delete: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("identity delete commit: %w", err)
	}
	return nil
}

// VerifyByProvider atomically registers a provider-asserted identity as
// verified, evicts other accounts' claims, clears their personas, and
// notifies them — the same guarantees as the email-OTP path.
func (r *IdentityClaim) VerifyByProvider(ctx context.Context, value string, accountID, authMethodID uuid.UUID) (*Eviction, error) {
	value = NormalizeIdentity(value)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("identity provider verify begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	_, err = tx.Exec(ctx, `
		INSERT INTO account_identities
			(identity, account_id, source, status, verified_at, verified_by, auth_method_id)
		VALUES ($1, $2, 'google', 'verified', now(), 'provider', $3)
		ON CONFLICT (identity, account_id) DO UPDATE SET
			source = 'google', status = 'verified', verified_at = now(),
			verified_by = 'provider', auth_method_id = $3
	`, value, accountID, authMethodID)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrIdentityVerified
		}
		return nil, fmt.Errorf("identity provider upsert: %w", err)
	}

	ev, err := finalizeVerification(ctx, tx, value, accountID, "provider", &authMethodID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("identity provider verify commit: %w", err)
	}
	return ev, nil
}
