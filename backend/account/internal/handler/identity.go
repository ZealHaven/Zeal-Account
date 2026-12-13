package handler

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/mailer"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/service"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/session"
)

// Identity handles the email-OTP verification of a persona's identity.
type Identity struct {
	svc      *service.Account
	sessions *session.Store
	mailer   *mailer.Mailer
	log      *slog.Logger
}

// NewIdentity wires the handler.
func NewIdentity(svc *service.Account, sessions *session.Store, m *mailer.Mailer, log *slog.Logger) *Identity {
	return &Identity{svc: svc, sessions: sessions, mailer: m, log: log}
}

func (h *Identity) accountID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	acctID, err := h.sessions.Account(r.Context(), r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not authenticated"})
		return uuid.Nil, false
	}
	return acctID, true
}

// Add POST /api/me/identities — claim an account-owned identity (pending).
func (h *Identity) Add(w http.ResponseWriter, r *http.Request) {
	acctID, ok := h.accountID(w, r)
	if !ok {
		return
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := decode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	identity, err := h.svc.CreateIdentity(r.Context(), acctID, body.Value)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, identity)
}

// Delete DELETE /api/me/identities/{id} — remove an account-owned identity.
func (h *Identity) Delete(w http.ResponseWriter, r *http.Request) {
	acctID, ok := h.accountID(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if err := h.svc.DeleteIdentity(r.Context(), acctID, id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RequestByID POST /api/me/identities/{id}/verify — send an OTP email.
func (h *Identity) RequestByID(w http.ResponseWriter, r *http.Request) {
	acctID, ok := h.accountID(w, r)
	if !ok {
		return
	}
	identityID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	code, to, err := h.svc.RequestIdentityOTPByID(r.Context(), acctID, identityID)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.mailer.SendVerificationCode(r.Context(), to, code); err != nil {
		h.log.Error("send otp", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not send verification code"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "code sent"})
}

// ConfirmByID POST /api/me/identities/{id}/confirm — check the OTP.
func (h *Identity) ConfirmByID(w http.ResponseWriter, r *http.Request) {
	acctID, ok := h.accountID(w, r)
	if !ok {
		return
	}
	identityID, ok := pathID(r, "id")
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := decode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	ev, err := h.svc.ConfirmIdentityOTPByID(r.Context(), acctID, identityID, body.Code)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":           "verified",
		"evicted_accounts": ev.AccountsNotified,
		"cleared_personas": ev.PersonasCleared,
	})
}
