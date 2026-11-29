package attempts

import (
	"encoding/json"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

const testQuizzes = `[{"id":"prediction","when":"before_work","file":"quizzes/prediction.yaml","title":"Before you change anything","questions":[
  {"id":"panics","type":"single","prompt":"Which statement panics?","required":true,"options":[{"id":"a","label":"m[k]++ on a nil map"},{"id":"b","label":"len(m)"}],"other":false},
  {"id":"why","type":"text","prompt":"Why?","required":true,"multiline":false,"maxLength":2000}]},
 {"id":"reflection","when":"after_pass","file":"quizzes/reflection.yaml","title":"Looking back","questions":[
  {"id":"learned","type":"text","prompt":"What did you learn?","required":true,"multiline":false,"maxLength":2000}]}]`

// quizFixture publishes v1.1.0 of alice/go-worker-pool with two quizzes as the latest and starts
// bob's attempt at it; main of every repository is commit "c"×40.
func quizFixture(t *testing.T) (*fixture, *Attempt, []katas.StoredQuiz) {
	t.Helper()
	f := newFixture(t)
	v := addVersion(t, f.s.DB, f.kata, katas.Semver{Major: 1, Minor: 1}, strings.Repeat("d", 40), true)
	if err := f.s.DB.Exec(`UPDATE kata_versions SET quizzes = ?::jsonb WHERE id = ?`, testQuizzes, v.ID).Error; err != nil {
		t.Fatal(err)
	}
	var qs []katas.StoredQuiz
	if err := json.Unmarshal([]byte(testQuizzes), &qs); err != nil {
		t.Fatal(err)
	}
	f.git.mu.Lock()
	f.git.main = strings.Repeat("c", 40)
	f.git.mu.Unlock()
	return f, f.start(t), qs
}

func answerFile(q katas.StoredQuiz, answers map[string]string) string {
	af := manifest.NewAnswerFile(q.ManifestQuiz(), "alice/go-worker-pool", "v1.1.0")
	for i := range af.Questions {
		if a, ok := answers[af.Questions[i].ID]; ok {
			af.Questions[i].Answer = json.RawMessage(a)
		}
	}
	return string(af.Render())
}

func quizzesOf(t *testing.T, f *fixture, u *identity.User, id string) map[string]map[string]any {
	t.Helper()
	code, a := f.do(u, "GET", "/api/v1/attempts/"+id, "")
	if code != 200 {
		t.Fatalf("detail: %d %v", code, a)
	}
	out := map[string]map[string]any{}
	for _, q := range a["quizzes"].([]any) {
		m := q.(map[string]any)
		out[m["id"].(string)] = m
	}
	return out
}

func TestAttemptQuizzes(t *testing.T) {
	t.Parallel()
	f, a, qs := quizFixture(t)
	id := a.ID.String()
	main := strings.Repeat("c", 40)

	// Files not written yet (started on the web, no CLI).
	f.git.setTree(main, map[string]string{"README.md": "x"})
	for name, q := range quizzesOf(t, f, f.bob, id) {
		if q["state"] != "missing" || q["answers"] != nil || q["path"] != "answers/"+name+".yaml" {
			t.Errorf("%s: %v", name, q)
		}
	}

	// Prediction answered, reflection empty; carol reads it too.
	f.git.setTree(main, map[string]string{
		"answers/prediction.yaml": answerFile(qs[0], map[string]string{"panics": `"a"`, "why": `"writes to a nil map panic"`}),
		"answers/reflection.yaml": answerFile(qs[1], nil),
	})
	got := quizzesOf(t, f, f.carol, id)
	p, r := got["prediction"], got["reflection"]
	if p["state"] != "answered" || p["title"] != "Before you change anything" || p["when"] != "before_work" ||
		p["answers"].(map[string]any)["panics"] != "a" || len(p["problems"].([]any)) != 0 {
		t.Errorf("prediction %v", p)
	}
	if r["state"] != "unanswered" || r["answers"] != nil {
		t.Errorf("reflection %v", r)
	}

	// Typed with a problem.
	f.git.setTree(main, map[string]string{
		"answers/prediction.yaml": answerFile(qs[0], map[string]string{"panics": `"d"`, "why": `"x"`}),
	})
	p = quizzesOf(t, f, f.bob, id)["prediction"]
	probs, _ := p["problems"].([]any)
	if p["state"] != "partial" || len(probs) == 0 || probs[0].(map[string]any)["question"] != "panics" {
		t.Errorf("typed d: %v", p)
	}

	// Git unavailable: 200, every state unknown.
	f.git.mu.Lock()
	f.git.treeFails = true
	f.git.mu.Unlock()
	for name, q := range quizzesOf(t, f, f.bob, id) {
		if q["state"] != "unknown" {
			t.Errorf("%s: %v", name, q)
		}
	}
}

func TestAttemptQuizzesVersion1(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	code, m := f.do(f.bob, "GET", "/api/v1/attempts/"+a.ID.String(), "")
	if qs, ok := m["quizzes"].([]any); code != 200 || !ok || len(qs) != 0 {
		t.Fatalf("%d %v", code, m["quizzes"])
	}
}
