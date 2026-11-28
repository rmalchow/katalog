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
// This file holds the GORM models and the question shapes; validate.go turns a create body into a
// normalised []Question and checks answer values against them.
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
	Status    Status
	ExpiresAt time.Time
	EndedAt   *time.Time // set exactly when Status is final; the submission time when submitted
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

// QuestionType is the kind of control a question is answered with.
type QuestionType string

const (
	TypeSingle   QuestionType = "single"   // one option id, or {"other": text} when Other
	TypeMultiple QuestionType = "multiple" // a list of distinct option ids
	TypeText     QuestionType = "text"     // a string
	TypeScale    QuestionType = "scale"    // an integer from Min to Max
)

// Option is one choice of a single or multiple question. Label is plain text, never Markdown.
type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Question is one normalised question: after ParseCreate every field of its type carries its value
// or default, and the fields of other types are zero. Its JSON (MarshalJSON) carries the common
// fields and only the fields of its own type, as the api spells them:
//
//	single:   options, other
//	multiple: options, min, max
//	text:     multiline, maxLength
//	scale:    min, max, minLabel, maxLabel (labels omitted when empty)
//
// Stored questions decode with the default json.Unmarshal.
type Question struct {
	ID       string       `json:"id"`
	Type     QuestionType `json:"type"`
	Label    string       `json:"label,omitempty"` // stepper name, plain text; "" shows "Question n"
	Prompt   string       `json:"prompt"`          // Markdown
	Required bool         `json:"required"`

	Options []Option `json:"options,omitempty"` // single, multiple
	Other   bool     `json:"other,omitempty"`   // single: offer a free-text "Other"

	Min int `json:"min,omitempty"` // multiple: fewest choices on submit; scale: lowest value
	Max int `json:"max,omitempty"` // multiple: most choices; scale: highest value

	MinLabel string `json:"minLabel,omitempty"` // scale
	MaxLabel string `json:"maxLabel,omitempty"` // scale

	Multiline bool `json:"multiline,omitempty"` // text
	MaxLength int  `json:"maxLength,omitempty"` // text: in characters (runes)
}

// questionJSON is the wire shape: pointers so each type emits exactly its own fields, zero values
// included (min 0, other false).
type questionJSON struct {
	ID        string       `json:"id"`
	Type      QuestionType `json:"type"`
	Label     string       `json:"label,omitempty"`
	Prompt    string       `json:"prompt"`
	Required  bool         `json:"required"`
	Options   []Option     `json:"options,omitempty"`
	Other     *bool        `json:"other,omitempty"`
	Min       *int         `json:"min,omitempty"`
	Max       *int         `json:"max,omitempty"`
	MinLabel  string       `json:"minLabel,omitempty"`
	MaxLabel  string       `json:"maxLabel,omitempty"`
	Multiline *bool        `json:"multiline,omitempty"`
	MaxLength *int         `json:"maxLength,omitempty"`
}

// MarshalJSON emits the common fields and the fields of q's type with their values.
func (q Question) MarshalJSON() ([]byte, error) {
	w := questionJSON{ID: q.ID, Type: q.Type, Label: q.Label, Prompt: q.Prompt, Required: q.Required}
	switch q.Type {
	case TypeSingle:
		w.Options, w.Other = q.Options, &q.Other
	case TypeMultiple:
		w.Options, w.Min, w.Max = q.Options, &q.Min, &q.Max
	case TypeText:
		w.Multiline, w.MaxLength = &q.Multiline, &q.MaxLength
	case TypeScale:
		w.Min, w.Max, w.MinLabel, w.MaxLabel = &q.Min, &q.Max, q.MinLabel, q.MaxLabel
	}
	return json.Marshal(w)
}

// hasOption reports whether id is one of q's option ids.
func (q Question) hasOption(id string) bool {
	for _, o := range q.Options {
		if o.ID == id {
			return true
		}
	}
	return false
}
