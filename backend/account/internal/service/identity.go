package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/model"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/repository"
)

// ErrInvalidIdentity is returned when an identity value is empty or too long.
var ErrInvalidIdentity = errors.New("identity must be 1-254 characters")

// CreateIdentity registers a pending, account-owned identity. Pending claims
// may collide freely; a VERIFIED identity stays exclusive to its account.
func (s *Account) CreateIdentity(ctx context.Context, accountID uuid.UUID, value string) (model.AccountIdentity, error) {
	v := repository.NormalizeIdentity(value)
	if v == "" || len(v) > maxIdentityLen {
		return model.AccountIdentity{}, ErrInvalidIdentity
	}
	exclusive, err := s.identityExclusiveToOther(ctx, v, accountID)
	if err != nil {
		return model.AccountIdentity{}, err
	}
	if exclusive {
		return model.AccountIdentity{}, ErrIdentityVerified
	}
	return s.claims.ClaimManual(ctx, v, accountID)
}

// DeleteIdentity removes an identity the account owns. Personas pointing at
// it are unlinked in the same transaction.
func (s *Account) DeleteIdentity(ctx context.Context, accountID, identityID uuid.UUID) error {
	return s.claims.DeleteForAccount(ctx, identityID, accountID)
}

// RequestIdentityOTPByID starts verification for one account-owned identity.
func (s *Account) RequestIdentityOTPByID(ctx context.Context, accountID, identityID uuid.UUID) (code, destination string, err error) {
	identity, err := s.claims.GetForAccount(ctx, identityID, accountID)
	if err != nil {
		return "", "", err
	}
	if identity.Source == "google" {
		return "", "", ErrProviderIdentity
	}
	if identity.Status == "verified" {
		return "", "", ErrAlreadyVerified
	}
	plain, hash, err := repository.HashOTP()
	if err != nil {
		return "", "", err
	}
	if err := s.claims.SetOTP(ctx, identity.Value, accountID, hash); err != nil {
		return "", "", err
	}
	return plain, identity.Value, nil
}

// ConfirmIdentityOTPByID verifies the pending identity, atomically evicting
// losing claims (and notifying their accounts).
func (s *Account) ConfirmIdentityOTPByID(ctx context.Context, accountID, identityID uuid.UUID, code string) (*repository.Eviction, error) {
	identity, err := s.claims.GetForAccount(ctx, identityID, accountID)
	if err != nil {
		return nil, err
	}
	return s.claims.Verify(ctx, identity.Value, accountID, strings.TrimSpace(code))
}
