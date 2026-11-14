package account

import (
	"errors"
	"net/http"
	"time"
)

// Config configures a Zeal Account OIDC client.
//
// The zero value is not usable; at minimum set Issuer, ClientID and
// RedirectURI. ClientSecret is required for confidential clients and must
// be empty for public (SPA/BFF-frontend) clients — PKCE S256 is the only
// credential for those.
type Config struct {
	// Issuer is the Account front-door origin, e.g. "http://localhost:8082"
	// or "https://account.zealhaven.id". Discovery is fetched from here.
	Issuer string

	// ClientID is your product's OAuth client id (also the token `aud`).
	ClientID string

	// ClientSecret is the confidential-client secret. Leave empty for
	// public clients (no Authorization header is then sent at /token).
	ClientSecret string

	// RedirectURI must exactly match a registered redirect URI
	// (scheme, host, port, path). Fosite rejects mismatches.
	RedirectURI string

	// Scopes to request. Defaults to []string{"openid", "profile"}.
	// `{openid,profile}` is enough for first-party products.
	Scopes []string

	// HTTPClient is used for discovery, /token and /userinfo.
	// Defaults to http.DefaultClient.
	HTTPClient *http.Client

	// Now overrides the clock (tests). Defaults to time.Now.
	Now func() time.Time
}

// defaults fills optional fields.
func (c *Config) defaults() {
	if len(c.Scopes) == 0 {
		c.Scopes = []string{"openid", "profile"}
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: 15 * time.Second}
	}
	if c.Now == nil {
		c.Now = time.Now
	}
}

// Validate checks required fields.
func (c *Config) Validate() error {
	if c.Issuer == "" {
		return errors.New("account: Config.Issuer is required")
	}
	if c.ClientID == "" {
		return errors.New("account: Config.ClientID is required")
	}
	if c.RedirectURI == "" {
		return errors.New("account: Config.RedirectURI is required")
	}
	return nil
}
