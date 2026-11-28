package attempts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

var fullCommitRe = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

const refExistsRetries = 3

// Submit tags commit as submission/<n> in the learner's attempt and records it.
func (s *Service) Submit(ctx context.Context, actor *identity.User, attemptID uuid.UUID, commit string) (*Submission, error) {
	if !fullCommitRe.MatchString(commit) {
		return nil, &BadRequestError{Msg: "commit must be a full commit id; use git rev-parse HEAD"}
	}
	var sub *Submission
	queued := false
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		l, err := s.load(ctx, tx, attemptID, true)
		if err != nil {
			return err
		}
		if !repos.CanRead(actor, &l.Repo) {
			return ErrNotFound
		}
		if !l.isLearner(actor.ID) {
			return ErrForbidden
		}
		var prev Submission
		err = tx.Where("attempt_id = ? AND commit_sha = ?", attemptID, commit).Take(&prev).Error
		if err == nil {
			return fmt.Errorf("%w as submission %d", ErrAlreadySubmitted, prev.Number)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var n int
		if err := tx.Model(&Submission{}).Where("attempt_id = ?", attemptID).
			Select("COALESCE(MAX(number), 0) + 1").Scan(&n).Error; err != nil {
			return err
		}
		// ponytail: if this transaction fails after the tag was created, the tag stays without a
		// row. It points at a pushed commit of the learner's own and harms nothing: a retry with the
		// same commit gets created=false for the same number and heals it; no cleanup job.
		for retry := 0; ; retry++ {
			_, err = s.Repos.CreateRef(ctx, attemptID, "refs/tags/submission/"+strconv.Itoa(n), commit, "refs/heads/main")
			if !errors.Is(err, repos.ErrRefExists) || retry == refExistsRetries {
				break
			}
			slog.WarnContext(ctx, "submission tag exists without a row; trying the next number",
				"attempt", attemptID, "number", n)
			n++
		}
		switch {
		case errors.Is(err, repos.ErrNotCommit):
			return ErrUnknownCommit
		case errors.Is(err, repos.ErrNotReachable):
			return ErrNotOnBranch
		case err != nil:
			return err
		}
		sub = &Submission{AttemptID: attemptID, Number: n, CommitSHA: commit}
		if err := tx.Create(sub).Error; err != nil {
			return err
		}
		if err := recompute(ctx, tx, attemptID); err != nil {
			return err
		}
		if err := publish(ctx, tx, "submission.created", actor.ID, &l.KataRepo,
			map[string]any{"attempt": attemptID, "submission": sub.ID}); err != nil {
			return err
		}
		queued = s.queueOnSubmit(ctx, tx, actor.ID, sub)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if d := s.aiFor(); queued && d != nil {
		d.ai.Poke()
	}
	return sub, nil
}
