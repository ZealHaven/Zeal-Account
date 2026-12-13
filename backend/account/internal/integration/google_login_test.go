//go:build integration

// Google sign-in against real Postgres + Redis, with a fake upstream provider.
// Run with: go test -tags=integration ./...
package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"log/slog"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/db"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/google"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/server"
)

// fakeGoogle drives the full HTTP flow without contacting Google.
type fakeGoogle struct {
	profile google.Profile
}

func (f *fakeGoogle) Enabled() bool { return true }

func (f *fakeGoogle) AuthURL(_ context.Context, state, _, _ string) (string, error) {
	return "/api/auth/google/callback?code=fake-code&state=" + url.QueryEscape(state), nil
}

func (f *fakeGoogle) Verify(_ context.Context, _, _, _ string) (google.Profile, error) {
	return f.profile, nil
}

func newGoogleClient(t *testing.T, base string) *client {
	c := newClient(t, base)
	// Keep redirects so the test can assert where each step lands.
	c.hc.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return c
}

func (c *client) location(path string) string {
	c.t.Helper()
	resp, _ := c.do(http.MethodGet, path, nil)
	if resp.StatusCode != http.StatusFound {
		c.t.Fatalf("GET %s: want 302, got %d", path, resp.StatusCode)
	}
	return resp.Header.Get("Location")
}

// googleSignIn follows start → fake callback and returns the final redirect.
func (c *client) googleSignIn(path string) string {
	c.t.Helper()
	callback := c.location(path)
	resp, body := c.do(http.MethodGet, callback, nil)
	if resp.StatusCode != http.StatusFound {
		c.t.Fatalf("callback %s: want 302, got %d %v", callback, resp.StatusCode, body)
	}
	return resp.Header.Get("Location")
}

func TestGoogleLoginPhase8(t *testing.T) {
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
	if _, err := pool.Exec(ctx, `TRUNCATE account_auth_methods, account_identities,
		notifications, recovery_codes, personas, accounts, signing_keys CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	rdb, err := db.NewRedis(ctx, redisURL)
	if err != nil {
		t.Fatalf("redis: %v", err)
	}
	defer rdb.Close()
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flush redis: %v", err)
	}

	upstream := &fakeGoogle{profile: google.Profile{
		Subject: "google-sub-1", Email: "alice@example.com",
		EmailVerified: true, Name: "Alice",
	}}
	h, err := server.New(server.Deps{
		Pool: pool, RDB: rdb, Secure: false,
		Issuer:         "http://localhost:8082",
		KeyEncHex:      testKeyEncHex,
		GlobalSecret:   testGlobalSecret,
		GoogleProvider: upstream,
		Log:            slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("server: %v", err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	c := newGoogleClient(t, srv.URL)

	// --- signup: new sub + verified email ------------------------------------
	location := c.googleSignIn("/api/auth/google/start?next=/personas")
	if want := "/onboarding?next=%2Fpersonas&recovery=1"; location != want {
		t.Fatalf("signup redirect = %q, want %q", location, want)
	}
	// Recovery codes are issued once; the onboarding page collects them.
	resp, codesBody := c.do(http.MethodGet, "/api/me/recovery-codes/initial", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pending recovery codes: %d %v", resp.StatusCode, codesBody)
	}
	if got := len(codesBody["recovery_codes"].([]any)); got != 10 {
		t.Fatalf("pending recovery codes = %d, want 10", got)
	}
	resp, _ = c.do(http.MethodGet, "/api/me/recovery-codes/initial", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("second pending recovery read: want 404, got %d", resp.StatusCode)
	}
	resp, me := c.do(http.MethodGet, "/api/me", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me after signup: %d %v", resp.StatusCode, me)
	}
	account := me["account"].(map[string]any)
	accountID := account["id"].(string)
	if account["username"] != "alice" {
		t.Fatalf("derived username = %v, want alice", account["username"])
	}
	identities := me["identities"].([]any)
	if len(identities) != 1 {
		t.Fatalf("identities = %d, want 1", len(identities))
	}
	identity := identities[0].(map[string]any)
	if identity["value"] != "alice@example.com" || identity["status"] != "verified" || identity["verified_by"] != "provider" {
		t.Fatalf("google identity: %v", identity)
	}
	identityID := identity["id"].(string)

	// A password must not work for a Google-only account.
	resp, _ = c.do(http.MethodPost, "/api/auth/login", map[string]any{
		"username": "alice", "password": "not-a-password",
	})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("password login on google account: %d, want 401", resp.StatusCode)
	}

	// --- persona points at the account identity ------------------------------
	resp, persona := c.do(http.MethodPost, "/api/personas", map[string]any{
		"name": "Main", "identity_id": identityID,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("persona create: %d %v", resp.StatusCode, persona)
	}
	if persona["identity_id"] != identityID || persona["identity"] != "alice@example.com" || persona["identity_verified"] != true {
		t.Fatalf("persona pointer/snapshot: %v", persona)
	}

	// --- set a password on the Google-only account --------------------------
	resp, pw := c.do(http.MethodPost, "/api/me/password", map[string]string{
		"new_password": "a real password",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("set password: %d %v", resp.StatusCode, pw)
	}
	if got := len(pw["recovery_codes"].([]any)); got != 10 {
		t.Fatalf("set password recovery codes = %d, want 10", got)
	}
	resp, _ = c.do(http.MethodPost, "/api/auth/login", map[string]string{
		"username": "alice", "password": "a real password",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("password login after set: %d, want 200", resp.StatusCode)
	}

	// --- known sub: plain sign-in, no onboarding -----------------------------
	location = c.googleSignIn("/api/auth/google/start")
	if location != "/" {
		t.Fatalf("known-sub redirect = %q, want /", location)
	}

	// --- verified email collision: sign in to the SAME account ---------------
	upstream.profile = google.Profile{
		Subject: "google-sub-2", Email: "alice@example.com",
		EmailVerified: true, Name: "Alice",
	}
	location = c.googleSignIn("/api/auth/google/start")
	if location != "/" {
		t.Fatalf("collision redirect = %q, want /", location)
	}
	resp, me = c.do(http.MethodGet, "/api/me", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me after collision: %d", resp.StatusCode)
	}
	if got := me["account"].(map[string]any)["id"]; got != accountID {
		t.Fatalf("collision created a second account: %v != %v", got, accountID)
	}
	if got := len(me["identities"].([]any)); got != 1 {
		t.Fatalf("collision identities = %d, want 1", got)
	}

	// --- unverified Google email: account, but NO identity row ---------------
	upstream.profile = google.Profile{
		Subject: "google-sub-3", Email: "bob@example.com",
		EmailVerified: false, Name: "Bob",
	}
	location = c.googleSignIn("/api/auth/google/start")
	if location != "/onboarding?recovery=1" {
		t.Fatalf("unverified signup redirect = %q, want /onboarding?recovery=1", location)
	}
	resp, me = c.do(http.MethodGet, "/api/me", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me after unverified signup: %d", resp.StatusCode)
	}
	if got := me["account"].(map[string]any)["username"]; got != "bob" {
		t.Fatalf("unverified username = %v, want bob", got)
	}
	if got := len(me["identities"].([]any)); got != 0 {
		t.Fatalf("unverified google email must not create an identity, got %d", got)
	}

	// --- removing the identity that backs Google severs the provider link ----
	upstream.profile = google.Profile{
		Subject: "google-sub-4", Email: "carol@example.com",
		EmailVerified: true, Name: "Carol",
	}
	location = c.googleSignIn("/api/auth/google/start")
	if !strings.HasPrefix(location, "/onboarding") {
		t.Fatalf("verified signup redirect = %q, want /onboarding…", location)
	}
	resp, me = c.do(http.MethodGet, "/api/me", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me after carol signup: %d", resp.StatusCode)
	}
	ids := me["identities"].([]any)
	if len(ids) != 1 {
		t.Fatalf("carol identities = %d, want 1", len(ids))
	}
	carolIdentityID := ids[0].(map[string]any)["id"].(string)

	resp, del := c.do(http.MethodDelete, "/api/me/identities/"+carolIdentityID, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("remove only sign-in identity: want 400, got %d %v", resp.StatusCode, del)
	}
	resp, pw = c.do(http.MethodPost, "/api/me/password", map[string]string{
		"new_password": "carol password",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("carol set password: %d %v", resp.StatusCode, pw)
	}
	resp, _ = c.do(http.MethodDelete, "/api/me/identities/"+carolIdentityID, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("remove identity after password: %d", resp.StatusCode)
	}
	resp, methods := c.do(http.MethodGet, "/api/me/auth-methods", nil)
	if resp.StatusCode != http.StatusOK || len(methods["auth_methods"].([]any)) != 0 {
		t.Fatalf("google method should be gone: %d %v", resp.StatusCode, methods)
	}

	// A later Google sign-in must NOT resurrect the deleted identity: the
	// subject is unlinked, so this starts a fresh account instead.
	location = c.googleSignIn("/api/auth/google/start")
	if !strings.HasPrefix(location, "/onboarding") {
		t.Fatalf("re-login after removal redirect = %q, want /onboarding…", location)
	}
}
