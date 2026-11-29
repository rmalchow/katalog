// Package attempts holds learner attempts at a kata. An attempt is a repository of kind attempt;
// a submission is a server-set submission/<n> tag on one of its commits; a review judges exactly
// one submission.
package attempts

import (
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/attempts/aireview"
	"gitlab.rand0m.me/share/katalog/backend/internal/db"
)

type Status string

const (
	StatusInProgress       Status = "in_progress"
	StatusSubmitted        Status = "submitted"
	StatusNeedsCorrections Status = "needs_corrections"
	StatusPassed           Status = "passed"
)

type ReviewerKind string

const (
	ReviewerAI       ReviewerKind = "ai"
	ReviewerHuman    ReviewerKind = "human"
	ReviewerServerAI ReviewerKind = "server_ai"
)

type Verdict string

const (
	VerdictPassed    Verdict = "passed"
	VerdictNeedsWork Verdict = "needs_work"
)

// Attempt is the row of an attempt repository; ID is the repository's id.
type Attempt struct {
	db.Model
	KataID        uuid.UUID `gorm:"type:uuid"`
	KataVersionID uuid.UUID `gorm:"type:uuid"`
	Status        Status
	ObjectivesMet int
	PassedAt      *time.Time
	PassedTrust   *string    // trust of the highest-ranked passing deciding review; nil unless passed
	AbandonedAt   *time.Time // set while the learner has abandoned (hidden) the attempt
	WorkspaceID   *uuid.UUID `gorm:"type:uuid"` // the learner's workspace it is worked in, or nil
}

func (Attempt) TableName() string { return "attempts" }

// Submission is one numbered hand-in of a commit.
type Submission struct {
	db.Model
	AttemptID uuid.UUID `gorm:"type:uuid"`
	Number    int
	CommitSHA string
}

func (Submission) TableName() string { return "submissions" }

// ObjectiveResult is one objective's verdict inside a review.
type ObjectiveResult struct {
	ID      string `json:"id"`
	Met     bool   `json:"met"`
	Comment string `json:"comment,omitempty"`
}

// Review is one reviewer's judgement of one submission.
type Review struct {
	db.Model
	SubmissionID  uuid.UUID  `gorm:"type:uuid"`
	ReviewerID    *uuid.UUID `gorm:"type:uuid"` // nil for server_ai: the platform reviewed it
	ReviewerKind  ReviewerKind
	Verdict       Verdict
	Objectives    []ObjectiveResult `gorm:"serializer:json;type:jsonb"`
	ObjectivesMet int
	Summary       string
	Details       *aireview.Details `gorm:"serializer:json;type:jsonb"` // server_ai only
	AIJobID       *uuid.UUID        `gorm:"column:ai_job_id;type:uuid"`
}

func (Review) TableName() string { return "reviews" }

// Trust is how far a review of this kind can be believed.
func (k ReviewerKind) Trust() string {
	switch k {
	case ReviewerHuman:
		return "reviewer"
	case ReviewerServerAI:
		return "trusted"
	}
	return "self_reported"
}

func (k ReviewerKind) rank() int {
	switch k {
	case ReviewerHuman:
		return 3
	case ReviewerServerAI:
		return 2
	case ReviewerAI:
		return 1
	}
	return 0
}
