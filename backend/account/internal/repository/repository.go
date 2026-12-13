// Package repository persists account-domain entities in Postgres.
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
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/password"
)

// ErrNotFound is returned when an entity does not exist.
var ErrNotFound = errors.New("not found")

// ErrConflict is returned on unique-constraint violations (e.g. username).
var ErrConflict = errors.New("conflict")

// Account persists accounts.
type Account struct {
	pool *pgxpool.Pool
}

func NewAccount(pool *pgxpool.Pool) *Account { return &Account{pool: pool} }

// Create inserts an account and returns it with generated fields.
func (r *Account) Create(ctx context.Context, username, passwordHash string) (model.Account, error) {
	var a model.Account
	err := r.pool.QueryRow(ctx, `
		INSERT INTO accounts (username, password_hash)
		VALUES ($1, NULLIF($2, ''))
		RETURNING id, username, COALESCE(password_hash, ''), created_at, updated_at
	`, username, passwordHash).Scan(&a.ID, &a.Username, &a.PasswordHash, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return model.Account{}, ErrConflict
		}
		return model.Account{}, fmt.Errorf("account create: %w", err)
	}
	return a, nil
}

// GetByUsername returns the ACTIVE account with the given username
// (case-insensitive). Soft-deleted accounts are treated as nonexistent.
func (r *Account) GetByUsername(ctx context.Context, username string) (model.Account, error) {
	var a model.Account
	err := r.pool.QueryRow(ctx, `
		SELECT id, username, COALESCE(password_hash, ''), created_at, updated_at
		FROM accounts WHERE lower(username) = lower($1) AND deleted_at IS NULL
	`, username).Scan(&a.ID, &a.Username, &a.PasswordHash, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Account{}, ErrNotFound
	}
	if err != nil {
		return model.Account{}, fmt.Errorf("account get by username: %w", err)
	}
	return a, nil
}

// Get returns an ACTIVE account by id. Soft-deleted accounts are treated
// as nonexistent everywhere (login, /api/me, /authorize).
func (r *Account) Get(ctx context.Context, id uuid.UUID) (model.Account, error) {
	var a model.Account
	err := r.pool.QueryRow(ctx, `
		SELECT id, username, COALESCE(password_hash, ''), created_at, updated_at
		FROM accounts WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&a.ID, &a.Username, &a.PasswordHash, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Account{}, ErrNotFound
	}
	if err != nil {
		return model.Account{}, fmt.Errorf("account get: %w", err)
	}
	return a, nil
}

// GetAny returns an account by id INCLUDING soft-deleted rows (purge/ops).
func (r *Account) GetAny(ctx context.Context, id uuid.UUID) (model.Account, error) {
	var a model.Account
	err := r.pool.QueryRow(ctx, `
		SELECT id, username, COALESCE(password_hash, ''), deleted_at, purge_at, created_at, updated_at
		FROM accounts WHERE id = $1
	`, id).Scan(&a.ID, &a.Username, &a.PasswordHash, &a.DeletedAt, &a.PurgeAt, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Account{}, ErrNotFound
	}
	if err != nil {
		return model.Account{}, fmt.Errorf("account get any: %w", err)
	}
	return a, nil
}

// SoftDelete hides an account immediately and schedules its hard purge.
// The deleted_at guard makes reconciliation safe under concurrency.
func (r *Account) SoftDelete(ctx context.Context, id uuid.UUID, purgeAt time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE accounts SET deleted_at = now(), purge_at = $2, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, id, purgeAt)
	if err != nil {
		return fmt.Errorf("account soft delete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListPurgeable returns ids of soft-deleted accounts whose grace period
// has elapsed, oldest first.
func (r *Account) ListPurgeable(ctx context.Context, limit int) ([]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id FROM accounts
		WHERE purge_at IS NOT NULL AND purge_at <= now()
		ORDER BY purge_at
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("account list purgeable: %w", err)
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("account purgeable scan: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("account purgeable rows: %w", err)
	}
	return out, nil
}

// Purge hard-deletes an already soft-deleted account and its personas.
// Personas have a RESTRICT FK to accounts, so they must go first; every
// other dependent table cascades.
func (r *Account) Purge(ctx context.Context, id uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("account purge begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	if _, err := tx.Exec(ctx, `DELETE FROM personas WHERE account_id = $1`, id); err != nil {
		return fmt.Errorf("account purge personas: %w", err)
	}
	// The deleted_at guard prevents purging a live account (or one that was
	// concurrently restored) even if it somehow reached the purge list.
	tag, err := tx.Exec(ctx, `
		DELETE FROM accounts WHERE id = $1 AND deleted_at IS NOT NULL
	`, id)
	if err != nil {
		return fmt.Errorf("account purge: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("account purge commit: %w", err)
	}
	return nil
}

// HasPassword reports whether the account has a password credential.
// Google-only accounts have no password_hash.
func (r *Account) HasPassword(ctx context.Context, id uuid.UUID) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM accounts
			WHERE id = $1 AND password_hash IS NOT NULL AND password_hash <> ''
		)
	`, id).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("account has password: %w", err)
	}
	return exists, nil
}

// UpdateUsername renames an account.
func (r *Account) UpdateUsername(ctx context.Context, id uuid.UUID, username string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE accounts SET username = $2, updated_at = now() WHERE id = $1
	`, id, username)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrConflict
		}
		return fmt.Errorf("account update username: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetPasswordIfEmpty sets a password only when the account has none. The
// guard in the WHERE clause makes concurrent "add a password" calls safe.
func (r *Account) SetPasswordIfEmpty(ctx context.Context, id uuid.UUID, passwordHash string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE accounts SET password_hash = $2, updated_at = now()
		WHERE id = $1 AND (password_hash IS NULL OR password_hash = '')
	`, id, passwordHash)
	if err != nil {
		return false, fmt.Errorf("account set password: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// UpdatePassword sets a new password hash.
func (r *Account) UpdatePassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE accounts SET password_hash = $2, updated_at = now() WHERE id = $1
	`, id, passwordHash)
	if err != nil {
		return fmt.Errorf("account update password: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Persona persists personas.
type Persona struct {
	pool *pgxpool.Pool
}

func NewPersona(pool *pgxpool.Pool) *Persona { return &Persona{pool: pool} }

// The persona's identity is a derived view of its account identity row;
// personas never store the text themselves.
const personaColumns = `
	p.id, p.account_id, p.name, ai.identity, p.identity_id,
	COALESCE(ai.status = 'verified', false) AS identity_verified,
	p.description, p.created_at, p.updated_at`
const personaFrom = ` FROM personas p
	LEFT JOIN account_identities ai ON ai.id = p.identity_id`

// scanner is implemented by both pgx.Row and pgx.Rows.
type scanner interface {
	Scan(dest ...any) error
}

func scanPersona(row scanner) (model.Persona, error) {
	var p model.Persona
	err := row.Scan(&p.ID, &p.AccountID, &p.Name, &p.Identity, &p.IdentityID,
		&p.IdentityVerified, &p.Description, &p.CreatedAt, &p.UpdatedAt)
	return p, err
}

// Create inserts a persona for an account. identityID points at one of the
// account's identity rows; the text is always derived on read.
func (r *Persona) Create(ctx context.Context, accountID uuid.UUID, name string, identityID *uuid.UUID, description *string) (model.Persona, error) {
	var id uuid.UUID
	err := r.pool.QueryRow(ctx, `
		INSERT INTO personas (account_id, name, identity_id, description)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, accountID, name, identityID, description).Scan(&id)
	if err != nil {
		return model.Persona{}, fmt.Errorf("persona create: %w", err)
	}
	p, err := r.Get(ctx, id, accountID)
	if err != nil {
		return model.Persona{}, fmt.Errorf("persona create reload: %w", err)
	}
	return p, nil
}

// ListByAccount returns all personas of an account, oldest first.
func (r *Persona) ListByAccount(ctx context.Context, accountID uuid.UUID) ([]model.Persona, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+personaColumns+personaFrom+`
		WHERE p.account_id = $1 ORDER BY p.created_at
	`, accountID)
	if err != nil {
		return nil, fmt.Errorf("persona list: %w", err)
	}
	defer rows.Close()
	var out []model.Persona
	for rows.Next() {
		p, err := scanPersona(rows)
		if err != nil {
			return nil, fmt.Errorf("persona scan: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Get returns one persona, verifying it belongs to the account.
func (r *Persona) Get(ctx context.Context, id, accountID uuid.UUID) (model.Persona, error) {
	p, err := scanPersona(r.pool.QueryRow(ctx, `
		SELECT `+personaColumns+personaFrom+`
		WHERE p.id = $1 AND p.account_id = $2
	`, id, accountID))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Persona{}, ErrNotFound
	}
	if err != nil {
		return model.Persona{}, fmt.Errorf("persona get: %w", err)
	}
	return p, nil
}

// Update patches mutable persona fields. Nil name/description leave those
// fields unchanged; identityID is written only when writeIdentityID is true
// (nil clears the persona's identity pointer).
func (r *Persona) Update(ctx context.Context, id, accountID uuid.UUID, name, description *string, identityID *uuid.UUID, writeIdentityID bool) (model.Persona, error) {
	var found uuid.UUID
	err := r.pool.QueryRow(ctx, `
		UPDATE personas SET
			name        = COALESCE($3, name),
			identity_id = CASE WHEN $5::boolean THEN $6 ELSE identity_id END,
			description = COALESCE($4, description),
			updated_at  = now()
		WHERE id = $1 AND account_id = $2
		RETURNING id
	`, id, accountID, name, description, writeIdentityID, identityID).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Persona{}, ErrNotFound
	}
	if err != nil {
		return model.Persona{}, fmt.Errorf("persona update: %w", err)
	}
	return r.Get(ctx, found, accountID)
}

// Delete removes a persona owned by the account. Returns ErrNotFound if
// no such persona exists.
func (r *Persona) Delete(ctx context.Context, id, accountID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM personas WHERE id = $1 AND account_id = $2
	`, id, accountID)
	if err != nil {
		return fmt.Errorf("persona delete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RecoveryCode persists recovery codes.
type RecoveryCode struct {
	pool *pgxpool.Pool
}

func NewRecoveryCode(pool *pgxpool.Pool) *RecoveryCode { return &RecoveryCode{pool: pool} }

// ReplaceForAccount wipes a account's codes and inserts fresh ones
// (hashes only — plaintext is returned to the caller once, never stored).
func (r *RecoveryCode) ReplaceForAccount(ctx context.Context, accountID uuid.UUID, codeHashes []string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("recovery replace begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	if _, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE account_id = $1`, accountID); err != nil {
		return fmt.Errorf("recovery replace delete: %w", err)
	}
	for _, h := range codeHashes {
		if _, err := tx.Exec(ctx, `
			INSERT INTO recovery_codes (account_id, code_hash) VALUES ($1, $2)
		`, accountID, h); err != nil {
			return fmt.Errorf("recovery replace insert: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("recovery replace commit: %w", err)
	}
	return nil
}

// CountUnused returns how many unused codes an account has.
func (r *RecoveryCode) CountUnused(ctx context.Context, accountID uuid.UUID) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM recovery_codes
		WHERE account_id = $1 AND used_at IS NULL
	`, accountID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("recovery count: %w", err)
	}
	return n, nil
}

// Consume atomically marks one unused code of the account as used.
// Codes are stored with fresh argon2 salts, so matching tries each unused
// row (≤10 per account) until one verifies — then flips used_at in the
// same statement to prevent double-spend under concurrency.
func (r *RecoveryCode) Consume(ctx context.Context, accountID uuid.UUID, normalizedPlain string) (bool, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, code_hash FROM recovery_codes
		WHERE account_id = $1 AND used_at IS NULL
		ORDER BY created_at
	`, accountID)
	if err != nil {
		return false, fmt.Errorf("recovery consume list: %w", err)
	}
	type candidate struct {
		id   uuid.UUID
		hash string
	}
	var candidates []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.hash); err != nil {
			rows.Close()
			return false, fmt.Errorf("recovery consume scan: %w", err)
		}
		candidates = append(candidates, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("recovery consume rows: %w", err)
	}
	if len(candidates) == 0 {
		return false, nil
	}
	for _, c := range candidates {
		if password.Verify(normalizedPlain, c.hash) == nil {
			tag, err := r.pool.Exec(ctx, `
				UPDATE recovery_codes SET used_at = now()
				WHERE id = $1 AND used_at IS NULL
			`, c.id)
			if err != nil {
				return false, fmt.Errorf("recovery consume update: %w", err)
			}
			return tag.RowsAffected() == 1, nil
		}
	}
	return false, nil
}
