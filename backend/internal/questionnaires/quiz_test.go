package questionnaires

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

// storedPrediction is the quizzes column of katalog/go-dejava-zero-values v1.1.0 (worked example):
// prediction (expiresIn 2h) and reflection.
const storedQuizzes = `[{"id":"prediction","when":"before_work","file":"quizzes/prediction.yaml",
  "title":"Before you change anything","intro":"Read zero.go.","expiresIn":"2h","questions":[
  {"id":"panics","type":"single","prompt":"Which statement panics?","required":true,"options":[{"id":"a","label":"m[k]++"},{"id":"b","label":"len(m)"}],"other":false},
  {"id":"why","type":"text","prompt":"Why?","required":true,"multiline":true,"maxLength":2000}]},
 {"id":"reflection","when":"after_pass","file":"quizzes/reflection.yaml","title":"Looking back","questions":[
  {"id":"learned","type":"text","prompt":"What did you learn?","required":false,"multiline":false,"maxLength":2000}]}]`

// quizAttempt adds the platform kata katalog/go-dejava-zero-values with v1.0.0 (no quizzes) and
// v1.1.0 (storedQuizzes), and bob's attempts at each; it returns their ids.
func (f *fixture) quizAttempt(t *testing.T) (v11, v10 uuid.UUID) {
	t.Helper()
	kata := uuid.New()
	f.exec(t, `INSERT INTO repositories (id, owner_id, name, kind, visibility, created_at, updated_at)
		VALUES (?, NULL, 'go-dejava-zero-values', 'kata', 'signed_in', now(), now())`, kata)
	f.exec(t, `INSERT INTO katas (id, short_id, created_at, updated_at) VALUES (?, ?, now(), now())`, kata, kata.String()[:8])
	for i, minor := range []int{0, 1} {
		version := uuid.New()
		quizzes := "[]"
		if minor == 1 {
			quizzes = storedQuizzes
		}
		f.exec(t, `INSERT INTO kata_versions (id, kata_id, major, minor, patch, commit_sha, manifest, learner_instructions,
			search_text, quizzes, created_at, updated_at, published_at) VALUES (?, ?, 1, ?, 0, ?, '{}', '', '', ?::jsonb, now(), now(), now())`,
			version, kata, minor, strings.Repeat("b", 40), quizzes)
		a := f.repo(t, f.bob, "go-dejava-zero-values-"+string(rune('1'+i)), "attempt", "private")
		f.exec(t, `INSERT INTO attempts (id, kata_id, kata_version_id, status, objectives_met, created_at, updated_at)
			VALUES (?, ?, ?, 'in_progress', 0, now(), now())`, a, kata, version)
		if minor == 1 {
			v11 = a
		} else {
			v10 = a
		}
	}
	return v11, v10
}

func TestKataQuizQuestionnaire(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	v11, v10 := f.quizAttempt(t)
	body := `{"attempt":"` + v11.String() + `","quiz":"prediction"}`

	// Quiz sent by the agent.
	r := f.call(t, f.bob, claudeCode, "POST", base, body)
	qs, _ := r.Body["questions"].([]any)
	if r.Code != 201 || r.str("title") != "Before you change anything" || r.str("quiz") != "prediction" ||
		r.str("kata") != "katalog/go-dejava-zero-values" || r.str("version") != "v1.1.0" || r.str("attempt") != v11.String() || len(qs) != 2 {
		t.Fatalf("create: %d %s", r.Code, r.Raw)
	}
	id := r.str("id")
	var hours float64
	if err := f.db.Raw(`SELECT extract(epoch FROM expires_at - created_at) / 3600 FROM questionnaires WHERE id = ?`, id).Scan(&hours).Error; err != nil || hours < 1.99 || hours > 2.01 {
		t.Errorf("expiry from the quiz: %v hours %v", hours, err)
	}

	// Sent twice: 200 with the same questionnaire.
	if r := f.call(t, f.bob, claudeCode, "POST", base, body); r.Code != 200 || r.str("id") != id {
		t.Fatalf("again: %d %s", r.Code, r.Raw)
	}
	// Every read carries quiz, kata and version.
	if r := f.call(t, f.bob, nil, "GET", base+"/"+id, ""); r.str("quiz") != "prediction" || r.str("kata") != "katalog/go-dejava-zero-values" || r.str("version") != "v1.1.0" {
		t.Errorf("get: %s", r.Raw)
	}
	r = f.call(t, f.bob, nil, "GET", base+"?attempt="+v11.String(), "")
	if items, _ := r.Body["items"].([]any); len(items) != 1 || items[0].(map[string]any)["version"] != "v1.1.0" {
		t.Errorf("list: %s", r.Raw)
	}

	// Asked again after an answer: a new one.
	f.answer(t, f.bob, id, "panics", `"a"`)
	f.answer(t, f.bob, id, "why", `"nil map"`)
	if r := f.call(t, f.bob, nil, "POST", base+"/"+id+"/submit", ""); r.Code != 200 {
		t.Fatalf("submit: %d %s", r.Code, r.Raw)
	}
	// Nothing committed: the api has no git service in this fixture and needs none.
	r = f.call(t, f.bob, claudeCode, "POST", base, `{"attempt":"`+v11.String()+`","quiz":"prediction","expiresIn":"30m"}`)
	if r.Code != 201 || r.str("id") == id {
		t.Fatalf("after answer: %d %s", r.Code, r.Raw)
	}

	// An expired open one does not block a new one.
	f.pastExpiry(t, r.str("id"))
	if r2 := f.call(t, f.bob, claudeCode, "POST", base, body); r2.Code != 201 || r2.str("id") == r.str("id") {
		t.Fatalf("after expiry: %d %s", r2.Code, r2.Raw)
	}

	for _, tc := range []struct{ body, code string }{
		{`{"attempt":"` + v11.String() + `","quiz":"prediction","questions":[]}`, "bad_request"},
		{`{"quiz":"prediction"}`, "bad_request"},
		{`{"attempt":"` + v11.String() + `","quiz":"prediction","title":"T"}`, "bad_request"},
		{`{"attempt":"` + v10.String() + `","quiz":"prediction"}`, "unknown_quiz"},
		{`{"attempt":"` + v11.String() + `","quiz":"nope"}`, "unknown_quiz"},
		{`{"attempt":"` + f.carolAttempt.String() + `","quiz":"prediction"}`, "unknown_attempt"},
	} {
		if r := f.call(t, f.bob, claudeCode, "POST", base, tc.body); r.Code != 400 || r.errCode() != tc.code {
			t.Errorf("%s: %d %s, want %s", tc.body, r.Code, r.Raw, tc.code)
		}
	}
	// Ordinary questionnaires carry quiz null.
	r = f.call(t, f.bob, claudeCode, "POST", base, fourQuestions)
	if v, ok := r.Body["quiz"]; r.Code != 201 || !ok || v != nil {
		t.Errorf("ad hoc: %s", r.Raw)
	}
}

func TestFetchedAt(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.create(t, f.bob, claudeCode, "")
	f.answer(t, f.bob, id, "goroutines", `3`)
	f.answer(t, f.bob, id, "focus", `["channels","sync"]`)
	// Read in the browser and by a token while open: no fetch.
	f.call(t, f.bob, claudeCode, "GET", base+"/"+id, "")
	if r := f.call(t, f.bob, nil, "POST", base+"/"+id+"/submit", ""); r.Code != 200 {
		t.Fatalf("submit: %s", r.Raw)
	}
	if r := f.call(t, f.bob, nil, "GET", base+"/"+id, ""); r.Body["fetchedAt"] != nil {
		t.Fatalf("browser read fetched: %s", r.Raw)
	}
	// The agent's first read records it; a later read keeps it.
	r := f.call(t, f.bob, claudeCode, "GET", base+"/"+id+"/result", "")
	first := r.str("fetchedAt")
	if first == "" {
		t.Fatalf("result: %s", r.Raw)
	}
	f.exec(t, `UPDATE questionnaires SET fetched_at = fetched_at - interval '1 day' WHERE id = ?`, id)
	monday := f.call(t, f.bob, nil, "GET", base+"/"+id, "").str("fetchedAt")
	if r := f.call(t, f.bob, claudeCode, "GET", base+"/"+id, ""); r.str("fetchedAt") != monday || monday == first {
		t.Errorf("second read moved fetchedAt: %s (monday %s)", r.Raw, monday)
	}
}
