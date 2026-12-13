// Package repository persists organization-domain entities in Postgres.
package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/model"
)

// Organization persists organizations and memberships.
type Organization struct {
	pool *pgxpool.Pool
}

func NewOrganization(pool *pgxpool.Pool) *Organization { return &Organization{pool: pool} }

// Create inserts an organization and returns it.
func (r *Organization) Create(ctx context.Context, name string, createdBy *uuid.UUID) (model.Organization, error) {
	var o model.Organization
	err := r.pool.QueryRow(ctx, `
		INSERT INTO organizations (name, created_by)
		VALUES ($1, $2)
		RETURNING id, name, created_by, created_at, updated_at
	`, name, createdBy).Scan(&o.ID, &o.Name, &o.CreatedBy, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return model.Organization{}, ErrConflict
		}
		return model.Organization{}, fmt.Errorf("org create: %w", err)
	}
	return o, nil
}

func (r *Organization) Get(ctx context.Context, id uuid.UUID) (model.Organization, error) {
	var o model.Organization
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, created_by, created_at, updated_at
		FROM organizations WHERE id = $1
	`, id).Scan(&o.ID, &o.Name, &o.CreatedBy, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Organization{}, ErrNotFound
	}
	if err != nil {
		return model.Organization{}, fmt.Errorf("org get: %w", err)
	}
	return o, nil
}

func (r *Organization) UpdateName(ctx context.Context, id uuid.UUID, name string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE organizations SET name = $2, updated_at = now() WHERE id = $1
	`, id, name)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrConflict
		}
		return fmt.Errorf("org update: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Organization) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("org delete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListByAccount returns organizations the account belongs to.
func (r *Organization) ListByAccount(ctx context.Context, accountID uuid.UUID) ([]model.Organization, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT o.id, o.name, o.created_by, o.created_at, o.updated_at
		FROM organizations o
		JOIN organization_members m ON m.org_id = o.id
		WHERE m.account_id = $1
		ORDER BY o.name
	`, accountID)
	if err != nil {
		return nil, fmt.Errorf("org list: %w", err)
	}
	defer rows.Close()
	var out []model.Organization
	for rows.Next() {
		var o model.Organization
		if err := rows.Scan(&o.ID, &o.Name, &o.CreatedBy, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, fmt.Errorf("org scan: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// AddMember upserts a membership with the given role.
func (r *Organization) AddMember(ctx context.Context, orgID, accountID uuid.UUID, role string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO organization_members (org_id, account_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (org_id, account_id) DO UPDATE SET role = EXCLUDED.role
	`, orgID, accountID, role)
	if err != nil {
		return fmt.Errorf("org add member: %w", err)
	}
	return nil
}

func (r *Organization) RemoveMember(ctx context.Context, orgID, accountID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM organization_members WHERE org_id = $1 AND account_id = $2
	`, orgID, accountID)
	if err != nil {
		return fmt.Errorf("org remove member: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Organization) UpdateMemberRole(ctx context.Context, orgID, accountID uuid.UUID, role string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE organization_members SET role = $3 WHERE org_id = $1 AND account_id = $2
	`, orgID, accountID, role)
	if err != nil {
		return fmt.Errorf("org update member role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Organization) ListMembers(ctx context.Context, orgID uuid.UUID) ([]model.OrgMember, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT m.org_id, m.account_id, a.username, m.role, m.created_at
		FROM organization_members m
		JOIN accounts a ON a.id = m.account_id
		WHERE m.org_id = $1
		ORDER BY m.created_at
	`, orgID)
	if err != nil {
		return nil, fmt.Errorf("org list members: %w", err)
	}
	defer rows.Close()
	var out []model.OrgMember
	for rows.Next() {
		var m model.OrgMember
		if err := rows.Scan(&m.OrgID, &m.AccountID, &m.Username, &m.Role, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("org member scan: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *Organization) GetMember(ctx context.Context, orgID, accountID uuid.UUID) (model.OrgMember, error) {
	var m model.OrgMember
	err := r.pool.QueryRow(ctx, `
		SELECT org_id, account_id, role, created_at
		FROM organization_members WHERE org_id = $1 AND account_id = $2
	`, orgID, accountID).Scan(&m.OrgID, &m.AccountID, &m.Role, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.OrgMember{}, ErrNotFound
	}
	if err != nil {
		return model.OrgMember{}, fmt.Errorf("org get member: %w", err)
	}
	return m, nil
}

func (r *Organization) CountSuperadmins(ctx context.Context, orgID uuid.UUID) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM organization_members WHERE org_id = $1 AND role = 'superadmin'
	`, orgID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("org count superadmins: %w", err)
	}
	return n, nil
}

// Client persists OAuth clients (apps) with org scoping.
type Client struct {
	pool *pgxpool.Pool
}

func NewClient(pool *pgxpool.Pool) *Client { return &Client{pool: pool} }

func (r *Client) Get(ctx context.Context, id string) (model.OrgApp, error) {
	var a model.OrgApp
	var orgID *uuid.UUID
	var scopes []string
	var uris []string
	err := r.pool.QueryRow(ctx, `
		SELECT id, organization_id, name, status, scopes, is_public, created_at, updated_at
		FROM oauth_clients WHERE id = $1
	`, id).Scan(&a.ID, &orgID, &a.Name, &a.Status, &scopes, &a.IsPublic, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.OrgApp{}, ErrNotFound
	}
	if err != nil {
		return model.OrgApp{}, fmt.Errorf("client get: %w", err)
	}
	a.OrgID = orgID
	a.Scopes = scopes
	uris, err = r.redirectURIs(ctx, id)
	if err != nil {
		return model.OrgApp{}, err
	}
	a.RedirectURIs = uris
	if a.Scopes == nil {
		a.Scopes = []string{}
	}
	if a.RedirectURIs == nil {
		a.RedirectURIs = []string{}
	}
	return a, nil
}

func (r *Client) ListByOrg(ctx context.Context, orgID uuid.UUID) ([]model.OrgApp, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, organization_id, name, status, scopes, is_public, created_at, updated_at
		FROM oauth_clients WHERE organization_id = $1 ORDER BY name
	`, orgID)
	if err != nil {
		return nil, fmt.Errorf("client list: %w", err)
	}
	defer rows.Close()
	var out []model.OrgApp
	for rows.Next() {
		var a model.OrgApp
		var orgID *uuid.UUID
		var scopes []string
		if err := rows.Scan(&a.ID, &orgID, &a.Name, &a.Status, &scopes, &a.IsPublic, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, fmt.Errorf("client scan: %w", err)
		}
		a.OrgID = orgID
		a.Scopes = scopes
		if a.Scopes == nil {
			a.Scopes = []string{}
		}
		uris, _ := r.redirectURIs(ctx, a.ID)
		a.RedirectURIs = uris
		if a.RedirectURIs == nil {
			a.RedirectURIs = []string{}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *Client) Create(ctx context.Context, orgID *uuid.UUID, id, name string, isPublic bool, scopes []string, redirectURIs []string, secretHash *string) (model.OrgApp, error) {
	status := "active"
	if scopes == nil {
		scopes = []string{"openid", "profile"}
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return model.OrgApp{}, fmt.Errorf("client create begin: %w", err)
	}
	defer tx.Rollback(ctx)
	var a model.OrgApp
	var orgPtr *uuid.UUID = orgID
	err = tx.QueryRow(ctx, `
		INSERT INTO oauth_clients (id, secret_hash, name, status, scopes, is_public, organization_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, organization_id, name, status, scopes, is_public, created_at, updated_at
	`, id, secretHash, name, status, scopes, isPublic, orgPtr).Scan(&a.ID, &a.OrgID, &a.Name, &a.Status, &a.Scopes, &a.IsPublic, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return model.OrgApp{}, ErrConflict
		}
		return model.OrgApp{}, fmt.Errorf("client create: %w", err)
	}
	for _, u := range redirectURIs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO oauth_client_redirect_uris (client_id, redirect_uri) VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, id, u); err != nil {
			return model.OrgApp{}, fmt.Errorf("client redirect insert: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return model.OrgApp{}, fmt.Errorf("client create commit: %w", err)
	}
	a.RedirectURIs = redirectURIs
	if a.Scopes == nil {
		a.Scopes = []string{}
	}
	if a.RedirectURIs == nil {
		a.RedirectURIs = []string{}
	}
	return a, nil
}

// Update applies a partial update: empty name/status and nil scopes mean
// "leave as-is", a non-nil redirectURIs replaces the whole set.
//
// The client type and its secret move together: a non-nil secretHash stores a
// new secret (the client just turned confidential), while isPublic=true with
// no hash clears any stored secret (the client just turned public).
func (r *Client) Update(ctx context.Context, id, name, status string, scopes []string, redirectURIs []string, isPublic *bool, secretHash *string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("client update begin: %w", err)
	}
	defer tx.Rollback(ctx)
	if name != "" || status != "" || scopes != nil {
		_, err := tx.Exec(ctx, `
			UPDATE oauth_clients SET
				name = COALESCE(NULLIF($2, ''), name),
				status = COALESCE(NULLIF($3, ''), status),
				scopes = COALESCE($4, scopes),
				updated_at = now()
			WHERE id = $1
		`, id, name, status, scopes)
		if err != nil {
			return fmt.Errorf("client update: %w", err)
		}
	}
	if isPublic != nil {
		if _, err := tx.Exec(ctx, `
			UPDATE oauth_clients SET is_public = $2, updated_at = now() WHERE id = $1
		`, id, *isPublic); err != nil {
			return fmt.Errorf("client public flag update: %w", err)
		}
	}
	switch {
	case secretHash != nil:
		if _, err := tx.Exec(ctx, `
			UPDATE oauth_clients SET secret_hash = $2, updated_at = now() WHERE id = $1
		`, id, *secretHash); err != nil {
			return fmt.Errorf("client secret update: %w", err)
		}
	case isPublic != nil && *isPublic:
		// Public clients authenticate with PKCE only — no secret to keep.
		if _, err := tx.Exec(ctx, `
			UPDATE oauth_clients SET secret_hash = NULL, updated_at = now() WHERE id = $1
		`, id); err != nil {
			return fmt.Errorf("client secret clear: %w", err)
		}
	}
	if redirectURIs != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM oauth_client_redirect_uris WHERE client_id = $1`, id); err != nil {
			return fmt.Errorf("client redirect delete: %w", err)
		}
		for _, u := range redirectURIs {
			if _, err := tx.Exec(ctx, `
				INSERT INTO oauth_client_redirect_uris (client_id, redirect_uri) VALUES ($1, $2)
				ON CONFLICT DO NOTHING
			`, id, u); err != nil {
				return fmt.Errorf("client redirect insert: %w", err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("client update commit: %w", err)
	}
	return nil
}

func (r *Client) UpdateSecret(ctx context.Context, id string, secretHash string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE oauth_clients SET secret_hash = $2, updated_at = now() WHERE id = $1
	`, id, secretHash)
	if err != nil {
		return fmt.Errorf("client secret update: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Client) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM oauth_clients WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("client delete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Client) redirectURIs(ctx context.Context, clientID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT redirect_uri FROM oauth_client_redirect_uris WHERE client_id = $1
	`, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *Client) SetOrg(ctx context.Context, id string, orgID *uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE oauth_clients SET organization_id = $2, updated_at = now() WHERE id = $1
	`, id, orgID)
	if err != nil {
		return fmt.Errorf("client set org: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
