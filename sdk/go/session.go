package account

import "time"

// Session is the result of a successful login: the Persona plus the token
// set. Persist it server-side (Redis) keyed by an opaque session id in an
// HttpOnly cookie — never expose the tokens to the browser (BFF model).
type Session struct {
	Persona      Persona   `json:"persona"`
	AccessToken  string    `json:"-"`
	IDToken      string    `json:"-"`
	RefreshToken string    `json:"-"` // opaque; send to /token only
	TokenType    string    `json:"tokenType,omitempty"`
	Expiry       time.Time `json:"expiry,omitempty"`
}

// AccessExpired reports whether the access token is expired (with a small
// safety margin so a request isn't sent with a token that expires in
// transit). Refresh proactively when this is true.
func (s *Session) AccessExpired(now time.Time) bool {
	if s.Expiry.IsZero() {
		return false
	}
	return !now.Before(s.Expiry.Add(-30 * time.Second))
}
