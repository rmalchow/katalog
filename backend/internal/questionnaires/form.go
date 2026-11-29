package questionnaires

import "gitlab.rand0m.me/share/katalog/backend/internal/questionnaires/form"

// The question shapes and the body and answer rules live in the leaf package form, shared with
// internal/manifest (kata quiz files) and internal/cli (answer files); these names keep this
// package's code and tests reading as before.
type (
	Question        = form.Question
	Option          = form.Option
	QuestionType    = form.QuestionType
	CreateRequest   = form.CreateRequest
	FieldError      = form.FieldError
	IncompleteError = form.IncompleteError
)

const (
	TypeSingle   = form.TypeSingle
	TypeMultiple = form.TypeMultiple
	TypeText     = form.TypeText
	TypeScale    = form.TypeScale

	MaxBodyBytes     = form.MaxBodyBytes
	MaxQuestions     = form.MaxQuestions
	MaxOptions       = form.MaxOptions
	MinOptions       = form.MinOptions
	MaxOpenPerUser   = form.MaxOpenPerUser
	MaxTitle         = form.MaxTitle
	MaxIntro         = form.MaxIntro
	MaxPrompt        = form.MaxPrompt
	MaxLabel         = form.MaxLabel
	MaxOptionLabel   = form.MaxOptionLabel
	MaxScaleLabel    = form.MaxScaleLabel
	MaxOtherText     = form.MaxOtherText
	DefaultMaxLength = form.DefaultMaxLength
	MaxMaxLength     = form.MaxMaxLength
	MaxScaleSpan     = form.MaxScaleSpan

	DefaultExpiresIn = form.DefaultExpiresIn
	MinExpiresIn     = form.MinExpiresIn
	MaxExpiresIn     = form.MaxExpiresIn
)

var (
	ErrTooLarge   = form.ErrTooLarge
	ParseCreate   = form.ParseCreate
	CheckDraft    = form.CheckDraft
	CheckComplete = form.CheckComplete
)
