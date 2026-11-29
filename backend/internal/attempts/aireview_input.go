package attempts

import (
	"context"
	"errors"
	"sort"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/attempts/aireview"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// errSubmissionGone: the submission was deleted (its attempt repository was deleted).
var errSubmissionGone = errors.New("submission deleted")

// reviewMaterial loads what a platform review of submission id reads (design Decision 7): the
// submission, its attempt, the version's objectives and instructions, the nearest earlier deciding
// review and the trees of the submission and version commits of the attempt repository. Blobs are
// read lazily through the returned Material; nothing is checked out or executed.
func (s *Service) reviewMaterial(ctx context.Context, db *gorm.DB, id uuid.UUID, maxTokens int) (aireview.Material, *Submission, *loaded, error) {
	var sub Submission
	if err := db.WithContext(ctx).Take(&sub, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return aireview.Material{}, nil, nil, errSubmissionGone
		}
		return aireview.Material{}, nil, nil, err
	}
	l, err := s.load(ctx, db, sub.AttemptID, false)
	if errors.Is(err, ErrNotFound) {
		return aireview.Material{}, nil, nil, errSubmissionGone
	}
	if err != nil {
		return aireview.Material{}, nil, nil, err
	}
	ref, err := katas.Ref(ctx, db, &l.KataRepo)
	if err != nil {
		return aireview.Material{}, nil, nil, err
	}
	prev, err := previousReview(ctx, db, &sub)
	if err != nil {
		return aireview.Material{}, nil, nil, err
	}
	m := l.Version.Manifest
	mat := aireview.Material{
		Kata: ref, KataTitle: m.Title, Version: l.Version.Semver().String(), AttemptName: l.Repo.Name,
		SubmissionNumber: sub.Number, VersionCommit: l.Version.CommitSHA, SubmissionCommit: sub.CommitSHA,
		LearnerInstructions: l.Version.LearnerInstructions, LearnerFile: m.Instructions.Learner.File,
		Previous: prev, MaxTokens: maxTokens,
		SpecialFiles: append(append([]string(nil), manifest.FileNames...), m.Instructions.Learner.File),
	}
	if l.Version.TeacherInstructions != nil {
		mat.TeacherInstructions = *l.Version.TeacherInstructions
	}
	if m.Instructions.Teacher != nil {
		mat.TeacherFile = m.Instructions.Teacher.File
		mat.SpecialFiles = append(mat.SpecialFiles, m.Instructions.Teacher.File)
	}
	for _, o := range m.Objectives {
		mat.Objectives = append(mat.Objectives, aireview.Objective{ID: o.ID, Title: o.Title, Checks: o.Checks})
	}
	repoID := sub.AttemptID
	read := func(rev string) ([]aireview.Entry, error) {
		_, es, err := s.Repos.Entries(ctx, repoID, rev)
		if err != nil {
			return nil, err
		}
		out := make([]aireview.Entry, len(es))
		for i, e := range es {
			out[i] = aireview.Entry{Path: e.Path, Mode: e.Mode, Object: e.Object, Size: e.Size}
		}
		return out, nil
	}
	if mat.SubmissionEntries, err = read(sub.CommitSHA); err != nil {
		return aireview.Material{}, nil, nil, err
	}
	if mat.VersionEntries, err = read(l.Version.CommitSHA); err != nil {
		return aireview.Material{}, nil, nil, err
	}
	if mat.Commits, mat.CommitsTotal, err = s.commits(ctx, repoID, l.Version.CommitSHA, sub.CommitSHA); err != nil {
		return aireview.Material{}, nil, nil, err
	}
	mat.Blob = func(object string) ([]byte, error) { return s.Repos.Blob(ctx, repoID, object) }
	return mat, &sub, l, nil
}

// commits lists the commits of repository repoID from the version commit to the submission commit
// for the review input (questionnaires-in-git Decision 12).
func (s *Service) commits(ctx context.Context, repoID uuid.UUID, from, to string) ([]aireview.Commit, int, error) {
	cs, total, err := s.Repos.Log(ctx, repoID, from, to, aireview.MaxCommits)
	if err != nil {
		return nil, 0, err
	}
	out := make([]aireview.Commit, len(cs))
	for i, c := range cs {
		out[i] = aireview.Commit{Short: c.Short, Time: c.Time, Subject: c.Subject, Paths: c.Paths, More: c.More}
	}
	return out, total, nil
}

// previousReview is the deciding review of the nearest earlier submission of sub's attempt that
// has one, or nil.
func previousReview(ctx context.Context, db *gorm.DB, sub *Submission) (*aireview.PreviousReview, error) {
	var subs []Submission
	if err := db.WithContext(ctx).Where("attempt_id = ? AND number < ?", sub.AttemptID, sub.Number).
		Find(&subs).Error; err != nil {
		return nil, err
	}
	if len(subs) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(subs))
	for i := range subs {
		ids[i] = subs[i].ID
	}
	var revs []Review
	if err := db.WithContext(ctx).Where("submission_id IN ?", ids).Find(&revs).Error; err != nil {
		return nil, err
	}
	bySub := map[uuid.UUID][]Review{}
	for _, r := range revs {
		bySub[r.SubmissionID] = append(bySub[r.SubmissionID], r)
	}
	var cands []aireview.PreviousReview
	for _, s := range subs {
		d := deciding(bySub[s.ID])
		if d == nil {
			continue
		}
		p := aireview.PreviousReview{Number: s.Number, Kind: string(d.ReviewerKind), Verdict: string(d.Verdict),
			Summary: d.Summary, UnmetObjectives: []string{}}
		for _, o := range d.Objectives {
			if !o.Met {
				p.UnmetObjectives = append(p.UnmetObjectives, o.ID)
			}
		}
		sort.Strings(p.UnmetObjectives)
		if d.Details != nil {
			for _, o := range d.Details.Objectives {
				for _, c := range o.Checks {
					if !c.Satisfied {
						p.UnmetChecks = append(p.UnmetChecks, c.Ref)
					}
				}
			}
		}
		cands = append(cands, p)
	}
	return aireview.ChoosePrevious(sub.Number, cands), nil
}

// isGitError reports a git hosting failure.
func isGitError(err error) bool { return errors.Is(err, repos.ErrGitUnavailable) }
