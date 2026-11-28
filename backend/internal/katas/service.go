package katas

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// reader is the part of *repos.Service that reads repo contents; tests replace it.
type reader interface {
	Refs(ctx context.Context, repoID uuid.UUID, prefix string) ([]repos.Ref, error)
	Tree(ctx context.Context, repoID uuid.UUID, rev, quarantine string) (fs.FS, string, error)
}

type Service struct {
	DB    *gorm.DB
	Repos *repos.Service
	git   reader
	files blobReader // nil: Repos
	log   *slog.Logger

	reviewItems ReviewItems // the review side of the admin AI submissions list; nil until UseReviewItems

	versionsAdded []func(ctx context.Context, kataID uuid.UUID)
}

// OnVersionsAdded registers f to run after Sync inserted at least one version (latest recomputed,
// visibility settled, no transaction open). Call it at startup only: the slice is read unlocked.
func (s *Service) OnVersionsAdded(f func(ctx context.Context, kataID uuid.UUID)) {
	s.versionsAdded = append(s.versionsAdded, f)
}

var (
	ErrForbidden = errors.New("forbidden")
	ErrNotFound  = errors.New("kata not found")
	ErrDraft     = errors.New("a draft has no visibility to change; publish a version first")
	ErrPublished = errors.New("a published kata cannot be deleted; make it private instead")
)

// New registers the kata publish rule, version-tag protection and the indexing observer on
// reposSvc.Policy.
func New(gdb *gorm.DB, reposSvc *repos.Service) *Service {
	s := &Service{DB: gdb, Repos: reposSvc, git: reposSvc, log: slog.Default()}
	reposSvc.Policy.Protect(repos.KindKata, "refs/tags/v[0-9]*")
	reposSvc.Policy.AddRule(s.publishRule)
	reposSvc.Policy.OnPushed(s.onPushed)
	return s
}

// Create makes a draft kata: a private repo of kind kata plus its katas row. ownerSegment is ""
// or the actor's handle (the actor's own kata) or "katalog" (a platform kata, admins only).
// ponytail: two transactions (repo, then katas row); a repo left without its row is healed by a
// retried Create or by Sync on the first push.
func (s *Service) Create(ctx context.Context, actor *identity.User, ownerSegment, name string) (*repos.Repository, error) {
	var owner *identity.User
	switch {
	case strings.EqualFold(ownerSegment, repos.PlatformOwner):
		if actor.Role != identity.RoleAdmin {
			return nil, ErrForbidden
		}
		ownerSegment = repos.PlatformOwner
	case ownerSegment == "" || strings.EqualFold(ownerSegment, actor.Handle):
		owner, ownerSegment = actor, actor.Handle
	default:
		return nil, ErrForbidden
	}

	r, err := s.Repos.Create(ctx, owner, name, repos.KindKata, repos.VisibilityPrivate)
	if errors.Is(err, repos.ErrExists) {
		// Recovery: a kata repo of this owner without its katas row counts as created now.
		existing, lerr := s.Repos.Lookup(ctx, ownerSegment, name)
		if lerr != nil {
			return nil, lerr
		}
		if existing.Kind != repos.KindKata {
			return nil, repos.ErrExists
		}
		created, ierr := s.ensureKata(ctx, existing.ID)
		if ierr != nil {
			return nil, ierr
		}
		if !created {
			return nil, repos.ErrExists
		}
		return existing, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.ensureKata(ctx, r.ID); err != nil {
		return nil, err
	}
	return r, nil
}

// shortIDDraws bounds the short ids ensureKata tries before giving up (a collision is ~0 likely).
const shortIDDraws = 5

// ensureKata inserts the katas row for repo id unless it exists; created reports an insert. A short
// id already taken is drawn again. The conflict target is the key only: a short-id collision must
// fail, not silently skip the insert.
func (s *Service) ensureKata(ctx context.Context, id uuid.UUID) (created bool, err error) {
	for range shortIDDraws {
		res := s.DB.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).
			Create(&Kata{Model: db.Model{ID: id}})
		if c, ok := db.UniqueViolation(res.Error); ok && c == "katas_short_id_key" {
			continue
		}
		return res.RowsAffected > 0, res.Error
	}
	return false, fmt.Errorf("katas: no free short id in %d draws", shortIDDraws)
}
