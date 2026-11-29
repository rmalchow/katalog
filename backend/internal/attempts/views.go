package attempts

import (
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/attempts/aireview"
)

// The JSON views of design.md Decision 10: camelCase, lists never null.

type KataRef struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
	// Title to EstimatedMinutes mirror the attempted version's manifest; lists never null.
	Title            string   `json:"title"`
	Summary          string   `json:"summary"`
	Languages        []string `json:"languages"`
	Tools            []string `json:"tools"`
	Topics           []string `json:"topics"`
	Difficulty       string   `json:"difficulty"`
	EstimatedMinutes int      `json:"estimatedMinutes"`
	// Available: the caller may read the kata (false once its author made it private).
	Available bool `json:"available"`
	// HumanReviewers: an active user other than the learner may write the kata; attempt detail only.
	HumanReviewers *bool `json:"humanReviewers,omitempty"`
}

type Progress struct {
	Met   int `json:"met"`
	Total int `json:"total"`
}

// Item is an attempt in a list; Detail adds objectives and submissions.
type Item struct {
	ID              uuid.UUID  `json:"id"`
	Learner         string     `json:"learner"`
	Kata            KataRef    `json:"kata"`
	Version         string     `json:"version"`
	Name            string     `json:"name"`
	Branch          string     `json:"branch"`
	CloneURL        string     `json:"cloneUrl"`
	Status          Status     `json:"status"`
	Progress        Progress   `json:"progress"`
	StartedAt       time.Time  `json:"startedAt"`
	LastActivityAt  time.Time  `json:"lastActivityAt"`
	PassedAt        *time.Time `json:"passedAt"`
	PassedTrust     *string    `json:"passedTrust"` // self_reported | trusted | reviewer; null unless passed
	SubmissionCount int        `json:"submissionCount"`
	AbandonedAt     *time.Time `json:"abandonedAt"` // null unless the learner abandoned it
	// Workspace ("<owner>/<name>", current) and WorkspaceID: the workspace the attempt is worked in;
	// null without one and for every reader but the learner (page-breadcrumbs).
	Workspace   *string    `json:"workspace"`
	WorkspaceID *uuid.UUID `json:"workspaceId"`
}

type ObjectiveStatus struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Met   *bool  `json:"met"` // nil before any review
}

type Detail struct {
	Item
	Objectives  []ObjectiveStatus `json:"objectives"`
	Submissions []SubmissionView  `json:"submissions"`
	// Quizzes are the attempted version's kata quizzes with their answer files read from main ([]
	// for a version without quizzes).
	Quizzes []QuizStatus `json:"quizzes"`
}

type SubmissionView struct {
	ID          uuid.UUID    `json:"id"`
	Number      int          `json:"number"`
	Tag         string       `json:"tag"`
	Commit      string       `json:"commit"`
	SubmittedAt time.Time    `json:"submittedAt"`
	Reviews     []ReviewView `json:"reviews"`
	// ReviewRequest is the submission's most recent review request; attempt detail only, else null.
	ReviewRequest *RequestView `json:"reviewRequest"`
	// AIReview is the state of the submission's most recent platform review job; attempt detail
	// only, null when it has none.
	AIReview *AIReviewSummary `json:"aiReview"`
	// AIReviewAvailability is whether the viewer may request a platform review of the submission now
	// and why not; attempt detail only (review-on-submit Decision 3).
	AIReviewAvailability *AIReviewAvailability `json:"aiReviewAvailability"`
}

// AIReviewAvailability is canRequest and reason of the platform review state, per submission.
type AIReviewAvailability struct {
	CanRequest bool            `json:"canRequest"`
	Reason     *AIReviewReason `json:"reason"`
}

// AIReviewSummary is a submission's platform review job as the attempt detail shows it.
type AIReviewSummary struct {
	State string         `json:"state"` // queued | running | done | failed
	JobID uuid.UUID      `json:"jobId"`
	Error *AIReviewError `json:"error"`
	// CreatedAt and StartedAt time the job (review-on-submit Decision 6: the page's elapsed time).
	CreatedAt time.Time  `json:"createdAt"`
	StartedAt *time.Time `json:"startedAt"`
}

// AIReviewError is a failed job's code and the message the learner reads (design Decision 15).
type AIReviewError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// RequestView is a review request as the attempt detail shows it.
type RequestView struct {
	ID        uuid.UUID  `json:"id"`
	State     string     `json:"state"`
	Message   string     `json:"message"`
	CreatedAt time.Time  `json:"createdAt"`
	ClosedAt  *time.Time `json:"closedAt"`
}

func newRequestView(r *ReviewRequest) *RequestView {
	return &RequestView{ID: r.ID, State: r.State, Message: r.Message, CreatedAt: r.CreatedAt, ClosedAt: r.ClosedAt}
}

// RequestItem is a review request in a list or as the answer of POST and DELETE.
type RequestItem struct {
	RequestView
	Learner    string            `json:"learner"`
	Attempt    RequestAttempt    `json:"attempt"`
	Submission RequestSubmission `json:"submission"`
	Kata       RequestKata       `json:"kata"`
}

type RequestAttempt struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type RequestSubmission struct {
	ID     uuid.UUID `json:"id"`
	Number int       `json:"number"`
}

type RequestKata struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
	Title string `json:"title"`
}

type ReviewView struct {
	ID           uuid.UUID         `json:"id"`
	SubmissionID uuid.UUID         `json:"submissionId"`
	ReviewerKind ReviewerKind      `json:"reviewerKind"`
	Reviewer     string            `json:"reviewer"`
	Trust        string            `json:"trust"`
	Verdict      Verdict           `json:"verdict"`
	Met          int               `json:"met"`
	Total        int               `json:"total"`
	Objectives   []ObjectiveResult `json:"objectives"`
	Summary      string            `json:"summary"`
	CreatedAt    time.Time         `json:"createdAt"`
	Deciding     bool              `json:"deciding,omitempty"`
	Details      *aireview.Details `json:"details"` // server_ai only, else null
}

func newReviewView(r *Review, reviewer string, total int) ReviewView {
	objs := r.Objectives
	if objs == nil {
		objs = []ObjectiveResult{}
	}
	return ReviewView{ID: r.ID, SubmissionID: r.SubmissionID, ReviewerKind: r.ReviewerKind, Reviewer: reviewer,
		Trust: r.ReviewerKind.Trust(), Verdict: r.Verdict, Met: r.ObjectivesMet, Total: total,
		Objectives: objs, Summary: r.Summary, CreatedAt: r.CreatedAt, Details: r.Details}
}

func newSubmissionView(s *Submission, reviews []ReviewView) SubmissionView {
	if reviews == nil {
		reviews = []ReviewView{}
	}
	return SubmissionView{ID: s.ID, Number: s.Number, Tag: "submission/" + itoa(s.Number), Commit: s.CommitSHA,
		SubmittedAt: s.CreatedAt, Reviews: reviews}
}
