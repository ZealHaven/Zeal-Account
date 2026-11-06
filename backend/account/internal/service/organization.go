package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"account/backend/account/internal/model"
	"account/backend/account/internal/repository"
)

// Org errors.
var (
	ErrOrgNotFound      = errors.New("organization not found")
	ErrOrgForbidden     = errors.New("not a member of this organization")
	ErrOrgNotSuperadmin = errors.New("superadmin role required")
	ErrOrgConflict      = errors.New("organization name already taken")
	ErrLastSuperadmin   = errors.New("cannot remove or demote the last superadmin")
	ErrMemberNotFound   = errors.New("member not found")
	ErrAppNotFound      = errors.New("app not found")
	ErrAppConflict      = errors.New("app id already taken")
	ErrInvalidOrgName   = errors.New("organization name is required (1-80 chars)")
	ErrInvalidAppName   = errors.New("app name is required (1-80 chars)")
	ErrInvalidClientID  = errors.New("app id must be 1-64 chars: letters, digits, dash, underscore")
)

var clientIDRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// OrganizationService handles organization, membership, and app management.
type OrganizationService struct {
	orgs     *repository.Organization
	accounts *repository.Account
	clients  *repository.Client
}

func NewOrganizationService(orgs *repository.Organization, accounts *repository.Account, clients *repository.Client) *OrganizationService {
	return &OrganizationService{orgs: orgs, accounts: accounts, clients: clients}
}

func (s *OrganizationService) CreateOrg(ctx context.Context, accountID uuid.UUID, name string) (model.Organization, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return model.Organization{}, ErrInvalidOrgName
	}
	org, err := s.orgs.Create(ctx, name, &accountID)
	if err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return model.Organization{}, ErrOrgConflict
		}
		return model.Organization{}, err
	}
	if err := s.orgs.AddMember(ctx, org.ID, accountID, "superadmin"); err != nil {
		return model.Organization{}, err
	}
	return org, nil
}

func (s *OrganizationService) ListOrgs(ctx context.Context, accountID uuid.UUID) ([]model.Organization, error) {
	return s.orgs.ListByAccount(ctx, accountID)
}

func (s *OrganizationService) GetOrg(ctx context.Context, accountID, orgID uuid.UUID) (model.Organization, error) {
	if _, err := s.orgs.GetMember(ctx, orgID, accountID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Organization{}, ErrOrgForbidden
		}
		return model.Organization{}, err
	}
	return s.orgs.Get(ctx, orgID)
}

func (s *OrganizationService) UpdateOrg(ctx context.Context, accountID, orgID uuid.UUID, name string) (model.Organization, error) {
	if err := s.requireSuperadmin(ctx, accountID, orgID); err != nil {
		return model.Organization{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return model.Organization{}, ErrInvalidOrgName
	}
	if err := s.orgs.UpdateName(ctx, orgID, name); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return model.Organization{}, ErrOrgConflict
		}
		if errors.Is(err, repository.ErrNotFound) {
			return model.Organization{}, ErrOrgNotFound
		}
		return model.Organization{}, err
	}
	return s.orgs.Get(ctx, orgID)
}

func (s *OrganizationService) ListMembers(ctx context.Context, accountID, orgID uuid.UUID) ([]model.OrgMember, error) {
	if _, err := s.orgs.GetMember(ctx, orgID, accountID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrOrgForbidden
		}
		return nil, err
	}
	return s.orgs.ListMembers(ctx, orgID)
}

func (s *OrganizationService) AddMember(ctx context.Context, accountID, orgID uuid.UUID, username, role string) (model.OrgMember, error) {
	if err := s.requireSuperadmin(ctx, accountID, orgID); err != nil {
		return model.OrgMember{}, err
	}
	if role != "superadmin" && role != "member" {
		role = "member"
	}
	acct, err := s.accounts.GetByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.OrgMember{}, repository.ErrNotFound
		}
		return model.OrgMember{}, err
	}
	if err := s.orgs.AddMember(ctx, orgID, acct.ID, role); err != nil {
		return model.OrgMember{}, err
	}
	return s.orgs.GetMember(ctx, orgID, acct.ID)
}

func (s *OrganizationService) UpdateMemberRole(ctx context.Context, accountID, orgID, targetAccountID uuid.UUID, role string) error {
	if err := s.requireSuperadmin(ctx, accountID, orgID); err != nil {
		return err
	}
	if role != "superadmin" && role != "member" {
		return errors.New("invalid role")
	}
	if role == "member" {
		// prevent demoting last superadmin
		mem, err := s.orgs.GetMember(ctx, orgID, targetAccountID)
		if err != nil {
			return err
		}
		if mem.Role == "superadmin" {
			n, err := s.orgs.CountSuperadmins(ctx, orgID)
			if err != nil {
				return err
			}
			if n <= 1 {
				return ErrLastSuperadmin
			}
		}
	}
	return s.orgs.UpdateMemberRole(ctx, orgID, targetAccountID, role)
}

func (s *OrganizationService) RemoveMember(ctx context.Context, accountID, orgID, targetAccountID uuid.UUID) error {
	if err := s.requireSuperadmin(ctx, accountID, orgID); err != nil {
		return err
	}
	mem, err := s.orgs.GetMember(ctx, orgID, targetAccountID)
	if err != nil {
		return err
	}
	if mem.Role == "superadmin" {
		n, err := s.orgs.CountSuperadmins(ctx, orgID)
		if err != nil {
			return err
		}
		if n <= 1 {
			return ErrLastSuperadmin
		}
	}
	return s.orgs.RemoveMember(ctx, orgID, targetAccountID)
}

// Apps
func (s *OrganizationService) ListApps(ctx context.Context, accountID, orgID uuid.UUID) ([]model.OrgApp, error) {
	if _, err := s.orgs.GetMember(ctx, orgID, accountID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrOrgForbidden
		}
		return nil, err
	}
	return s.clients.ListByOrg(ctx, orgID)
}

func (s *OrganizationService) GetApp(ctx context.Context, accountID, orgID uuid.UUID, clientID string) (model.OrgApp, error) {
	if _, err := s.orgs.GetMember(ctx, orgID, accountID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.OrgApp{}, ErrOrgForbidden
		}
		return model.OrgApp{}, err
	}
	app, err := s.clients.Get(ctx, clientID)
	if err != nil {
		return model.OrgApp{}, err
	}
	if app.OrgID == nil || *app.OrgID != orgID {
		return model.OrgApp{}, ErrAppNotFound
	}
	return app, nil
}

type CreateAppResult struct {
	App          model.OrgApp
	ClientSecret string // plaintext, only for confidential clients, shown once
}

func (s *OrganizationService) CreateApp(ctx context.Context, accountID, orgID uuid.UUID, id, name string, isPublic bool, scopes []string, redirectURIs []string) (CreateAppResult, error) {
	if err := s.requireSuperadmin(ctx, accountID, orgID); err != nil {
		return CreateAppResult{}, err
	}
	id = strings.TrimSpace(id)
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return CreateAppResult{}, ErrInvalidAppName
	}
	if id == "" {
		// generate
		b := make([]byte, 8)
		if _, err := rand.Read(b); err != nil {
			return CreateAppResult{}, err
		}
		id = "app-" + base64.RawURLEncoding.EncodeToString(b)
	}
	if !clientIDRe.MatchString(id) {
		return CreateAppResult{}, ErrInvalidClientID
	}
	if len(redirectURIs) == 0 {
		return CreateAppResult{}, errors.New("at least one redirect URI is required")
	}
	if scopes == nil {
		scopes = []string{"openid", "profile"}
	}
	var secretHash *string
	var plaintext string
	if !isPublic {
		sec, err := randomSecret()
		if err != nil {
			return CreateAppResult{}, err
		}
		plaintext = sec
		h, err := bcrypt.GenerateFromPassword([]byte(sec), 12)
		if err != nil {
			return CreateAppResult{}, err
		}
		hs := string(h)
		secretHash = &hs
	}
	app, err := s.clients.Create(ctx, &orgID, id, name, isPublic, scopes, redirectURIs, secretHash)
	if err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return CreateAppResult{}, ErrAppConflict
		}
		return CreateAppResult{}, err
	}
	return CreateAppResult{App: app, ClientSecret: plaintext}, nil
}

func (s *OrganizationService) UpdateApp(ctx context.Context, accountID, orgID uuid.UUID, clientID, name, status string, scopes []string, redirectURIs []string) (model.OrgApp, error) {
	if err := s.requireSuperadmin(ctx, accountID, orgID); err != nil {
		return model.OrgApp{}, err
	}
	app, err := s.clients.Get(ctx, clientID)
	if err != nil {
		return model.OrgApp{}, err
	}
	if app.OrgID == nil || *app.OrgID != orgID {
		return model.OrgApp{}, ErrAppNotFound
	}
	if status != "" && status != "active" && status != "disabled" {
		return model.OrgApp{}, errors.New("invalid status")
	}
	if err := s.clients.Update(ctx, clientID, name, status, scopes, redirectURIs); err != nil {
		return model.OrgApp{}, err
	}
	return s.clients.Get(ctx, clientID)
}

func (s *OrganizationService) RegenerateAppSecret(ctx context.Context, accountID, orgID uuid.UUID, clientID string) (string, error) {
	if err := s.requireSuperadmin(ctx, accountID, orgID); err != nil {
		return "", err
	}
	app, err := s.clients.Get(ctx, clientID)
	if err != nil {
		return "", err
	}
	if app.OrgID == nil || *app.OrgID != orgID {
		return "", ErrAppNotFound
	}
	if app.IsPublic {
		return "", errors.New("public clients have no secret")
	}
	sec, err := randomSecret()
	if err != nil {
		return "", err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(sec), 12)
	if err != nil {
		return "", err
	}
	if err := s.clients.UpdateSecret(ctx, clientID, string(h)); err != nil {
		return "", err
	}
	return sec, nil
}

func (s *OrganizationService) DeleteApp(ctx context.Context, accountID, orgID uuid.UUID, clientID string) error {
	if err := s.requireSuperadmin(ctx, accountID, orgID); err != nil {
		return err
	}
	app, err := s.clients.Get(ctx, clientID)
	if err != nil {
		return err
	}
	if app.OrgID == nil || *app.OrgID != orgID {
		return ErrAppNotFound
	}
	return s.clients.Delete(ctx, clientID)
}

func (s *OrganizationService) AssignClientToOrg(ctx context.Context, accountID, orgID uuid.UUID, clientID string) error {
	if err := s.requireSuperadmin(ctx, accountID, orgID); err != nil {
		return err
	}
	return s.clients.SetOrg(ctx, clientID, &orgID)
}

func (s *OrganizationService) requireSuperadmin(ctx context.Context, accountID, orgID uuid.UUID) error {
	mem, err := s.orgs.GetMember(ctx, orgID, accountID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrOrgForbidden
		}
		return err
	}
	if mem.Role != "superadmin" {
		return ErrOrgNotSuperadmin
	}
	// ensure org exists
	if _, err := s.orgs.Get(ctx, orgID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrOrgNotFound
		}
		return err
	}
	return nil
}

func randomSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
