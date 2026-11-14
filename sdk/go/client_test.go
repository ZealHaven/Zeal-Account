package account

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"
)

func TestLoginURLCarriesPKCEStateNonce(t *testing.T) {
	fp := newFakeProvider(t)
	c := newTestClient(t, fp)

	authURL, flow, err := c.LoginURL(context.Background())
	if err != nil {
		t.Fatalf("LoginURL: %v", err)
	}
	if flow.State == "" || flow.Nonce == "" || flow.Verifier == "" {
		t.Fatalf("flow missing fields: %+v", flow)
	}
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse authURL: %v", err)
	}
	q := u.Query()
	if q.Get("client_id") != "test-client" {
		t.Errorf("client_id = %q", q.Get("client_id"))
	}
	if q.Get("redirect_uri") == "" {
		t.Error("missing redirect_uri")
	}
	if q.Get("state") != flow.State {
		t.Error("state not carried")
	}
	if q.Get("nonce") != flow.Nonce {
		t.Error("nonce not carried")
	}
	if q.Get("code_challenge_method") != "S256" {
		t.Errorf("code_challenge_method = %q, want S256", q.Get("code_challenge_method"))
	}
	if q.Get("code_challenge") == "" {
		t.Error("missing code_challenge")
	}
	// S256 challenge must be the base64url(SHA256(verifier)).
	if want := s256Challenge(flow.Verifier); q.Get("code_challenge") != want {
		t.Errorf("code_challenge = %q, want %q", q.Get("code_challenge"), want)
	}
}

func TestHandleCallbackRoundTrip(t *testing.T) {
	fp := newFakeProvider(t)
	c := newTestClient(t, fp)

	_, flow, err := c.LoginURL(context.Background())
	if err != nil {
		t.Fatalf("LoginURL: %v", err)
	}
	fp.nonce = flow.Nonce // the fake echoes the nonce in the ID token

	sess, err := c.HandleCallback(context.Background(), "fake-code", flow.State, flow)
	if err != nil {
		t.Fatalf("HandleCallback: %v", err)
	}
	if sess.Persona.Sub != fp.sub {
		t.Errorf("Persona.Sub = %q, want %q (sub is the persona-ID contract)", sess.Persona.Sub, fp.sub)
	}
	if sess.Persona.AccountID != fp.accountID {
		t.Errorf("AccountID = %q, want %q", sess.Persona.AccountID, fp.accountID)
	}
	if sess.Persona.Name != fp.name {
		t.Errorf("Name = %q, want %q", sess.Persona.Name, fp.name)
	}
	if !sess.Persona.IdentityVerified {
		t.Error("IdentityVerified = false, want true")
	}
	if sess.AccessToken != "opaque-access-token" {
		t.Errorf("AccessToken = %q", sess.AccessToken)
	}
	if sess.RefreshToken != "opaque-refresh-token" {
		t.Errorf("RefreshToken = %q", sess.RefreshToken)
	}
	if sess.IDToken == "" {
		t.Error("missing IDToken")
	}
}

func TestHandleCallbackRejectsBadState(t *testing.T) {
	fp := newFakeProvider(t)
	c := newTestClient(t, fp)

	_, flow, _ := c.LoginURL(context.Background())
	_, err := c.HandleCallback(context.Background(), "code", "WRONG-STATE", flow)
	if !errors.Is(err, ErrStateMismatch) {
		t.Fatalf("err = %v, want ErrStateMismatch", err)
	}
}

func TestHandleCallbackRejectsBadNonce(t *testing.T) {
	fp := newFakeProvider(t)
	c := newTestClient(t, fp)

	_, flow, _ := c.LoginURL(context.Background())
	fp.nonce = "some-other-nonce" // replay/mismatch
	_, err := c.HandleCallback(context.Background(), "code", flow.State, flow)
	if !errors.Is(err, ErrNonceMismatch) {
		t.Fatalf("err = %v, want ErrNonceMismatch", err)
	}
}

func TestNewLazyDefersDiscoveryAndWorks(t *testing.T) {
	fp := newFakeProvider(t)
	// NewLazy does no network I/O at construction — even a valid issuer
	// isn't contacted until first use.
	c, err := NewLazy(Config{Issuer: fp.issuer(), ClientID: "test-client", RedirectURI: "http://localhost/cb"})
	if err != nil {
		t.Fatalf("NewLazy: %v", err)
	}
	_, flow, err := c.LoginURL(context.Background())
	if err != nil {
		t.Fatalf("LoginURL: %v", err)
	}
	fp.nonce = flow.Nonce
	if _, err := c.HandleCallback(context.Background(), "code", flow.State, flow); err != nil {
		t.Fatalf("HandleCallback: %v", err)
	}
}

func TestNewLazyValidatesConfig(t *testing.T) {
	if _, err := NewLazy(Config{}); err == nil {
		t.Fatal("expected validation error for empty config")
	}
}

func TestS256ChallengeRFC7636Vector(t *testing.T) {
	// RFC 7636 Appendix B worked example.
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	want := "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if got := s256Challenge(verifier); got != want {
		t.Errorf("s256Challenge = %q, want %q", got, want)
	}
}

func TestSafeNext(t *testing.T) {
	cases := map[string]string{
		"":                 "/",
		"/dashboard":       "/dashboard",
		"/a?b=1#frag":      "/a?b=1#frag",
		"https://evil":     "/",
		"//evil.com/x":     "/",
		"javascript:alert": "/",
		"not-a-path":       "/",
	}
	for in, want := range cases {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPersonaFromClaims(t *testing.T) {
	identity := "ada@example.com"
	p := personaFromClaims(map[string]any{
		"sub":                            "p-1",
		"zeal_account_id":                "a-1",
		"zeal_persona_name":              "Ada",
		"zeal_persona_identity":          identity,
		"zeal_persona_identity_verified": true,
	})
	if p.Sub != "p-1" || p.AccountID != "a-1" || p.Name != "Ada" {
		t.Errorf("persona = %+v", p)
	}
	if p.Identity == nil || *p.Identity != identity {
		t.Errorf("identity = %v, want %q", p.Identity, identity)
	}
	if !p.IdentityVerified {
		t.Error("IdentityVerified = false")
	}

	// A null identity must stay nil (not an empty string).
	p2 := personaFromClaims(map[string]any{"sub": "p-2", "zeal_persona_identity": nil})
	if p2.Identity != nil {
		t.Errorf("identity = %v, want nil", *p2.Identity)
	}
}

func TestAccessExpired(t *testing.T) {
	now := time.Now()
	s := &Session{Expiry: now.Add(10 * time.Minute)}
	if s.AccessExpired(now) {
		t.Error("fresh token reported expired")
	}
	s.Expiry = now.Add(-time.Minute)
	if !s.AccessExpired(now) {
		t.Error("past token not reported expired")
	}
	// Zero expiry (unknown) is treated as not-expired.
	if (&Session{}).AccessExpired(now) {
		t.Error("zero expiry reported expired")
	}
}
