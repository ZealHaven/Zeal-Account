package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/model"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/repository"
)

// GoogleProfile is the verified upstream identity Google gives us after an
// authorization-code exchange. Subject is stable; email is PII.
type GoogleProfile struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
}

// GoogleVerifier turns an authorization code into a profile. The real Google
// OIDC client implements this; tests inject a fake.
type GoogleVerifier interface {
	Verify(ctx context.Context, code, verifier, nonce string) (GoogleProfile, error)
}

var (
	ErrGoogleSubjectRequired = errors.New("google profile has no subject")
	ErrGoogleAlreadyLinked   = errors.New("google is already linked to this account")
	// ErrGoogleEmailUnverified means Google did not assert the email as
	// verified, so it cannot back an account identity or a link.
	ErrGoogleEmailUnverified = errors.New("google did not verify this email address")
)

// GoogleResult describes the outcome of a sign-in.
type GoogleResult struct {
	Account    model.Account
	Identities []model.AccountIdentity
	IsNew      bool
	// RecoveryCodes are plaintext, returned once for a brand-new account.
	RecoveryCodes []string
}

// Google owns the account-level decisions for upstream sign-in.
type Google struct {
	accounts    *repository.Account
	authMethods *repository.AuthMethod
	claims      *repository.IdentityClaim
	recovery    *repository.RecoveryCode
}

func NewGoogle(accounts *repository.Account, authMethods *repository.AuthMethod, claims *repository.IdentityClaim, recovery *repository.RecoveryCode) *Google {
	return &Google{accounts: accounts, authMethods: authMethods, claims: claims, recovery: recovery}
}

// Login resolves an upstream profile to an account:
//   - known (google, sub) → sign in;
//   - new sub + verified email owned by another account → sign in to THAT
//     account and attach the method (no second account for the same email);
//   - otherwise → create an account (derived username, recovery codes),
//     attach the method, and claim/verify the email identity.
func (s *Google) Login(ctx context.Context, profile GoogleProfile) (GoogleResult, error) {
	if profile.Subject == "" {
		return GoogleResult{}, ErrGoogleSubjectRequired
	}
	profile.Email = repository.NormalizeIdentity(profile.Email)
	verified := profile.EmailVerified && profile.Email != ""

	method, err := s.authMethods.FindBySubject(ctx, "google", profile.Subject)
	if err == nil {
		if err := s.authMethods.Touch(ctx, method.ID); err != nil {
			return GoogleResult{}, err
		}
		acct, err := s.accounts.Get(ctx, method.AccountID)
		if err != nil {
			return GoogleResult{}, err
		}
		return s.result(ctx, acct, false, nil)
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return GoogleResult{}, err
	}

	if verified {
		identity, err := s.claims.FindVerifiedByValue(ctx, profile.Email)
		if err == nil {
			acct, err := s.accounts.Get(ctx, identity.AccountID)
			if err != nil {
				return GoogleResult{}, err
			}
			if _, err := s.attach(ctx, acct.ID, profile, verified); err != nil {
				return GoogleResult{}, err
			}
			return s.result(ctx, acct, false, nil)
		}
		if !errors.Is(err, repository.ErrNotFound) {
			return GoogleResult{}, err
		}
	}

	acct, codes, err := s.createAccount(ctx, profile)
	if err != nil {
		return GoogleResult{}, err
	}
	method, err = s.attach(ctx, acct.ID, profile, verified)
	if err != nil {
		return GoogleResult{}, err
	}
	if verified {
		if _, err := s.claims.VerifyByProvider(ctx, profile.Email, acct.ID, method.ID); err != nil {
			return GoogleResult{}, err
		}
	}
	// An unverified Google email does not create an identity row: provider
	// identities are verified by the provider, never left pending. The email
	// stays on the auth method for display only.
	return s.result(ctx, acct, true, codes)
}

// Link attaches Google to an already authenticated account. Never called from
// an unauthenticated sign-in callback.
func (s *Google) Link(ctx context.Context, accountID uuid.UUID, profile GoogleProfile) error {
	if profile.Subject == "" {
		return ErrGoogleSubjectRequired
	}
	profile.Email = repository.NormalizeIdentity(profile.Email)
	if !profile.EmailVerified || profile.Email == "" {
		return ErrGoogleEmailUnverified
	}
	linked, err := s.authMethods.HasProvider(ctx, accountID, "google")
	if err != nil {
		return err
	}
	if linked {
		return ErrGoogleAlreadyLinked
	}
	method, err := s.attach(ctx, accountID, profile, true)
	if err != nil {
		return err
	}
	_, err = s.claims.VerifyByProvider(ctx, profile.Email, accountID, method.ID)
	return err
} // ListMethods returns the account's sign-in methods (settings display).
func (s *Google) ListMethods(ctx context.Context, accountID uuid.UUID) ([]model.AuthMethod, error) {
	methods, err := s.authMethods.ListByAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if methods == nil {
		methods = []model.AuthMethod{}
	}
	return methods, nil
}

// attach records the upstream subject as a sign-in method for accountID.
func (s *Google) attach(ctx context.Context, accountID uuid.UUID, profile GoogleProfile, verified bool) (model.AuthMethod, error) {
	var email *string
	if profile.Email != "" {
		email = &profile.Email
	}
	method, err := s.authMethods.Create(ctx, accountID, "google", profile.Subject, email, verified)
	if err != nil {
		if errors.Is(err, repository.ErrConflict) {
			// Another request linked this subject first — treat it as a
			// login rather than failing the user.
			existing, findErr := s.authMethods.FindBySubject(ctx, "google", profile.Subject)
			if findErr == nil && existing.AccountID == accountID {
				return existing, nil
			}
			return model.AuthMethod{}, repository.ErrConflict
		}
		return model.AuthMethod{}, err
	}
	return method, nil
}

// createAccount derives a unique username from the profile and issues the
// account's first recovery codes. The codes are returned plaintext once; only
// their hashes are stored. This matters for Google-only accounts: recovery
// codes are how they regain access if the provider account is lost.
func (s *Google) createAccount(ctx context.Context, profile GoogleProfile) (model.Account, []string, error) {
	base := usernameBase(profile)
	for n := 1; n <= 99; n++ {
		candidate := base
		if n > 1 {
			suffix := strconv.Itoa(n)
			if len(base)+len(suffix) > 32 {
				candidate = base[:32-len(suffix)] + suffix
			} else {
				candidate = base + suffix
			}
		}
		acct, err := s.accounts.Create(ctx, candidate, "")
		if err == nil {
			codes, hashes, err := generateRecoveryCodes(recoveryCodeCount)
			if err != nil {
				return model.Account{}, nil, err
			}
			if err := s.recovery.ReplaceForAccount(ctx, acct.ID, hashes); err != nil {
				return model.Account{}, nil, err
			}
			return acct, codes, nil
		}
		if !errors.Is(err, repository.ErrConflict) {
			return model.Account{}, nil, err
		}
	}
	return model.Account{}, nil, fmt.Errorf("google signup: could not derive a unique username")
}

// usernameBase produces a valid, lowercase username stem. Pure function.
func usernameBase(profile GoogleProfile) string {
	raw := profile.Email
	if i := strings.IndexByte(raw, '@'); i > 0 {
		raw = raw[:i]
	}
	if raw == "" {
		raw = profile.Name
	}
	if raw == "" {
		raw = profile.Subject
	}
	var b strings.Builder
	for _, r := range strings.ToLower(raw) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	u := strings.Trim(b.String(), ".-_")
	if len(u) > 32 {
		u = strings.Trim(u[:32], ".-_")
	}
	if len(u) < 3 {
		u = "user" + u
	}
	if len(u) > 32 {
		u = u[:32]
	}
	return u
}

func (s *Google) result(ctx context.Context, acct model.Account, isNew bool, codes []string) (GoogleResult, error) {
	identities, err := s.claims.ListByAccount(ctx, acct.ID)
	if err != nil {
		return GoogleResult{}, err
	}
	if identities == nil {
		identities = []model.AccountIdentity{}
	}
	return GoogleResult{Account: acct, Identities: identities, IsNew: isNew, RecoveryCodes: codes}, nil
}
