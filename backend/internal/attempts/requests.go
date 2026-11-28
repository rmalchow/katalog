package attempts

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// Request states.
const (
	RequestOpen      = "open"
	RequestAnswered  = "answered"
	RequestWithdrawn = "withdrawn"
)

const maxRequestMessage = 2000

var (
	ErrNotLatest       = errors.New("only the attempt's latest submission can be requested for review")
	ErrAlreadyReviewed = errors.New("the submission already has a human review; submit again to ask for another")
	ErrNoReviewer      = errors.New("nobody but you may review this kata")
	ErrRequestClosed   = errors.New("the review request is no longer open")
)

// ReviewRequest is a learner's request for a human review of one submission.
type ReviewRequest struct {
	ID             uuid.UUID `gorm:"type:uuid"`
	SubmissionID   uuid.UUID `gorm:"type:uuid"`
	AttemptID      uuid.UUID `gorm:"type:uuid"`
	KataID         uuid.UUID `gorm:"type:uuid"`
	RequesterID    uuid.UUID `gorm:"type:uuid"`
	Message        string
	State          string
	AnswerReviewID *uuid.UUID `gorm:"type:uuid"`
	CreatedAt      time.Time
	ClosedAt       *time.Time
}

func (ReviewRequest) TableName() string { return "review_requests" }

// Request asks the kata's writers for a human review of submission submissionID. created is false
// when an open request on it already existed (returned unchanged). An open request on an earlier
// submission of the attempt is withdrawn without a request_withdrawn notification.
func (s *Service) Request(ctx context.Context, actor *identity.User, submissionID uuid.UUID, message string) (rr *ReviewRequest, created bool, err error) {
	if utf8.RuneCountInString(message) > maxRequestMessage {
		return nil, false, &BadRequestError{Msg: "message must be at most 2000 characters"}
	}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var sub Submission
		if err := tx.Take(&sub, "id = ?", submissionID).Error; err != nil {
			return notFound(err)
		}
		// The attempt row lock serialises requests (and reviews) of one attempt, so a concurrent
		// second request sees the first; the partial unique index is the backstop.
		l, err := s.load(ctx, tx, sub.AttemptID, true)
		if err != nil {
			return err
		}
		if !repos.CanRead(actor, &l.Repo) {
			return ErrNotFound
		}
		if !l.isLearner(actor.ID) {
			return ErrForbidden
		}
		var latest int
		if err := tx.Raw(`SELECT max(number) FROM submissions WHERE attempt_id = ?`, sub.AttemptID).Scan(&latest).Error; err != nil {
			return err
		}
		if sub.Number != latest {
			return ErrNotLatest
		}
		var open ReviewRequest
		switch err := tx.Take(&open, "submission_id = ? AND state = ?", sub.ID, RequestOpen).Error; {
		case err == nil:
			rr = &open
			return nil
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}
		var human bool
		if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM reviews WHERE submission_id = ? AND reviewer_kind = ?)`,
			sub.ID, ReviewerHuman).Scan(&human).Error; err != nil {
			return err
		}
		if human {
			return ErrAlreadyReviewed
		}
		if ok, err := hasHumanReviewers(ctx, tx, &l.KataRepo, actor.ID); err != nil {
			return err
		} else if !ok {
			return ErrNoReviewer
		}

		var withdrawn []ReviewRequest
		if err := tx.Raw(`UPDATE review_requests SET state = ?, closed_at = now() WHERE attempt_id = ? AND state = ?
			RETURNING *`, RequestWithdrawn, sub.AttemptID, RequestOpen).Scan(&withdrawn).Error; err != nil {
			return err
		}
		for i := range withdrawn {
			if err := publishRequest(ctx, tx, "review.request.withdrawn", l, &withdrawn[i]); err != nil {
				return err
			}
		}

		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		rr = &ReviewRequest{ID: id, SubmissionID: sub.ID, AttemptID: sub.AttemptID, KataID: l.KataRepo.ID,
			RequesterID: actor.ID, Message: message, State: RequestOpen, CreatedAt: time.Now().UTC()}
		if err := tx.Create(rr).Error; err != nil {
			return err
		}
		created = true
		if err := notifyRequest(ctx, tx, TypeReviewRequested, actor, l, sub.Number, message); err != nil {
			return err
		}
		return publishRequest(ctx, tx, "review.requested", l, rr)
	})
	if err != nil {
		return nil, false, err
	}
	if created {
		notifications.Poke()
	}
	return rr, created, nil
}

// Withdraw closes the learner's open request id.
func (s *Service) Withdraw(ctx context.Context, actor *identity.User, id uuid.UUID) (*ReviewRequest, error) {
	var rr ReviewRequest
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Take(&rr, "id = ?", id).Error; err != nil {
			return notFound(err)
		}
		l, err := s.load(ctx, tx, rr.AttemptID, true)
		if err != nil {
			return err
		}
		if !repos.CanRead(actor, &l.Repo) {
			return ErrNotFound
		}
		if !l.isLearner(actor.ID) {
			return ErrForbidden
		}
		// Re-read under the attempt lock: a review may have answered it meanwhile.
		if err := tx.Take(&rr, "id = ?", id).Error; err != nil {
			return err
		}
		if rr.State != RequestOpen {
			return ErrRequestClosed
		}
		now := time.Now().UTC()
		rr.State, rr.ClosedAt = RequestWithdrawn, &now
		if err := tx.Model(&rr).Updates(map[string]any{"state": rr.State, "closed_at": now}).Error; err != nil {
			return err
		}
		var number int
		if err := tx.Raw(`SELECT number FROM submissions WHERE id = ?`, rr.SubmissionID).Scan(&number).Error; err != nil {
			return err
		}
		if err := notifyRequest(ctx, tx, TypeRequestWithdrawn, actor, l, number, rr.Message); err != nil {
			return err
		}
		return publishRequest(ctx, tx, "review.request.withdrawn", l, &rr)
	})
	if err != nil {
		return nil, err
	}
	notifications.Poke()
	return &rr, nil
}

// answerRequest marks the open request of submission sub answered by review rev; inside
// PostReview's transaction.
func answerRequest(ctx context.Context, tx *gorm.DB, sub, rev uuid.UUID) error {
	return tx.WithContext(ctx).Exec(`UPDATE review_requests SET state = ?, closed_at = now(), answer_review_id = ?
		WHERE submission_id = ? AND state = ?`, RequestAnswered, rev, sub, RequestOpen).Error
}

// hasHumanReviewers: an active user other than learner may write kataRepo.
func hasHumanReviewers(ctx context.Context, db *gorm.DB, kataRepo *repos.Repository, learner uuid.UUID) (bool, error) {
	writers, err := katas.Writers(ctx, db, kataRepo)
	if err != nil || len(writers) == 0 {
		return false, err
	}
	var ok bool
	err = db.WithContext(ctx).Raw(`SELECT EXISTS (SELECT 1 FROM users WHERE id IN ? AND id <> ? AND status = ?)`,
		writers, learner, identity.StatusActive).Scan(&ok).Error
	return ok, err
}

func publishRequest(ctx context.Context, tx *gorm.DB, typ string, l *loaded, rr *ReviewRequest) error {
	return publish(ctx, tx, typ, *l.Repo.OwnerID, &l.KataRepo,
		map[string]any{"reviewRequest": rr.ID, "attempt": rr.AttemptID, "submission": rr.SubmissionID})
}

// Notification types of review requests (design Decision 6).
const (
	TypeReviewRequested  = "review_requested"
	TypeReviewPosted     = "review_posted"
	TypeRequestWithdrawn = "request_withdrawn"
)

// maxNotifiedMessage: the message is cut to this many characters in the inbox and email.
const maxNotifiedMessage = 300

func init() {
	notifications.Register(notifications.Type{
		Name: TypeReviewRequested, Label: "Review requested at your kata",
		Description: "A learner asks for a human review of a submission at a kata you may write.",
		Inbox:       true, Email: true,
		Render: func(r notifications.Row) notifications.Rendered {
			text := "No message."
			if m, _ := r.Data["message"].(string); m != "" {
				text = fmt.Sprintf("%q", m)
			}
			return notifications.Rendered{
				Title: fmt.Sprintf("@%v asks for a review of submission %v of %v", r.Data["actor"], r.Data["submission"], r.Data["attempt"]),
				Text:  fmt.Sprintf("%s The review form is on the attempt page of %v.", text, r.Data["kataTitle"]),
				Link:  notifications.Link{Label: "Open the attempt", Href: submissionHref(r)},
			}
		},
	})
	notifications.Register(notifications.Type{
		Name: TypeReviewPosted, Label: "Human review of your submission",
		Description: "An author posts a human review of one of your submissions.",
		Inbox:       true, Email: true,
		Render: func(r notifications.Row) notifications.Rendered {
			return notifications.Rendered{
				Title: fmt.Sprintf("@%v reviewed submission %v: %v", r.Data["actor"], r.Data["submission"], r.Data["verdict"]),
				Text:  fmt.Sprintf("Your attempt %v at %v has a human review.", r.Data["attempt"], r.Data["kataTitle"]),
				Link:  notifications.Link{Label: "Open the attempt", Href: submissionHref(r)},
			}
		},
	})
	notifications.Register(notifications.Type{
		Name: TypeRequestWithdrawn, Label: "Review request withdrawn",
		Description: "A learner withdraws a review request at a kata you may write.",
		Inbox:       true, Email: false,
		Render: func(r notifications.Row) notifications.Rendered {
			return notifications.Rendered{
				Title: fmt.Sprintf("@%v withdrew the review request on %v", r.Data["actor"], r.Data["attempt"]),
				Text:  fmt.Sprintf("Submission %v at %v no longer waits for your review.", r.Data["submission"], r.Data["kataTitle"]),
				Link:  notifications.Link{Label: "Open the attempt", Href: submissionHref(r)},
			}
		},
	})
}

// submissionHref is "/attempts/<id>#submission-<n>".
func submissionHref(r notifications.Row) string {
	if r.AttemptID == nil {
		return ""
	}
	return fmt.Sprintf("/attempts/%s#submission-%v", r.AttemptID, r.Data["submission"])
}

// notifyRequest notifies the kata's writers of a request event by actor (the learner) on submission
// number of l.
func notifyRequest(ctx context.Context, tx *gorm.DB, typ string, actor *identity.User, l *loaded, number int, message string) error {
	writers, err := katas.Writers(ctx, tx, &l.KataRepo)
	if err != nil {
		return err
	}
	if r := []rune(message); len(r) > maxNotifiedMessage {
		message = string(r[:maxNotifiedMessage-1]) + "…"
	}
	data := map[string]any{"actor": actor.Handle, "kataTitle": l.Version.Manifest.Title, "attempt": l.Repo.Name,
		"submission": number}
	if typ == TypeReviewRequested {
		data["message"] = message
	}
	return notifications.Notify(ctx, tx, notifications.N{Type: typ, Users: writers, Actor: actor.ID,
		KataID: &l.KataRepo.ID, AttemptID: &l.Attempt.ID, Data: data})
}

// notifyReviewPosted tells the learner of l that reviewer posted a human review on submission number.
func notifyReviewPosted(ctx context.Context, tx *gorm.DB, reviewer *identity.User, l *loaded, number int, v Verdict) error {
	return notifications.Notify(ctx, tx, notifications.N{Type: TypeReviewPosted, Users: []uuid.UUID{*l.Repo.OwnerID},
		Actor: reviewer.ID, KataID: &l.KataRepo.ID, AttemptID: &l.Attempt.ID,
		Data: map[string]any{"actor": reviewer.Handle, "kataTitle": l.Version.Manifest.Title, "attempt": l.Repo.Name,
			"submission": number, "verdict": string(v)}})
}
