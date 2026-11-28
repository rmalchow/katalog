package repos

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

func (s *Service) user(ctx context.Context, id uuid.UUID) (*identity.User, error) {
	var u identity.User
	err := s.DB.WithContext(ctx).Where("id = ?", id).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// fail answers ErrNotFound with 404 and anything else with 500.
func fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrNotFound) {
		httpx.NotFound(w, r)
		return
	}
	httpx.Internal(w, err)
}

// Access: POST /internal/v1/git/access. Unknown user, owner or repo and unreadable repos all answer 404.
// An old name of a renamed repo the user may read answers {"redirect":{"owner","name"}} instead.
func (s *Service) Access(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID uuid.UUID `json:"userId"`
		Owner  string    `json:"owner"`
		Name   string    `json:"name"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	u, err := s.user(r.Context(), req.UserID)
	if err != nil {
		fail(w, r, err)
		return
	}
	repo, err := s.Lookup(r.Context(), req.Owner, req.Name)
	if errors.Is(err, ErrNotFound) {
		repo, err = s.Redirect(r.Context(), req.Owner, req.Name)
		if err == nil && CanRead(u, repo) {
			httpx.WriteJSON(w, http.StatusOK, map[string]any{"redirect": map[string]string{"owner": req.Owner, "name": repo.Name}})
			return
		}
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	if !CanRead(u, repo) {
		httpx.NotFound(w, r)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"repositoryId": repo.ID, "kind": repo.Kind, "canWrite": CanWrite(u, repo),
	})
}

type hookRequest struct {
	RepositoryID uuid.UUID   `json:"repositoryId"`
	UserID       uuid.UUID   `json:"userId"`
	Updates      []RefUpdate `json:"updates"`
	Quarantine   string      `json:"quarantine"` // pre-receive only, optional
}

// push decodes a hook body into a Push; it has answered the request when ok is false.
func (s *Service) push(w http.ResponseWriter, r *http.Request) (Push, bool) {
	var req hookRequest
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return Push{}, false
	}
	repo, err := s.byID(r.Context(), req.RepositoryID)
	if err != nil {
		fail(w, r, err)
		return Push{}, false
	}
	u, err := s.user(r.Context(), req.UserID)
	if err != nil {
		fail(w, r, err)
		return Push{}, false
	}
	return Push{Repo: repo, User: u, Updates: req.Updates, Quarantine: req.Quarantine}, true
}

// PreReceive: POST /internal/v1/git/pre-receive → {"rejections":[…]}, empty when accepted.
func (s *Service) PreReceive(w http.ResponseWriter, r *http.Request) {
	p, ok := s.push(w, r)
	if !ok {
		return
	}
	rej := s.Policy.Check(r.Context(), p)
	if rej == nil {
		rej = []Rejection{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"rejections": rej})
}

// PostReceive: POST /internal/v1/git/post-receive → 204 after recording pushed_at and notifying observers.
func (s *Service) PostReceive(w http.ResponseWriter, r *http.Request) {
	p, ok := s.push(w, r)
	if !ok {
		return
	}
	err := s.Policy.Pushed(r.Context(), p, func(ctx context.Context) error {
		return s.DB.WithContext(ctx).Model(p.Repo).Update("pushed_at", time.Now()).Error
	})
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
