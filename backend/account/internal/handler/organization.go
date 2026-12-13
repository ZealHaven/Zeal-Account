package handler

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/issuer"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/model"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/service"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/session"
)

// Organization handles org, member, and app management endpoints.
type Organization struct {
	svc         *service.OrganizationService
	sessions    *session.Store
	issuer      string
	issuerHosts issuer.Hosts
	log         *slog.Logger
}

// NewOrganization wires the handler.
func NewOrganization(svc *service.OrganizationService, sessions *session.Store, issuer string, issuerHosts issuer.Hosts, log *slog.Logger) *Organization {
	return &Organization{svc: svc, sessions: sessions, issuer: issuer, issuerHosts: issuerHosts, log: log}
}

func (h *Organization) account(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := h.sessions.Account(r.Context(), r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not authenticated"})
		return uuid.Nil, false
	}
	return id, true
}

// --- organizations ---

func (h *Organization) ListOrgs(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgs, err := h.svc.ListOrgs(r.Context(), aid)
	if err != nil {
		writeError(w, err)
		return
	}
	if orgs == nil {
		orgs = []model.Organization{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"organizations": orgs})
}

func (h *Organization) CreateOrg(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	org, err := h.svc.CreateOrg(r.Context(), aid, body.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"organization": org})
}

func (h *Organization) GetOrg(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	org, err := h.svc.GetOrg(r.Context(), aid, orgID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"organization": org})
}

func (h *Organization) UpdateOrg(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	org, err := h.svc.UpdateOrg(r.Context(), aid, orgID, body.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"organization": org})
}

// --- members ---

func (h *Organization) ListMembers(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	members, err := h.svc.ListMembers(r.Context(), aid, orgID)
	if err != nil {
		writeError(w, err)
		return
	}
	if members == nil {
		members = []model.OrgMember{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

func (h *Organization) AddMember(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	var body struct {
		Username string `json:"username"`
		Role     string `json:"role"`
	}
	if err := decode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	mem, err := h.svc.AddMember(r.Context(), aid, orgID, body.Username, body.Role)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"member": mem})
}

func (h *Organization) UpdateMember(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	targetID, ok := pathID(r, "accountId")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid account id"})
		return
	}
	var body struct {
		Role string `json:"role"`
	}
	if err := decode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if err := h.svc.UpdateMemberRole(r.Context(), aid, orgID, targetID, body.Role); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

func (h *Organization) RemoveMember(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	targetID, ok := pathID(r, "accountId")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid account id"})
		return
	}
	if err := h.svc.RemoveMember(r.Context(), aid, orgID, targetID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

// --- apps ---

func (h *Organization) ListApps(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	apps, err := h.svc.ListApps(r.Context(), aid, orgID)
	if err != nil {
		writeError(w, err)
		return
	}
	if apps == nil {
		apps = []model.OrgApp{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": apps})
}

func (h *Organization) GetApp(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	clientID := chi.URLParam(r, "clientId")
	app, err := h.svc.GetApp(r.Context(), aid, orgID, clientID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"app": app})
}

func (h *Organization) CreateApp(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	var body struct {
		ID           string   `json:"id"`
		Name         string   `json:"name"`
		IsPublic     bool     `json:"is_public"`
		Scopes       []string `json:"scopes"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := decode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	res, err := h.svc.CreateApp(r.Context(), aid, orgID, body.ID, body.Name, body.IsPublic, body.Scopes, body.RedirectURIs)
	if err != nil {
		writeError(w, err)
		return
	}
	out := map[string]any{"app": res.App}
	if res.ClientSecret != "" {
		out["client_secret"] = res.ClientSecret
	}
	writeJSON(w, http.StatusCreated, out)
}

func (h *Organization) UpdateApp(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	clientID := chi.URLParam(r, "clientId")
	var body struct {
		Name         string   `json:"name"`
		Status       string   `json:"status"`
		Scopes       []string `json:"scopes"`
		RedirectURIs []string `json:"redirect_uris"`
		IsPublic     *bool    `json:"is_public"`
	}
	if err := decode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	res, err := h.svc.UpdateApp(r.Context(), aid, orgID, clientID, body.Name, body.Status, body.Scopes, body.RedirectURIs, body.IsPublic)
	if err != nil {
		writeError(w, err)
		return
	}
	out := map[string]any{"app": res.App}
	if res.ClientSecret != "" {
		// Converting to confidential: mint a fresh secret, shown once.
		out["client_secret"] = res.ClientSecret
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Organization) RegenerateSecret(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	clientID := chi.URLParam(r, "clientId")
	sec, err := h.svc.RegenerateAppSecret(r.Context(), aid, orgID, clientID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"client_secret": sec})
}

func (h *Organization) DeleteApp(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	clientID := chi.URLParam(r, "clientId")
	if err := h.svc.DeleteApp(r.Context(), aid, orgID, clientID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

func (h *Organization) AssignClient(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	var body struct {
		ClientID string `json:"client_id"`
	}
	if err := decode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if err := h.svc.AssignClientToOrg(r.Context(), aid, orgID, body.ClientID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

// --- oidc info ---

func (h *Organization) OIDCInfo(w http.ResponseWriter, r *http.Request) {
	aid, ok := h.account(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid org id"})
		return
	}
	if _, err := h.svc.GetOrg(r.Context(), aid, orgID); err != nil {
		writeError(w, err)
		return
	}
	// discovery subset, resolved per-request like the OIDC endpoints
	iss := issuer.ResolveWithHosts(r, h.issuer, h.issuerHosts)
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                 iss,
		"authorization_endpoint": iss + "/authorize",
		"token_endpoint":         iss + "/token",
		"userinfo_endpoint":      iss + "/userinfo",
		"jwks_uri":               iss + "/.well-known/jwks.json",
	})
}
