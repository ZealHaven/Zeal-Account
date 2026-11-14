package account

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// newRedisStore starts a miniredis and returns a RedisStore over it plus
// the server handle (for TTL manipulation).
func newRedisStore(t *testing.T) (*RedisStore, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewRedisStore(rdb), mr
}

func TestRedisStoreFlowSingleUse(t *testing.T) {
	s, _ := newRedisStore(t)
	ctx := context.Background()
	flow := &Flow{State: "st", Nonce: "n", Verifier: "v", Next: "/dash"}

	if err := s.SaveFlow(ctx, "st", flow, time.Minute); err != nil {
		t.Fatalf("SaveFlow: %v", err)
	}
	got, err := s.ConsumeFlow(ctx, "st")
	if err != nil {
		t.Fatalf("ConsumeFlow: %v", err)
	}
	if got.State != "st" || got.Next != "/dash" || got.Verifier != "v" {
		t.Errorf("flow = %+v", got)
	}
	// Single-use: a second consume fails.
	if _, err := s.ConsumeFlow(ctx, "st"); !errors.Is(err, ErrFlowNotFound) {
		t.Errorf("second consume err = %v, want ErrFlowNotFound", err)
	}
}

func TestRedisStoreFlowTTL(t *testing.T) {
	s, mr := newRedisStore(t)
	ctx := context.Background()
	if err := s.SaveFlow(ctx, "st", &Flow{State: "st"}, time.Minute); err != nil {
		t.Fatalf("SaveFlow: %v", err)
	}
	mr.FastForward(2 * time.Minute)
	if _, err := s.ConsumeFlow(ctx, "st"); !errors.Is(err, ErrFlowNotFound) {
		t.Errorf("expired flow err = %v, want ErrFlowNotFound", err)
	}
}

func TestRedisStoreSessionRoundTrip(t *testing.T) {
	s, _ := newRedisStore(t)
	ctx := context.Background()
	identity := "ada@example.com"
	in := &Session{
		Persona: Persona{
			Sub:              "p-1",
			AccountID:        "a-1",
			Name:             "Ada",
			Identity:         &identity,
			IdentityVerified: true,
		},
		AccessToken:  "at",
		IDToken:      "idt",
		RefreshToken: "rt",
		TokenType:    "Bearer",
		Expiry:       time.Now().Add(time.Hour).UTC().Truncate(time.Second),
	}
	if err := s.SaveSession(ctx, "sid", in, time.Hour); err != nil {
		t.Fatalf("SaveSession: %v", err)
	}
	out, err := s.GetSession(ctx, "sid")
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if out.Persona.Sub != "p-1" || out.Persona.Name != "Ada" {
		t.Errorf("persona = %+v", out.Persona)
	}
	if out.Persona.Identity == nil || *out.Persona.Identity != identity {
		t.Errorf("identity = %v", out.Persona.Identity)
	}
	if !out.Persona.IdentityVerified {
		t.Error("IdentityVerified lost")
	}
	// Tokens must survive the round-trip (MarshalForStore keeps them).
	if out.AccessToken != "at" || out.RefreshToken != "rt" || out.IDToken != "idt" {
		t.Errorf("tokens = %+v", out)
	}
	if !out.Expiry.Equal(in.Expiry) {
		t.Errorf("expiry = %v, want %v", out.Expiry, in.Expiry)
	}
}

func TestRedisStoreSessionMissing(t *testing.T) {
	s, _ := newRedisStore(t)
	if _, err := s.GetSession(context.Background(), "nope"); !errors.Is(err, ErrNoSession) {
		t.Errorf("err = %v, want ErrNoSession", err)
	}
}

func TestRedisStoreSessionDelete(t *testing.T) {
	s, _ := newRedisStore(t)
	ctx := context.Background()
	if err := s.SaveSession(ctx, "sid", &Session{Persona: Persona{Sub: "p"}}, time.Hour); err != nil {
		t.Fatalf("SaveSession: %v", err)
	}
	if err := s.DeleteSession(ctx, "sid"); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := s.GetSession(ctx, "sid"); !errors.Is(err, ErrNoSession) {
		t.Errorf("err = %v, want ErrNoSession", err)
	}
}
