package repos

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

var (
	ErrNotReachable = errors.New("commit not reachable")
	ErrRefExists    = errors.New("ref exists")
)

// Fork creates a repository like Create and seeds branch main with commit and its history from
// source, all inside Create's transaction: a failed fetch leaves no row.
func (s *Service) Fork(ctx context.Context, owner *identity.User, name string, kind Kind, vis Visibility,
	source *Repository, commit string) (*Repository, error) {
	return s.create(ctx, owner, name, kind, vis, func(ctx context.Context, id uuid.UUID) error {
		return s.git.fetch(ctx, id, source.ID, commit, "refs/heads/main")
	})
}

// CreateRef creates ref at object in the repo without running hooks; with reachableFrom, object
// must be reachable from that ref. created is false when ref already pointed at object.
// ErrNotCommit, ErrNotReachable, ErrRefExists, ErrGitUnavailable.
func (s *Service) CreateRef(ctx context.Context, repoID uuid.UUID, ref, object, reachableFrom string) (bool, error) {
	if !s.Enabled() {
		return false, ErrGitUnavailable
	}
	return s.git.createRef(ctx, repoID, ref, object, reachableFrom)
}
