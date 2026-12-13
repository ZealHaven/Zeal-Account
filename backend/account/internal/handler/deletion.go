package handler

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/service"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/session"
)

// Deletion exposes the self-service account deletion endpoint.
type Deletion struct {
	svc      *service.Deletion
	sessions *session.Store
	revoke   func(context.Context, uuid.UUID) error
	log      *slog.Logger
}

// NewDeletion wires the handler. revoke is the OIDC storage hook that
// invalidates every token/code belonging to the account.
func NewDeletion(svc *service.Deletion, sessions *session.Store, revoke func(context.Context, uuid.UUID) error, log *slog.Logger) *Deletion {
	return &Deletion{svc: svc, sessions: sessions, revoke: revoke, log: log}
}

// DeleteAccount DELETE /api/me — soft-deletes the caller's account after
// an exact-username confirmation, then logs it out everywhere.
func (h *Deletion) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	id, err := h.sessions.Account(r.Context(), r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not authenticated"})
		return
	}
	var body struct {
		Confirmation string `json:"confirmation"`
	}
	if err := decode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	purgeAt, err := h.svc.Request(r.Context(), id, body.Confirmation)
	if err != nil {
		writeError(w, err)
		return
	}
	// Cleanup is best effort: a failure must not strand the user in a
	// half-deleted state (the session is gone from the DB already, and the
	// defense-in-depth token check keeps any leftover token unusable).
	if err := h.sessions.DestroyAll(r.Context(), id); err != nil {
		h.log.Error("destroy all sessions", "err", err)
	}
	if err := h.sessions.Destroy(w, r.Context(), r); err != nil {
		h.log.Error("destroy session", "err", err)
	}
	if err := h.revoke(r.Context(), id); err != nil {
		h.log.Error("revoke account tokens", "err", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"purge_at": purgeAt.Format(time.RFC3339)})
}
