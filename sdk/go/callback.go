package account

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/oauth2"
)

// HandleCallback completes the login: it verifies the callback `state`
// against the persisted Flow, exchanges the authorization code for tokens
// (PKCE), and validates the ID token (signature, issuer, audience, expiry,
// nonce) locally via JWKS.
//
// Pass the code and state from the callback query string, and the Flow
// you stored at LoginURL time. On success it returns a Session carrying
// the Persona (sub = persona ID) and the token set.
//
// Errors: ErrStateMismatch / ErrNonceMismatch mean a CSRF or replay
// attempt — drop the Flow. ErrInvalidGrant means the code was rejected
// (expired or replayed; a replay revokes the token family) — restart the
// login. Any other error is a transport/server problem.
func (c *Client) HandleCallback(ctx context.Context, code, state string, flow *Flow) (*Session, error) {
	if err := c.ensureInit(ctx); err != nil {
		return nil, err
	}
	if flow == nil {
		return nil, errors.New("account: nil flow (was LoginURL called?)")
	}
	if state == "" || state != flow.State {
		return nil, ErrStateMismatch
	}

	// Exchange the code. The PKCE verifier goes as code_verifier; oauth2
	// adds the confidential-client Basic header (or public-client body id)
	// per the AuthStyle configured in New.
	tok, err := c.oauth2.Exchange(ctx, code,
		oauth2.SetAuthURLParam("code_verifier", flow.Verifier),
	)
	if err != nil {
		return nil, mapTokenErr(err)
	}

	idTokenRaw, ok := tok.Extra("id_token").(string)
	if !ok || idTokenRaw == "" {
		return nil, fmt.Errorf("account: token response missing id_token (is scope %q requested?)", "openid")
	}

	// Verify signature + iss + aud + exp against the provider's JWKS.
	idToken, err := c.verifier.Verify(ctx, idTokenRaw)
	if err != nil {
		return nil, fmt.Errorf("account: id token verify: %w", err)
	}
	// go-oidc surfaces the nonce but does not enforce it — compare here.
	if idToken.Nonce != flow.Nonce {
		return nil, ErrNonceMismatch
	}

	var claims map[string]any
	if err := idToken.Claims(&claims); err != nil {
		return nil, fmt.Errorf("account: id token claims: %w", err)
	}

	return &Session{
		Persona:      personaFromClaims(claims),
		AccessToken:  tok.AccessToken,
		IDToken:      idTokenRaw,
		RefreshToken: tok.RefreshToken,
		TokenType:    tok.TokenType,
		Expiry:       tok.Expiry,
	}, nil
}

// mapTokenErr converts oauth2/fosite token-endpoint errors to SDK
// sentinels. fosite returns RFC 6749 JSON; oauth2 surfaces it as an
// *oauth2.RetrieveError whose text carries the `error` code.
func mapTokenErr(err error) error {
	var retrieveErr *oauth2.RetrieveError
	if errors.As(err, &retrieveErr) && strings.Contains(retrieveErr.Error(), "invalid_grant") {
		return fmt.Errorf("%w: %v", ErrInvalidGrant, err)
	}
	return err
}
