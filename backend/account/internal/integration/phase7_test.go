//go:build integration

// Phase 7: organization apps (OAuth clients). Locks down the app update
// contract — name, scopes and redirect URIs are editable while the app id
// (the OAuth client_id) is not, and flipping public/confidential mints or
// drops the client secret.
// Run with: go test -tags=integration -run TestPhase7 ./...
package integration_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/db"
)

// testPassword satisfies checkPassword for every phase-7 fixture account.
const testPassword = "Correct-Horse-Battery-Staple-9" // gitleaks:allow -- synthetic integration-test fixture, not a real credential

func objField(t *testing.T, m map[string]any, key string) map[string]any {
	t.Helper()
	v, ok := m[key].(map[string]any)
	if !ok {
		t.Fatalf("field %q: want object, got %v", key, m[key])
	}
	return v
}

func strField(t *testing.T, m map[string]any, key string) string {
	t.Helper()
	v, ok := m[key].(string)
	if !ok {
		t.Fatalf("field %q: want string, got %v", key, m[key])
	}
	return v
}

// optStr reads an optional string field, "" when absent or not a string.
func optStr(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func strSlice(t *testing.T, m map[string]any, key string) []string {
	t.Helper()
	if m[key] == nil {
		return nil
	}
	raw, ok := m[key].([]any)
	if !ok {
		t.Fatalf("field %q: want array, got %v", key, m[key])
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("field %q: want strings, got %v", key, raw)
		}
		out = append(out, s)
	}
	return out
}

func randomSuffix(t *testing.T) string {
	t.Helper()
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func TestPhase7AppManagement(t *testing.T) {
	srv, cleanup := startOIDCServer(t)
	defer cleanup()

	ctx := context.Background()
	pool, err := db.NewPostgres(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("postgres: %v", err)
	}
	// Registered before the row cleanup so it runs last (cleanups are LIFO).
	t.Cleanup(pool.Close)

	c := newClient(t, srv.URL)

	// --- fixture: account + organization --------------------------------
	resp, body := c.do("POST", "/api/auth/register", map[string]any{
		"username": "phase7-" + randomSuffix(t),
		"password": testPassword,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("register: %d %v", resp.StatusCode, body)
	}
	accountID := strField(t, objField(t, body, "account"), "id")

	resp, body = c.do("POST", "/api/organizations", map[string]any{"name": "Phase 7 Org"})
	if resp.StatusCode != 201 {
		t.Fatalf("create org: %d %v", resp.StatusCode, body)
	}
	orgID := strField(t, objField(t, body, "organization"), "id")
	appsPath := "/api/organizations/" + orgID + "/apps"

	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `DELETE FROM oauth_clients WHERE organization_id = $1`, orgID); err != nil {
			t.Logf("cleanup clients: %v", err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID); err != nil {
			t.Logf("cleanup org: %v", err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM accounts WHERE id = $1`, accountID); err != nil {
			t.Logf("cleanup account: %v", err)
		}
	})

	// --- create a confidential app (one-time secret) ---------------------
	resp, body = c.do("POST", appsPath, map[string]any{
		"name":          "Confidential App",
		"is_public":     false,
		"scopes":        []string{"openid", "profile"},
		"redirect_uris": []string{"https://app.example.com/callback"},
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create app: %d %v", resp.StatusCode, body)
	}
	app := objField(t, body, "app")
	appID := strField(t, app, "id")
	firstSecret := optStr(body, "client_secret")
	if firstSecret == "" {
		t.Fatal("confidential app should be issued a client secret")
	}
	appURL := appsPath + "/" + appID

	// --- name, scopes and redirect URIs are editable ---------------------
	resp, body = c.do("PATCH", appURL, map[string]any{
		"name":          "Renamed App",
		"scopes":        []string{"openid", "profile", "email"},
		"redirect_uris": []string{"https://app.example.com/callback", "http://localhost:5173/callback"},
	})
	if resp.StatusCode != 200 {
		t.Fatalf("update app: %d %v", resp.StatusCode, body)
	}
	app = objField(t, body, "app")
	if got := strField(t, app, "name"); got != "Renamed App" {
		t.Errorf("name: got %q, want %q", got, "Renamed App")
	}
	if got := strSlice(t, app, "scopes"); len(got) != 3 || got[2] != "email" {
		t.Errorf("scopes: got %v, want [openid profile email]", got)
	}
	if got := strSlice(t, app, "redirect_uris"); len(got) != 2 {
		t.Errorf("redirect_uris: got %v, want 2 entries", got)
	}
	if got := strField(t, app, "id"); got != appID {
		t.Errorf("app id changed: got %q, want %q", got, appID)
	}
	if _, ok := body["client_secret"]; ok {
		t.Error("no secret should be minted when the client type is unchanged")
	}

	// --- validation rejects empty/unsupported input with 400 -------------
	for _, tc := range []struct {
		name    string
		payload map[string]any
	}{
		{"no redirect uris", map[string]any{"redirect_uris": []string{}}},
		{"no scopes", map[string]any{"scopes": []string{}}},
		{"unsupported scope", map[string]any{"scopes": []string{"openid", "telepathy"}}},
		{"bad status", map[string]any{"status": "zombie"}},
	} {
		resp, body := c.do("PATCH", appURL, tc.payload)
		if resp.StatusCode != 400 {
			t.Errorf("%s: got %d, want 400 (%v)", tc.name, resp.StatusCode, body)
		}
	}

	// --- the app id is not part of the update contract -------------------
	resp, body = c.do("PATCH", appURL, map[string]any{"id": "some-other-id"})
	if resp.StatusCode != 400 {
		t.Errorf("renaming the app id: got %d, want 400 (%v)", resp.StatusCode, body)
	}

	// --- confidential -> public drops the stored secret -------------------
	resp, body = c.do("PATCH", appURL, map[string]any{"is_public": true})
	if resp.StatusCode != 200 {
		t.Fatalf("make public: %d %v", resp.StatusCode, body)
	}
	app = objField(t, body, "app")
	if app["is_public"] != true {
		t.Errorf("is_public: got %v, want true", app["is_public"])
	}
	if _, ok := body["client_secret"]; ok {
		t.Error("a public client must not be issued a secret")
	}
	var storedHash *string
	if err := pool.QueryRow(ctx, `SELECT secret_hash FROM oauth_clients WHERE id = $1`, appID).Scan(&storedHash); err != nil {
		t.Fatalf("read secret_hash: %v", err)
	}
	if storedHash != nil {
		t.Errorf("secret_hash should be cleared for a public client, got %q", *storedHash)
	}

	// --- public -> confidential mints a fresh, hashed secret --------------
	resp, body = c.do("PATCH", appURL, map[string]any{"is_public": false})
	if resp.StatusCode != 200 {
		t.Fatalf("make confidential: %d %v", resp.StatusCode, body)
	}
	app = objField(t, body, "app")
	if app["is_public"] != false {
		t.Errorf("is_public: got %v, want false", app["is_public"])
	}
	secondSecret := optStr(body, "client_secret")
	if secondSecret == "" {
		t.Fatal("a public client becoming confidential must be issued a secret")
	}
	if secondSecret == firstSecret {
		t.Error("the new secret must differ from the discarded one")
	}
	if err := pool.QueryRow(ctx, `SELECT secret_hash FROM oauth_clients WHERE id = $1`, appID).Scan(&storedHash); err != nil {
		t.Fatalf("read secret_hash: %v", err)
	}
	if storedHash == nil {
		t.Fatal("secret_hash should be stored for a confidential client")
	}
	if !strings.HasPrefix(*storedHash, "$2") {
		t.Errorf("secret_hash should be a bcrypt hash, got %q", *storedHash)
	}
	if *storedHash == secondSecret {
		t.Error("client secret must never be stored in plaintext")
	}

	// --- status toggles without touching the secret -----------------------
	resp, body = c.do("PATCH", appURL, map[string]any{"status": "disabled"})
	if resp.StatusCode != 200 {
		t.Fatalf("disable: %d %v", resp.StatusCode, body)
	}
	if got := strField(t, objField(t, body, "app"), "status"); got != "disabled" {
		t.Errorf("status: got %q, want disabled", got)
	}
	resp, body = c.do("PATCH", appURL, map[string]any{"status": "active"})
	if resp.StatusCode != 200 {
		t.Fatalf("enable: %d %v", resp.StatusCode, body)
	}
	if got := strField(t, objField(t, body, "app"), "status"); got != "active" {
		t.Errorf("status: got %q, want active", got)
	}

	// --- the edit round-trip persisted -----------------------------------
	resp, body = c.do("GET", appURL, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("get app: %d %v", resp.StatusCode, body)
	}
	app = objField(t, body, "app")
	if got := strField(t, app, "name"); got != "Renamed App" {
		t.Errorf("persisted name: got %q, want %q", got, "Renamed App")
	}
	if got := strSlice(t, app, "redirect_uris"); len(got) != 2 {
		t.Errorf("persisted redirect_uris: got %v, want 2 entries", got)
	}
}
