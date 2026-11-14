package account

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// newBFFTest mounts one Handler at /auth/ (and an optional guarded route)
// behind an httptest server, returning it plus a cookie-jar client that
// does NOT follow redirects (so tests can inspect each 302). One server +
// one store means the session cookie set at login is visible to /guarded.
func newBFFTest(t *testing.T, fp *fakeProvider, guarded http.Handler) (*httptest.Server, *http.Client) {
	t.Helper()
	c := newTestClient(t, fp)
	h := NewHandler(c, HandlerConfig{CookieSecure: false}) // httptest is HTTP
	mux := http.NewServeMux()
	mux.Handle("/auth/", h)
	if guarded != nil {
		mux.Handle("/guarded", h.RequireAuth(guarded))
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return srv, client
}

func TestBFFLoginCallbackMeLogout(t *testing.T) {
	fp := newFakeProvider(t)

	// The guarded handler echoes the Persona's sub out of the context.
	guarded := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := PersonaFrom(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, p.Sub)
	})
	srv, client := newBFFTest(t, fp, guarded)

	// 1. Start login → 302 to Account /authorize carrying state+nonce+PKCE.
	resp, err := client.Get(srv.URL + "/auth/login?next=/dashboard")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("login status = %d, want 302", resp.StatusCode)
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	state := loc.Query().Get("state")
	nonce := loc.Query().Get("nonce")
	if state == "" || nonce == "" {
		t.Fatalf("authorize URL missing state/nonce: %s", loc)
	}
	if loc.Query().Get("code_challenge_method") != "S256" {
		t.Error("expected PKCE S256")
	}
	fp.nonce = nonce // fake echoes it in the ID token

	// 2. Callback → 302 back to ?next, sets the session cookie.
	resp, err = client.Get(srv.URL + "/auth/callback?code=fake-code&state=" + url.QueryEscape(state))
	if err != nil {
		t.Fatalf("callback: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("callback status = %d, want 302", resp.StatusCode)
	}
	if got := resp.Header.Get("Location"); got != "/dashboard" {
		t.Errorf("redirect = %q, want /dashboard", got)
	}

	// 3. /me with the cookie → the Persona (sub = persona ID).
	resp, err = client.Get(srv.URL + "/auth/me")
	if err != nil {
		t.Fatalf("me: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me status = %d, want 200", resp.StatusCode)
	}
	var p Persona
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatalf("decode persona: %v", err)
	}
	resp.Body.Close()
	if p.Sub != fp.sub {
		t.Errorf("me sub = %q, want %q", p.Sub, fp.sub)
	}

	// 4. RequireAuth attaches the Persona to the context.
	resp, err = client.Get(srv.URL + "/guarded")
	if err != nil {
		t.Fatalf("guarded: %v", err)
	}
	gbody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(gbody) != fp.sub {
		t.Errorf("guarded = %d %q, want 200 %q", resp.StatusCode, gbody, fp.sub)
	}

	// 5. Logout clears the cookie; /me then 401s.
	resp, err = client.Post(srv.URL+"/auth/logout", "application/json", strings.NewReader(""))
	if err != nil {
		t.Fatalf("logout: %v", err)
	}
	resp.Body.Close()
	resp, err = client.Get(srv.URL + "/auth/me")
	if err != nil {
		t.Fatalf("me after logout: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("me after logout = %d, want 401", resp.StatusCode)
	}
}

func TestBFFMeUnauthenticated(t *testing.T) {
	fp := newFakeProvider(t)
	srv, _ := newBFFTest(t, fp, nil)
	resp, err := http.Get(srv.URL + "/auth/me")
	if err != nil {
		t.Fatalf("me: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("me = %d, want 401", resp.StatusCode)
	}
}

func TestRequireAuthUnauthenticated(t *testing.T) {
	fp := newFakeProvider(t)
	c := newTestClient(t, fp)
	h := NewHandler(c, HandlerConfig{CookieSecure: false})
	srv := httptest.NewServer(h.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))
	t.Cleanup(srv.Close)
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
	if resp.Header.Get("WWW-Authenticate") == "" {
		t.Error("missing WWW-Authenticate")
	}
}

// ensure the flow is single-use: a second callback with the same state fails.
func TestBFFCallbackStateSingleUse(t *testing.T) {
	fp := newFakeProvider(t)
	srv, client := newBFFTest(t, fp, nil)

	resp, _ := client.Get(srv.URL + "/auth/login")
	loc, _ := url.Parse(resp.Header.Get("Location"))
	resp.Body.Close()
	state := loc.Query().Get("state")
	fp.nonce = loc.Query().Get("nonce")

	// First callback succeeds.
	resp, err := client.Get(srv.URL + "/auth/callback?code=fake-code&state=" + url.QueryEscape(state))
	if err != nil {
		t.Fatalf("callback1: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("callback1 status = %d", resp.StatusCode)
	}

	// Replay with the same state must fail (flow consumed).
	resp, err = client.Get(srv.URL + "/auth/callback?code=fake-code&state=" + url.QueryEscape(state))
	if err != nil {
		t.Fatalf("callback2: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("replay status = %d, want 400", resp.StatusCode)
	}
}
