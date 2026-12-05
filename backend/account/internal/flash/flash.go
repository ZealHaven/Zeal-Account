// Package flash stores short-lived, one-time values keyed by account. It
// carries secrets that must be shown exactly once (e.g. the recovery codes
// issued when an upstream sign-up creates an account) across a redirect.
package flash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Store is a Redis-backed one-time slot per account.
type Store struct {
	rdb *redis.Client
	ttl time.Duration
}

// New builds a Store. ttl bounds how long a value may wait to be collected.
func New(rdb *redis.Client, ttl time.Duration) *Store {
	return &Store{rdb: rdb, ttl: ttl}
}

// Put stores v for the account until Take or expiry.
func (s *Store) Put(ctx context.Context, accountID uuid.UUID, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("flash marshal: %w", err)
	}
	if err := s.rdb.Set(ctx, key(accountID), raw, s.ttl).Err(); err != nil {
		return fmt.Errorf("flash put: %w", err)
	}
	return nil
}

// Take atomically reads and deletes the value. ok is false when nothing is
// pending (never stored, already taken, or expired).
func (s *Store) Take(ctx context.Context, accountID uuid.UUID, dst any) (ok bool, err error) {
	raw, err := s.rdb.GetDel(ctx, key(accountID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("flash take: %w", err)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return false, fmt.Errorf("flash decode: %w", err)
	}
	return true, nil
}

func key(accountID uuid.UUID) string {
	return "flash:recovery:" + accountID.String()
}
