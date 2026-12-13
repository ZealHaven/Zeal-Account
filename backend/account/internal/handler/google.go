package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/flash"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/google"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/service"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/session"
)

const (
	googleStateCookie = "google_state"
	googleStateTTL    = 10 * time.Minute
)

// googleFlow is the short-lived, cookie-bound OAuth state. The browser never
// sees it as a URL parameter other than the opaque state echo.
type googleFlow struct {
	State    string `json:"s"`
	Verifier string `json:"v"`
	Nonce    string `json:"n"`
	Next     string `json:"x"`
	Mode     string `json:"m"`
}

// Google handles the upstream Google login (Account as an OIDC client).
type Google struct {
	provider  google.Provider
	googleSvc *service.Google
	sessions  *session.Store
	flash     *flash.Store
	secure    bool
	log       *slog.Logger
}

func NewGoogle(provider google.Provider, googleSvc *service.Google, sessions *session.Store, fl *flash.Store, secure bool, log *slog.Logger) *Google {
	return &Google{provider: provider, googleSvc: googleSvc, sessions: sessions, flash: fl, secure: secure, log: log}
}

// Status GET /api/auth/google/status — lets the UI hide the button when
// Google credentials aren't configured.
func (h *Google) Status(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": h.provider.Enabled()})
}

// Methods GET /api/me/auth-methods — sign-in methods for the portal.
func (h *Google) Methods(w http.ResponseWriter, r *http.Request) {
	accountID, err := h.sessions.Account(r.Context(), r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not authenticated"})
		return
	}
	methods, err := h.googleSvc.ListMethods(r.Context(), accountID)
	if err != nil {
		h.log.Error("list auth methods", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"auth_methods": methods})
}

// Start GET /api/auth/google/start?next=…&mode=login|link
func (h *Google) Start(w http.ResponseWriter, r *http.Request) {
	if !h.provider.Enabled() {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "google sign-in is not configured"})
		return
	}
	mode := r.URL.Query().Get("mode")
	if mode != "link" {
		mode = "login"
	}
	if mode == "link" {
		if _, err := h.sessions.Account(r.Context(), r); err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not authenticated"})
			return
		}
	}

	state, err := randomOAuthToken()
	if err != nil {
		h.serverError(w, err)
		return
	}
	verifier, err := randomOAuthToken()
	if err != nil {
		h.serverError(w, err)
		return
	}
	nonce, err := randomOAuthToken()
	if err != nil {
		h.serverError(w, err)
		return
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	authURL, err := h.provider.AuthURL(r.Context(), state, challenge, nonce)
	if err != nil {
		h.log.Error("google auth url", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not start Google sign-in"})
		return
	}

	flow := googleFlow{
		State:    state,
		Verifier: verifier,
		Nonce:    nonce,
		Next:     sanitizeNext(r.URL.Query().Get("next")),
		Mode:     mode,
	}
	raw, err := json.Marshal(flow)
	if err != nil {
		h.serverError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     googleStateCookie,
		Value:    base64.RawURLEncoding.EncodeToString(raw),
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(googleStateTTL / time.Second),
	})
	http.Redirect(w, r, authURL, http.StatusFound)
}

// Callback GET /api/auth/google/callback
func (h *Google) Callback(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(googleStateCookie)
	if err != nil {
		h.redirectError(w, r, "login", "google_state_missing")
		return
	}
	// One-shot state cookie.
	http.SetCookie(w, &http.Cookie{
		Name: googleStateCookie, Value: "", Path: "/", HttpOnly: true,
		Secure: h.secure, SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
	raw, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		h.redirectError(w, r, "login", "google_state_invalid")
		return
	}
	var flow googleFlow
	if err := json.Unmarshal(raw, &flow); err != nil || flow.State == "" || flow.Verifier == "" || flow.Nonce == "" {
		h.redirectError(w, r, "login", "google_state_invalid")
		return
	}
	mode := flow.Mode
	if mode != "link" {
		mode = "login"
	}

	// Compare state even on upstream errors so a forged callback can't be
	// used to sign somebody in.
	if r.URL.Query().Get("state") != flow.State {
		h.redirectError(w, r, mode, "google_state_mismatch")
		return
	}
	if upstreamErr := r.URL.Query().Get("error"); upstreamErr != "" {
		h.redirectError(w, r, mode, "google_cancelled")
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		h.redirectError(w, r, mode, "google_code_missing")
		return
	}

	profile, err := h.provider.Verify(r.Context(), code, flow.Verifier, flow.Nonce)
	if err != nil {
		h.log.Error("google verify", "err", err)
		h.redirectError(w, r, mode, "google_verify_failed")
		return
	}
	upstream := service.GoogleProfile{
		Subject:       profile.Subject,
		Email:         profile.Email,
		EmailVerified: profile.EmailVerified,
		Name:          profile.Name,
	}

	if mode == "link" {
		accountID, err := h.sessions.Account(r.Context(), r)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not authenticated"})
			return
		}
		if err := h.googleSvc.Link(r.Context(), accountID, upstream); err != nil {
			h.log.Error("google link", "err", err)
			h.redirectError(w, r, mode, "google_link_failed")
			return
		}
		http.Redirect(w, r, "/settings?success=google_linked", http.StatusFound)
		return
	}

	res, err := h.googleSvc.Login(r.Context(), upstream)
	if err != nil {
		h.log.Error("google login", "err", err)
		h.redirectError(w, r, mode, "google_login_failed")
		return
	}
	if err := h.sessions.Create(w, r.Context(), res.Account.ID); err != nil {
		h.log.Error("google session create", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if len(res.RecoveryCodes) > 0 {
		// Held for one redirect, then collected by the onboarding page.
		if err := h.flash.Put(r.Context(), res.Account.ID, res.RecoveryCodes); err != nil {
			h.log.Error("google recovery codes flash", "err", err)
			// Never block sign-in; the user can regenerate codes in Settings.
		}
	}
	target := flow.Next
	if res.IsNew {
		q := url.Values{}
		q.Set("recovery", "1")
		if flow.Next != "/" {
			q.Set("next", flow.Next)
		}
		target = "/onboarding?" + q.Encode()
	}
	http.Redirect(w, r, target, http.StatusFound)
}

// PendingRecoveryCodes GET /api/me/recovery-codes/initial — one-time read of
// the codes issued by an upstream sign-up. 404 when nothing is pending.
func (h *Google) PendingRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	accountID, err := h.sessions.Account(r.Context(), r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not authenticated"})
		return
	}
	var codes []string
	ok, err := h.flash.Take(r.Context(), accountID, &codes)
	if err != nil {
		h.log.Error("take pending recovery codes", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no recovery codes pending"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

func (h *Google) serverError(w http.ResponseWriter, err error) {
	h.log.Error("google start", "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not start Google sign-in"})
}

func (h *Google) redirectError(w http.ResponseWriter, r *http.Request, mode, reason string) {
	path := "/login"
	if mode == "link" {
		path = "/settings"
	}
	http.Redirect(w, r, path+"?error="+url.QueryEscape(reason), http.StatusFound)
}

// sanitizeNext allows only same-origin absolute paths — no open redirects.
func sanitizeNext(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return "/"
	}
	return next
}

func randomOAuthToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
