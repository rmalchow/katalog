// Package form parses and checks questionnaire bodies and answer values without touching a
// database: the create body of POST /api/v1/questionnaires, a kata's quiz files (internal/manifest)
// and the answer files the CLI writes (internal/manifest, internal/cli) share these rules. It is a
// leaf package so that manifest can import it without an import cycle through questionnaires.
package form

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of a questionnaire and its answers (design.md Decisions 1 and 2).
const (
	MaxBodyBytes     = 64 << 10 // create body; larger is 413 too_large
	MaxQuestions     = 30
	MaxOptions       = 20
	MinOptions       = 2
	MaxOpenPerUser   = 20 // open and not past expiry; more is 429 too_many_questionnaires
	MaxTitle         = 200
	MaxIntro         = 4000
	MaxPrompt        = 4000
	MaxLabel         = 40 // question label
	MaxOptionLabel   = 200
	MaxScaleLabel    = 100
	MaxOtherText     = 500
	DefaultMaxLength = 2000
	MaxMaxLength     = 10000
	MaxScaleSpan     = 10 // max - min; 2 to 11 steps

	DefaultExpiresIn = 24 * time.Hour
	MinExpiresIn     = 5 * time.Minute
	MaxExpiresIn     = 7 * 24 * time.Hour
)

// ErrTooLarge is returned by ParseCreate for a body over MaxBodyBytes (413 too_large).
var ErrTooLarge = errors.New("request body too large")

// FieldError is a validation failure naming the place, e.g. Field "questions[2].options" and
// Message "at most 20 options". Its Error() is "<field>: <message>" (just the message without a
// field) and is safe to send as a 400 bad_request message.
type FieldError struct {
	Field   string
	Message string
}

func (e *FieldError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return e.Field + ": " + e.Message
}

func fieldErr(field, format string, args ...any) *FieldError {
	return &FieldError{Field: field, Message: fmt.Sprintf(format, args...)}
}

// IncompleteError is CheckComplete's failure (409 answers_incomplete): the ids of the questions
// that are required but unanswered, or multiple with fewer than min choices, in question order.
type IncompleteError struct {
	Questions []string
}

func (e *IncompleteError) Error() string {
	return "answers incomplete: " + strings.Join(e.Questions, ", ")
}

// CreateRequest is a validated, normalised create body. The links are checked for shape only;
// whether the attempt is the caller's and the kata visible is the service's job.
type CreateRequest struct {
	Title     string        // trimmed
	Intro     string        // "" when absent
	ExpiresIn time.Duration // DefaultExpiresIn when absent; 0 when absent from a quiz request
	Attempt   *uuid.UUID    // attempt id, or nil
	Kata      string        // "<owner>/<name>", or ""
	Workspace string        // "<owner>/<name>" of the caller's workspace, or "" (page-breadcrumbs)
	Questions []Question    // every default filled in
	// Quiz names a kata quiz of the attempted version (kata quiz questionnaires): the body then has
	// Attempt and no Title, Intro, Questions or Kata, which the service takes from the stored quiz.
	Quiz string
}

var (
	idPattern        = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	expiresInPattern = regexp.MustCompile(`^(\d+)([mhd])$`)
)

// Fields per question type, beyond the common ones.
var (
	commonFields = []string{"id", "type", "label", "prompt", "required"}
	typeFields   = map[QuestionType][]string{
		TypeSingle:   {"options", "other"},
		TypeMultiple: {"options", "min", "max"},
		TypeText:     {"multiline", "maxLength"},
		TypeScale:    {"min", "max", "minLabel", "maxLabel"},
	}
)

// ParseCreate validates a POST /api/v1/questionnaires body and fills in every default. It returns
// ErrTooLarge for a body over MaxBodyBytes and a *FieldError for anything else wrong: invalid JSON,
// unknown fields at any level (such as "correct"), fields of another question type, and every
// bound of design.md Decisions 1 and 2. A JSON null counts as an absent field.
func ParseCreate(body []byte) (*CreateRequest, error) {
	if len(body) > MaxBodyBytes {
		return nil, ErrTooLarge
	}
	top, err := decodeObject(body, "")
	if err != nil {
		return nil, err
	}
	if err := knownFields(top, "", []string{"title", "intro", "expiresIn", "attempt", "kata", "workspace", "questions", "quiz"}, ""); err != nil {
		return nil, err
	}
	if _, ok := top["quiz"]; ok {
		return parseQuizRequest(top)
	}
	req := &CreateRequest{ExpiresIn: DefaultExpiresIn}

	title, ok, err := str(top, "", "title")
	if err != nil {
		return nil, err
	}
	req.Title = strings.TrimSpace(title)
	if !ok || req.Title == "" {
		return nil, fieldErr("title", "required")
	}
	if n := utf8.RuneCountInString(req.Title); n > MaxTitle {
		return nil, fieldErr("title", "at most %d characters", MaxTitle)
	}
	if req.Intro, _, err = str(top, "", "intro"); err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(req.Intro) > MaxIntro {
		return nil, fieldErr("intro", "at most %d characters", MaxIntro)
	}
	if s, ok, err := str(top, "", "expiresIn"); err != nil {
		return nil, err
	} else if ok {
		if req.ExpiresIn, err = parseExpiresIn(s); err != nil {
			return nil, err
		}
	}

	attempt, hasAttempt, err := str(top, "", "attempt")
	if err != nil {
		return nil, err
	}
	kata, hasKata, err := str(top, "", "kata")
	if err != nil {
		return nil, err
	}
	workspace, hasWorkspace, err := str(top, "", "workspace")
	if err != nil {
		return nil, err
	}
	switch {
	case hasAttempt && hasKata:
		return nil, fieldErr("attempt", "give either attempt or kata, not both")
	case hasWorkspace && (hasAttempt || hasKata):
		return nil, fieldErr("workspace", "give one link: attempt, kata or workspace")
	case hasWorkspace:
		owner, name, found := strings.Cut(workspace, "/")
		if !found || owner == "" || name == "" || strings.Contains(name, "/") {
			return nil, fieldErr("workspace", "must be <owner>/<name>")
		}
		req.Workspace = workspace
	case hasAttempt:
		id, err := uuid.Parse(attempt)
		if err != nil {
			return nil, fieldErr("attempt", "must be an attempt id")
		}
		req.Attempt = &id
	case hasKata:
		owner, name, found := strings.Cut(kata, "/")
		if !found || owner == "" || name == "" || strings.Contains(name, "/") {
			return nil, fieldErr("kata", "must be <owner>/<name>")
		}
		req.Kata = kata
	}

	raw, ok := top["questions"]
	if !ok {
		return nil, fieldErr("questions", "required")
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fieldErr("questions", "must be a list")
	}
	if len(items) == 0 {
		return nil, fieldErr("questions", "at least one question")
	}
	if len(items) > MaxQuestions {
		return nil, fieldErr("questions", "at most %d questions", MaxQuestions)
	}
	seen := map[string]bool{}
	for i, item := range items {
		q, err := parseQuestion(item, fmt.Sprintf("questions[%d]", i))
		if err != nil {
			return nil, err
		}
		if seen[q.ID] {
			return nil, fieldErr(fmt.Sprintf("questions[%d].id", i), "duplicate id %q", q.ID)
		}
		seen[q.ID] = true
		req.Questions = append(req.Questions, q)
	}
	return req, nil
}

// parseQuizRequest reads a body with "quiz": the quiz id and the attempt, and optionally expiresIn
// (0 when absent, so the service can fall back to the quiz's own).
func parseQuizRequest(top map[string]json.RawMessage) (*CreateRequest, error) {
	quiz, _, err := str(top, "", "quiz")
	if err != nil {
		return nil, err
	}
	if !idPattern.MatchString(quiz) {
		return nil, fieldErr("quiz", "1 to 40 of a-z, 0-9 and -")
	}
	for _, k := range []string{"title", "intro", "questions", "kata", "workspace"} {
		if _, ok := top[k]; ok {
			return nil, fieldErr(k, "not allowed with quiz: a kata quiz brings its own")
		}
	}
	attempt, ok, err := str(top, "", "attempt")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fieldErr("attempt", "required with quiz")
	}
	id, err := uuid.Parse(attempt)
	if err != nil {
		return nil, fieldErr("attempt", "must be an attempt id")
	}
	req := &CreateRequest{Quiz: quiz, Attempt: &id}
	if s, ok, err := str(top, "", "expiresIn"); err != nil {
		return nil, err
	} else if ok {
		if req.ExpiresIn, err = parseExpiresIn(s); err != nil {
			return nil, err
		}
	}
	return req, nil
}

// ParseExpiresIn reads "30m", "24h", "7d" as the create body's expiresIn does.
func ParseExpiresIn(s string) (time.Duration, error) { return parseExpiresIn(s) }

// parseExpiresIn reads "30m", "24h", "7d" and checks MinExpiresIn ≤ d ≤ MaxExpiresIn.
func parseExpiresIn(s string) (time.Duration, error) {
	m := expiresInPattern.FindStringSubmatch(s)
	if m == nil {
		return 0, fieldErr("expiresIn", `digits and one unit m, h or d, e.g. "24h"`)
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n > int64(MaxExpiresIn/time.Minute) { // also guards the multiplication below
		return 0, fieldErr("expiresIn", "between 5m and 7d")
	}
	unit := map[string]time.Duration{"m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}[m[2]]
	d := time.Duration(n) * unit
	if d < MinExpiresIn || d > MaxExpiresIn {
		return 0, fieldErr("expiresIn", "between 5m and 7d")
	}
	return d, nil
}

func parseQuestion(raw json.RawMessage, path string) (Question, error) {
	var q Question
	m, err := decodeObject(raw, path)
	if err != nil {
		return q, err
	}
	typ, ok, err := str(m, path, "type")
	if err != nil {
		return q, err
	}
	if !ok {
		return q, fieldErr(path+".type", "required")
	}
	q.Type = QuestionType(typ)
	own, known := typeFields[q.Type]
	if !known {
		return q, fieldErr(path+".type", "must be single, multiple, text or scale")
	}
	if err := knownFields(m, path, append(slices.Clone(commonFields), own...), q.Type); err != nil {
		return q, err
	}

	id, _, err := str(m, path, "id")
	if err != nil {
		return q, err
	}
	if !idPattern.MatchString(id) {
		return q, fieldErr(path+".id", "1 to 40 of a-z, 0-9 and -")
	}
	q.ID = id
	if q.Prompt, _, err = str(m, path, "prompt"); err != nil {
		return q, err
	}
	if strings.TrimSpace(q.Prompt) == "" {
		return q, fieldErr(path+".prompt", "required")
	}
	if utf8.RuneCountInString(q.Prompt) > MaxPrompt {
		return q, fieldErr(path+".prompt", "at most %d characters", MaxPrompt)
	}
	if q.Label, _, err = str(m, path, "label"); err != nil {
		return q, err
	}
	if utf8.RuneCountInString(q.Label) > MaxLabel {
		return q, fieldErr(path+".label", "at most %d characters", MaxLabel)
	}
	if q.Required, _, err = boolean(m, path, "required"); err != nil {
		return q, err
	}

	switch q.Type {
	case TypeSingle, TypeMultiple:
		if q.Options, err = parseOptions(m, path); err != nil {
			return q, err
		}
	}
	switch q.Type {
	case TypeSingle:
		if q.Other, _, err = boolean(m, path, "other"); err != nil {
			return q, err
		}
	case TypeMultiple:
		min, _, err := integer(m, path, "min")
		if err != nil {
			return q, err
		}
		max, hasMax, err := integer(m, path, "max")
		if err != nil {
			return q, err
		}
		if !hasMax {
			max = len(q.Options)
		}
		switch {
		case max < 1 || max > len(q.Options):
			return q, fieldErr(path+".max", "from 1 to the number of options (%d)", len(q.Options))
		case min < 0 || min > max:
			return q, fieldErr(path+".min", "from 0 to max (%d)", max)
		}
		q.Min, q.Max = min, max
	case TypeText:
		if q.Multiline, _, err = boolean(m, path, "multiline"); err != nil {
			return q, err
		}
		n, ok, err := integer(m, path, "maxLength")
		if err != nil {
			return q, err
		}
		if !ok {
			n = DefaultMaxLength
		}
		if n < 1 || n > MaxMaxLength {
			return q, fieldErr(path+".maxLength", "from 1 to %d", MaxMaxLength)
		}
		q.MaxLength = n
	case TypeScale:
		min, hasMin, err := integer(m, path, "min")
		if err != nil {
			return q, err
		}
		max, hasMax, err := integer(m, path, "max")
		if err != nil {
			return q, err
		}
		if !hasMin {
			return q, fieldErr(path+".min", "required")
		}
		if !hasMax {
			return q, fieldErr(path+".max", "required")
		}
		// Written so that it cannot overflow: min+span only wraps for min near MaxInt, and then
		// max > min fails the second test.
		if !(min < max && max <= min+MaxScaleSpan) {
			return q, fieldErr(path+".max", "a scale has 2 to %d steps (max - min from 1 to %d)", MaxScaleSpan+1, MaxScaleSpan)
		}
		q.Min, q.Max = min, max
		for _, f := range []struct {
			key string
			dst *string
		}{{"minLabel", &q.MinLabel}, {"maxLabel", &q.MaxLabel}} {
			if *f.dst, _, err = str(m, path, f.key); err != nil {
				return q, err
			}
			if utf8.RuneCountInString(*f.dst) > MaxScaleLabel {
				return q, fieldErr(path+"."+f.key, "at most %d characters", MaxScaleLabel)
			}
		}
	}
	return q, nil
}

func parseOptions(m map[string]json.RawMessage, path string) ([]Option, error) {
	field := path + ".options"
	raw, ok := m["options"]
	if !ok {
		return nil, fieldErr(field, "required")
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fieldErr(field, "must be a list")
	}
	if len(items) < MinOptions {
		return nil, fieldErr(field, "at least %d options", MinOptions)
	}
	if len(items) > MaxOptions {
		return nil, fieldErr(field, "at most %d options", MaxOptions)
	}
	opts := make([]Option, 0, len(items))
	seen := map[string]bool{}
	for i, item := range items {
		p := fmt.Sprintf("%s[%d]", field, i)
		om, err := decodeObject(item, p)
		if err != nil {
			return nil, err
		}
		if err := knownFields(om, p, []string{"id", "label"}, ""); err != nil {
			return nil, err
		}
		id, _, err := str(om, p, "id")
		if err != nil {
			return nil, err
		}
		if !idPattern.MatchString(id) {
			return nil, fieldErr(p+".id", "1 to 40 of a-z, 0-9 and -")
		}
		if seen[id] {
			return nil, fieldErr(p+".id", "duplicate id %q", id)
		}
		seen[id] = true
		label, _, err := str(om, p, "label")
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(label) == "" {
			return nil, fieldErr(p+".label", "required")
		}
		if utf8.RuneCountInString(label) > MaxOptionLabel {
			return nil, fieldErr(p+".label", "at most %d characters", MaxOptionLabel)
		}
		opts = append(opts, Option{ID: id, Label: label})
	}
	return opts, nil
}

// decodeObject decodes exactly one JSON object into its fields, dropping null-valued ones.
func decodeObject(raw []byte, path string) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var m map[string]json.RawMessage
	err := dec.Decode(&m)
	if err == nil && dec.Decode(&struct{}{}) != io.EOF {
		err = errors.New("trailing data")
	}
	if err != nil || m == nil {
		if path == "" {
			return nil, &FieldError{Message: "request body must be one JSON object"}
		}
		return nil, fieldErr(path, "must be an object")
	}
	for k, v := range m {
		if string(v) == "null" {
			delete(m, k)
		}
	}
	return m, nil
}

// knownFields refuses fields outside allowed; with typ set, a field of another question type is
// named as such.
func knownFields(m map[string]json.RawMessage, path string, allowed []string, typ QuestionType) error {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys) // deterministic message when several are wrong
	for _, k := range keys {
		if slices.Contains(allowed, k) {
			continue
		}
		if typ != "" {
			for _, other := range []QuestionType{TypeSingle, TypeMultiple, TypeText, TypeScale} {
				if slices.Contains(typeFields[other], k) {
					return fieldErr(join(path, k), "not a field of a %s question", typ)
				}
			}
		}
		return fieldErr(join(path, k), "unknown field")
	}
	return nil
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func str(m map[string]json.RawMessage, path, key string) (string, bool, error) {
	raw, ok := m[key]
	if !ok {
		return "", false, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false, fieldErr(join(path, key), "must be a string")
	}
	return s, true, nil
}

func boolean(m map[string]json.RawMessage, path, key string) (bool, bool, error) {
	raw, ok := m[key]
	if !ok {
		return false, false, nil
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err != nil {
		return false, false, fieldErr(join(path, key), "must be true or false")
	}
	return b, true, nil
}

func integer(m map[string]json.RawMessage, path, key string) (int, bool, error) {
	raw, ok := m[key]
	if !ok {
		return 0, false, nil
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, false, fieldErr(join(path, key), "must be an integer")
	}
	return n, true, nil
}

// CheckDraft checks an answer value saved as a draft for q (PUT …/answers/{q}): its shape and
// every upper bound (known option ids, distinct choices, at most max choices, at most maxLength
// characters, within the scale, "Other" text only when allowed and at most 500 characters). Lower
// bounds (required, min choices) wait for CheckComplete.
//
// It returns the value as compact JSON to store, or nil when the value clears the answer (absent,
// null, "", [] or {"other": ""}). Failures are *FieldError with Field "value".
func CheckDraft(q Question, value json.RawMessage) (json.RawMessage, error) {
	value = bytes.TrimSpace(value)
	if len(value) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(value))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		return nil, fieldErr("value", "must be one JSON value")
	}
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		if x == "" {
			return nil, nil
		}
	case []any:
		if len(x) == 0 {
			return nil, nil
		}
	}

	switch q.Type {
	case TypeSingle:
		switch x := v.(type) {
		case string:
			if !q.HasOption(x) {
				return nil, fieldErr("value", "unknown option %q", x)
			}
			return json.Marshal(x)
		case map[string]any:
			if !q.Other {
				return nil, fieldErr("value", "this question has no \"other\" answer")
			}
			text, ok := x["other"].(string)
			if !ok || len(x) != 1 {
				return nil, fieldErr("value", `must be an option id or {"other": text}`)
			}
			if text == "" {
				return nil, nil
			}
			if utf8.RuneCountInString(text) > MaxOtherText {
				return nil, fieldErr("value", "other: at most %d characters", MaxOtherText)
			}
			return json.Marshal(map[string]string{"other": text})
		}
		if q.Other {
			return nil, fieldErr("value", `must be an option id or {"other": text}`)
		}
		return nil, fieldErr("value", "must be an option id")
	case TypeMultiple:
		list, ok := v.([]any)
		if !ok {
			return nil, fieldErr("value", "must be a list of option ids")
		}
		ids := make([]string, 0, len(list))
		for _, e := range list {
			id, ok := e.(string)
			if !ok {
				return nil, fieldErr("value", "must be a list of option ids")
			}
			if !q.HasOption(id) {
				return nil, fieldErr("value", "unknown option %q", id)
			}
			if slices.Contains(ids, id) {
				return nil, fieldErr("value", "option %q chosen twice", id)
			}
			ids = append(ids, id)
		}
		if len(ids) > q.Max {
			return nil, fieldErr("value", "at most %d choices", q.Max)
		}
		return json.Marshal(ids)
	case TypeText:
		s, ok := v.(string)
		if !ok {
			return nil, fieldErr("value", "must be a string")
		}
		if utf8.RuneCountInString(s) > q.MaxLength {
			return nil, fieldErr("value", "at most %d characters", q.MaxLength)
		}
		return json.Marshal(s)
	case TypeScale:
		num, ok := v.(json.Number)
		n, err := strconv.Atoi(string(num))
		if !ok || err != nil {
			return nil, fieldErr("value", "must be an integer from %d to %d", q.Min, q.Max)
		}
		if n < q.Min || n > q.Max {
			return nil, fieldErr("value", "must be an integer from %d to %d", q.Min, q.Max)
		}
		return json.Marshal(n)
	}
	return nil, fieldErr("value", "unknown question type %q", q.Type)
}

// CheckComplete checks the lower bounds on submit: every required question has an answer and every
// answered multiple question has at least min choices. answers maps question ids to the stored
// values (as CheckDraft returned them); a missing, empty or null entry is unanswered. It returns
// nil or an *IncompleteError naming the offending questions in question order.
func CheckComplete(questions []Question, answers map[string]json.RawMessage) error {
	var missing []string
	for _, q := range questions {
		v := bytes.TrimSpace(answers[q.ID])
		if len(v) == 0 || string(v) == "null" {
			if q.Required {
				missing = append(missing, q.ID)
			}
			continue
		}
		if q.Type == TypeMultiple && q.Min > 0 {
			var ids []string
			if err := json.Unmarshal(v, &ids); err != nil || len(ids) < q.Min {
				missing = append(missing, q.ID)
			}
		}
	}
	if missing != nil {
		return &IncompleteError{Questions: missing}
	}
	return nil
}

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

// HasOption reports whether id is one of q's option ids.
func (q Question) HasOption(id string) bool {
	for _, o := range q.Options {
		if o.ID == id {
			return true
		}
	}
	return false
}
