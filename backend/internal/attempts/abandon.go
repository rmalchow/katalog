package attempts

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// errHasSubmissions: an attempt with a submission can only be abandoned, not deleted
// (attempt-abandon design.md Decision 1).
var errHasSubmissions = &codedError{status: http.StatusConflict, code: "attempt_submitted",
	msg: "the attempt has submissions and cannot be deleted; abandon it to hide it instead"}

// learnerTx loads attempt id locked FOR UPDATE through tx and checks that actor is its learner:
// ErrNotFound when it does not exist or actor may not read it, ErrForbidden for anyone else. The row
// lock serialises it with Submit, which locks the same row.
func (s *Service) learnerTx(ctx context.Context, tx *gorm.DB, actor *identity.User, id uuid.UUID) (*loaded, error) {
	l, err := s.load(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if !repos.CanRead(actor, &l.Repo) {
		return nil, ErrNotFound
	}
	if !l.isLearner(actor.ID) {
		return nil, ErrForbidden
	}
	return l, nil
}

// Delete deletes actor's attempt id completely: its repository row and storage (repos.Service.Delete,
// as for workspaces and draft katas), the attempt row (cascading from the repository), the links of
// questionnaires to it (set to NULL by the schema) and every notification about it. Only an attempt
// without submissions can be deleted: no review, review request or platform review job can exist
// without one, so there is nothing else to remove. The learner and the kata's writers get
// attempt.deleted on commit. Errors: ErrNotFound, ErrForbidden, errHasSubmissions,
// repos.ErrGitUnavailable (storage not removed; the attempt stays).
func (s *Service) Delete(ctx context.Context, actor *identity.User, id uuid.UUID) error {
	err := s.Repos.Delete(ctx, id, func(tx *gorm.DB) error {
		l, err := s.learnerTx(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		var n int64
		if err := tx.WithContext(ctx).Model(&Submission{}).Where("attempt_id = ?", id).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return errHasSubmissions
		}
		if err := notifications.DeleteAttempt(ctx, tx, id); err != nil {
			return err
		}
		return publish(ctx, tx, "attempt.deleted", actor.ID, &l.KataRepo, map[string]any{"attempt": id})
	})
	if errors.Is(err, repos.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

// SetAbandoned abandons (hides) or restores actor's attempt id; any attempt, with or without
// submissions. Already in that state is a no-op without an event. Abandoning is no activity: the
// column is written without touching updated_at, so last activity and the list order stay. The
// learner and the kata's writers get attempt.updated on commit. Errors: ErrNotFound, ErrForbidden.
func (s *Service) SetAbandoned(ctx context.Context, actor *identity.User, id uuid.UUID, abandoned bool) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		l, err := s.learnerTx(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if (l.Attempt.AbandonedAt != nil) == abandoned {
			return nil
		}
		var at *time.Time
		if abandoned {
			now := time.Now()
			at = &now
		}
		if err := tx.WithContext(ctx).Exec(`UPDATE attempts SET abandoned_at = ? WHERE id = ?`, at, id).Error; err != nil {
			return err
		}
		return publish(ctx, tx, "attempt.updated", actor.ID, &l.KataRepo, map[string]any{"attempt": id})
	})
}

// DeleteHandler: DELETE /api/v1/attempts/{id}; 204.
func (h *Handlers) DeleteHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	u, _ := identity.UserFrom(r.Context())
	if !fail(w, h.S.Delete(r.Context(), u, id)) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// AbandonHandler: PUT /api/v1/attempts/{id}/abandoned; the attempt's detail.
func (h *Handlers) AbandonHandler(w http.ResponseWriter, r *http.Request) { h.setAbandoned(w, r, true) }

// RestoreHandler: DELETE /api/v1/attempts/{id}/abandoned; the attempt's detail.
func (h *Handlers) RestoreHandler(w http.ResponseWriter, r *http.Request) {
	h.setAbandoned(w, r, false)
}

func (h *Handlers) setAbandoned(w http.ResponseWriter, r *http.Request, abandoned bool) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	u, _ := identity.UserFrom(r.Context())
	if fail(w, h.S.SetAbandoned(r.Context(), u, id, abandoned)) {
		return
	}
	d, err := h.detail(r, id)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusOK, d)
	}
}
