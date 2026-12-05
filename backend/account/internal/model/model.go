// Package model holds account-domain data types shared across layers.
package model

import (
	"time"

	"github.com/google/uuid"
)

// Account is the login credential: username + password, nothing else.
type Account struct {
	ID           uuid.UUID `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	// HasPassword is surfaced so the portal can show which methods are set.
	HasPassword bool       `json:"has_password"`
	DeletedAt   *time.Time `json:"-"`
	// PurgeAt is exposed so the portal can show the scheduled purge date.
	PurgeAt   *time.Time `json:"purge_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// AuthMethod is a way an account proves who it is. Password is implicit (its
// hash lives on Account); Google rows carry the provider's stable subject.
type AuthMethod struct {
	ID              uuid.UUID  `json:"id"`
	AccountID       uuid.UUID  `json:"-"`
	Provider        string     `json:"provider"`
	ProviderSubject *string    `json:"provider_subject,omitempty"`
	Email           *string    `json:"email,omitempty"`
	EmailVerified   bool       `json:"email_verified"`
	LastUsedAt      *time.Time `json:"last_used_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

// AccountIdentity is PII owned by the ACCOUNT first. Personas point at one of
// these rows; verification and exclusivity are account-level concerns.
type AccountIdentity struct {
	ID           uuid.UUID  `json:"id"`
	AccountID    uuid.UUID  `json:"-"`
	Value        string     `json:"value"`
	Source       string     `json:"source"`                // manual | google
	Status       string     `json:"status"`                // pending | verified
	VerifiedBy   *string    `json:"verified_by,omitempty"` // otp | provider
	VerifiedAt   *time.Time `json:"verified_at,omitempty"`
	AuthMethodID *uuid.UUID `json:"auth_method_id,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

// Persona is the identity an account presents to Zeal products.
// Its ID is the OIDC `sub` issued to products. IdentityID points at one of the
// account's identities; Identity is its derived text snapshot.
type Persona struct {
	ID               uuid.UUID  `json:"id"`
	AccountID        uuid.UUID  `json:"-"`
	Name             string     `json:"name"`
	IdentityID       *uuid.UUID `json:"identity_id"`
	Identity         *string    `json:"identity"`
	IdentityVerified bool       `json:"identity_verified"`
	Description      *string    `json:"description"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// RecoveryCode is a single-use forgot-password code, stored hashed.
type RecoveryCode struct {
	ID        uuid.UUID  `json:"id"`
	AccountID uuid.UUID  `json:"-"`
	CodeHash  string     `json:"-"`
	UsedAt    *time.Time `json:"-"`
	CreatedAt time.Time  `json:"created_at"`
}

// Organization groups accounts and owns app/OIDC configuration.
type Organization struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	CreatedBy *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// OrgMember is an account's membership in an organization.
type OrgMember struct {
	OrgID     uuid.UUID `json:"org_id"`
	AccountID uuid.UUID `json:"account_id"`
	Username  string    `json:"username,omitempty"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// OrgApp is an OAuth/OIDC client scoped to an organization.
type OrgApp struct {
	ID           string     `json:"id"`
	OrgID        *uuid.UUID `json:"organization_id,omitempty"`
	Name         string     `json:"name"`
	Status       string     `json:"status"`
	Scopes       []string   `json:"scopes"`
	IsPublic     bool       `json:"is_public"`
	RedirectURIs []string   `json:"redirect_uris"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}
