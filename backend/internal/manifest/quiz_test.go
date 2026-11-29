package manifest

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// baseV2 is base in format version 2 with the quizzes of the worked example (design.md).
var baseV2 = strings.Replace(base, "formatVersion: 1", "formatVersion: 2", 1) + `quizzes:
  - id: prediction
    file: quizzes/prediction.yaml
    when: before_work
  - id: reflection
    file: quizzes/reflection.json
    when: after_pass
`

// predictionQuiz is quizzes/prediction.yaml; its line 14 is the second question's type.
const predictionQuiz = "title: Before you change anything\n" + // 1
	"intro: Read `zero/zero.go` and `zero/zero_test.go`. Do not change them yet.\n" + // 2
	"questions:\n" + // 3
	"  - id: panics\n" + // 4
	"    label: Which line panics?\n" + // 5
	"    type: single\n" + // 6
	"    required: true\n" + // 7
	"    prompt: |\n" + // 8
	"      `go test ./...` fails. Which statement in `Count` panics?\n" + // 9
	"    options:\n" + // 10
	"      - {id: a, label: \"m[k]++ on a nil map\"}\n" + // 11
	"      - {id: b, label: \"len(m) on a nil map\"}\n" + // 12
	"      - {id: c, label: \"none, the test fails for another reason\"}\n" + // 13
	"  - id: why\n" + // 14
	"    label: Why?\n" + // 15
	"    type: text\n" + // 16
	"    multiline: true\n" + // 17
	"    required: true\n" + // 18
	"    prompt: Explain in two or three sentences, the way you would to a Java colleague.\n" + // 19
	"  - id: confidence\n" + // 20
	"    type: scale\n" + // 21
	"    min: 1\n" + // 22
	"    max: 5\n" + // 23
	"    minLabel: guessing\n" + // 24
	"    maxLabel: certain\n" + // 25
	"    prompt: How sure are you?\n" // 26

const reflectionQuiz = `{"title": "Looking back", "expiresIn": "3d", "questions": [
  {"id": "learned", "type": "text", "required": true, "prompt": "What did you learn about **zero values**?"}
]}`

func quizRepo(pairs ...string) fstest.MapFS {
	fsys := repo("katalog.yaml", baseV2, "quizzes/prediction.yaml", predictionQuiz, "quizzes/reflection.json", reflectionQuiz)
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] == "" {
			delete(fsys, pairs[i])
			continue
		}
		fsys[pairs[i]] = &fstest.MapFile{Data: []byte(pairs[i+1])}
	}
	return fsys
}

func TestQuizzes(t *testing.T) {
	t.Parallel()
	m, err := Load(quizRepo())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Quizzes) != 2 {
		t.Fatalf("quizzes %+v", m.Quizzes)
	}
	p := m.Quizzes[0]
	if p.ID != "prediction" || p.When != BeforeWork || p.Body == nil || p.Body.Title != "Before you change anything" ||
		len(p.Body.Questions) != 3 || p.AnswerPath() != "answers/prediction.yaml" {
		t.Errorf("prediction %+v %+v", p, p.Body)
	}
	if q := p.Body.Questions[1]; q.MaxLength != 2000 || !q.Multiline || !q.Required {
		t.Errorf("why not normalised: %+v", q)
	}
	if r := m.Quizzes[1]; r.Body == nil || r.Body.ExpiresIn != "3d" || r.When != AfterPass {
		t.Errorf("reflection %+v", r)
	}
	// The manifest's JSON carries the quiz entries, not the bodies.
	b, _ := json.Marshal(m)
	if !strings.Contains(string(b), `"quizzes":[{"id":"prediction","file":"quizzes/prediction.yaml","when":"before_work"}`) {
		t.Errorf("json %s", b)
	}
}

func TestQuizErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		fsys fstest.MapFS
		want string
	}{
		{"version 2 field in version 1", repo("katalog.yaml", strings.Replace(baseV2, "formatVersion: 2", "formatVersion: 1", 1)),
			"katalog.yaml:19: quizzes: unknown field"},
		{"invalid question", quizRepo("quizzes/prediction.yaml", strings.Replace(predictionQuiz, "    min: 1\n    max: 5\n", "    min: 0\n    max: 11\n", 1)),
			"katalog.yaml:21: quizzes[0].file: quizzes/prediction.yaml:23: questions[2].max: a scale has 2 to 11 steps (max - min from 1 to 10)"},
		{"correct answer", quizRepo("quizzes/prediction.yaml", strings.Replace(predictionQuiz, "    required: true\n    prompt: |", "    required: true\n    correct: a\n    prompt: |", 1)),
			"katalog.yaml:21: quizzes[0].file: quizzes/prediction.yaml:8: questions[0].correct: unknown field"},
		{"unknown moment", quizRepo("katalog.yaml", strings.Replace(baseV2, "when: before_work", "when: during_work", 1)),
			"katalog.yaml:22: quizzes[0].when: must be one of before_work, before_submit, after_pass"},
		{"answers shipped", quizRepo("answers/prediction.yaml", "x: 1\n"),
			"katalog.yaml: answers/prediction.yaml: a kata must not contain answers/, the folder belongs to the learner's answer files"},
		{"answers file", quizRepo("answers", "x"),
			"katalog.yaml: answers: a kata must not contain answers/, the folder belongs to the learner's answer files"},
		{"duplicate id", quizRepo("katalog.yaml", strings.Replace(baseV2, "id: reflection", "id: prediction", 1)),
			"katalog.yaml:23: quizzes[1].id: duplicate quiz id \"prediction\" (also quizzes[0].id)"},
		{"missing file", quizRepo("quizzes/reflection.json", ""),
			"katalog.yaml:24: quizzes[1].file: file not found: quizzes/reflection.json"},
		{"link field", quizRepo("quizzes/reflection.json", `{"title":"T","attempt":"x","questions":[]}`),
			"katalog.yaml:24: quizzes[1].file: quizzes/reflection.json:1: attempt: not allowed in a quiz file (a quiz is linked when it is sent)"},
		{"anchor", quizRepo("quizzes/prediction.yaml", "title: &t T\nquestions: []\n"),
			"katalog.yaml:21: quizzes[0].file: quizzes/prediction.yaml:1: title: anchors and aliases are not supported"},
		{"duplicate key", quizRepo("quizzes/prediction.yaml", "title: T\ntitle: U\n"),
			"katalog.yaml:21: quizzes[0].file: quizzes/prediction.yaml:2: title: duplicate key (first at line 1)"},
		{"other extension", quizRepo("katalog.yaml", strings.Replace(baseV2, "quizzes/reflection.json", "quizzes/reflection.md", 1), "quizzes/reflection.md", "x"),
			"katalog.yaml:24: quizzes[1].file: quizzes/reflection.md: must be a .yaml, .yml or .json file"},
		{"too many", repo("katalog.yaml", baseV2+strings.Repeat("  - {id: x, file: README.md, when: after_pass}\n", 9)),
			"katalog.yaml:19: quizzes: must have at most 10 items"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(tc.fsys)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got:\n%v\nwant:\n%s", err, tc.want)
			}
		})
	}
}

func TestQuizNotSearchable(t *testing.T) {
	t.Parallel()
	m, err := Load(quizRepo("quizzes/prediction.yaml", strings.Replace(predictionQuiz, "How sure are you?", "How sure are you? spoiler", 1)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.SearchText(), "spoiler") || strings.Contains(m.SearchText(), "Before you change") {
		t.Errorf("quiz text in search text: %q", m.SearchText())
	}
}

func loadedPrediction(t *testing.T) Quiz {
	t.Helper()
	m, err := Load(quizRepo())
	if err != nil {
		t.Fatal(err)
	}
	return m.Quizzes[0]
}

// answeredPrediction is bob's answer file of the worked example.
func answeredPrediction(t *testing.T) *AnswerFile {
	f := NewAnswerFile(loadedPrediction(t), "katalog/go-dejava-zero-values", "v1.1.0")
	at := time.Date(2026, 11, 29, 10, 42, 7, 0, time.UTC)
	f.Questionnaire, f.SubmittedAt = "9a3f0c1e-5b7d-4e2a-9c11-0f6a2b8d4e71", &at
	f.Questions[0].Answer = json.RawMessage(`"a"`)
	f.Questions[1].Answer = json.RawMessage(`"In Java the field would be null and the increment would throw an NPE.\nIn Go writing to a nil map panics.\n"`)
	f.Questions[2].Answer = json.RawMessage(`4`)
	return f
}

func TestAnswerFileRender(t *testing.T) {
	t.Parallel()
	empty := NewAnswerFile(loadedPrediction(t), "katalog/go-dejava-zero-values", "v1.1.0").Render()
	for _, want := range []string{
		"# Quiz \"prediction\" of katalog/go-dejava-zero-values v1.1.0, asked before work.\n",
		"formatVersion: 1\nquiz: prediction\nkata: katalog/go-dejava-zero-values\nversion: v1.1.0\nwhen: before_work\nquestionnaire: null\nsubmittedAt: null\n",
		"      - {id: a, label: 'm[k]++ on a nil map'}\n",
		"    answer:\n",
	} {
		if !bytes.Contains(empty, []byte(want)) {
			t.Errorf("empty file lacks %q:\n%s", want, empty)
		}
	}
	full := answeredPrediction(t).Render()
	for _, want := range []string{"questionnaire: 9a3f0c1e-5b7d-4e2a-9c11-0f6a2b8d4e71\nsubmittedAt: 2026-11-29T10:42:07Z\n", "    answer: a\n", "    answer: |\n      In Java", "    answer: 4\n"} {
		if !bytes.Contains(full, []byte(want)) {
			t.Errorf("answered file lacks %q:\n%s", want, full)
		}
	}
	// Round trip: render → parse → render is byte-identical, for both files.
	for _, b := range [][]byte{empty, full} {
		f, err := ParseAnswerFile(b)
		if err != nil {
			t.Fatalf("%v\n%s", err, b)
		}
		if again := f.Render(); !bytes.Equal(again, b) {
			t.Errorf("round trip differs:\n%s\n---\n%s", b, again)
		}
	}
}

func TestJournalEntryRoundTrip(t *testing.T) {
	t.Parallel()
	q := loadedPrediction(t)
	e := &JournalEntry{FormatVersion: 1, Questionnaire: "7c2d9e41-0a5b-4f3e-8d2c-6b1e9a7f0c33", Title: "Go maps: where am I?",
		Client: "Claude Code", Topics: []string{"go-maps"}, Attempt: "go-dejava-zero-values-1", Kata: "katalog/go-dejava-zero-values",
		CreatedAt: time.Date(2026, 11, 29, 11, 20, 31, 0, time.UTC), SubmittedAt: time.Date(2026, 11, 29, 11, 23, 2, 0, time.UTC)}
	for _, qq := range q.Body.Questions {
		e.Questions = append(e.Questions, AnsweredQuestion{Question: qq})
	}
	e.Questions[2].Answer = json.RawMessage(`5`)
	b := e.Render()
	if !bytes.Contains(b, []byte("title: 'Go maps: where am I?'\nclient: Claude Code\ntopics: [go-maps]\n")) {
		t.Errorf("journal entry:\n%s", b)
	}
	got, err := ParseJournalEntry(b)
	if err != nil {
		t.Fatal(err)
	}
	if again := got.Render(); !bytes.Equal(again, b) {
		t.Errorf("round trip differs:\n%s\n---\n%s", b, again)
	}
}

func TestCheckAnswerFile(t *testing.T) {
	t.Parallel()
	q := loadedPrediction(t)
	check := func(b []byte) AnswerCheck {
		return CheckAnswerFile("answers/prediction.yaml", b, q, "katalog/go-dejava-zero-values", "v1.1.0")
	}
	full := answeredPrediction(t).Render()

	if c := check(full); c.State != StateAnswered || len(c.Problems) != 0 || string(c.Answers["panics"]) != `"a"` || c.SubmittedAt == nil {
		t.Errorf("answered: %+v", c)
	}
	if c := check(nil); c.State != StateMissing {
		t.Errorf("missing: %+v", c)
	}
	if c := check(NewAnswerFile(q, "katalog/go-dejava-zero-values", "v1.1.0").Render()); c.State != StateUnanswered || len(c.Problems) != 0 || c.Answers != nil {
		t.Errorf("unanswered: %+v", c)
	}

	// Unknown option typed in the editor.
	typed := bytes.Replace(full, []byte("    answer: a\n"), []byte("    answer: d\n"), 1)
	c := check(typed)
	if c.State != StatePartial || len(c.Problems) == 0 {
		t.Fatalf("typed d: %+v", c)
	}
	line := 1 + bytes.Count(typed[:bytes.Index(typed, []byte("answer: d"))], []byte("\n"))
	if got, want := c.Problems[0].Error(), "answers/prediction.yaml:"+itoa(line)+`: panics: "d" is not an option (a, b, c)`; got != want {
		t.Errorf("problem %q, want %q", got, want)
	}

	// Edited question.
	edited := bytes.Replace(full, []byte("the way you would to a Java colleague"), []byte("briefly"), 1)
	if c := check(edited); len(c.Problems) != 1 || !strings.Contains(c.Problems[0].Message, "the questions differ from the quiz of v1.1.0") || c.State != StatePartial {
		t.Errorf("edited: %+v", c)
	}

	// Required answer missing.
	f := answeredPrediction(t)
	f.Questions[1].Answer = nil
	if c := check(f.Render()); c.State != StatePartial || len(c.Problems) != 1 || c.Problems[0].Question != "why" {
		t.Errorf("why missing: %+v", c)
	}

	// Another kata version.
	if c := CheckAnswerFile("answers/prediction.yaml", full, q, "katalog/go-dejava-zero-values", "v1.2.0"); c.State != StatePartial ||
		!strings.Contains(c.Problems[0].Message, `version is "v1.1.0", expected "v1.2.0"`) {
		t.Errorf("version: %+v", c)
	}

	// Not parseable.
	if c := check([]byte("quiz: [\n")); c.State != StateUnanswered || len(c.Problems) != 1 || c.Problems[0].Line == 0 {
		t.Errorf("syntax: %+v", c)
	}
	if c := check(append(bytes.Clone(full), []byte("extra: 1\n")...)); len(c.Problems) != 1 || !strings.Contains(c.Problems[0].Message, "extra: unknown field") {
		t.Errorf("unknown field: %+v", c)
	}
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }
