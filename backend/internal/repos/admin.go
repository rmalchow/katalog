package repos

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

// AdminCreate: POST /api/v1/admin/repositories. owner is a handle or "katalog".
func (s *Service) AdminCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Owner      string     `json:"owner"`
		Name       string     `json:"name"`
		Kind       Kind       `json:"kind"`
		Visibility Visibility `json:"visibility"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	owner, err := s.resolveOwner(r.Context(), req.Owner)
	if err != nil {
		if errors.Is(err, ErrUnknownOwner) {
			httpx.Error(w, http.StatusBadRequest, "unknown_owner", "no user with handle "+req.Owner)
			return
		}
		httpx.Internal(w, err)
		return
	}
	repo, err := s.Create(r.Context(), owner, req.Name, req.Kind, req.Visibility)
	var inv *InvalidError
	switch {
	case errors.As(err, &inv):
		httpx.Error(w, http.StatusBadRequest, "invalid_repository", inv.Msg)
		return
	case errors.Is(err, ErrExists):
		httpx.Error(w, http.StatusConflict, "repository_exists", "a repository with this owner and name exists")
		return
	case errors.Is(err, ErrGitUnavailable):
		httpx.Error(w, http.StatusServiceUnavailable, "git_unavailable", "git hosting is unavailable")
		return
	case err != nil:
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, struct {
		ID         uuid.UUID  `json:"id"`
		Owner      string     `json:"owner"`
		Name       string     `json:"name"`
		Kind       Kind       `json:"kind"`
		Visibility Visibility `json:"visibility"`
		CloneURL   string     `json:"cloneUrl"`
		CreatedAt  time.Time  `json:"createdAt"`
	}{repo.ID, req.Owner, repo.Name, repo.Kind, repo.Visibility, s.CloneURL(req.Owner, repo.Name), repo.CreatedAt})
}
