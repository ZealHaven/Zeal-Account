package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisStore implements Store over Redis: sessions and flows are shared
// across app instances and survive restarts. This is the production
// Store; MemoryStore is for dev and single-instance use.
//
// Keys are namespaced under a prefix (default "zeal:auth:"). Flow values
// are consumed atomically with GETDEL, so a callback race can't redeem the
// same authorization code twice.
type RedisStore struct {
	rdb    *redis.Client
	prefix string
}

// NewRedisStore wraps a go-redis client. The optional prefix namespaces
// keys when several apps share one Redis (default "zeal:auth:").
func NewRedisStore(rdb *redis.Client, prefix ...string) *RedisStore {
	p := "zeal:auth:"
	if len(prefix) > 0 && prefix[0] != "" {
		p = prefix[0]
	}
	return &RedisStore{rdb: rdb, prefix: p}
}

func (s *RedisStore) flowKey(state string) string { return s.prefix + "flow:" + state }
func (s *RedisStore) sessionKey(id string) string { return s.prefix + "session:" + id }

// SaveFlow implements Store.
func (s *RedisStore) SaveFlow(ctx context.Context, state string, flow *Flow, ttl time.Duration) error {
	b, err := json.Marshal(flow)
	if err != nil {
		return fmt.Errorf("redis store: marshal flow: %w", err)
	}
	if err := s.rdb.Set(ctx, s.flowKey(state), b, ttl).Err(); err != nil {
		return fmt.Errorf("redis store: save flow: %w", err)
	}
	return nil
}

// ConsumeFlow implements Store: returns and deletes the Flow atomically
// (GETDEL), so it is genuinely single-use under concurrency.
func (s *RedisStore) ConsumeFlow(ctx context.Context, state string) (*Flow, error) {
	b, err := s.rdb.GetDel(ctx, s.flowKey(state)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrFlowNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("redis store: consume flow: %w", err)
	}
	var flow Flow
	if err := json.Unmarshal(b, &flow); err != nil {
		return nil, fmt.Errorf("redis store: unmarshal flow: %w", err)
	}
	return &flow, nil
}

// SaveSession implements Store.
func (s *RedisStore) SaveSession(ctx context.Context, id string, sess *Session, ttl time.Duration) error {
	b, err := sess.MarshalForStore()
	if err != nil {
		return fmt.Errorf("redis store: marshal session: %w", err)
	}
	if err := s.rdb.Set(ctx, s.sessionKey(id), b, ttl).Err(); err != nil {
		return fmt.Errorf("redis store: save session: %w", err)
	}
	return nil
}

// GetSession implements Store. Returns ErrNoSession when absent/expired.
func (s *RedisStore) GetSession(ctx context.Context, id string) (*Session, error) {
	b, err := s.rdb.Get(ctx, s.sessionKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrNoSession
	}
	if err != nil {
		return nil, fmt.Errorf("redis store: get session: %w", err)
	}
	sess, err := UnmarshalFromStore(b)
	if err != nil {
		return nil, fmt.Errorf("redis store: unmarshal session: %w", err)
	}
	return sess, nil
}

// DeleteSession implements Store.
func (s *RedisStore) DeleteSession(ctx context.Context, id string) error {
	if err := s.rdb.Del(ctx, s.sessionKey(id)).Err(); err != nil {
		return fmt.Errorf("redis store: delete session: %w", err)
	}
	return nil
}
