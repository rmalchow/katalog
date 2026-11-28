package repos

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// Config: PublicURL without trailing slash; GitInternalURL and InternalSecret both set or both
// empty (empty disables git hosting).
type Config struct {
	PublicURL, GitInternalURL, InternalSecret string
}

type Service struct {
	DB     *gorm.DB
	Policy *Policy
	Cfg    Config
	git    *gitClient // nil when disabled
}

var (
	ErrGitUnavailable = errors.New("git service unavailable")
	ErrExists         = errors.New("repository exists")
	ErrUnknownOwner   = errors.New("unknown owner")
	ErrNotFound       = errors.New("repository not found")
)

// InvalidError: a repo that breaks a naming or kind rule; Msg goes out with invalid_repository.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }

func New(gdb *gorm.DB, cfg Config) *Service {
	s := &Service{DB: gdb, Policy: &Policy{}, Cfg: cfg}
	if cfg.GitInternalURL != "" && cfg.InternalSecret != "" {
		s.git = newGitClient(cfg.GitInternalURL, cfg.InternalSecret)
	}
	return s
}

// Enabled: git hosting is configured.
func (s *Service) Enabled() bool { return s.git != nil }

// Create inserts the repo and has the git binary initialise it inside one transaction, so a failed
// initialisation leaves no row. owner nil means the platform.
func (s *Service) Create(ctx context.Context, owner *identity.User, name string, kind Kind, vis Visibility) (*Repository, error) {
	return s.create(ctx, owner, name, kind, vis, nil)
}

// create is Create with an optional seed step that runs after the git binary initialised the repo,
// still inside the transaction; its error rolls back the row and is returned as is.
// ponytail: a DB transaction held across the HTTP calls (10 s init, plus up to 60 s for a fork's
// fetch); fine at this scale.
func (s *Service) create(ctx context.Context, owner *identity.User, name string, kind Kind, vis Visibility,
	seed func(ctx context.Context, id uuid.UUID) error) (*Repository, error) {
	if !s.Enabled() {
		return nil, ErrGitUnavailable
	}
	r := &Repository{Name: name, Kind: kind, Visibility: vis}
	if owner != nil {
		r.OwnerID = &owner.ID
	}
	if err := validate(r.OwnerID, name, kind, vis); err != nil {
		return nil, &InvalidError{Msg: err.Error()}
	}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := dropRedirect(tx, r.OwnerID, name); err != nil { // the name lapses as a redirect
			return err
		}
		if err := tx.Create(r).Error; err != nil {
			if _, ok := db.UniqueViolation(err); ok {
				return ErrExists
			}
			return err
		}
		if err := s.git.create(ctx, r.ID); err != nil {
			return fmt.Errorf("%w: %v", ErrGitUnavailable, err)
		}
		if seed != nil {
			return seed(ctx, r.ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

// resolveOwner maps an <owner> segment to a user, or nil for the platform.
func (s *Service) resolveOwner(ctx context.Context, segment string) (*identity.User, error) {
	if segment == PlatformOwner {
		return nil, nil
	}
	var u identity.User
	err := s.DB.WithContext(ctx).Where("handle = ?", segment).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUnknownOwner
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// Lookup finds a repo by <owner> segment (a handle or "katalog") and name; ErrNotFound when either
// does not exist.
func (s *Service) Lookup(ctx context.Context, ownerSegment, name string) (*Repository, error) {
	ownerID, err := s.ownerID(ctx, ownerSegment)
	if err != nil {
		return nil, err
	}
	return take(byOwner(s.DB.WithContext(ctx).Where("name = ?", name), ownerID))
}

// ownerID is resolveOwner reduced to the id (nil: the platform); an unknown owner is ErrNotFound.
func (s *Service) ownerID(ctx context.Context, segment string) (*uuid.UUID, error) {
	owner, err := s.resolveOwner(ctx, segment)
	if errors.Is(err, ErrUnknownOwner) {
		return nil, ErrNotFound
	}
	if err != nil || owner == nil {
		return nil, err
	}
	return &owner.ID, nil
}

func (s *Service) byID(ctx context.Context, id uuid.UUID) (*Repository, error) {
	return take(s.DB.WithContext(ctx).Where("id = ?", id))
}

func take(q *gorm.DB) (*Repository, error) {
	var r Repository
	err := q.Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// CloneURL: <public URL>/git/<owner>/<name>.git.
func (s *Service) CloneURL(ownerSegment, name string) string {
	return s.Cfg.PublicURL + "/git/" + ownerSegment + "/" + name + ".git"
}
