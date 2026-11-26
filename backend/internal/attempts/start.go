package attempts

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const startTries = 5

// Start forks the kata version into a new attempt repository of actor's. kataRef is
// "<owner>/<name>"; version "" means the kata's latest. A missing, unreadable or draft kata, or an
// unpublished version, is ErrNotFound.
func (s *Service) Start(ctx context.Context, actor *identity.User, kataRef, version string) (*Attempt, error) {
	owner, name, ok := strings.Cut(kataRef, "/")
	owner = identity.NormalizeHandle(owner)
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return nil, &BadRequestError{Msg: "kata must be <owner>/<name>"}
	}
	kataRepo, err := s.Repos.Lookup(ctx, owner, name)
	if errors.Is(err, repos.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// A draft (private kata) is not startable, not even by its author.
	if kataRepo.Kind != repos.KindKata || kataRepo.Visibility != repos.VisibilitySignedIn ||
		!repos.CanRead(actor, kataRepo) {
		return nil, ErrNotFound
	}

	v, err := s.version(ctx, kataRepo, version)
	if err != nil {
		return nil, err
	}

	base := nameBase(kataRepo.Name)
	var existing []string
	if err := s.DB.WithContext(ctx).Model(&repos.Repository{}).
		Where("owner_id = ? AND name ~ ('^' || ? || '-[0-9]+$')", actor.ID, base).
		Pluck("name", &existing).Error; err != nil {
		return nil, err
	}
	n := nextNumber(base, existing)
	var repo *repos.Repository
	for try := 0; ; try++ {
		repo, err = s.Repos.Fork(ctx, actor, attemptName(base, n), repos.KindAttempt, repos.VisibilitySignedIn,
			kataRepo, v.CommitSHA)
		if !errors.Is(err, repos.ErrExists) || try == startTries-1 {
			break
		}
		n++
	}
	if err != nil {
		return nil, err
	}

	// ponytail: the attempts row is inserted after Fork's transaction; if this insert fails, the
	// repository stays without its row (unlisted, harmless) and the next start takes the next number.
	a := &Attempt{Model: db.Model{ID: repo.ID}, KataID: kataRepo.ID, KataVersionID: v.ID, Status: StatusInProgress}
	if err := s.DB.WithContext(ctx).Create(a).Error; err != nil {
		return nil, err
	}
	if err := publish(ctx, s.DB, "attempt.updated", actor.ID, kataRepo, map[string]any{"attempt": a.ID}); err != nil {
		slog.ErrorContext(ctx, "publish attempt.updated failed", "attempt", a.ID, "error", err)
	}
	return a, nil
}

// version resolves "" to the kata's latest version, else "vX.Y.Z" among its published versions.
func (s *Service) version(ctx context.Context, kataRepo *repos.Repository, version string) (*katas.KataVersion, error) {
	q := s.DB.WithContext(ctx)
	var v katas.KataVersion
	var err error
	if version == "" {
		var k katas.Kata
		if err := q.Take(&k, "id = ?", kataRepo.ID).Error; err != nil {
			return nil, notFound(err)
		}
		if k.LatestVersionID == nil {
			return nil, ErrNotFound
		}
		err = q.Take(&v, "id = ?", *k.LatestVersionID).Error
	} else {
		sv, perr := katas.ParseVersion(version)
		if perr != nil {
			return nil, &BadRequestError{Msg: perr.Error()}
		}
		err = q.Take(&v, "kata_id = ? AND major = ? AND minor = ? AND patch = ?",
			kataRepo.ID, sv.Major, sv.Minor, sv.Patch).Error
	}
	if err != nil {
		return nil, notFound(err)
	}
	return &v, nil
}

func notFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}
