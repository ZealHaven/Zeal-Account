package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/repository"
)

// ErrConfirmationMismatch is returned when the typed confirmation is not
// exactly the account's current username.
var ErrConfirmationMismatch = errors.New("confirmation does not match account username")

// defaultDeleteGrace is used when config leaves the grace period unset.
const defaultDeleteGrace = 30 * 24 * time.Hour

// Deletion implements soft-delete-now, purge-later account deletion.
type Deletion struct {
	accounts *repository.Account
	grace    time.Duration
}

// NewDeletion builds the service. Non-positive grace falls back to 30 days.
func NewDeletion(accounts *repository.Account, grace time.Duration) *Deletion {
	if grace <= 0 {
		grace = defaultDeleteGrace
	}
	return &Deletion{accounts: accounts, grace: grace}
}

// Request verifies the confirmation and soft-deletes the account,
// returning the scheduled (UTC) purge time.
func (s *Deletion) Request(ctx context.Context, id uuid.UUID, confirmation string) (time.Time, error) {
	acct, err := s.accounts.Get(ctx, id)
	if err != nil {
		return time.Time{}, err
	}
	if confirmation != acct.Username {
		return time.Time{}, ErrConfirmationMismatch
	}
	purgeAt := time.Now().UTC().Add(s.grace)
	if err := s.accounts.SoftDelete(ctx, id, purgeAt); err != nil {
		return time.Time{}, err
	}
	return purgeAt, nil
}

// PurgeDue hard-purges up to limit accounts whose grace period elapsed and
// returns how many were removed. A concurrent purge (ErrNotFound) is skipped,
// not treated as a failure — the next tick will pick up anything left over.
func (s *Deletion) PurgeDue(ctx context.Context, limit int) (int, error) {
	ids, err := s.accounts.ListPurgeable(ctx, limit)
	if err != nil {
		return 0, err
	}
	purged := 0
	for _, id := range ids {
		if err := s.accounts.Purge(ctx, id); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				continue
			}
			return purged, err
		}
		purged++
	}
	return purged, nil
}
