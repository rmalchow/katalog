package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"gitlab.rand0m.me/share/katalog/backend/internal/questionnaires/form"
)

// Answer files and journal entries (kata-manifest "Answer files"): the learner's answers to a kata
// quiz in answers/<quiz id>.yaml of an attempt, and to an ad-hoc questionnaire in
// journal/<date>-<id>-<slug>.yaml of a workspace. Both carry the questions with an answer each, so
// the file is self-contained and easy to fill in an editor. The CLI renders and parses them, the
// api checks them for the attempt detail.

// AnsweredQuestion is a normalised question with its answer: nil when there is none, else the
// answer in the questionnaire's answer shape as JSON ("a", ["a","b"], 4, {"other":"…"}, "text").
type AnsweredQuestion struct {
	form.Question
	Answer json.RawMessage
}

// AnswerFile is answers/<quiz id>.yaml. Questionnaire is "" and SubmittedAt nil when the answers did
// not come through Katalog (or not yet).
type AnswerFile struct {
	FormatVersion int
	Quiz          string
	Kata          string // <owner>/<name>
	Version       string // v1.1.0
	When          When
	Questionnaire string
	SubmittedAt   *time.Time
	Title         string
	Intro         string
	Questions     []AnsweredQuestion
}

// JournalEntry is journal/<date>-<id>-<slug>.yaml of a workspace: a submitted ad-hoc questionnaire.
type JournalEntry struct {
	FormatVersion int
	Questionnaire string
	Title         string
	Intro         string
	Client        string
	Topics        []string // at most MaxJournalTopics slugs
	Attempt       string   // attempt name, optional
	Kata          string   // <owner>/<name>, optional
	CreatedAt     time.Time
	SubmittedAt   time.Time
	Questions     []AnsweredQuestion
}

// MaxJournalTopics is the most topics a journal entry carries.
const MaxJournalTopics = 5

// HasAnswers reports whether any question of f has an answer.
func (f *AnswerFile) HasAnswers() bool {
	for _, q := range f.Questions {
		if HasAnswer(q.Answer) {
			return true
		}
	}
	return false
}

// NewAnswerFile is the empty answer file of quiz (whose Body is set) of kata at version.
func NewAnswerFile(q Quiz, kata, version string) *AnswerFile {
	f := &AnswerFile{FormatVersion: 1, Quiz: q.ID, Kata: kata, Version: version, When: q.When}
	if q.Body != nil {
		f.Title, f.Intro = q.Body.Title, q.Body.Intro
		for _, qq := range q.Body.Questions {
			f.Questions = append(f.Questions, AnsweredQuestion{Question: qq})
		}
	}
	return f
}

var whenText = map[When]string{
	BeforeWork:   "asked before work",
	BeforeSubmit: "asked before the first submission",
	AfterPass:    "asked after the attempt passed",
}

const answerHint = "# single: one option id; multiple: a list of option ids; scale: a number; text: text."

// Render writes the file in its fixed layout: a comment header, the fields in the order of the
// format, each question's fields and then its answer.
func (f *AnswerFile) Render() []byte {
	head := fmt.Sprintf("# Quiz %q of %s %s, %s.\n", f.Quiz, f.Kata, f.Version, whenText[f.When]) +
		"# Your agent sends it as a questionnaire, or fill in each `answer:` here. Keep the questions as they are.\n" +
		answerHint
	m := &yaml.Node{Kind: yaml.MappingNode, HeadComment: head}
	add := func(k string, v *yaml.Node) { m.Content = append(m.Content, str(k), v) }
	add("formatVersion", integer(f.FormatVersion))
	add("quiz", str(f.Quiz))
	add("kata", str(f.Kata))
	add("version", str(f.Version))
	add("when", str(string(f.When)))
	add("questionnaire", optString(f.Questionnaire))
	add("submittedAt", optTime(f.SubmittedAt))
	add("title", str(f.Title))
	if f.Intro != "" {
		add("intro", str(f.Intro))
	}
	add("questions", questionsNode(f.Questions))
	return encode(m)
}

// Render writes the journal entry in its fixed layout, like AnswerFile.Render.
func (e *JournalEntry) Render() []byte {
	m := &yaml.Node{Kind: yaml.MappingNode, HeadComment: "# Answers to a questionnaire your agent asked. Private to this workspace.\n" + answerHint}
	add := func(k string, v *yaml.Node) { m.Content = append(m.Content, str(k), v) }
	add("formatVersion", integer(e.FormatVersion))
	add("questionnaire", str(e.Questionnaire))
	add("title", str(e.Title))
	if e.Intro != "" {
		add("intro", str(e.Intro))
	}
	add("client", optString(e.Client))
	topics := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, t := range e.Topics {
		topics.Content = append(topics.Content, str(t))
	}
	add("topics", topics)
	if e.Attempt != "" {
		add("attempt", str(e.Attempt))
	}
	if e.Kata != "" {
		add("kata", str(e.Kata))
	}
	add("createdAt", optTime(&e.CreatedAt))
	add("submittedAt", optTime(&e.SubmittedAt))
	add("questions", questionsNode(e.Questions))
	return encode(m)
}

func encode(root *yaml.Node) []byte {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(&yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}); err != nil {
		panic("manifest: render: " + err.Error()) // only built from known node kinds
	}
	_ = enc.Close()
	return b.Bytes()
}

func str(s string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
	if strings.Contains(s, "\n") {
		n.Style = yaml.LiteralStyle
	}
	return n
}

func integer(i int) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(i)}
}

func boolean(b bool) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(b)}
}

func null(empty bool) *yaml.Node {
	if empty {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: ""}
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
}

func optString(s string) *yaml.Node {
	if s == "" {
		return null(false)
	}
	return str(s)
}

func optTime(t *time.Time) *yaml.Node {
	if t == nil || t.IsZero() {
		return null(false)
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!timestamp", Value: t.UTC().Format(time.RFC3339)}
}

// questionsNode renders the questions with the fields of their type, defaults left out, and the
// answer last (empty when there is none).
func questionsNode(qs []AnsweredQuestion) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, q := range qs {
		m := &yaml.Node{Kind: yaml.MappingNode}
		add := func(k string, v *yaml.Node) { m.Content = append(m.Content, str(k), v) }
		add("id", str(q.ID))
		add("type", str(string(q.Type)))
		if q.Label != "" {
			add("label", str(q.Label))
		}
		if q.Required {
			add("required", boolean(true))
		}
		add("prompt", str(q.Prompt))
		switch q.Type {
		case form.TypeSingle, form.TypeMultiple:
			opts := &yaml.Node{Kind: yaml.SequenceNode}
			for _, o := range q.Options {
				opts.Content = append(opts.Content, &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle,
					Content: []*yaml.Node{str("id"), str(o.ID), str("label"), str(o.Label)}})
			}
			add("options", opts)
		}
		switch q.Type {
		case form.TypeSingle:
			if q.Other {
				add("other", boolean(true))
			}
		case form.TypeMultiple:
			if q.Min > 0 {
				add("min", integer(q.Min))
			}
			if q.Max != len(q.Options) {
				add("max", integer(q.Max))
			}
		case form.TypeText:
			if q.Multiline {
				add("multiline", boolean(true))
			}
			if q.MaxLength != form.DefaultMaxLength {
				add("maxLength", integer(q.MaxLength))
			}
		case form.TypeScale:
			add("min", integer(q.Min))
			add("max", integer(q.Max))
			if q.MinLabel != "" {
				add("minLabel", str(q.MinLabel))
			}
			if q.MaxLabel != "" {
				add("maxLabel", str(q.MaxLabel))
			}
		}
		add("answer", answerNode(q.Answer))
		seq.Content = append(seq.Content, m)
	}
	return seq
}

// answerNode renders an answer value; an absent or null answer is an empty `answer:`.
func answerNode(raw json.RawMessage) *yaml.Node {
	if !HasAnswer(raw) {
		return null(true)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return null(true)
	}
	var node func(v any) *yaml.Node
	node = func(v any) *yaml.Node {
		switch x := v.(type) {
		case string:
			return str(x)
		case json.Number:
			tag := "!!int"
			if strings.ContainsAny(string(x), ".eE") {
				tag = "!!float"
			}
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: string(x)}
		case bool:
			return boolean(x)
		case []any:
			s := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
			for _, e := range x {
				s.Content = append(s.Content, node(e))
			}
			return s
		case map[string]any:
			m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
			for _, k := range slices.Sorted(maps.Keys(x)) {
				m.Content = append(m.Content, str(k), node(x[k]))
			}
			return m
		}
		return null(true)
	}
	return node(v)
}

// HasAnswer reports whether raw is an answer: not absent and not null.
func HasAnswer(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 0 && string(t) != "null"
}

// answerFileJSON and journalJSON are the strict shapes of the two files after YAML decoding.
type answerFileJSON struct {
	FormatVersion *int              `json:"formatVersion"`
	Quiz          string            `json:"quiz"`
	Kata          string            `json:"kata"`
	Version       string            `json:"version"`
	When          When              `json:"when"`
	Questionnaire *string           `json:"questionnaire"`
	SubmittedAt   *string           `json:"submittedAt"`
	Title         string            `json:"title"`
	Intro         string            `json:"intro"`
	Questions     []json.RawMessage `json:"questions"`
}

type journalJSON struct {
	FormatVersion *int              `json:"formatVersion"`
	Questionnaire string            `json:"questionnaire"`
	Title         string            `json:"title"`
	Intro         string            `json:"intro"`
	Client        *string           `json:"client"`
	Topics        []string          `json:"topics"`
	Attempt       string            `json:"attempt"`
	Kata          string            `json:"kata"`
	CreatedAt     *string           `json:"createdAt"`
	SubmittedAt   *string           `json:"submittedAt"`
	Questions     []json.RawMessage `json:"questions"`
}

// decodeStrict parses YAML data strictly into v (a pointer to one of the shapes above). Errors are
// Error values with the line and path where known.
func decodeStrict(data []byte, v any) (lineMap, error) {
	root, err := parseYAML(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, Error{Message: "file is empty"}
	}
	val, lines, err := nodeValue(root)
	if err != nil {
		return nil, err
	}
	if _, ok := val.(map[string]any); !ok {
		return nil, Error{Line: root.Line, Message: "must be an object at the top level"}
	}
	raw, _ := json.Marshal(val)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) {
			return lines, Error{Line: lines.of(te.Field), Path: te.Field, Message: "must be " + jsonKind(te.Type)}
		}
		msg := err.Error()
		if f, ok := strings.CutPrefix(msg, "json: unknown field "); ok {
			f = strings.Trim(f, `"`)
			return lines, Error{Line: lines.of(f), Path: f, Message: "unknown field"}
		}
		return lines, Error{Message: msg}
	}
	return lines, nil
}

func jsonKind(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String:
		return "a string"
	case reflect.Int:
		return "an integer"
	case reflect.Slice:
		return "a list"
	}
	return "a " + t.Kind().String()
}

// parseQuestions splits each raw question into the question, normalised by the questionnaire rules
// (as a create body with title and intro), and its answer.
func parseQuestions(title, intro string, raws []json.RawMessage, lines lineMap) ([]AnsweredQuestion, error) {
	var answers []json.RawMessage
	var bare []map[string]json.RawMessage
	for i, raw := range raws {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			p := fmt.Sprintf("questions[%d]", i)
			return nil, Error{Line: lines.of(p), Path: p, Message: "must be an object"}
		}
		answers = append(answers, m["answer"])
		delete(m, "answer")
		bare = append(bare, m)
	}
	body := map[string]any{"title": title, "questions": bare}
	if intro != "" {
		body["intro"] = intro
	}
	b, _ := json.Marshal(body)
	req, err := form.ParseCreate(b)
	if fe, ok := errors.AsType[*form.FieldError](err); ok {
		return nil, Error{Line: lines.of(fe.Field), Path: fe.Field, Message: fe.Message}
	}
	if err != nil {
		return nil, Error{Message: err.Error()}
	}
	out := make([]AnsweredQuestion, len(req.Questions))
	for i, q := range req.Questions {
		out[i] = AnsweredQuestion{Question: q}
		if HasAnswer(answers[i]) {
			out[i].Answer = answers[i]
		}
	}
	return out, nil
}

func parseTime(s *string, p string, lines lineMap) (*time.Time, error) {
	if s == nil {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, *s)
	if err != nil {
		return nil, Error{Line: lines.of(p), Path: p, Message: "must be a time such as 2026-11-29T10:42:07Z"}
	}
	t = t.UTC()
	return &t, nil
}

// ParseAnswerFile reads an answer file strictly. The error is an Error with line and path.
func ParseAnswerFile(data []byte) (*AnswerFile, error) {
	f, _, err := parseAnswerFile(data)
	return f, err
}

func parseAnswerFile(data []byte) (*AnswerFile, lineMap, error) {
	var j answerFileJSON
	lines, err := decodeStrict(data, &j)
	if err != nil {
		return nil, lines, err
	}
	if j.FormatVersion == nil || *j.FormatVersion != 1 {
		return nil, lines, Error{Line: lines.of("formatVersion"), Path: "formatVersion", Message: "unsupported answer file format version (supported: 1)"}
	}
	for _, r := range []struct{ p, v string }{{"quiz", j.Quiz}, {"kata", j.Kata}, {"version", j.Version}, {"title", j.Title}} {
		if r.v == "" {
			return nil, lines, Error{Line: lines.of(r.p), Path: r.p, Message: "required"}
		}
	}
	f := &AnswerFile{FormatVersion: 1, Quiz: j.Quiz, Kata: j.Kata, Version: j.Version, When: j.When, Title: j.Title, Intro: j.Intro}
	if j.Questionnaire != nil {
		f.Questionnaire = *j.Questionnaire
	}
	if f.SubmittedAt, err = parseTime(j.SubmittedAt, "submittedAt", lines); err != nil {
		return nil, lines, err
	}
	if f.Questions, err = parseQuestions(j.Title, j.Intro, j.Questions, lines); err != nil {
		return nil, lines, err
	}
	return f, lines, nil
}

// ParseJournalEntry reads a journal entry strictly. The error is an Error with line and path.
func ParseJournalEntry(data []byte) (*JournalEntry, error) {
	var j journalJSON
	lines, err := decodeStrict(data, &j)
	if err != nil {
		return nil, err
	}
	if j.FormatVersion == nil || *j.FormatVersion != 1 {
		return nil, Error{Line: lines.of("formatVersion"), Path: "formatVersion", Message: "unsupported journal format version (supported: 1)"}
	}
	if len(j.Topics) > MaxJournalTopics {
		return nil, Error{Line: lines.of("topics"), Path: "topics", Message: fmt.Sprintf("at most %d topics", MaxJournalTopics)}
	}
	e := &JournalEntry{FormatVersion: 1, Questionnaire: j.Questionnaire, Title: j.Title, Intro: j.Intro,
		Topics: j.Topics, Attempt: j.Attempt, Kata: j.Kata}
	if j.Client != nil {
		e.Client = *j.Client
	}
	for _, t := range []struct {
		p   string
		s   *string
		dst *time.Time
	}{{"createdAt", j.CreatedAt, &e.CreatedAt}, {"submittedAt", j.SubmittedAt, &e.SubmittedAt}} {
		tt, err := parseTime(t.s, t.p, lines)
		if err != nil {
			return nil, err
		}
		if tt != nil {
			*t.dst = *tt
		}
	}
	if e.Questions, err = parseQuestions(j.Title, j.Intro, j.Questions, lines); err != nil {
		return nil, err
	}
	return e, nil
}

// AnswerState is the state of a quiz's answer file.
type AnswerState string

const (
	StateMissing    AnswerState = "missing"    // no file
	StateUnanswered AnswerState = "unanswered" // no answer
	StatePartial    AnswerState = "partial"    // an answer present, but not answered
	StateAnswered   AnswerState = "answered"   // every required answer present and valid, no problems
	StateUnknown    AnswerState = "unknown"    // the file could not be read
)

// Problem is one finding of CheckAnswerFile: file, line (0 when unknown), question id ("" for the
// file as a whole) and message.
type Problem struct {
	File     string `json:"file"`
	Line     int    `json:"line,omitempty"`
	Question string `json:"question,omitempty"`
	Message  string `json:"message"`
}

// Error renders "file:line: question: message", leaving out the empty parts.
func (p Problem) Error() string {
	return Error{File: p.File, Line: p.Line, Path: p.Question, Message: p.Message}.Error()
}

// AnswerCheck is the result of CheckAnswerFile. Answers maps question ids to the valid answers
// present; it is nil in states missing and unanswered.
type AnswerCheck struct {
	State         AnswerState
	Answers       map[string]json.RawMessage
	Questionnaire string
	SubmittedAt   *time.Time
	Problems      []Problem
}

// CheckAnswerFile checks the answer file at path (data nil: there is none) against quiz q of kata
// at version by the rules of "Answer files": it parses strictly; quiz, kata and version match; its
// questions equal the quiz's apart from the answers; every answer fits its question; and it is
// answered when every required question has an answer, every multiple answer has at least min
// choices and nothing else is wrong.
func CheckAnswerFile(path string, data []byte, q Quiz, kata, version string) AnswerCheck {
	if data == nil {
		return AnswerCheck{State: StateMissing}
	}
	problem := func(line int, question, format string, args ...any) Problem {
		return Problem{File: path, Line: line, Question: question, Message: fmt.Sprintf(format, args...)}
	}
	f, lines, err := parseAnswerFile(data)
	if err != nil {
		e, _ := errors.AsType[Error](err)
		msg := err.Error()
		if e.Message != "" {
			msg = e.Message
			if e.Path != "" {
				msg = e.Path + ": " + msg
			}
		}
		return AnswerCheck{State: StateUnanswered, Problems: []Problem{problem(e.Line, "", "%s", msg)}}
	}
	out := AnswerCheck{Questionnaire: f.Questionnaire, SubmittedAt: f.SubmittedAt}
	for _, m := range []struct{ field, got, want string }{{"quiz", f.Quiz, q.ID}, {"kata", f.Kata, kata}, {"version", f.Version, version}} {
		if m.got != m.want {
			out.Problems = append(out.Problems, problem(lines.of(m.field), "", "%s is %q, expected %q", m.field, m.got, m.want))
		}
	}
	var quizQuestions []form.Question
	if q.Body != nil {
		quizQuestions = q.Body.Questions
	}
	byID := map[string]form.Question{}
	for _, qq := range quizQuestions {
		byID[qq.ID] = qq
	}
	same := len(f.Questions) == len(quizQuestions) && (q.Body == nil || f.Title == q.Body.Title)
	for i, aq := range f.Questions {
		if !same || !reflect.DeepEqual(aq.Question, quizQuestions[i]) {
			same = false
			break
		}
	}
	if !same {
		out.Problems = append(out.Problems, problem(lines.of("questions"), "", "the questions differ from the quiz of %s; keep them as they are", version))
	}

	answers := map[string]json.RawMessage{}
	present := false
	for i, aq := range f.Questions {
		if !HasAnswer(aq.Answer) {
			continue
		}
		present = true
		line := lines.of(fmt.Sprintf("questions[%d].answer", i))
		quizQ, known := byID[aq.ID]
		if !known {
			quizQ = aq.Question
		}
		v, err := checkAnswer(quizQ, aq.Answer)
		if err != "" {
			out.Problems = append(out.Problems, problem(line, aq.ID, "%s", err))
			continue
		}
		if v != nil {
			answers[aq.ID] = v
		}
	}
	incomplete := form.CheckComplete(quizQuestions, answers)
	if inc, ok := errors.AsType[*form.IncompleteError](incomplete); ok && present {
		for _, id := range inc.Questions {
			out.Problems = append(out.Problems, problem(questionLine(f, lines, id), id, "%s", "required answer missing or too few choices"))
		}
	}
	switch {
	case !present:
		out.State = StateUnanswered
	case incomplete == nil && len(out.Problems) == 0:
		out.State, out.Answers = StateAnswered, answers
	default:
		out.State, out.Answers = StatePartial, answers
	}
	return out
}

func questionLine(f *AnswerFile, lines lineMap, id string) int {
	for i, q := range f.Questions {
		if q.ID == id {
			return lines.of(fmt.Sprintf("questions[%d].answer", i))
		}
	}
	return lines.of("questions")
}

// checkAnswer applies the questionnaire's draft rules to an answer and returns it normalised, or a
// message for the learner.
func checkAnswer(q form.Question, raw json.RawMessage) (json.RawMessage, string) {
	if q.Type == form.TypeSingle || q.Type == form.TypeMultiple {
		var ids []string
		var one string
		if json.Unmarshal(raw, &one) == nil {
			ids = []string{one}
		} else {
			_ = json.Unmarshal(raw, &ids)
		}
		for _, id := range ids {
			if !q.HasOption(id) {
				var all []string
				for _, o := range q.Options {
					all = append(all, o.ID)
				}
				return nil, fmt.Sprintf("%q is not an option (%s)", id, strings.Join(all, ", "))
			}
		}
	}
	v, err := form.CheckDraft(q, raw)
	if err != nil {
		msg := err.Error()
		if fe, ok := errors.AsType[*form.FieldError](err); ok {
			msg = fe.Message
		}
		if q.Type == form.TypeText && msg == "must be a string" {
			msg += " (put the answer in quotes)"
		}
		return nil, msg
	}
	return v, ""
}
