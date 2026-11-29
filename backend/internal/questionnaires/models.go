// Package questionnaires holds agent-written forms for one learner.
//
// An agent (through the MCP server or the CLI, with a bearer token) or the learner in the browser
// creates a questionnaire: a title, an optional Markdown intro and 1 to 30 questions of the types
// single, multiple, text and scale. The learner answers it at /q/<id>; every answer is saved as a
// draft, one row per question, and the questionnaire ends submitted, declined, cancelled (by the
// agent) or expired.
//
// Rules that hold throughout the package:
//
//   - A questionnaire belongs to the user whose credential created it. Nobody else may see it,
//     administrators included: every other user gets not_found.
//   - Only a browser session answers, submits, declines or deletes; a bearer token may create, read,
//     wait and cancel.
//   - Answers are withheld from bearer tokens until the learner submits: drafts are the learner
//     thinking, and not even their count reaches a token.
//   - Katalog judges nothing. It validates shapes, keeps drafts and returns answers; there is no
//     correct-answer field and no scoring.
//
// This file holds the GORM models; the question shapes, the create body's parser and the answer
// checks live in the leaf package form (aliased in form.go).
package questionnaires

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
)

// Status is a questionnaire's state. Open is the only non-final one.
type Status string

const (
	StatusOpen      Status = "open"
	StatusSubmitted Status = "submitted"
	StatusDeclined  Status = "declined"
	StatusCancelled Status = "cancelled"
	StatusExpired   Status = "expired"
)

// Final reports whether s is one of the read-only end states.
func (s Status) Final() bool { return s != StatusOpen }

// Questionnaire is a row of questionnaires. ID is a UUIDv7 assigned on create (db.Model).
type Questionnaire struct {
	db.Model
	UserID    uuid.UUID  `gorm:"type:uuid"`
	Client    *string    // label of the creating client ("Claude Code", `token "laptop"`); nil for a session
	Title     string     // plain text
	Intro     string     // Markdown, "" when none
	Questions []Question `gorm:"serializer:json;type:jsonb"` // normalised by ParseCreate
	AttemptID *uuid.UUID `gorm:"type:uuid"`
	KataID    *uuid.UUID `gorm:"type:uuid"`
	// WorkspaceID links an ad-hoc questionnaire to the owner's workspace it is journaled in
	// (page-breadcrumbs); at most one of AttemptID, KataID and WorkspaceID is set.
	WorkspaceID *uuid.UUID `gorm:"type:uuid"`
	Status      Status
	ExpiresAt   time.Time
	EndedAt     *time.Time // set exactly when Status is final; the submission time when submitted
	// QuizID and KataVersionID are set for a questionnaire made from a kata quiz: the quiz's id and
	// the attempted version it came from (questionnaires-in-git Decision 6).
	QuizID        *string
	KataVersionID *uuid.UUID `gorm:"type:uuid"`
	// FetchedAt is the first bearer read of the answers of the submitted questionnaire; retention
	// runs from it (Decision 9).
	FetchedAt *time.Time
}

func (Questionnaire) TableName() string { return "questionnaires" }

// Answer is one question's stored answer (a draft until the questionnaire is submitted). Value is
// the normalised JSON CheckDraft returned, e.g. `"a"`, `["channels","ctx"]`, `3` or `{"other":"…"}`.
type Answer struct {
	QuestionnaireID uuid.UUID       `gorm:"type:uuid;primaryKey"`
	QuestionID      string          `gorm:"primaryKey"`
	Value           json.RawMessage `gorm:"serializer:json;type:jsonb"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (Answer) TableName() string { return "questionnaire_answers" }
