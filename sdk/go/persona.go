package account

// Persona is the authenticated subject. It is the SDK's view of the
// Zeal Account contract: `sub` in every issued token is the PERSONA ID,
// and products key all authorization data off it.
//
// One login account can hold many personas; the persona (not the account)
// is what your product sees. Never assume one human == one Sub.
type Persona struct {
	// Sub is the PERSONA ID — a system-generated UUID, never reused.
	// This is your primary key for the user.
	Sub string `json:"sub"`

	// AccountID is the login account that owns the persona. Same-account
	// personas share it. Ignore unless you need account-level grouping.
	AccountID string `json:"accountId,omitempty"`

	// Name is the persona display name (refreshed at every login).
	Name string `json:"name,omitempty"`

	// Identity is the freeform identity string (e.g. an email), or nil.
	Identity *string `json:"identity,omitempty"`

	// IdentityVerified is true only if the identity was verified via
	// email OTP. Trust ONLY verified identities; unverified ones are
	// informational.
	IdentityVerified bool `json:"identityVerified"`
}

// zeal claim names carried in the ID token (first-party extension claims).
const (
	claimAccountID    = "zeal_account_id"
	claimPersonaName  = "zeal_persona_name"
	claimIdentity     = "zeal_persona_identity"
	claimIdentityVeri = "zeal_persona_identity_verified"
)

// personaFromClaims builds a Persona from raw ID-token claims. `sub` is
// the persona ID (the contract); the zeal_* claims are optional.
func personaFromClaims(claims map[string]any) Persona {
	p := Persona{Sub: asString(claims["sub"])}
	p.AccountID = asString(claims[claimAccountID])
	p.Name = asString(claims[claimPersonaName])
	if v, ok := claims[claimIdentity]; ok && v != nil {
		if s := asString(v); s != "" {
			p.Identity = &s
		}
	}
	p.IdentityVerified = asBool(claims[claimIdentityVeri])
	return p
}

// asString coerces a claim to string (claims are decoded as any).
func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// asBool coerces a claim to bool.
func asBool(v any) bool {
	b, _ := v.(bool)
	return b
}
