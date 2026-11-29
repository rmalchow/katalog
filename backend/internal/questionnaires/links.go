package questionnaires

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

var (
	errUnknownAttempt = &Error{http.StatusBadRequest, "unknown_attempt", "attempt: no such attempt of yours"}
	errUnknownKata    = &Error{http.StatusBadRequest, "unknown_kata", "kata: no such kata"}
	errUnknownWs      = &Error{http.StatusBadRequest, "unknown_workspace", "workspace: no such workspace of yours"}
)

// workspaceLink resolves the request's workspace link to a workspace of user's (nil without one).
func (s *Service) workspaceLink(ctx context.Context, user *identity.User, req *CreateRequest) (*uuid.UUID, error) {
	if req.Workspace == "" {
		return nil, nil
	}
	id, err := s.repos.OwnWorkspace(ctx, user.ID, req.Workspace)
	if errors.Is(err, repos.ErrNotFound) {
		return nil, errUnknownWs
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// fillWorkspaces sets Workspace of the workspace-linked questionnaires among ls to the workspace's
// current "<owner>/<name>".
func fillWorkspaces(ctx context.Context, db *gorm.DB, ls []*Loaded) error {
	var qs []Questionnaire
	for _, l := range ls {
		if l.WorkspaceID != nil {
			qs = append(qs, Questionnaire{KataID: l.WorkspaceID})
		}
	}
	paths, err := kataPaths(ctx, db, qs) // a repository's path, whatever its kind
	if err != nil {
		return err
	}
	for _, l := range ls {
		if l.WorkspaceID != nil {
			l.Workspace = paths[*l.WorkspaceID]
		}
	}
	return nil
}

// links checks the request's link: an attempt must be the user's own (an attempt's id is its
// repository's id), a kata must exist under its address or an address it had before a rename, be
// readable by the user and be a kata. It returns the ids to store and the kata's current path.
func (s *Service) links(ctx context.Context, tx *gorm.DB, user *identity.User, req *CreateRequest) (attempt, kata *uuid.UUID, kataPath string, err error) {
	switch {
	case req.Attempt != nil:
		var ids []uuid.UUID
		if err := tx.WithContext(ctx).Raw(`SELECT a.id FROM attempts a JOIN repositories r ON r.id = a.id
			WHERE a.id = ? AND r.owner_id = ?`, *req.Attempt, user.ID).Scan(&ids).Error; err != nil {
			return nil, nil, "", err
		}
		if len(ids) == 0 {
			return nil, nil, "", errUnknownAttempt
		}
		return &ids[0], nil, "", nil
	case req.Kata != "":
		owner, name, _ := strings.Cut(req.Kata, "/")
		r, err := s.repos.Lookup(ctx, owner, name)
		if errors.Is(err, repos.ErrNotFound) {
			r, err = s.repos.Redirect(ctx, owner, name)
		}
		if errors.Is(err, repos.ErrNotFound) {
			return nil, nil, "", errUnknownKata
		}
		if err != nil {
			return nil, nil, "", err
		}
		if r.Kind != repos.KindKata || !repos.CanRead(user, r) {
			return nil, nil, "", errUnknownKata
		}
		var n int64
		if err := tx.WithContext(ctx).Table("katas").Where("id = ?", r.ID).Count(&n).Error; err != nil {
			return nil, nil, "", err
		}
		if n == 0 {
			return nil, nil, "", errUnknownKata
		}
		paths, err := kataPaths(ctx, tx, []Questionnaire{{KataID: &r.ID}})
		if err != nil {
			return nil, nil, "", err
		}
		return nil, &r.ID, paths[r.ID], nil
	}
	return nil, nil, "", nil
}

// kataPaths answers the current "<owner>/<name>" of the kata links of qs, so a rename never breaks
// a link.
func kataPaths(ctx context.Context, db *gorm.DB, qs []Questionnaire) (map[uuid.UUID]string, error) {
	var ids []uuid.UUID
	for _, q := range qs {
		if q.KataID != nil {
			ids = append(ids, *q.KataID)
		}
	}
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID   uuid.UUID
		Path string
	}
	if err := db.WithContext(ctx).Raw(`SELECT r.id, COALESCE(u.handle, ?) || '/' || r.name AS path
		FROM repositories r LEFT JOIN users u ON u.id = r.owner_id WHERE r.id IN ?`, repos.PlatformOwner, ids).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = r.Path
	}
	return out, nil
}
