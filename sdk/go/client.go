package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"sync"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Client is a Zeal Account OIDC client. It performs OIDC discovery, then
// drives the authorization-code + PKCE (S256) flow and validates tokens.
//
// Build it once at startup and share it:
//
//	c, err := account.New(ctx, account.Config{
//	    Issuer:       "http://localhost:8082",
//	    ClientID:     "connect",
//	    ClientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
//	    RedirectURI:  "http://localhost:8190/auth/callback",
//	})
//
// Use New instead of NewLazy when you want misconfiguration to fail at
// boot; use NewLazy when the service must start even if the identity
// provider is temporarily unreachable (discovery then happens on first
// use and retries after transient failures).
type Client struct {
	cfg      Config
	mu       sync.Mutex
	inited   bool
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	oauth2   *oauth2.Config
}

// New performs OIDC discovery against cfg.Issuer eagerly and returns a
// ready Client. It fails fast if the issuer is unreachable or not an OIDC
// provider, so misconfiguration surfaces at boot, not at first login.
func New(ctx context.Context, cfg Config) (*Client, error) {
	c, err := newClient(cfg)
	if err != nil {
		return nil, err
	}
	if err := c.ensureInit(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// NewLazy validates cfg but defers discovery to the first use, so a
// service can boot while Zeal Account is down. Discovery errors are not
// cached — a transient outage retries on the next call.
func NewLazy(cfg Config) (*Client, error) {
	return newClient(cfg)
}

// newClient validates config and returns an uninitialized Client.
func newClient(cfg Config) (*Client, error) {
	cfg.defaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Client{cfg: cfg}, nil
}

// ensureInit performs discovery once (guarded by c.mu). Errors are not
// persisted, so the next call retries.
func (c *Client) ensureInit(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inited {
		return nil
	}
	// Discovery via go-oidc (fetches /.well-known/openid-configuration).
	provider, err := oidc.NewProvider(ctx, c.cfg.Issuer)
	if err != nil {
		return fmt.Errorf("account: discovery failed for %s: %w", c.cfg.Issuer, err)
	}
	c.provider = provider
	c.verifier = provider.Verifier(&oidc.Config{ClientID: c.cfg.ClientID})
	c.oauth2 = &oauth2.Config{
		ClientID:     c.cfg.ClientID,
		ClientSecret: c.cfg.ClientSecret,
		RedirectURL:  c.cfg.RedirectURI,
		Endpoint:     provider.Endpoint(),
		Scopes:       c.cfg.Scopes,
	}
	// Public clients (no secret) must send client_id in the body with no
	// Authorization header — fosite expects `none` auth for them. InParams
	// forces that; confidential clients keep the default Basic header.
	if c.cfg.ClientSecret == "" {
		c.oauth2.Endpoint.AuthStyle = oauth2.AuthStyleInParams
	}
	c.inited = true
	return nil
}

// Flow is the server-side state of one in-flight login. Generate it with
// Client.LoginURL, persist it (Redis/session — it is single-use), and
// present it back to Client.HandleCallback. It carries the PKCE verifier,
// which is a credential: never ship it to the browser.
type Flow struct {
	// State binds the callback to this login (CSRF/replay protection).
	State string
	// Nonce is echoed in the ID token (replay protection).
	Nonce string
	// Verifier is the PKCE code_verifier (secret; server-side only).
	Verifier string
	// Next is where to send the browser after a successful callback (the
	// BFF's return-to path). It is validated against open redirects at
	// callback time; empty means "/".
	Next string
}

// LoginURL starts a login. It generates state + nonce + a PKCE S256
// verifier, and returns:
//
//   - authURL: the /authorize URL to redirect the browser to,
//   - flow:    the state to persist server-side and pass to HandleCallback.
//
// opts may add extra authorize params (e.g. account.SelectAccount() to
// force the persona picker).
func (c *Client) LoginURL(ctx context.Context, opts ...AuthCodeOption) (authURL string, flow *Flow, err error) {
	if err := c.ensureInit(ctx); err != nil {
		return "", nil, err
	}
	state, err := randomString(32)
	if err != nil {
		return "", nil, err
	}
	nonce, err := randomString(32)
	if err != nil {
		return "", nil, err
	}
	verifier, err := randomString(64)
	if err != nil {
		return "", nil, err
	}
	flow = &Flow{State: state, Nonce: nonce, Verifier: verifier}

	challenge := s256Challenge(verifier)
	u := c.oauth2.AuthCodeURL(state,
		oidc.Nonce(nonce),
		oauth2.SetAuthURLParam("code_challenge", challenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	)
	for _, o := range opts {
		u = o(u)
	}
	return u, flow, nil
}

// AuthCodeOption adds a parameter to the /authorize URL.
type AuthCodeOption func(u string) string

// SelectAccount forces the persona picker (prompt=select_account). Without
// it, the first authorization per (account, client) shows the picker and
// later logins reuse the saved default.
func SelectAccount() AuthCodeOption {
	return func(u string) string { return addParam(u, "prompt", "select_account") }
}

// addParam appends/sets a query parameter on an absolute URL.
func addParam(rawURL, key, val string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := u.Query()
	q.Set(key, val)
	u.RawQuery = q.Encode()
	return u.String()
}

// s256Challenge computes the PKCE S256 challenge: BASE64URL(SHA256(verifier)).
func s256Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// randomString returns n bytes of CSPRNG randomness, base64url-encoded
// (unpadded). n=32 gives a 256-bit state/nonce; n=64 a 512-bit verifier
// (well above the 43-byte PKCE minimum).
func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("account: rand: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
