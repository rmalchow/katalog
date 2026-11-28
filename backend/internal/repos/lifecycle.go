package repos

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
)

// redirect: an old (owner, name) of a renamed repository. No redirect shares owner and name with a
// repository: create and Rename delete it when a repository takes the name.
type redirect struct {
	db.Model
	OwnerID      *uuid.UUID `gorm:"type:uuid"`
	Name         string
	RepositoryID uuid.UUID `gorm:"type:uuid"`
}

func (redirect) TableName() string { return "repository_redirects" }

// byOwner narrows q to ownerID (nil: the platform).
func byOwner(q *gorm.DB, ownerID *uuid.UUID) *gorm.DB {
	if ownerID == nil {
		return q.Where("owner_id IS NULL")
	}
	return q.Where("owner_id = ?", *ownerID)
}

// dropRedirect deletes the redirect (ownerID, name), if any: the name is taken by a repository now.
func dropRedirect(tx *gorm.DB, ownerID *uuid.UUID, name string) error {
	return byOwner(tx.Where("name = ?", name), ownerID).Delete(&redirect{}).Error
}

// InTx is a copy of s whose database calls run in the caller's transaction tx, so several calls
// (Rename, SetVisibility, …) commit or roll back together; their own transactions become savepoints.
func (s *Service) InTx(tx *gorm.DB) *Service {
	c := *s
	c.DB = tx
	return &c
}

// Rename gives the repo a new name and records the old one as a redirect to it. The same name is a
// no-op. InvalidError for a bad name, ErrNotFound, ErrExists when the owner has a repository of
// that name. Only the row changes: storage is by id.
func (s *Service) Rename(ctx context.Context, repoID uuid.UUID, newName string) error {
	if !validName(newName) {
		return &InvalidError{Msg: "name must be at most 100 lowercase letters, digits and single hyphens between them"}
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var r Repository
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", repoID).Take(&r).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil || r.Name == newName {
			return err
		}
		err = tx.Model(&Repository{}).Where("id = ?", repoID).
			Updates(map[string]any{"name": newName, "updated_at": time.Now()}).Error
		if _, ok := db.UniqueViolation(err); ok {
			return ErrExists
		}
		if err != nil {
			return err
		}
		if err := dropRedirect(tx, r.OwnerID, newName); err != nil {
			return err
		}
		return tx.Create(&redirect{OwnerID: r.OwnerID, Name: r.Name, RepositoryID: r.ID}).Error
	})
}

// Redirect resolves an old name under an <owner> segment to the repository it was renamed to (with
// its current name; the owner segment stays the same). ErrNotFound when there is no such redirect.
// Callers try Lookup first.
func (s *Service) Redirect(ctx context.Context, ownerSegment, name string) (*Repository, error) {
	ownerID, err := s.ownerID(ctx, ownerSegment)
	if err != nil {
		return nil, err
	}
	q := s.DB.WithContext(ctx).Where("id = (?)",
		byOwner(s.DB.Model(&redirect{}).Select("repository_id").Where("name = ?", name), ownerID))
	return take(q)
}

// Delete removes the repo's row (cascading to katas, redirects, …) and its storage in one
// transaction. inTx, when not nil, runs first inside the transaction (for row locks and checks); its
// error rolls back and is returned as is. ErrNotFound when the row is gone; ErrGitUnavailable when
// the git binary could not remove the storage (the row stays).
// ponytail: if the commit fails after the storage was removed, a row without storage remains; a
// repeated Delete removes it (removal is idempotent on the git side).
func (s *Service) Delete(ctx context.Context, repoID uuid.UUID, inTx func(tx *gorm.DB) error) error {
	if !s.Enabled() {
		return ErrGitUnavailable
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if inTx != nil {
			if err := inTx(tx); err != nil {
				return err
			}
		}
		res := tx.Where("id = ?", repoID).Delete(&Repository{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		if err := s.git.remove(ctx, repoID); err != nil {
			return fmt.Errorf("%w: %v", ErrGitUnavailable, err)
		}
		return nil
	})
}
