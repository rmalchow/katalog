package attempts

import (
	"time"

	"github.com/google/uuid"
)

// The JSON views of design.md Decision 10: camelCase, lists never null.

type KataRef struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
	Title string `json:"title"`
	// Languages and Tools mirror the version's manifest; lists never null.
	Languages []string `json:"languages"`
	Tools     []string `json:"tools"`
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
	SubmissionCount int        `json:"submissionCount"`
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
}

type SubmissionView struct {
	ID          uuid.UUID    `json:"id"`
	Number      int          `json:"number"`
	Tag         string       `json:"tag"`
	Commit      string       `json:"commit"`
	SubmittedAt time.Time    `json:"submittedAt"`
	Reviews     []ReviewView `json:"reviews"`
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
}

func newReviewView(r *Review, reviewer string, total int) ReviewView {
	objs := r.Objectives
	if objs == nil {
		objs = []ObjectiveResult{}
	}
	return ReviewView{ID: r.ID, SubmissionID: r.SubmissionID, ReviewerKind: r.ReviewerKind, Reviewer: reviewer,
		Trust: r.ReviewerKind.Trust(), Verdict: r.Verdict, Met: r.ObjectivesMet, Total: total,
		Objectives: objs, Summary: r.Summary, CreatedAt: r.CreatedAt}
}

func newSubmissionView(s *Submission, reviews []ReviewView) SubmissionView {
	if reviews == nil {
		reviews = []ReviewView{}
	}
	return SubmissionView{ID: s.ID, Number: s.Number, Tag: "submission/" + itoa(s.Number), Commit: s.CommitSHA,
		SubmittedAt: s.CreatedAt, Reviews: reviews}
}
