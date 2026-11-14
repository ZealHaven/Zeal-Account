package account

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// Store persists login Flows (short-lived, single-use) and Sessions
// (the logged-in token set) server-side. Implement it over Redis/DB for
// production; MemoryStore is provided for dev and single-instance use.
//
// The BFF model keeps tokens out of the browser: the browser only ever
// holds an opaque session id in an HttpOnly cookie, which maps to a
// Session here.
type Store interface {
	// SaveFlow records an in-flight login keyed by its state.
	SaveFlow(ctx context.Context, state string, flow *Flow, ttl time.Duration) error
	// ConsumeFlow returns the Flow for state and deletes it (single-use).
	// Returns ErrNoSession-equivalent (a not-found error) when absent.
	ConsumeFlow(ctx context.Context, state string) (*Flow, error)

	// SaveSession records a session keyed by its id.
	SaveSession(ctx context.Context, id string, sess *Session, ttl time.Duration) error
	// GetSession returns the session for id, or ErrNoSession.
	GetSession(ctx context.Context, id string) (*Session, error)
	// DeleteSession removes a session (logout).
	DeleteSession(ctx context.Context, id string) error
}

// ErrFlowNotFound is returned by Store.ConsumeFlow when no Flow exists for
// the state (missing, expired, or already consumed). The BFF treats it as
// "login session expired"; lower-level callers can branch on it to send the
// user back to /auth/login.
var ErrFlowNotFound = errors.New("account: flow not found")

// ---- in-memory implementation ----

// MemoryStore is a concurrency-safe, TTL-expiring Store kept in process
// memory. Suitable for dev and single-instance deployments. For
// multi-instance production, implement Store over Redis so sessions
// survive restarts and are shared across instances.
type MemoryStore struct {
	mu       sync.RWMutex
	flows    map[string]storedFlow
	sessions map[string]storedSession
}

type storedFlow struct {
	flow    *Flow
	expires time.Time
}

type storedSession struct {
	sess    *Session
	expires time.Time
}

// NewMemoryStore returns an empty in-memory Store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		flows:    make(map[string]storedFlow),
		sessions: make(map[string]storedSession),
	}
}

// SaveFlow implements Store.
func (m *MemoryStore) SaveFlow(_ context.Context, state string, flow *Flow, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.flows[state] = storedFlow{flow: flow, expires: time.Now().Add(ttl)}
	return nil
}

// ConsumeFlow implements Store: returns and deletes the Flow (single-use).
func (m *MemoryStore) ConsumeFlow(_ context.Context, state string) (*Flow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sf, ok := m.flows[state]
	if !ok || time.Now().After(sf.expires) {
		delete(m.flows, state)
		return nil, ErrFlowNotFound
	}
	delete(m.flows, state) // single-use
	return sf.flow, nil
}

// SaveSession implements Store.
func (m *MemoryStore) SaveSession(_ context.Context, id string, sess *Session, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[id] = storedSession{sess: sess, expires: time.Now().Add(ttl)}
	return nil
}

// GetSession implements Store.
func (m *MemoryStore) GetSession(_ context.Context, id string) (*Session, error) {
	m.mu.RLock()
	ss, ok := m.sessions[id]
	m.mu.RUnlock()
	if !ok || time.Now().After(ss.expires) {
		if ok {
			m.DeleteSession(context.Background(), id)
		}
		return nil, ErrNoSession
	}
	return ss.sess, nil
}

// DeleteSession implements Store.
func (m *MemoryStore) DeleteSession(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, id)
	return nil
}

// ---- storage marshaling (for app-provided persistent stores) ----

// storageSession is the wire shape for persisting a Session, including
// credentials. Session's own JSON tags hide tokens (so an accidental log
// or response never leaks them); persistent stores should marshal through
// this instead.
type storageSession struct {
	Persona      Persona   `json:"persona"`
	AccessToken  string    `json:"access_token"`
	IDToken      string    `json:"id_token,omitempty"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type,omitempty"`
	Expiry       time.Time `json:"expiry,omitempty"`
}

// MarshalForStore serializes the Session (including tokens) for a
// persistent Store. Use this in a Redis/DB Store implementation.
func (s *Session) MarshalForStore() ([]byte, error) {
	return json.Marshal(storageSession{
		Persona:      s.Persona,
		AccessToken:  s.AccessToken,
		IDToken:      s.IDToken,
		RefreshToken: s.RefreshToken,
		TokenType:    s.TokenType,
		Expiry:       s.Expiry,
	})
}

// UnmarshalFromStore deserializes a Session written by MarshalForStore.
func UnmarshalFromStore(data []byte) (*Session, error) {
	var ss storageSession
	if err := json.Unmarshal(data, &ss); err != nil {
		return nil, err
	}
	return &Session{
		Persona:      ss.Persona,
		AccessToken:  ss.AccessToken,
		IDToken:      ss.IDToken,
		RefreshToken: ss.RefreshToken,
		TokenType:    ss.TokenType,
		Expiry:       ss.Expiry,
	}, nil
}
