package attempts

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// The workspace an attempt is worked in (page-breadcrumbs design.md Decisions 6, 9, 10): set at start
// or later by the learner, read back only by the learner, dropped when the workspace is deleted.

var errUnknownWorkspace = &codedError{http.StatusBadRequest, "unknown_workspace", "workspace: no such workspace of yours"}

// ownWorkspace resolves ref ("<owner>/<name>") to a workspace of user's, else errUnknownWorkspace.
func (s *Service) ownWorkspace(ctx context.Context, user *identity.User, ref string) (uuid.UUID, error) {
	id, err := s.Repos.OwnWorkspace(ctx, user.ID, ref)
	if errors.Is(err, repos.ErrNotFound) {
		return uuid.Nil, errUnknownWorkspace
	}
	return id, err
}

// SetWorkspace links actor's own attempt id to the workspace ref, replacing a link it had.
func (s *Service) SetWorkspace(ctx context.Context, actor *identity.User, id uuid.UUID, ref string) error {
	ws, err := s.ownWorkspace(ctx, actor, ref)
	if err != nil {
		return err
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		l, err := s.learnerTx(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE attempts SET workspace_id = ? WHERE id = ?`, ws, id).Error; err != nil {
			return err
		}
		return publish(ctx, tx, "attempt.updated", actor.ID, &l.KataRepo, map[string]any{"attempt": id})
	})
}

// WorkspaceHandler: PUT /api/v1/attempts/{id}/workspace with {"workspace":"<owner>/<name>"}; the
// attempt's detail.
func (h *Handlers) WorkspaceHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Workspace string `json:"workspace"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if req.Workspace == "" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "workspace: required, as <owner>/<name>")
		return
	}
	u, _ := identity.UserFrom(r.Context())
	if fail(w, h.S.SetWorkspace(r.Context(), u, id, req.Workspace)) {
		return
	}
	d, err := h.detail(r, id)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusOK, d)
	}
}
