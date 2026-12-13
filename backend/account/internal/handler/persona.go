package handler

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/model"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/service"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/session"
)

// Persona exposes persona CRUD for the logged-in account.
type Persona struct {
	svc      *service.Account
	sessions *session.Store
	log      *slog.Logger
}

// NewPersona wires the handler.
func NewPersona(svc *service.Account, sessions *session.Store, log *slog.Logger) *Persona {
	return &Persona{svc: svc, sessions: sessions, log: log}
}

// resolve returns the session's account ID or writes 401.
func (h *Persona) resolve(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	acctID, err := h.sessions.Account(r.Context(), r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not authenticated"})
		return uuid.Nil, false
	}
	return acctID, true
}

type personaBody struct {
	Name *string `json:"name"`
	// Identity is rejected: identities are created/verified in Settings, and a
	// persona may only point at one via identity_id.
	Identity    *string `json:"identity"`
	IdentityID  *string `json:"identity_id"`
	Description *string `json:"description"`
}

// identityRef parses a persona identity pointer. Absent means "leave
// unchanged" (or "none" on create); an empty string explicitly clears it.
func identityRef(s *string) (id *uuid.UUID, present bool, ok bool) {
	if s == nil {
		return nil, false, true
	}
	if *s == "" {
		return nil, true, true
	}
	parsed, err := uuid.Parse(*s)
	if err != nil {
		return nil, true, false
	}
	return &parsed, true, true
}

// List GET /api/personas
func (h *Persona) List(w http.ResponseWriter, r *http.Request) {
	acctID, ok := h.resolve(w, r)
	if !ok {
		return
	}
	personas, err := h.svc.ListPersonas(r.Context(), acctID)
	if err != nil {
		h.log.Error("list personas", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if personas == nil {
		personas = []model.Persona{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"personas": personas})
}

// Create POST /api/personas
func (h *Persona) Create(w http.ResponseWriter, r *http.Request) {
	acctID, ok := h.resolve(w, r)
	if !ok {
		return
	}
	var body personaBody
	if err := decode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if body.Name == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": service.ErrInvalidName.Error()})
		return
	}
	if body.Identity != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identities are managed in Settings; use identity_id"})
		return
	}
	identityID, _, ok := identityRef(body.IdentityID)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid identity_id"})
		return
	}
	p, err := h.svc.CreatePersona(r.Context(), acctID, *body.Name, body.Description, identityID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

// Update PATCH /api/personas/{id}
func (h *Persona) Update(w http.ResponseWriter, r *http.Request) {
	acctID, ok := h.resolve(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	var body personaBody
	if err := decode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if body.Identity != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identities are managed in Settings; use identity_id"})
		return
	}
	identityID, writeIdentityID, ok := identityRef(body.IdentityID)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid identity_id"})
		return
	}
	p, err := h.svc.UpdatePersona(r.Context(), id, acctID, body.Name, body.Description, identityID, writeIdentityID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// Delete DELETE /api/personas/{id}
func (h *Persona) Delete(w http.ResponseWriter, r *http.Request) {
	acctID, ok := h.resolve(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if err := h.svc.DeletePersona(r.Context(), id, acctID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
