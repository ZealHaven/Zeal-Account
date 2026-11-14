package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// HandlerConfig configures the BFF Handler. The zero value uses safe
// defaults (in-memory store, "zeal_session" cookie, Secure).
type HandlerConfig struct {
	// Store persists flows and sessions. Defaults to NewMemoryStore().
	// Implement Store over Redis for multi-instance production.
	Store Store

	// CookieName is the session cookie name. Default "zeal_session".
	CookieName string
	// CookieSecure sets the Secure flag. Default true — set false only
	// for plain-HTTP local dev.
	CookieSecure bool
	// CookiePath scopes the cookie. Default "/".
	CookiePath string

	// FlowTTL is how long a pending login Flow lives. Default 10m.
	FlowTTL time.Duration
	// SessionTTL is how long a logged-in session lives. Default 30d
	// (matches the refresh-token lifetime).
	SessionTTL time.Duration
}

func (c *HandlerConfig) defaults() {
	if c.Store == nil {
		c.Store = NewMemoryStore()
	}
	if c.CookieName == "" {
		c.CookieName = "zeal_session"
	}
	if c.CookiePath == "" {
		c.CookiePath = "/"
	}
	if c.FlowTTL == 0 {
		c.FlowTTL = 10 * time.Minute
	}
	if c.SessionTTL == 0 {
		c.SessionTTL = 30 * 24 * time.Hour
	}
}

// Handler serves the BFF auth routes and guards app routes. Mount it at
// a prefix (e.g. mux.Handle("/auth/", h)) and it dispatches:
//
//	GET  {mount}/login     → start login (redirect to Account /authorize)
//	GET  {mount}/callback  → finish login (set session cookie)
//	ANY  {mount}/logout    → end session (clear cookie, revoke token)
//	GET  {mount}/me        → current Persona JSON (401 when logged out)
//
// Use RequireAuth to protect API routes and PersonaFrom to read the
// Persona in a handler.
type Handler struct {
	client *Client
	cfg    HandlerConfig
	// refreshMu serializes token refresh per session id (single-flight),
	// so concurrent requests don't rotate a refresh token out from under
	// each other.
	refreshMu sync.Map // session id → *sync.Mutex
}

// NewHandler builds a BFF Handler around a Client.
func NewHandler(client *Client, cfg HandlerConfig) *Handler {
	cfg.defaults()
	return &Handler{client: client, cfg: cfg}
}

// ServeHTTP dispatches the auth routes. It matches the final path
// segment, so it works whether mounted at the root ("/login") or under a
// prefix ("/auth/login").
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(r.URL.Path, "/")
	if i := strings.LastIndex(path, "/"); i >= 0 {
		path = path[i+1:]
	}
	switch path {
	case "login":
		h.Login(w, r)
	case "callback":
		h.Callback(w, r)
	case "logout":
		h.Logout(w, r)
	case "me":
		h.Me(w, r)
	default:
		http.NotFound(w, r)
	}
}

// ---- GET /login ----

// Login starts the OIDC flow: it persists a Flow (state/nonce/PKCE) and
// redirects the browser to Account's /authorize. Pass ?next=/path to
// return there after login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	authURL, flow, err := h.client.LoginURL(r.Context())
	if err != nil {
		http.Error(w, "could not start login", http.StatusInternalServerError)
		return
	}
	flow.Next = safeNext(r.URL.Query().Get("next"))
	if err := h.cfg.Store.SaveFlow(r.Context(), flow.State, flow, h.cfg.FlowTTL); err != nil {
		http.Error(w, "could not start login", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

// ---- GET /callback ----

// Callback finishes the login: consumes the Flow, exchanges the code,
// sets the session cookie, and redirects to the return-to path.
func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	state := q.Get("state")
	code := q.Get("code")
	if errParam := q.Get("error"); errParam != "" {
		// Account redirected back with an OAuth error (e.g. access_denied).
		http.Error(w, "login failed: "+errParam, http.StatusBadRequest)
		return
	}

	flow, err := h.cfg.Store.ConsumeFlow(r.Context(), state)
	if err != nil {
		http.Error(w, "login session expired, try again", http.StatusBadRequest)
		return
	}

	sess, err := h.client.HandleCallback(r.Context(), code, state, flow)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrInvalidGrant) {
			status = http.StatusBadRequest // restart login
		}
		http.Error(w, "login failed", status)
		return
	}

	sid, err := newSessionID()
	if err != nil {
		http.Error(w, "could not start session", http.StatusInternalServerError)
		return
	}
	if err := h.cfg.Store.SaveSession(r.Context(), sid, sess, h.cfg.SessionTTL); err != nil {
		http.Error(w, "could not start session", http.StatusInternalServerError)
		return
	}
	h.setSessionCookie(w, sid, h.cfg.SessionTTL)
	http.Redirect(w, r, flow.Next, http.StatusFound)
}

// ---- logout ----

// Logout clears the session: revokes the refresh token at Account
// (best-effort), deletes the stored session, and clears the cookie.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if sid, ok := h.sessionID(r); ok {
		if sess, err := h.cfg.Store.GetSession(r.Context(), sid); err == nil && sess.RefreshToken != "" {
			// Best-effort server-side revocation; ignore errors.
			_ = h.client.revoke(r.Context(), sess.RefreshToken, "refresh_token")
		}
		_ = h.cfg.Store.DeleteSession(r.Context(), sid)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     h.cfg.CookieName,
		Value:    "",
		Path:     h.cfg.CookiePath,
		MaxAge:   -1,
		Secure:   h.cfg.CookieSecure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	// SPA-friendly: 200 JSON if the caller is the JS SDK (fetch), else 302.
	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
		return
	}
	http.Redirect(w, r, "/", http.StatusFound)
}

// ---- GET /me ----

// Me returns the current Persona as JSON, refreshing the access token
// first if it is expired. Returns 401 when logged out.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, sess.Persona)
}

// ---- middleware ----

// RequireAuth wraps a handler, attaching the session's Persona to the
// request context. It refreshes an expired access token first (single
// flight). Unauthenticated requests get 401 with `WWW-Authenticate`.
func (h *Handler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, err := h.session(r)
		if err != nil {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), personaKey{}, sess.Persona)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// PersonaFrom returns the Persona RequireAuth attached to the context,
// or ErrNoSession if the request was not authenticated.
func PersonaFrom(ctx context.Context) (Persona, error) {
	p, ok := ctx.Value(personaKey{}).(Persona)
	if !ok {
		return Persona{}, ErrNoSession
	}
	return p, nil
}

type personaKey struct{}

// ---- internals ----

// session loads the session for the request, refreshing it if the access
// token is expired.
func (h *Handler) session(r *http.Request) (*Session, error) {
	sid, ok := h.sessionID(r)
	if !ok {
		return nil, ErrNoSession
	}
	sess, err := h.cfg.Store.GetSession(r.Context(), sid)
	if err != nil {
		return nil, err
	}
	return h.ensureFresh(r.Context(), sid, sess)
}

// ensureFresh refreshes the session's tokens if the access token is
// expired, using a per-session mutex so concurrent requests funnel
// through one refresh (rotation is single-use).
func (h *Handler) ensureFresh(ctx context.Context, sid string, sess *Session) (*Session, error) {
	if !sess.AccessExpired(h.client.cfg.Now()) {
		return sess, nil
	}
	m, _ := h.refreshMu.LoadOrStore(sid, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()

	// Re-read: another request may have refreshed while we waited.
	fresh, err := h.cfg.Store.GetSession(ctx, sid)
	if err != nil {
		return nil, err
	}
	if !fresh.AccessExpired(h.client.cfg.Now()) {
		return fresh, nil
	}
	refreshed, err := h.client.Refresh(ctx, fresh)
	if err != nil {
		return nil, err
	}
	if err := h.cfg.Store.SaveSession(ctx, sid, refreshed, h.cfg.SessionTTL); err != nil {
		return nil, err
	}
	return refreshed, nil
}

// sessionID reads the opaque session id from the cookie.
func (h *Handler) sessionID(r *http.Request) (string, bool) {
	c, err := r.Cookie(h.cfg.CookieName)
	if err != nil || c.Value == "" {
		return "", false
	}
	return c.Value, true
}

// setSessionCookie writes the HttpOnly session cookie.
func (h *Handler) setSessionCookie(w http.ResponseWriter, sid string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.cfg.CookieName,
		Value:    sid,
		Path:     h.cfg.CookiePath,
		MaxAge:   int(ttl.Seconds()),
		Secure:   h.cfg.CookieSecure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// newSessionID returns a fresh opaque session id.
func newSessionID() (string, error) {
	return randomString(32)
}

// safeNext validates a return-to path: it must be a same-origin relative
// path (no scheme/host, no protocol-relative "//host"). Anything else
// falls back to "/" — never an open redirect.
func safeNext(next string) string {
	if next == "" {
		return "/"
	}
	u, err := url.Parse(next)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(next, "//") {
		return "/"
	}
	return next
}

// writeJSON writes a JSON response.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
