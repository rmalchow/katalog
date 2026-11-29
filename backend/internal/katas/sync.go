package katas

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// Sync indexes every valid version tag of the kata repo not yet in kata_versions as pending_check
// and hands the new versions to queueVersionChecks, which publishes, holds or leaves them pending
// (kata-checks design.md Decision 11). Idempotent; indexed versions are never removed.
func (s *Service) Sync(ctx context.Context, repo *repos.Repository) error {
	if _, err := s.ensureKata(ctx, repo.ID); err != nil {
		return err
	}
	refs, err := s.git.Refs(ctx, repo.ID, "refs/tags/")
	if err != nil {
		return err
	}
	gdb := s.DB.WithContext(ctx)
	var have []KataVersion
	if err := gdb.Select("major", "minor", "patch").Where("kata_id = ?", repo.ID).Find(&have).Error; err != nil {
		return err
	}
	known := map[Semver]bool{}
	for _, v := range have {
		known[v.Semver()] = true
	}
	added := 0
	var addedIDs []uuid.UUID // the versions this sync inserted, for their kata checks
	for _, ref := range refs {
		v, isVersion, err := ParseTag(ref.Name)
		if !isVersion || err != nil || known[v] {
			continue
		}
		tree, commit, err := s.git.Tree(ctx, repo.ID, ref.Object, "")
		if errors.Is(err, repos.ErrNotCommit) {
			s.log.WarnContext(ctx, "kata version tag skipped", "repo", repo.ID, "tag", ref.Name, "errors", err.Error())
			continue
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", ref.Name, err)
		}
		m, err := manifest.Load(tree)
		if err != nil {
			s.log.WarnContext(ctx, "kata version tag skipped", "repo", repo.ID, "tag", ref.Name, "errors", err.Error())
			continue
		}
		kv := &KataVersion{KataID: repo.ID, Major: v.Major, Minor: v.Minor, Patch: v.Patch, CommitSHA: commit,
			Manifest: *m, LearnerInstructions: m.Instructions.Learner.Content, SearchText: m.SearchText(),
			Quizzes: storedQuizzes(m), State: StatePendingCheck} // queueVersionChecks gives it its state

		if t := m.Instructions.Teacher; t != nil {
			kv.TeacherInstructions = &t.Content
		}
		res := gdb.Clauses(clause.OnConflict{DoNothing: true}).Create(kv)
		if res.Error != nil {
			return res.Error
		}
		added += int(res.RowsAffected)
		if res.RowsAffected == 1 {
			addedIDs = append(addedIDs, kv.ID)
		}
		known[v] = true
	}
	// Each new version gets its state (kata-checks design.md Decision 11); the latest version, the
	// first-version visibility flip, kata.version.published and the versionsAdded callbacks happen in
	// setVersionState when a version becomes published.
	if added > 0 {
		s.queueVersionChecks(ctx, repo, addedIDs) // logs and swallows its errors
		var vis repos.Visibility
		if err := gdb.Model(&repos.Repository{}).Where("id = ?", repo.ID).Select("visibility").Scan(&vis).Error; err == nil && vis != "" {
			repo.Visibility = vis
		}
	}
	return nil
}

// onPushed indexes after every push to a kata repo; Policy observers have no error result, so the
// error is logged here.
func (s *Service) onPushed(ctx context.Context, push repos.Push) {
	if push.Repo.Kind != repos.KindKata {
		return
	}
	if err := s.Sync(ctx, push.Repo); err != nil {
		s.log.ErrorContext(ctx, "kata sync failed", "repo", push.Repo.ID, "error", err)
	}
	s.publish(ctx, push.Repo, "kata.updated", map[string]any{})
}

// Writers returns the users repos.CanWrite lets write kata repository r: its owner, or every
// active admin for a platform kata.
func Writers(ctx context.Context, tx *gorm.DB, r *repos.Repository) ([]uuid.UUID, error) {
	if r.OwnerID != nil {
		return []uuid.UUID{*r.OwnerID}, nil
	}
	return identity.ActiveAdminIDs(ctx, tx)
}

// Ref returns "<owner>/<name>" of repository r ("katalog/<name>" when it has no owner).
func Ref(ctx context.Context, tx *gorm.DB, r *repos.Repository) (string, error) {
	owner := repos.PlatformOwner
	if r.OwnerID != nil {
		if err := tx.WithContext(ctx).Table("users").Where("id = ?", *r.OwnerID).Select("handle").Scan(&owner).Error; err != nil {
			return "", err
		}
	}
	return owner + "/" + r.Name, nil
}

// publish sends event typ about repo to the kata's writers, data plus "kata" ("<owner>/<name>"); a
// failure is logged, the change it reports is already written.
func (s *Service) publish(ctx context.Context, repo *repos.Repository, typ string, data map[string]any) {
	err := func() error {
		users, err := Writers(ctx, s.DB, repo)
		if err != nil {
			return err
		}
		if data["kata"], err = Ref(ctx, s.DB, repo); err != nil {
			return err
		}
		return events.Publish(ctx, s.DB, events.Event{Type: typ, Users: users, Data: data})
	}()
	if err != nil {
		s.log.ErrorContext(ctx, "publish "+typ+" failed", "repo", repo.ID, "error", err)
	}
}
