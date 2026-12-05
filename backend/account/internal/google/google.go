// Package google implements Account's side of a Google OIDC login: Account
// acts as a relying party, exchanging an authorization code for a verified
// identity profile. It is deliberately separate from the fosite provider that
// Account runs for first-party products.
package google

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Issuer is Google's fixed OIDC issuer.
const Issuer = "https://accounts.google.com"

var (
	ErrDisabled      = errors.New("google sign-in is not configured")
	ErrNonceMismatch = errors.New("google id_token nonce mismatch")
)

// Config is the upstream OAuth client. Empty credentials disable the flow.
type Config struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

func (c Config) Enabled() bool { return c.ClientID != "" && c.ClientSecret != "" }

// Profile is the verified upstream identity (Subject is the stable `sub`).
type Profile struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
}

// Provider is the surface the HTTP handler needs. A fake can be injected in
// tests through server.Deps.GoogleProvider.
type Provider interface {
	Enabled() bool
	AuthURL(ctx context.Context, state, challenge, nonce string) (string, error)
	Verify(ctx context.Context, code, verifier, nonce string) (Profile, error)
}

// client lazily discovers Google's configuration so a disabled/misconfigured
// deployment doesn't pay (or fail) at boot.
type client struct {
	cfg Config

	mu         sync.Mutex
	provider   *oidc.Provider
	oauth      *oauth2.Config
	idVerifier *oidc.IDTokenVerifier
}

func New(cfg Config) Provider { return &client{cfg: cfg} }

func (c *client) ensure(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.provider != nil {
		return nil
	}
	p, err := oidc.NewProvider(ctx, Issuer)
	if err != nil {
		return fmt.Errorf("google discovery: %w", err)
	}
	c.provider = p
	c.oauth = &oauth2.Config{
		ClientID:     c.cfg.ClientID,
		ClientSecret: c.cfg.ClientSecret,
		RedirectURL:  c.cfg.RedirectURL,
		Endpoint:     p.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
	}
	c.idVerifier = p.Verifier(&oidc.Config{
		ClientID:             c.cfg.ClientID,
		SupportedSigningAlgs: []string{oidc.RS256},
	})
	return nil
}

func (c *client) Enabled() bool { return c.cfg.Enabled() }

// AuthURL builds Google's authorization URL with PKCE S256 and a nonce.
func (c *client) AuthURL(ctx context.Context, state, challenge, nonce string) (string, error) {
	if !c.Enabled() {
		return "", ErrDisabled
	}
	if err := c.ensure(ctx); err != nil {
		return "", err
	}
	return c.oauth.AuthCodeURL(state,
		oauth2.SetAuthURLParam("code_challenge", challenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
		oauth2.SetAuthURLParam("nonce", nonce),
		oauth2.AccessTypeOnline,
	), nil
}

// Verify exchanges the code and validates the id_token (signature, issuer,
// audience, expiry, nonce).
func (c *client) Verify(ctx context.Context, code, verifier, nonce string) (Profile, error) {
	if !c.Enabled() {
		return Profile{}, ErrDisabled
	}
	if err := c.ensure(ctx); err != nil {
		return Profile{}, err
	}
	token, err := c.oauth.Exchange(ctx, code, oauth2.SetAuthURLParam("code_verifier", verifier))
	if err != nil {
		return Profile{}, fmt.Errorf("google code exchange: %w", err)
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok || raw == "" {
		return Profile{}, errors.New("google token response has no id_token")
	}
	idToken, err := c.idVerifier.Verify(ctx, raw)
	if err != nil {
		return Profile{}, fmt.Errorf("google id_token verify: %w", err)
	}
	if idToken.Nonce != nonce {
		return Profile{}, ErrNonceMismatch
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return Profile{}, fmt.Errorf("google id_token claims: %w", err)
	}
	return Profile{
		Subject:       idToken.Subject,
		Email:         claims.Email,
		EmailVerified: claims.EmailVerified,
		Name:          claims.Name,
	}, nil
}
