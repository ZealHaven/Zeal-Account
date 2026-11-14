package account

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

// Refresh exchanges a refresh token for a new token set and returns an
// updated Session. The old refresh token is invalidated by the provider
// (rotation); store the returned Session atomically — replacing the old
// one in the same step — so a crash can't strand the user with a dead
// token.
//
// If the response carries a new ID token, the Persona is re-synced from
// its claims (claims refresh at every token issuance). On ErrInvalidGrant
// the token was reused or revoked (theft detection revokes the whole
// family): drop the Session and restart the login — do not retry.
//
// Concurrency: refresh tokens rotate on every use, so two concurrent
// Refresh calls with the same token will invalidate each other. Funnel
// refreshes for one session through a single in-flight request
// (mutex/single-flight) — the SDK's session store does this for you.
func (c *Client) Refresh(ctx context.Context, sess *Session) (*Session, error) {
	if err := c.ensureInit(ctx); err != nil {
		return nil, err
	}
	if sess == nil || sess.RefreshToken == "" {
		return nil, errors.New("account: no refresh token")
	}
	// Force oauth2 to use the refresh token (its Expiry is in the past).
	src := c.oauth2.TokenSource(ctx, &oauth2.Token{
		RefreshToken: sess.RefreshToken,
		Expiry:       c.cfg.Now().Add(-time.Minute),
	})
	tok, err := src.Token()
	if err != nil {
		return nil, mapTokenErr(err)
	}

	out := &Session{
		Persona:      sess.Persona, // preserved unless a new id_token lands
		AccessToken:  tok.AccessToken,
		RefreshToken: tok.RefreshToken,
		TokenType:    tok.TokenType,
		Expiry:       tok.Expiry,
	}
	if out.RefreshToken == "" {
		// Provider omitted a rotated refresh token; keep the old one so the
		// session doesn't silently lose its long-lived credential.
		out.RefreshToken = sess.RefreshToken
	}

	if idTokenRaw, ok := tok.Extra("id_token").(string); ok && idTokenRaw != "" {
		out.IDToken = idTokenRaw
		if p, perr := c.personaFromIDToken(ctx, idTokenRaw); perr == nil {
			out.Persona = p
		}
		// A failed claim re-sync is non-fatal: the access token is valid and
		// the previous Persona is still accurate.
	} else if sess.IDToken != "" {
		out.IDToken = sess.IDToken
	}
	return out, nil
}

// ValidateAccessToken checks a bearer access token by calling the
// provider's /userinfo endpoint (server-side introspection) and returns
// the Persona for it. Use this when your backend receives a raw access
// token (e.g. an Authorization header) rather than a session cookie.
//
// Access tokens are opaque (not JWTs), so they cannot be validated
// locally — /userinfo is the supported path. Returns ErrUnauthorized when
// the token is expired, malformed, or unknown.
func (c *Client) ValidateAccessToken(ctx context.Context, accessToken string) (Persona, error) {
	if err := c.ensureInit(ctx); err != nil {
		return Persona{}, err
	}
	if accessToken == "" {
		return Persona{}, ErrUnauthorized
	}
	ui, err := c.provider.UserInfo(ctx, oauth2.StaticTokenSource(&oauth2.Token{
		AccessToken: accessToken,
		TokenType:   "Bearer",
	}))
	if err != nil {
		return Persona{}, fmt.Errorf("%w: %v", ErrUnauthorized, err)
	}
	var claims map[string]any
	if err := ui.Claims(&claims); err != nil {
		return Persona{}, fmt.Errorf("%w: %v", ErrUnauthorized, err)
	}
	return personaFromClaims(claims), nil
}

// revoke calls the RFC 7009 revocation endpoint for a token (best-effort;
// the endpoint always returns 200 per spec, and errors are non-fatal).
func (c *Client) revoke(ctx context.Context, token, hint string) error {
	form := url.Values{}
	form.Set("token", token)
	if hint != "" {
		form.Set("token_type_hint", hint)
	}
	// Every client identifies itself with client_id in the body; confidential
	// clients additionally authenticate at the endpoint.
	form.Set("client_id", c.cfg.ClientID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(c.cfg.Issuer, "/")+"/revoke",
		strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if c.cfg.ClientSecret != "" {
		req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	}
	resp, err := c.cfg.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("account: revoke status %d", resp.StatusCode)
	}
	return nil
}

// personaFromIDToken verifies an ID token and extracts its Persona.
func (c *Client) personaFromIDToken(ctx context.Context, raw string) (Persona, error) {
	idToken, err := c.verifier.Verify(ctx, raw)
	if err != nil {
		return Persona{}, err
	}
	var claims map[string]any
	if err := idToken.Claims(&claims); err != nil {
		return Persona{}, err
	}
	return personaFromClaims(claims), nil
}
