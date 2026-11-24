package katas

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// Sync indexes every valid version tag of the kata repo not yet in kata_versions, recomputes the
// latest version and publishes a draft (private → signed_in) once it has one. Idempotent; indexed
// versions are never changed or removed.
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
			Manifest: *m, LearnerInstructions: m.Instructions.Learner.Content, SearchText: m.SearchText()}
		if t := m.Instructions.Teacher; t != nil {
			kv.TeacherInstructions = &t.Content
		}
		res := gdb.Clauses(clause.OnConflict{DoNothing: true}).Create(kv)
		if res.Error != nil {
			return res.Error
		}
		added += int(res.RowsAffected)
		known[v] = true
	}
	if err := gdb.Exec(`UPDATE katas SET latest_version_id = (SELECT id FROM kata_versions WHERE kata_id = ?
		ORDER BY major DESC, minor DESC, patch DESC LIMIT 1), updated_at = now() WHERE id = ?`, repo.ID, repo.ID).Error; err != nil {
		return err
	}
	if repo.Visibility == repos.VisibilityPrivate && len(known) > 0 {
		if err := s.Repos.SetVisibility(ctx, repo.ID, repos.VisibilitySignedIn); err != nil {
			return err
		}
		repo.Visibility = repos.VisibilitySignedIn
	}
	if added > 0 {
		for _, f := range s.versionsAdded {
			f(ctx, repo.ID)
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
}
