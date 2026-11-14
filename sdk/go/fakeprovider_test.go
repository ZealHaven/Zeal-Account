package account

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// fakeProvider is a minimal OIDC provider for tests: discovery, JWKS, and
// a /token endpoint that issues a signed ID token (echoing a nonce the
// test sets) plus opaque access/refresh tokens.
type fakeProvider struct {
	server *httptest.Server
	key    *rsa.PrivateKey
	kid    string

	// nonce the /token endpoint must echo in the ID token (set by the test
	// after LoginURL, since the nonce only travels on /authorize).
	nonce string

	// persona claims embedded in issued ID tokens.
	sub, accountID, name string
	identity             *string
	identityVerified     bool
}

// newFakeProvider starts the provider and returns it.
func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa: %v", err)
	}
	fp := &fakeProvider{
		key:              key,
		kid:              "test-key",
		sub:              "7fd618f4-0000-4000-8000-000000000001",
		accountID:        "dd7be26a-0000-4000-8000-000000000002",
		name:             "Test Persona",
		identityVerified: true,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", fp.discovery)
	mux.HandleFunc("/jwks.json", fp.jwks)
	mux.HandleFunc("/token", fp.token)
	fp.server = httptest.NewServer(mux)
	t.Cleanup(fp.server.Close)
	return fp
}

func (f *fakeProvider) issuer() string { return f.server.URL }

func (f *fakeProvider) discovery(w http.ResponseWriter, r *http.Request) {
	iss := f.server.URL
	_ = json.NewEncoder(w).Encode(map[string]any{
		"issuer":                                iss,
		"authorization_endpoint":                iss + "/authorize",
		"token_endpoint":                        iss + "/token",
		"userinfo_endpoint":                     iss + "/userinfo",
		"revocation_endpoint":                   iss + "/revoke",
		"jwks_uri":                              iss + "/jwks.json",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none", "client_secret_basic"},
	})
}

func (f *fakeProvider) jwks(w http.ResponseWriter, r *http.Request) {
	pub := &f.key.PublicKey
	_ = json.NewEncoder(w).Encode(map[string]any{
		"keys": []map[string]any{{
			"kty": "RSA",
			"use": "sig",
			"alg": "RS256",
			"kid": f.kid,
			"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
		}},
	})
}

// token issues a signed ID token + opaque access/refresh tokens.
func (f *fakeProvider) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	// PKCE: require a code_verifier (S256) so the SDK's wiring is exercised.
	if r.Form.Get("code_verifier") == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"missing code_verifier"}`))
		return
	}
	now := time.Now()
	claims := jwt.Claims{
		Issuer:   f.server.URL,
		Subject:  f.sub,
		Audience: jwt.Audience{"test-client"},
		IssuedAt: jwt.NewNumericDate(now),
		Expiry:   jwt.NewNumericDate(now.Add(time.Hour)),
	}
	extra := map[string]any{
		"zeal_account_id":                f.accountID,
		"zeal_persona_name":              f.name,
		"zeal_persona_identity_verified": f.identityVerified,
		"nonce":                          f.nonce,
	}
	if f.identity != nil {
		extra["zeal_persona_identity"] = *f.identity
	}

	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: f.key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", f.kid))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	signed, err := jwt.Signed(signer).Claims(claims).Claims(extra).Serialize()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token":  "opaque-access-token",
		"token_type":    "Bearer",
		"expires_in":    900,
		"refresh_token": "opaque-refresh-token",
		"id_token":      signed,
	})
}

// newTestClient builds a Client against the fake provider.
func newTestClient(t *testing.T, fp *fakeProvider) *Client {
	t.Helper()
	c, err := New(context.Background(), Config{
		Issuer:      fp.issuer(),
		ClientID:    "test-client",
		RedirectURI: "http://localhost/auth/callback",
		Now:         time.Now,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}
