package attempts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai"
	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/attempts/aireview"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// KindReview is the ai_jobs kind of a platform review; its subject is a submission.
const KindReview = "review"

const subjectSubmission = "submission"

// Triggers of a review job's payload.
const (
	triggerRequest = "request"
	triggerSubmit  = "submit"
)

// reviewPayload is a review job's payload: references only, never a prompt.
type reviewPayload struct {
	Attempt    uuid.UUID `json:"attempt"`
	Submission uuid.UUID `json:"submission"`
	Trigger    string    `json:"trigger"`
}

// aiDeps are what platform reviews need besides the attempts service (design Decision 1).
type aiDeps struct {
	svc       *Service
	ai        *ai.Service
	hub       *events.Hub
	publicURL string
}

var deps atomic.Pointer[aiDeps]

// UseAI enables platform reviews for s: the job kind registered at init runs with these, and the
// endpoints answer. Without it reviews are off. Repeated calls replace the dependencies.
func (s *Service) UseAI(aiSvc *ai.Service, hub *events.Hub, publicURL string) {
	if aiSvc == nil {
		deps.Store(nil)
		return
	}
	deps.Store(&aiDeps{svc: s, ai: aiSvc, hub: hub, publicURL: strings.TrimRight(publicURL, "/")})
}

// aiFor returns the dependencies when UseAI was called for s.
func (s *Service) aiFor() *aiDeps {
	d := deps.Load()
	if d == nil || d.svc != s {
		return nil
	}
	return d
}

func init() {
	ai.Register(ai.Kind{Name: KindReview, Task: provider.TaskReview, Budget: ai.Fail,
		Run: runReview, Store: storeReview, EventData: reviewEventData,
		Escalates:          func(ai.Job) bool { return true },
		InterruptedMessage: func(ai.Job) string { return interruptedReview }})
	notifications.Register(notifications.Type{
		Name: TypeAIReviewReady, Label: "Platform AI review of your submission",
		Description: "The platform's AI reviewer finished a review you requested or that ran on submit.",
		Inbox:       true, Email: false, Render: renderAIReviewReady,
	})
}

// interruptedReview is the message of a review job cut off by a restart (ai-cleanups Decision 1).
const interruptedReview = "The review was interrupted (server restart). Request it again."

// materialTimeout bounds reading and assembling a submission from git (ai-cleanups Decision 3), so a
// git service that does not answer fails the job instead of holding it until its lease expires.
const materialTimeout = 2 * time.Minute

// TypeAIReviewReady tells the learner that a platform review was stored.
const TypeAIReviewReady = "ai_review_ready"

func renderAIReviewReady(r notifications.Row) notifications.Rendered {
	href := ""
	if r.AttemptID != nil {
		href = "/attempts/" + r.AttemptID.String()
	}
	verdict := "needs work"
	if r.Data["verdict"] == string(VerdictPassed) {
		verdict = "passed"
	}
	return notifications.Rendered{
		Title: fmt.Sprintf("Platform review of submission %v: %s", r.Data["number"], verdict),
		Text: fmt.Sprintf("%v · %v of %v objectives met. Open the attempt for the reasoning per check and hints.",
			r.Data["kataTitle"], r.Data["met"], r.Data["total"]),
		Link: notifications.Link{Label: "Open the attempt", Href: href},
	}
}

func reviewEventData(j ai.Job) map[string]any {
	data := map[string]any{}
	if j.SubjectID != nil {
		data["submission"] = *j.SubjectID
	}
	var p reviewPayload
	if json.Unmarshal(j.Payload, &p) == nil && p.Attempt != uuid.Nil {
		data["attempt"] = p.Attempt
	}
	return data
}

// reviewOutcome is what runReview hands to storeReview.
type reviewOutcome struct {
	submission uuid.UUID
	derived    aireview.Derived
}

// modelLabel is "<model> via <provider>", or "<model> on this instance" for a local provider.
func modelLabel(model string, s ai.Settings) string {
	if s.Local() {
		return model + " on this instance"
	}
	if p := s.ProviderDisplayName(); p != "" {
		return model + " via " + p
	}
	return model
}

// runReview builds the input from git, calls the model once (plus A1's one repair) and derives the
// review. It runs outside any transaction and never executes what it reads.
func runReview(ctx context.Context, job ai.Job, call ai.Caller) (ai.Outcome, error) {
	d := deps.Load()
	if d == nil {
		return ai.Outcome{}, &ai.JobError{Code: "internal", Message: "platform reviews are not wired in this process"}
	}
	var p reviewPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil || job.SubjectID == nil {
		return ai.Outcome{}, &ai.JobError{Code: "internal", Message: "the job has no submission"}
	}
	set, err := d.ai.Current(ctx, d.svc.DB)
	if err != nil {
		return ai.Outcome{}, err
	}
	in, err := d.svc.reviewInput(ctx, *job.SubjectID, set.MaxInputTokens)
	if err != nil {
		return ai.Outcome{}, err
	}
	res, err := call(ctx, provider.Request{Task: provider.TaskReview, System: in.System, Stable: in.Stable,
		Volatile: in.Volatile, SchemaName: aireview.SchemaName, Schema: aireview.Schema(in.Objectives),
		MaxOutputTokens: aireview.MaxOutputTokens, Effort: aireview.Effort,
		Normalize: func(raw []byte) []byte { return aireview.Normalize(raw, in.Objectives) }},
		func(raw []byte) []string { return aireview.Validate(raw, in.Objectives) })
	if err != nil {
		return ai.Outcome{}, err
	}
	var a aireview.Answer
	if err := json.Unmarshal(res.Raw, &a); err != nil {
		return ai.Outcome{}, &ai.JobError{Code: "invalid_output", Message: "the answer could not be decoded"}
	}
	der := aireview.Derive(a, in)
	der.Details.JobID = job.ID.String()
	der.Details.Model = res.Model
	der.Details.Provider = set.ProviderDisplayName()
	der.Details.Local = set.Local()
	der.Details.ModelLabel = modelLabel(res.Model, set)
	if e := res.Escalation; e != nil {
		der.Details.Escalation = &aireview.Escalation{FromModel: e.FromModel, FromConfidence: e.FromConfidence, Model: e.Model}
	}
	return ai.Outcome{Result: der.Result, Data: &reviewOutcome{submission: *job.SubjectID, derived: der}}, nil
}

// reviewInput reads submission's material from git and builds the review input within
// materialTimeout. A submission that cannot be read or assembled fails at once with a reason the
// learner can act on (ai-cleanups Decision 3); a stopping worker's cancelled context is returned as
// is, so the job is failed as interrupted.
func (s *Service) reviewInput(ctx context.Context, submission uuid.UUID, maxTokens int) (*aireview.Input, error) {
	rctx, cancel := context.WithTimeout(ctx, materialTimeout)
	defer cancel()
	mat, _, _, err := s.reviewMaterial(rctx, s.DB, submission, maxTokens)
	if err == nil {
		var in *aireview.Input
		if in, err = buildInput(mat); err == nil {
			return in, nil
		}
	}
	var je *ai.JobError
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.As(err, &je):
		return nil, err
	case errors.Is(err, errSubmissionGone):
		return nil, &ai.JobError{Code: "submission_deleted", Message: "the submission was deleted"}
	case isGitError(err):
		return nil, &ai.JobError{Code: "git_unavailable", Message: "git hosting is unavailable"}
	case rctx.Err() != nil:
		return nil, &ai.JobError{Code: "git_unavailable", Message: "git hosting did not answer within 2 minutes"}
	case errors.Is(err, repos.ErrNotFound), errors.Is(err, repos.ErrNotCommit):
		return nil, &ai.JobError{Code: "submission_unreadable", Message: "the submission's commit could not be read from its repository"}
	}
	slog.ErrorContext(ctx, "platform review: reading the submission", "submission", submission, "error", err)
	return nil, &ai.JobError{Code: "submission_unreadable", Message: "the submission could not be read"}
}

// buildInput is aireview.Build with its refusal as the job error submission_too_large.
func buildInput(mat aireview.Material) (*aireview.Input, error) {
	in, err := aireview.Build(mat)
	var tl *aireview.TooLargeError
	switch {
	case errors.As(err, &tl):
		return nil, &ai.JobError{Code: "submission_too_large", Message: tooLargeText(tl)}
	case isGitError(err):
		return nil, &ai.JobError{Code: "git_unavailable", Message: "git hosting is unavailable"}
	}
	return in, err
}

// tooLargeText is "The changed files need about 71 200 tokens; this instance reviews at most 60 000."
func tooLargeText(tl *aireview.TooLargeError) string {
	return fmt.Sprintf("The changed files need about %s tokens; this instance reviews at most %s.",
		aireview.Thousands(tl.Needed), aireview.Thousands(tl.Allowed))
}

// storeReview stores the derived review in A1's finishing transaction (design Decision 13).
func storeReview(ctx context.Context, tx *gorm.DB, job ai.Job, out ai.Outcome) error {
	o, ok := out.Data.(*reviewOutcome)
	if !ok {
		return errors.New("attempts: review outcome missing")
	}
	d := deps.Load()
	if d == nil {
		return errors.New("attempts: platform reviews are not wired")
	}
	var sub Submission
	if err := tx.WithContext(ctx).Take(&sub, "id = ?", o.submission).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &ai.JobError{Code: "submission_deleted", Message: "the submission was deleted"}
		}
		return err
	}
	l, err := d.svc.load(ctx, tx, sub.AttemptID, true)
	if errors.Is(err, ErrNotFound) {
		return &ai.JobError{Code: "submission_deleted", Message: "the submission was deleted"}
	}
	if err != nil {
		return err
	}
	der := o.derived
	objs := make([]ObjectiveResult, len(der.Objectives))
	for i, r := range der.Objectives {
		objs[i] = ObjectiveResult{ID: r.ID, Met: r.Met, Comment: r.Comment}
	}
	details := der.Details
	jobID := job.ID
	rev := &Review{SubmissionID: sub.ID, ReviewerKind: ReviewerServerAI, Verdict: Verdict(der.Verdict),
		Objectives: objs, ObjectivesMet: der.Met, Summary: der.Summary, Details: &details, AIJobID: &jobID}
	if err := tx.WithContext(ctx).Create(rev).Error; err != nil {
		return err
	}
	if err := recompute(ctx, tx, sub.AttemptID); err != nil {
		return err
	}
	learner := *l.Repo.OwnerID
	if err := publish(ctx, tx, "review.posted", learner, &l.KataRepo,
		map[string]any{"attempt": sub.AttemptID, "submission": sub.ID}); err != nil {
		return err
	}
	if err := notifications.Notify(ctx, tx, notifications.N{
		Type: TypeAIReviewReady, Users: []uuid.UUID{learner}, Actor: uuid.Nil,
		KataID: &l.KataRepo.ID, AttemptID: &sub.AttemptID,
		Data: map[string]any{"number": sub.Number, "verdict": der.Verdict, "met": der.Met, "total": der.Total,
			"kataTitle": l.Version.Manifest.Title},
		Key: TypeAIReviewReady + ":" + rev.ID.String(),
	}); err != nil {
		return err
	}
	return tx.WithContext(ctx).Exec(`UPDATE ai_jobs SET input_digest = ? WHERE id = ?`,
		details.Input.Digest, job.ID).Error
}
