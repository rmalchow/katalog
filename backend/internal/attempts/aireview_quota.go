package attempts

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai"
)

// Job states counted against the quotas (design Decision 6): failed jobs are never charged.
var (
	dailyStates      = []string{"queued", "running", "done"}
	submissionStates = []string{"done"}
)

const quotaWindow = 24 * time.Hour

// reviewQuota is the learner's use of both quotas.
type reviewQuota struct {
	PerDay, UsedToday, PerSubmission, UsedForSubmission int
	NextAt                                              time.Time // oldest counted job + 24 h; zero when none
}

func (q reviewQuota) dailyLeft() bool      { return q.UsedToday < q.PerDay }
func (q reviewQuota) submissionLeft() bool { return q.UsedForSubmission < q.PerSubmission }

// quota counts learner's review jobs of the last 24 hours and the done review jobs of submission.
func quota(ctx context.Context, db *gorm.DB, set ai.Settings, learner, submission uuid.UUID) (reviewQuota, error) {
	q := reviewQuota{PerDay: set.Limits.ReviewsPerUserPerDay, PerSubmission: set.Limits.ReviewsPerSubmission}
	since := time.Now().Add(-quotaWindow)
	var err error
	if q.UsedToday, err = ai.CountUserJobs(ctx, db, KindReview, learner, since, dailyStates...); err != nil {
		return q, err
	}
	if q.UsedForSubmission, err = ai.CountSubjectJobs(ctx, db, KindReview, subjectSubmission, submission,
		submissionStates...); err != nil {
		return q, err
	}
	if !q.dailyLeft() {
		oldest, ok, err := ai.OldestUserJob(ctx, db, KindReview, learner, since, dailyStates...)
		if err != nil {
			return q, err
		}
		if ok {
			q.NextAt = oldest.Add(quotaWindow)
		}
	}
	return q, nil
}

// queueOnSubmit queues a platform review of sub for learner inside tx when the instance reviews on
// submit and the daily quota leaves room (design Decision 17). It runs in a savepoint, so nothing it
// does can make the submission fail; it reports whether a job was queued (Poke after commit).
func (s *Service) queueOnSubmit(ctx context.Context, tx *gorm.DB, learner uuid.UUID, sub *Submission) bool {
	d := s.aiFor()
	if d == nil {
		return false
	}
	queued := false
	err := tx.Transaction(func(stx *gorm.DB) error {
		set, err := d.ai.Current(ctx, stx)
		if err != nil {
			return err
		}
		if !set.ReviewsOn() || set.ReviewMode != "on_submit" {
			return nil
		}
		q, err := quota(ctx, stx, set, learner, sub.ID)
		if err != nil {
			return err
		}
		if !q.dailyLeft() {
			slog.InfoContext(ctx, "platform review on submit skipped: daily quota used", "submission", sub.ID)
			return nil
		}
		subID := sub.ID
		if _, err := d.ai.Enqueue(ctx, stx, ai.EnqueueInput{Kind: KindReview, SubjectType: subjectSubmission,
			SubjectID: &subID, UserID: &learner,
			Payload: reviewPayload{Attempt: sub.AttemptID, Submission: sub.ID, Trigger: triggerSubmit}}); err != nil {
			return err
		}
		queued = true
		return nil
	})
	switch {
	case err == nil:
	case errors.Is(err, ai.ErrAIOff), errors.Is(err, ai.ErrBudgetExhausted):
		slog.InfoContext(ctx, "platform review on submit skipped", "submission", sub.ID, "reason", err)
	default:
		slog.ErrorContext(ctx, "platform review on submit failed; the submission is recorded", "submission", sub.ID, "error", err)
	}
	return queued && err == nil
}
