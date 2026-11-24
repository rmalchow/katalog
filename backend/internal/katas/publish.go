package katas

import (
	"context"
	"errors"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const (
	reasonNotCommit  = "a version tag must point to a commit"
	reasonReadFailed = "could not read the tagged commit, try again"
	reasonDBFailed   = "could not check the version, try again"
)

// publishRule validates every newly created version tag in a push to a kata repo: well-formed,
// not yet published, pointing to a commit whose tree holds a valid manifest. Moves and deletes are
// left to the protection of refs/tags/v[0-9]*.
func (s *Service) publishRule(ctx context.Context, push repos.Push) []repos.Rejection {
	if push.Repo.Kind != repos.KindKata {
		return nil
	}
	var out []repos.Rejection
	for _, u := range push.Updates {
		if !u.Created() {
			continue
		}
		v, isVersion, err := ParseTag(u.Ref)
		if !isVersion {
			continue
		}
		reject := func(reason string) { out = append(out, repos.Rejection{Ref: u.Ref, Reason: reason}) }
		if err != nil {
			reject(err.Error())
			continue
		}
		var n int64
		if err := s.DB.WithContext(ctx).Model(&KataVersion{}).
			Where("kata_id = ? AND major = ? AND minor = ? AND patch = ?", push.Repo.ID, v.Major, v.Minor, v.Patch).
			Count(&n).Error; err != nil {
			reject(reasonDBFailed) // fail closed
			continue
		}
		if n > 0 {
			reject("version " + v.String() + " was already published")
			continue
		}
		tree, _, err := s.git.Tree(ctx, push.Repo.ID, u.New, push.Quarantine)
		if errors.Is(err, repos.ErrNotCommit) {
			reject(reasonNotCommit)
			continue
		}
		if err != nil {
			reject(reasonReadFailed)
			continue
		}
		if _, err := manifest.Load(tree); err != nil {
			var errs manifest.Errors
			if !errors.As(err, &errs) {
				reject(err.Error())
				continue
			}
			for _, e := range errs {
				reject(e.Error())
			}
		}
	}
	return out
}
