package repos

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// SetVisibility changes who may read the repo. Workspaces stay private (InvalidError).
func (s *Service) SetVisibility(ctx context.Context, repoID uuid.UUID, v Visibility) error {
	if v != VisibilitySignedIn && v != VisibilityPrivate {
		return &InvalidError{Msg: "visibility must be signed_in or private"}
	}
	r, err := s.byID(ctx, repoID)
	if err != nil {
		return err
	}
	if r.Kind == KindWorkspace && v != VisibilityPrivate {
		return &InvalidError{Msg: "workspace repositories must be private"}
	}
	return s.DB.WithContext(ctx).Model(&Repository{}).Where("id = ?", repoID).
		Updates(map[string]any{"visibility": v, "updated_at": time.Now()}).Error
}
