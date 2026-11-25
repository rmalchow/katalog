package workspaces

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/google/uuid"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const (
	mainRef           = "refs/heads/main"
	reasonMainDeleted = "main cannot be deleted in a persona or agent repository"
	reasonNotCommit   = "main must point at a commit"
	reasonReadFailed  = "cannot read the pushed tree; try again"
)

// Register adds the catalog push rule and the re-index observer to the push policy.
func (s *Service) Register(p *repos.Policy) {
	p.AddRule(s.catalogRule)
	p.OnPushed(s.onPushed)
}

// isCatalog: a platform-owned persona or agent repository (user-owned ones are ignored in the MVP).
func isCatalog(r *repos.Repository) bool {
	return r.OwnerID == nil && (r.Kind == repos.KindPersona || r.Kind == repos.KindAgent)
}

// catalogRule validates main of platform persona and agent repositories: one rejection per error.
// Other branches are not checked.
func (s *Service) catalogRule(ctx context.Context, push repos.Push) []repos.Rejection {
	if !isCatalog(push.Repo) {
		return nil
	}
	var out []repos.Rejection
	for _, u := range push.Updates {
		if u.Ref != mainRef {
			continue
		}
		reject := func(reason string) { out = append(out, repos.Rejection{Ref: u.Ref, Reason: reason}) }
		if u.Deleted() {
			reject(reasonMainDeleted)
			continue
		}
		tree, commit, err := s.git.Tree(ctx, push.Repo.ID, u.New, push.Quarantine)
		if errors.Is(err, repos.ErrNotCommit) {
			reject(reasonNotCommit)
			continue
		}
		if err != nil {
			reject(reasonReadFailed)
			continue
		}
		if _, _, err := loadDefinition(push.Repo.Kind, tree, push.Repo.ID, commit); err != nil {
			for _, e := range splitErrors(err) {
				reject(e.Error())
			}
		}
	}
	return out
}

// splitErrors flattens manifest.Errors and errors.Join results into one error per problem.
func splitErrors(err error) []error {
	var me manifest.Errors
	if errors.As(err, &me) {
		out := make([]error, len(me))
		for i := range me {
			out[i] = me[i]
		}
		return out
	}
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		var out []error
		for _, e := range j.Unwrap() {
			out = append(out, splitErrors(e)...)
		}
		return out
	}
	return []error{err}
}

// loadDefinition validates a persona or agent tree and returns its index row (ID and commit set)
// with the columns an upsert updates.
func loadDefinition(kind repos.Kind, tree fs.FS, id uuid.UUID, commit string) (any, []string, error) {
	switch kind {
	case repos.KindPersona:
		m, err := manifest.LoadPersona(tree)
		if err != nil {
			return nil, nil, err
		}
		p := &Persona{Title: m.Title, Summary: m.Summary, Instructions: m.Instructions.Content, CommitSHA: commit}
		p.ID = id
		return p, []string{"title", "summary", "instructions", "commit_sha", "updated_at"}, nil
	case repos.KindAgent:
		m, err := manifest.LoadAgent(tree)
		if err != nil {
			return nil, nil, err
		}
		if err := CheckAgent(m); err != nil {
			return nil, nil, err
		}
		a := &Agent{Title: m.Title, Summary: m.Summary, SkillsDir: m.Skills(), Files: []AgentFile{}, CommitSHA: commit}
		for _, f := range m.Files {
			a.Files = append(a.Files, AgentFile{Path: f.Path, Template: f.Template, Content: f.Content})
		}
		a.ID = id
		return a, []string{"title", "summary", "skills_dir", "files", "commit_sha", "updated_at"}, nil
	}
	return nil, nil, fmt.Errorf("not a catalog kind: %s", kind)
}

// onPushed re-indexes a platform persona or agent after a push that touched main.
func (s *Service) onPushed(ctx context.Context, push repos.Push) {
	if !isCatalog(push.Repo) {
		return
	}
	for _, u := range push.Updates {
		if u.Ref == mainRef {
			if err := s.Sync(ctx, push.Repo); err != nil {
				s.log.ErrorContext(ctx, "catalog sync failed", "repo", push.Repo.ID, "error", err)
			}
			return
		}
	}
}

// Sync indexes the tip of main of a platform persona or agent repository. An empty repository is
// skipped; an invalid tip is logged and leaves the previous index row.
func (s *Service) Sync(ctx context.Context, repo *repos.Repository) error {
	tip, err := s.mainTip(ctx, repo.ID)
	if err != nil || tip == "" {
		return err
	}
	tree, commit, err := s.git.Tree(ctx, repo.ID, tip, "")
	if err != nil {
		return fmt.Errorf("read main of %s: %w", repo.Name, err)
	}
	row, cols, err := loadDefinition(repo.Kind, tree, repo.ID, commit)
	if err != nil {
		s.log.WarnContext(ctx, "catalog tip invalid, index unchanged", "repo", repo.ID, "name", repo.Name, "errors", err.Error())
		return nil
	}
	return s.DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns(cols),
	}).Create(row).Error
}

// mainTip is the object id of refs/heads/main, or "" when the repository has no main.
func (s *Service) mainTip(ctx context.Context, id uuid.UUID) (string, error) {
	refs, err := s.git.Refs(ctx, id, mainRef)
	if err != nil {
		return "", err
	}
	for _, r := range refs {
		if r.Name == mainRef { // the prefix also matches refs/heads/main-x
			return r.Object, nil
		}
	}
	return "", nil
}
