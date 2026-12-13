//go:build integration

// End-to-end test for soft-delete-now, purge-later account deletion.
// Run with: go test -tags=integration -run TestAccountDeletion ./...
// Requires: docker compose up, migrations + seeds applied
// (just up && just migrate-up && just seed).
package integration_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/db"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/repository"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/server"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/service"
)

func TestAccountDeletion(t *testing.T) {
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
	defer pool.Close()
	// Isolate this run from dev data and other integration tests.
	if _, err := pool.Exec(ctx, `
		TRUNCATE notifications, account_identities, persona_defaults,
		         fosite_requests, oauth_access_tokens, oauth_client_assertions,
		         recovery_codes, personas, accounts, signing_keys CASCADE
	`); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	rdb, err := db.NewRedis(ctx, redisURL)
	if err != nil {
		t.Fatalf("redis: %v", err)
	}
	defer rdb.Close()
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	// Share one deletion service with the router so PurgeDue below acts on
	// the very same grace configuration the endpoint used.
	accounts := repository.NewAccount(pool)
	deletionSvc := service.NewDeletion(accounts, 30*24*time.Hour)
	handler, err := server.New(server.Deps{
		FrontendURL:  "", // API only
		Pool:         pool,
		RDB:          rdb,
		Secure:       false,
		Issuer:       "http://localhost:8082",
		KeyEncHex:    testKeyEncHex,
		GlobalSecret: testGlobalSecret,
		Deletion:     deletionSvc,
		Log:          slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("server: %v", err)
	}
	srv := httptest.NewServer(handler)
	defer srv.Close()

	username := fmt.Sprintf("del%d", time.Now().UnixNano()%1_000_000_000)
	password := "correct horse battery"
	c := newClient(t, srv.URL)

	// --- register + first persona --------------------------------------------
	resp, body := c.do("POST", "/api/auth/register", map[string]string{
		"username": username,
		"password": password,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("register: %d %v", resp.StatusCode, body)
	}
	accountMap, ok := body["account"].(map[string]any)
	if !ok {
		t.Fatalf("register: no account in %v", body)
	}
	accountID, _ := accountMap["id"].(string)
	if accountID == "" {
		t.Fatalf("register: no account id in %v", body)
	}

	resp, body = c.do("POST", "/api/personas", map[string]any{"name": "Main"})
	if resp.StatusCode != 201 {
		t.Fatalf("persona create: %d %v", resp.StatusCode, body)
	}
	personaID, _ := body["id"].(string)
	if personaID == "" {
		t.Fatalf("persona create: no id in %v", body)
	}

	// --- wrong confirmation: nothing is deleted ------------------------------
	resp, body = c.do("DELETE", "/api/me", map[string]string{"confirmation": "not-" + username})
	if resp.StatusCode != 400 {
		t.Fatalf("wrong confirmation: want 400, got %d %v", resp.StatusCode, body)
	}
	resp, _ = c.do("GET", "/api/me", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("me after wrong confirmation: want 200, got %d", resp.StatusCode)
	}

	// --- correct confirmation: soft-delete + logout everywhere ---------------
	before := time.Now().UTC()
	resp, body = c.do("DELETE", "/api/me", map[string]string{"confirmation": username})
	if resp.StatusCode != 200 {
		t.Fatalf("delete account: %d %v", resp.StatusCode, body)
	}
	purgeAtRaw, _ := body["purge_at"].(string)
	purgeAt, err := time.Parse(time.RFC3339, purgeAtRaw)
	if err != nil {
		t.Fatalf("purge_at %q: %v", purgeAtRaw, err)
	}
	if purgeAt.Before(before.Add(29*24*time.Hour)) || purgeAt.After(time.Now().UTC().Add(31*24*time.Hour)) {
		t.Fatalf("purge_at = %v, want ~30 days out from %v", purgeAt, before)
	}

	resp, _ = c.do("GET", "/api/me", nil)
	if resp.StatusCode != 401 {
		t.Fatalf("me after delete: want 401, got %d", resp.StatusCode)
	}
	fresh := newClient(t, srv.URL) // no inherited session cookie
	resp, _ = fresh.do("POST", "/api/auth/login", map[string]string{
		"username": username,
		"password": password,
	})
	if resp.StatusCode != 401 {
		t.Fatalf("login after delete: want 401, got %d", resp.StatusCode)
	}

	var active int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM accounts WHERE id = $1 AND deleted_at IS NULL
	`, accountID).Scan(&active); err != nil {
		t.Fatalf("count active: %v", err)
	}
	if active != 0 {
		t.Fatalf("account still active after soft delete: count=%d", active)
	}

	// --- force the grace period to elapse, then purge ------------------------
	var personasBefore int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM personas WHERE account_id = $1
	`, accountID).Scan(&personasBefore); err != nil {
		t.Fatalf("count personas: %v", err)
	}
	if personasBefore != 1 {
		t.Fatalf("personas before purge: want 1, got %d", personasBefore)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE accounts SET purge_at = now() - interval '1 second' WHERE id = $1
	`, accountID); err != nil {
		t.Fatalf("force purge_at: %v", err)
	}

	n, err := deletionSvc.PurgeDue(ctx, 100)
	if err != nil {
		t.Fatalf("PurgeDue: %v", err)
	}
	if n < 1 {
		t.Fatalf("PurgeDue: want at least 1 purge, got %d", n)
	}

	var accountsLeft, personasLeft int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM accounts WHERE id = $1`, accountID).Scan(&accountsLeft); err != nil {
		t.Fatalf("count account after purge: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM personas WHERE account_id = $1`, accountID).Scan(&personasLeft); err != nil {
		t.Fatalf("count personas after purge: %v", err)
	}
	if accountsLeft != 0 || personasLeft != 0 {
		t.Fatalf("after purge: accounts=%d personas=%d, want 0/0", accountsLeft, personasLeft)
	}
}
