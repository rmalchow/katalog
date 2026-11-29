// Package katas is the kata catalogue: repositories of kind kata, whose versions are git tags
// (vMAJOR.MINOR.PATCH) indexed from the repo's tags into kata_versions.
package katas

import (
	"crypto/rand"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

// Kata is the catalogue row of a kata repository; ID is the repository's id.
type Kata struct {
	db.Model
	ShortID         string
	LatestVersionID *uuid.UUID `gorm:"type:uuid"`
	StarCount       int        `gorm:"->"` // read-only: only stars.go moves it
}

func (Kata) TableName() string { return "katas" }

// BeforeCreate assigns the UUIDv7 and, when not preset, a fresh short id.
func (k *Kata) BeforeCreate(tx *gorm.DB) error {
	if k.ShortID == "" {
		k.ShortID = newShortID()
	}
	return k.Model.BeforeCreate(tx)
}

// shortIDAlphabet is lowercase Crockford base32: digits and letters without i, l, o, u.
const shortIDAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// newShortID draws a random short id; a variable so a test can force a collision.
var newShortID = func() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // crypto/rand.Read never fails
	for i := range b {
		b[i] = shortIDAlphabet[b[i]%32] // 256 = 8 × 32: uniform
	}
	return string(b)
}

// parseShortID lowercases s and reports whether it is a well-formed short id.
func parseShortID(s string) (string, bool) {
	if len(s) != 8 {
		return "", false
	}
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if !strings.ContainsRune(shortIDAlphabet, rune(c)) {
			return "", false
		}
		b[i] = c
	}
	return string(b), true
}

// KataVersion is one immutable, indexed version tag of a kata.
type KataVersion struct {
	db.Model
	KataID              uuid.UUID `gorm:"type:uuid"`
	Major, Minor, Patch int
	CommitSHA           string
	Manifest            manifest.Manifest `gorm:"serializer:json;type:jsonb"`
	LearnerInstructions string
	TeacherInstructions *string
	SearchText          string
	// Quizzes are the version's kata quizzes, parsed from their files at indexing, in manifest order
	// (questionnaires-in-git Decision 6); empty for format version 1.
	Quizzes []StoredQuiz `gorm:"serializer:json;type:jsonb"`
	// State is pending_check, published or held (kata-checks design.md Decision 11); only published
	// versions are listed, searched, startable and eligible as the latest.
	State       string
	Unchecked   bool       // published without a finished check
	PublishedAt *time.Time // when it became published; nil until then
	ReleasedAt  *time.Time
	ReleasedBy  *uuid.UUID `gorm:"type:uuid"`
	ReleaseNote *string
	// An admin's acknowledgement of a held version (held-acknowledge Decision 1): it stays held but
	// leaves the attention lists; cleared on every state change.
	AcknowledgedAt  *time.Time
	AcknowledgedBy  *uuid.UUID `gorm:"type:uuid"`
	AcknowledgeNote *string
}

// StoredQuiz is one kata quiz of a version as stored and served: its manifest entry and its
// normalised questionnaire body, flattened.
type StoredQuiz struct {
	ID   string        `json:"id"`
	When manifest.When `json:"when"`
	File string        `json:"file"`
	manifest.QuizBody
}

// Quiz returns the quiz with id, or nil.
func (v *KataVersion) Quiz(id string) *StoredQuiz {
	for i := range v.Quizzes {
		if v.Quizzes[i].ID == id {
			return &v.Quizzes[i]
		}
	}
	return nil
}

// ManifestQuiz is q as manifest.Quiz with its body, for the answer file functions.
func (q StoredQuiz) ManifestQuiz() manifest.Quiz {
	body := q.QuizBody
	return manifest.Quiz{ID: q.ID, File: q.File, When: q.When, Body: &body}
}

// storedQuizzes are the quizzes of a loaded manifest as stored.
func storedQuizzes(m *manifest.Manifest) []StoredQuiz {
	out := []StoredQuiz{}
	for _, q := range m.Quizzes {
		s := StoredQuiz{ID: q.ID, When: q.When, File: q.File}
		if q.Body != nil {
			s.QuizBody = *q.Body
		}
		out = append(out, s)
	}
	return out
}

// Version states.
const (
	StatePendingCheck = "pending_check"
	StatePublished    = "published"
	StateHeld         = "held"
)

func (KataVersion) TableName() string { return "kata_versions" }

// BeforeCreate assigns the UUIDv7; a version created without a state is published now (fixtures and
// callers that predate checked publishing).
func (v *KataVersion) BeforeCreate(tx *gorm.DB) error {
	if v.State == "" {
		now := time.Now()
		v.State, v.PublishedAt = StatePublished, &now
	}
	if v.Quizzes == nil {
		v.Quizzes = []StoredQuiz{} // the column is NOT NULL; a nil slice would be stored as NULL
	}
	return v.Model.BeforeCreate(tx)
}

func (v *KataVersion) Semver() Semver { return Semver{v.Major, v.Minor, v.Patch} }

// Loaded returns a copy of the stored manifest with the instruction contents filled in.
func (v *KataVersion) Loaded() *manifest.Manifest {
	m := v.Manifest
	m.Instructions.Learner.Content = v.LearnerInstructions
	if m.Instructions.Teacher != nil {
		t := *m.Instructions.Teacher
		if v.TeacherInstructions != nil {
			t.Content = *v.TeacherInstructions
		}
		m.Instructions.Teacher = &t
	}
	if len(m.Quizzes) > 0 {
		m.Quizzes = append([]manifest.Quiz(nil), m.Quizzes...)
		for i := range m.Quizzes {
			if q := v.Quiz(m.Quizzes[i].ID); q != nil {
				body := q.QuizBody
				m.Quizzes[i].Body = &body
			}
		}
	}
	return &m
}
