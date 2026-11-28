package attempts

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

type Service struct {
	DB    *gorm.DB
	Repos *repos.Service
	now   func() time.Time // the reminders' clock; tests set it

	waitMu sync.Mutex
	waits  map[uuid.UUID]int // waiting GET …/ai-review requests per user in this process
}

var (
	ErrNotFound         = errors.New("not found")
	ErrForbidden        = errors.New("forbidden")
	ErrAlreadySubmitted = errors.New("commit already submitted")
	ErrUnknownCommit    = errors.New("unknown commit: push the commit first")
	ErrNotOnBranch      = errors.New("the commit is not on main; push it to main first")
)

// InvalidReviewError: Msg goes out with invalid_review.
type InvalidReviewError struct{ Msg string }

func (e *InvalidReviewError) Error() string { return e.Msg }

// BadRequestError: Msg goes out with bad_request.
type BadRequestError struct{ Msg string }

func (e *BadRequestError) Error() string { return e.Msg }

// New registers the submission tag protection (moves, deletes) and rule (creations) on
// reposSvc.Policy.
func New(gdb *gorm.DB, reposSvc *repos.Service) *Service {
	s := &Service{DB: gdb, Repos: reposSvc, now: time.Now, waits: map[uuid.UUID]int{}}
	reposSvc.Policy.Protect(repos.KindAttempt, "refs/tags/submission/*")
	reposSvc.Policy.AddRule(s.submissionTagRule)
	reposSvc.Policy.OnPushed(s.onPushed)
	return s
}

// loaded is an attempt with the rows around it.
type loaded struct {
	Attempt  Attempt
	Repo     repos.Repository // the attempt's repository; its owner is the learner
	KataRepo repos.Repository
	Version  katas.KataVersion
}

// load reads attempt id and its repository, kata repository and version through tx, locking the
// attempt row FOR UPDATE when lock is set. ErrNotFound when the attempt does not exist.
func (s *Service) load(ctx context.Context, tx *gorm.DB, id uuid.UUID, lock bool) (*loaded, error) {
	l := &loaded{}
	q := tx.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.Take(&l.Attempt, "id = ?", id).Error; err != nil {
		return nil, notFound(err)
	}
	tx = tx.WithContext(ctx)
	if err := tx.Take(&l.Repo, "id = ?", id).Error; err != nil {
		return nil, err
	}
	if err := tx.Take(&l.KataRepo, "id = ?", l.Attempt.KataID).Error; err != nil {
		return nil, err
	}
	if err := tx.Take(&l.Version, "id = ?", l.Attempt.KataVersionID).Error; err != nil {
		return nil, err
	}
	return l, nil
}

// isLearner: u owns the attempt repository.
func (l *loaded) isLearner(id uuid.UUID) bool { return l.Repo.OwnerID != nil && *l.Repo.OwnerID == id }
