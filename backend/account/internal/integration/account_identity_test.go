//go:build integration

// Account-level identity management: identities belong to the account, and
// personas only point at them. Runs against real Postgres + Redis.
package integration_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/db"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/repository"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/server"
)

// startAccountServer boots an API-only server on a clean database.
func startAccountServer(t *testing.T) *httptest.Server {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	redisURL := os.Getenv("REDIS_URL")
	if dbURL == "" || redisURL == "" {
		t.Skip("DATABASE_URL/REDIS_URL not set")
	}
	ctx := context.Background()
	pool, err := db.NewPostgres(ctx, dbURL)
	if err != nil {
		t.Fatalf("postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `TRUNCATE account_auth_methods, account_identities,
		notifications, recovery_codes, persona_defaults, personas, accounts, signing_keys CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	rdb, err := db.NewRedis(ctx, redisURL)
	if err != nil {
		t.Fatalf("redis: %v", err)
	}
	t.Cleanup(func() { _ = rdb.Close() })
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flush redis: %v", err)
	}

	h, err := server.New(server.Deps{
		FrontendURL:  "",
		Pool:         pool,
		RDB:          rdb,
		Secure:       false,
		Issuer:       "http://localhost:8082",
		KeyEncHex:    testKeyEncHex,
		GlobalSecret: testGlobalSecret,
		Log:          slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestAccountIdentityManagement(t *testing.T) {
	srv := startAccountServer(t)
	ts := time.Now().UnixNano() % 1_000_000_000
	rawValue := fmt.Sprintf("  Account-%d@Example.COM  ", ts)
	value := strings.ToLower(strings.TrimSpace(rawValue))

	alice := newClient(t, srv.URL)
	if resp, body := alice.do("POST", "/api/auth/register", map[string]string{
		"username": fmt.Sprintf("alice%d", ts), "password": "password one two",
	}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("register alice: %d %v", resp.StatusCode, body)
	}

	// --- add a pending account identity (no persona yet) --------------------
	resp, identity := alice.do("POST", "/api/me/identities", map[string]string{"value": rawValue})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add identity: %d %v", resp.StatusCode, identity)
	}
	if identity["value"] != value || identity["status"] != "pending" {
		t.Fatalf("new identity: %v (want normalized %q)", identity, value)
	}
	identityID, _ := identity["id"].(string)

	// Re-adding the same value returns the same row instead of duplicating.
	resp, again := alice.do("POST", "/api/me/identities", map[string]string{"value": value})
	if resp.StatusCode != http.StatusCreated || again["id"] != identityID {
		t.Fatalf("re-add identity: %d %v", resp.StatusCode, again)
	}

	resp, list := alice.do("GET", "/api/me/identities", nil)
	if resp.StatusCode != http.StatusOK || len(list["identities"].([]any)) != 1 {
		t.Fatalf("list identities: %d %v", resp.StatusCode, list)
	}

	// An empty value is rejected.
	resp, body := alice.do("POST", "/api/me/identities", map[string]string{"value": "  "})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty identity: want 400, got %d %v", resp.StatusCode, body)
	}

	// --- persona points at the account identity -----------------------------
	resp, persona := alice.do("POST", "/api/personas", map[string]any{
		"name": "Main", "identity_id": identityID,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create persona: %d %v", resp.StatusCode, persona)
	}
	personaID, _ := persona["id"].(string)
	if persona["identity_id"] != identityID || persona["identity_verified"] != false {
		t.Fatalf("persona pointer before verification: %v", persona)
	}

	// --- verify the identity itself, then the persona reflects it -----------
	resp, body = alice.do("POST", "/api/me/identities/"+identityID+"/verify", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("verify request: %d %v", resp.StatusCode, body)
	}

	pool, err := db.NewPostgres(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("postgres: %v", err)
	}
	defer pool.Close()
	claims := repository.NewIdentityClaim(pool)
	plain, hash, err := repository.HashOTP()
	if err != nil {
		t.Fatalf("hash otp: %v", err)
	}
	if err := claims.SetOTP(context.Background(), value, accountIDOf(t, alice), hash); err != nil {
		t.Fatalf("set otp: %v", err)
	}

	resp, body = alice.do("POST", "/api/me/identities/"+identityID+"/confirm", map[string]string{"code": "000000"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("wrong code: want 400, got %d %v", resp.StatusCode, body)
	}
	resp, body = alice.do("POST", "/api/me/identities/"+identityID+"/confirm", map[string]string{"code": plain})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirm: %d %v", resp.StatusCode, body)
	}

	resp, persona = alice.do("GET", "/api/personas", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("personas: %d", resp.StatusCode)
	}
	p := persona["personas"].([]any)[0].(map[string]any)
	if p["identity_verified"] != true || p["identity"] != value {
		t.Fatalf("persona after verification: %v", p)
	}

	// Verifying again is refused.
	resp, body = alice.do("POST", "/api/me/identities/"+identityID+"/verify", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("re-verify: want 400, got %d %v", resp.StatusCode, body)
	}

	// --- another account cannot touch (or claim) the identity ---------------
	bob := newClient(t, srv.URL)
	if resp, body := bob.do("POST", "/api/auth/register", map[string]string{
		"username": fmt.Sprintf("bob%d", ts), "password": "password one two",
	}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("register bob: %d %v", resp.StatusCode, body)
	}
	resp, body = bob.do("POST", "/api/me/identities", map[string]string{"value": strings.ToUpper(value)})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("claim verified identity case-variant: want 400, got %d %v", resp.StatusCode, body)
	}
	resp, _ = bob.do("DELETE", "/api/me/identities/"+identityID, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete foreign identity: want 404, got %d", resp.StatusCode)
	}

	// --- deleting the identity unlinks the persona --------------------------
	resp, _ = alice.do("DELETE", "/api/me/identities/"+identityID, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete identity: %d", resp.StatusCode)
	}
	resp, body = alice.do("GET", "/api/personas", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("personas after delete: %d", resp.StatusCode)
	}
	p = body["personas"].([]any)[0].(map[string]any)
	if p["id"] != personaID || p["identity"] != nil || p["identity_id"] != nil || p["identity_verified"] != false {
		t.Fatalf("persona after identity delete: %v", p)
	}
}
