package attempts

import (
	"context"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

type ReviewInput struct {
	ReviewerKind, Verdict string
	Objectives            []ObjectiveResult
	Summary               string
}

const (
	maxCommentLen = 2000
	maxSummaryLen = 20000
)

// PostReview records actor's review of a submission and recomputes its attempt.
func (s *Service) PostReview(ctx context.Context, actor *identity.User, submissionID uuid.UUID, in ReviewInput) (*Review, error) {
	kind := ReviewerKind(in.ReviewerKind)
	switch kind {
	case ReviewerAI, ReviewerHuman:
	case ReviewerServerAI:
		return nil, &InvalidReviewError{Msg: "reviewerKind server_ai is reserved"}
	default:
		return nil, &InvalidReviewError{Msg: "reviewerKind must be ai or human"}
	}
	var rev *Review
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var sub Submission
		if err := tx.Take(&sub, "id = ?", submissionID).Error; err != nil {
			return notFound(err)
		}
		l, err := s.load(ctx, tx, sub.AttemptID, true)
		if err != nil {
			return err
		}
		if !repos.CanRead(actor, &l.Repo) {
			return ErrNotFound
		}
		learner := l.isLearner(actor.ID)
		if (kind == ReviewerAI && !learner) || (kind == ReviewerHuman && (learner || !repos.CanWrite(actor, &l.KataRepo))) {
			return ErrForbidden
		}
		ids := make([]string, len(l.Version.Manifest.Objectives))
		for i, o := range l.Version.Manifest.Objectives {
			ids[i] = o.ID
		}
		objs, met, err := validateReview(in, ids)
		if err != nil {
			return err
		}
		rev = &Review{SubmissionID: sub.ID, ReviewerID: &actor.ID, ReviewerKind: kind, Verdict: Verdict(in.Verdict),
			Objectives: objs, ObjectivesMet: met, Summary: in.Summary}
		if err := tx.Create(rev).Error; err != nil {
			return err
		}
		if err := recompute(ctx, tx, sub.AttemptID); err != nil {
			return err
		}
		if err := publish(ctx, tx, "review.posted", *l.Repo.OwnerID, &l.KataRepo,
			map[string]any{"attempt": sub.AttemptID, "submission": sub.ID}); err != nil {
			return err
		}
		if kind != ReviewerHuman {
			return nil
		}
		// A human review answers the submission's open request and tells the learner.
		if err := answerRequest(ctx, tx, sub.ID, rev.ID); err != nil {
			return err
		}
		return notifyReviewPosted(ctx, tx, actor, l, sub.Number, rev.Verdict)
	})
	if err != nil {
		return nil, err
	}
	if kind == ReviewerHuman {
		notifications.Poke()
	}
	return rev, nil
}

// validateReview checks in against the version's objective ids and returns its objectives sorted
// by id with the number met.
func validateReview(in ReviewInput, ids []string) ([]ObjectiveResult, int, error) {
	bad := func(msg string) ([]ObjectiveResult, int, error) { return nil, 0, &InvalidReviewError{Msg: msg} }
	v := Verdict(in.Verdict)
	if v != VerdictPassed && v != VerdictNeedsWork {
		return bad("verdict must be passed or needs_work")
	}
	known := map[string]bool{}
	for _, id := range ids {
		known[id] = true
	}
	seen := map[string]bool{}
	met := 0
	for _, o := range in.Objectives {
		switch {
		case !known[o.ID]:
			return bad("unknown objective " + o.ID)
		case seen[o.ID]:
			return bad("objective " + o.ID + " is listed twice")
		case utf8.RuneCountInString(o.Comment) > maxCommentLen:
			return bad("comment of objective " + o.ID + " is longer than 2000 characters")
		}
		seen[o.ID] = true
		if o.Met {
			met++
		}
	}
	for _, id := range ids {
		if !seen[id] {
			return bad("objective " + id + " is missing")
		}
	}
	if n := utf8.RuneCountInString(in.Summary); strings.TrimSpace(in.Summary) == "" || n > maxSummaryLen {
		return bad("summary must be 1 to 20000 characters")
	}
	if v == VerdictPassed && met != len(ids) {
		for _, o := range in.Objectives {
			if !o.Met {
				return bad("a passing review must mark every objective met; " + o.ID + " is not")
			}
		}
	}
	objs := append([]ObjectiveResult(nil), in.Objectives...)
	sort.Slice(objs, func(i, j int) bool { return objs[i].ID < objs[j].ID })
	return objs, met, nil
}
