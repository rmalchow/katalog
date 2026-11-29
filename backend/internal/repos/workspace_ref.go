package repos

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
)

// OwnWorkspace resolves ref, "<owner>/<name>" under its current name or one it had before a rename,
// to a workspace of userID's and returns its id (page-breadcrumbs design.md Decision 9). A malformed
// ref, a missing repository, one of another kind and another user's workspace are all ErrNotFound:
// a workspace of someone else's must look like a missing one.
func (s *Service) OwnWorkspace(ctx context.Context, userID uuid.UUID, ref string) (uuid.UUID, error) {
	owner, name, ok := strings.Cut(ref, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return uuid.Nil, ErrNotFound
	}
	r, err := s.Lookup(ctx, owner, name)
	if errors.Is(err, ErrNotFound) {
		r, err = s.Redirect(ctx, owner, name)
	}
	if err != nil {
		return uuid.Nil, err
	}
	if r.Kind != KindWorkspace || r.OwnerID == nil || *r.OwnerID != userID {
		return uuid.Nil, ErrNotFound
	}
	var n int64
	if err := s.DB.WithContext(ctx).Table("workspaces").Where("id = ?", r.ID).Count(&n).Error; err != nil {
		return uuid.Nil, err
	}
	if n == 0 {
		return uuid.Nil, ErrNotFound
	}
	return r.ID, nil
}
