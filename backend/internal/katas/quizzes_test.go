package katas

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const testPredictionQuiz = `title: Before you change anything
questions:
  - id: panics
    type: single
    required: true
    prompt: Which statement panics?
    options:
      - {id: a, label: "m[k]++ on a nil map"}
      - {id: b, label: "len(m) on a nil map"}
  - id: why
    type: text
    required: true
    prompt: Why?
`

const testReflectionQuiz = `{"title": "Looking back", "expiresIn": "3d", "questions": [{"id": "learned", "type": "text", "prompt": "What did you learn?"}]}`

// quizKata turns the example kata in dir into format version 2 with the quizzes prediction
// (before_work) and reflection (after_pass); prediction is replaced by predictionQuiz when not "".
func quizKata(t *testing.T, dir, predictionQuiz string) {
	t.Helper()
	if predictionQuiz == "" {
		predictionQuiz = testPredictionQuiz
	}
	replaceIn(t, filepath.Join(dir, "katalog.yaml"), "formatVersion: 1", "formatVersion: 2")
	f, err := os.OpenFile(filepath.Join(dir, "katalog.yaml"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("quizzes:\n  - {id: prediction, file: quizzes/prediction.yaml, when: before_work}\n  - {id: reflection, file: quizzes/reflection.json, when: after_pass}\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := os.MkdirAll(filepath.Join(dir, "quizzes"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"prediction.yaml": predictionQuiz, "reflection.json": testReflectionQuiz} {
		if err := os.WriteFile(filepath.Join(dir, "quizzes", name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestVersionQuizzes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.f.tag("refs/tags/v1.1.0", kataDir(t, func(d string) { quizKata(t, d, "") }))
	if err := e.s.Sync(t.Context(), e.repo); err != nil {
		t.Fatal(err)
	}
	p := "/api/v1/katas/alice/go-worker-pool/versions/"
	code, m := e.do(e.bob, "GET", p+"v1.1.0", "")
	if code != 200 {
		t.Fatalf("%d %v", code, m)
	}
	qs, _ := m["quizzes"].([]any)
	if len(qs) != 2 {
		t.Fatalf("quizzes %v", m["quizzes"])
	}
	pred := qs[0].(map[string]any)
	if pred["id"] != "prediction" || pred["when"] != "before_work" || pred["file"] != "quizzes/prediction.yaml" ||
		pred["answerPath"] != "answers/prediction.yaml" || pred["title"] != "Before you change anything" || len(pred["questions"].([]any)) != 2 {
		t.Errorf("prediction %v", pred)
	}
	if q := pred["questions"].([]any)[1].(map[string]any); q["maxLength"] != float64(2000) {
		t.Errorf("why not normalised: %v", q)
	}
	if refl := qs[1].(map[string]any); refl["id"] != "reflection" || refl["when"] != "after_pass" || refl["expiresIn"] != "3d" || refl["title"] != "Looking back" {
		t.Errorf("reflection %v", refl)
	}

	// Format version 1: quizzes [].
	_, m = e.do(e.bob, "GET", p+"v1.0.0", "")
	if qs, ok := m["quizzes"].([]any); !ok || len(qs) != 0 {
		t.Errorf("v1.0.0 quizzes %v", m["quizzes"])
	}

	var v KataVersion
	if err := e.s.DB.Take(&v, "kata_id = ? AND minor = 1", e.repo.ID).Error; err != nil {
		t.Fatal(err)
	}
	if loaded := v.Loaded(); len(loaded.Quizzes) != 2 || loaded.Quizzes[0].Body == nil || loaded.Quizzes[0].Body.Questions[0].ID != "panics" {
		t.Errorf("Loaded quizzes %+v", loaded.Quizzes)
	}
}

func TestPublishRuleInvalidQuiz(t *testing.T) {
	t.Parallel()
	s, f := newTestService(t)
	u, r := newKata(t, s)
	id := f.tag("refs/tags/v1.1.0", kataDir(t, func(d string) {
		quizKata(t, d, strings.Replace(testPredictionQuiz, "    type: text\n", "    type: text\n    correct: yes\n", 1))
	}))
	rs := s.publishRule(t.Context(), push(r, u, repos.RefUpdate{Ref: "refs/tags/v1.1.0", Old: zero, New: id}))
	if len(rs) != 1 || !strings.Contains(rs[0].Reason, "quizzes[0].file: quizzes/prediction.yaml:12: questions[1].correct: unknown field") {
		t.Fatalf("got %v", reasons(rs))
	}
	id = f.tag("refs/tags/v1.1.1", kataDir(t, func(d string) {
		quizKata(t, d, "")
		if err := os.MkdirAll(filepath.Join(d, "answers"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "answers", "prediction.yaml"), []byte("x: 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}))
	rs = s.publishRule(t.Context(), push(r, u, repos.RefUpdate{Ref: "refs/tags/v1.1.1", Old: zero, New: id}))
	if len(rs) != 1 || !strings.Contains(rs[0].Reason, "answers/prediction.yaml") {
		t.Fatalf("answers: got %v", reasons(rs))
	}
}
