package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

// quizVersion is what the api serves as the quizzes of katalog/go-worker-pool v1.0.0 in these
// tests: prediction (before_work) and reflection (after_pass), as in the worked example.
func quizVersion() []map[string]any {
	return []map[string]any{
		{"id": "prediction", "when": "before_work", "file": "quizzes/prediction.yaml", "answerPath": "answers/prediction.yaml",
			"title": "Before you change anything", "questions": []any{
				map[string]any{"id": "panics", "type": "single", "required": true, "prompt": "Which statement panics?",
					"options": []any{map[string]any{"id": "a", "label": "m[k]++ on a nil map"}, map[string]any{"id": "b", "label": "len(m) on a nil map"},
						map[string]any{"id": "c", "label": "none"}}, "other": false},
				map[string]any{"id": "why", "type": "text", "required": true, "prompt": "Why?", "multiline": true, "maxLength": 2000},
				map[string]any{"id": "confidence", "type": "scale", "required": false, "prompt": "How sure are you?", "min": 1, "max": 5}}},
		{"id": "reflection", "when": "after_pass", "file": "quizzes/reflection.yaml", "answerPath": "answers/reflection.yaml",
			"title": "Looking back", "questions": []any{
				map[string]any{"id": "learned", "type": "text", "required": true, "prompt": "What did you learn?", "multiline": false, "maxLength": 2000}}},
	}
}

type quizEnv struct {
	f     *fakeAPI
	g     *ctx
	ws    string // bob's workspace clone (a git repository with .katalog/workspace.json)
	clone string // attempts/go-worker-pool-1 after start
}

// newQuizEnv is TestE2E's setup with quizzes on v1.0.0 and the workspace a git repository.
func newQuizEnv(t *testing.T) *quizEnv {
	g, _ := gitCtx(t)
	execPath := strings.TrimSpace(mustGit(t, g, "", "--exec-path"))
	if _, err := os.Stat(filepath.Join(execPath, "git-http-backend")); err != nil {
		t.Skip("git http-backend not installed")
	}
	f := newFakeAPI(t)
	f.quizzes = map[string][]map[string]any{"v1.0.0": quizVersion()}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(exe, filepath.Join(bin, progName)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cfg := t.TempDir()
	t.Setenv("KATALOG_CONFIG_DIR", cfg)
	if err := saveCredentials(cfg, &credentials{FormatVersion: 1, Current: f.URL, Instances: map[string]*entry{f.URL: {
		Handle: "bob", Kind: "oauth", AccessToken: "katalog_at_1", RefreshToken: "katalog_rt_1",
		ExpiresAt: time.Now().Add(time.Hour), Scopes: []string{"katalog", "git:write"}}}}); err != nil {
		t.Fatal(err)
	}
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".katalog"), 0o755); err != nil {
		t.Fatal(err)
	}
	wsJSON := `{"formatVersion":1,"instanceUrl":"` + f.URL + `","workspace":"bob/go-practice"}`
	if err := os.WriteFile(filepath.Join(ws, ".katalog", "workspace.json"), []byte(wsJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".gitignore"), []byte("/attempts/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, g, ws, "init", "-q", "-b", "main")
	mustGit(t, g, ws, "add", ".")
	mustGit(t, g, ws, "commit", "-q", "-m", "workspace")
	return &quizEnv{f: f, g: g, ws: ws, clone: filepath.Join(ws, "attempts", "go-worker-pool-1")}
}

func (e *quizEnv) k(t *testing.T, dir string, args ...string) string {
	t.Helper()
	stdout, stderr, code := run(t, Env{Dir: dir}, args...)
	if code != 0 {
		t.Fatalf("katalog %v: exit %d\n%s%s", args, code, stdout, stderr)
	}
	return stdout + stderr
}

func (e *quizEnv) git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(mustGit(t, e.g, dir, args...))
}

// submitted makes every questionnaire the fake api creates submitted at once with answers.
func (e *quizEnv) submitted(answers map[string]any, at time.Time) {
	e.f.state(func() {
		e.f.qCreate = func(b map[string]any) map[string]any {
			q := map[string]any{"status": "submitted", "answers": answers, "submittedAt": at, "endedAt": at}
			if b["quiz"] != nil { // the api builds a kata quiz from the version
				for _, vq := range quizVersion() {
					if vq["id"] == b["quiz"] {
						q["title"], q["questions"] = vq["title"], vq["questions"]
						q["kata"], q["version"] = "katalog/go-worker-pool", "v1.0.0"
					}
				}
			}
			return q
		}
	})
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Answer files in attempt clones: start writes and commits them, resume keeps existing ones, an
// attempt started on the web gets them on resume, and a version without quizzes gets none.
func TestQuizAnswerFilesOnStartAndResume(t *testing.T) {
	e := newQuizEnv(t)
	out := e.k(t, e.ws, "start", "katalog/go-worker-pool")
	if !strings.Contains(out, "katalog questionnaire create --from answers/prediction.yaml") || strings.Contains(out, "--from answers/reflection.yaml") {
		t.Errorf("start output:\n%s", out)
	}
	if got := e.git(t, e.clone, "log", "-1", "--format=%s"); got != "Add quiz answer files" {
		t.Fatalf("HEAD %q", got)
	}
	if got := e.git(t, e.clone, "show", "--name-only", "--format=", "HEAD"); got != "answers/prediction.yaml\nanswers/reflection.yaml" {
		t.Errorf("commit files %q", got)
	}
	pred := readFile(t, filepath.Join(e.clone, "answers", "prediction.yaml"))
	if f, err := manifest.ParseAnswerFile([]byte(pred)); err != nil || f.Quiz != "prediction" || f.Kata != "katalog/go-worker-pool" || f.Version != "v1.0.0" || f.HasAnswers() {
		t.Errorf("prediction file %+v %v\n%s", f, err, pred)
	}

	// Existing file kept: an edited file survives resume and no commit is written for it.
	edited := strings.Replace(pred, "    answer:\n", "    answer: b\n", 1)
	if err := os.WriteFile(filepath.Join(e.clone, "answers", "prediction.yaml"), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	head := e.git(t, e.clone, "rev-parse", "HEAD")
	e.k(t, e.ws, "resume", "go-worker-pool-1")
	if readFile(t, filepath.Join(e.clone, "answers", "prediction.yaml")) != edited || e.git(t, e.clone, "rev-parse", "HEAD") != head {
		t.Error("resume changed the edited file or committed")
	}

	// Attempt started on the web: resume clones it and adds both files in one commit.
	e.k(t, e.ws, "start", "--no-clone", "katalog/go-worker-pool")
	out = e.k(t, e.ws, "resume", "go-worker-pool-2")
	clone2 := filepath.Join(e.ws, "attempts", "go-worker-pool-2")
	if e.git(t, clone2, "log", "-1", "--format=%s") != "Add quiz answer files" || !exists(filepath.Join(clone2, "answers", "reflection.yaml")) {
		t.Errorf("web attempt: %s", e.git(t, clone2, "log", "--format=%s"))
	}
	if !strings.Contains(out, "--from answers/prediction.yaml") {
		t.Errorf("resume does not name the due quiz:\n%s", out)
	}

	// No quizzes: no file, no commit.
	e.f.state(func() { e.f.quizzes = nil })
	e.k(t, e.ws, "start", "katalog/go-worker-pool")
	clone3 := filepath.Join(e.ws, "attempts", "go-worker-pool-3")
	if exists(filepath.Join(clone3, "answers")) || e.git(t, clone3, "log", "-1", "--format=%s") != "kata v1.0.0" {
		t.Error("files or a commit for a version without quizzes")
	}
}

// Writing answers back: the prediction is written and committed alone, other work stays as it
// was, nothing is pushed; typed answers, a decline and another quiz are refused or left alone.
func TestQuizWriteBack(t *testing.T) {
	e := newQuizEnv(t)
	e.k(t, e.ws, "start", "katalog/go-worker-pool")
	at := time.Date(2026, 11, 29, 10, 42, 7, 0, time.UTC)
	e.submitted(map[string]any{"panics": "a", "why": "In Go writing to a nil map panics.", "confidence": 4}, at)

	// Other work: a staged new file and an unstaged change.
	if err := os.WriteFile(filepath.Join(e.clone, "zero.go"), []byte("package zero\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.git(t, e.clone, "add", "zero.go")
	if err := os.WriteFile(filepath.Join(e.clone, "README.md"), []byte("# changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	remoteBefore := e.git(t, e.f.repo("bob", "go-worker-pool-1"), "rev-parse", "refs/heads/main")

	out := e.k(t, e.clone, "questionnaire", "create", "--from", "answers/prediction.yaml", "--wait", "--no-open")
	var posted map[string]any
	e.f.state(func() { posted = e.f.qPosted[len(e.f.qPosted)-1] })
	if len(posted) != 2 || posted["quiz"] != "prediction" || posted["attempt"] != "0193d1aa-0000-7000-8000-000000000001" {
		t.Errorf("posted %v", posted)
	}
	if !strings.Contains(out, "committed it as") {
		t.Errorf("output:\n%s", out)
	}
	f, err := manifest.ParseAnswerFile([]byte(readFile(t, filepath.Join(e.clone, "answers", "prediction.yaml"))))
	if err != nil || f.SubmittedAt == nil || !f.SubmittedAt.Equal(at) || f.Questionnaire == "" || string(f.Questions[0].Answer) != `"a"` || string(f.Questions[2].Answer) != "4" {
		t.Fatalf("answer file %+v %v", f, err)
	}
	if got := e.git(t, e.clone, "log", "-1", "--format=%s%n%b"); got != "Answer quiz prediction\nKatalog-Questionnaire: "+f.Questionnaire {
		t.Errorf("commit message %q", got)
	}
	if got := e.git(t, e.clone, "show", "--name-only", "--format=", "HEAD"); got != "answers/prediction.yaml" {
		t.Errorf("answer commit files %q", got)
	}
	if st := mustGit(t, e.g, e.clone, "status", "--porcelain"); !strings.Contains(st, "A  zero.go") || !strings.Contains(st, " M README.md") {
		t.Errorf("other work changed:\n%q", st)
	}
	if e.git(t, e.f.repo("bob", "go-worker-pool-1"), "rev-parse", "refs/heads/main") != remoteBefore {
		t.Error("something was pushed")
	}

	// Answers typed meanwhile: exit 1, both sets shown, file unchanged.
	typed := strings.Replace(readFile(t, filepath.Join(e.clone, "answers", "reflection.yaml")), "    answer:\n", "    answer: typed in the editor\n", 1)
	if err := os.WriteFile(filepath.Join(e.clone, "answers", "reflection.yaml"), []byte(typed), 0o644); err != nil {
		t.Fatal(err)
	}
	e.submitted(map[string]any{"learned": "from the web"}, at)
	stdout, stderr, code := run(t, Env{Dir: e.clone}, "questionnaire", "create", "--from", "answers/reflection.yaml", "--wait", "--no-open")
	if code != 1 || !strings.Contains(stdout+stderr, "typed in the editor") || !strings.Contains(stdout+stderr, "from the web") || !strings.Contains(stderr, "already holds answers") {
		t.Errorf("typed: %d\n%s%s", code, stdout, stderr)
	}
	if after := readFile(t, filepath.Join(e.clone, "answers", "reflection.yaml")); !strings.Contains(after, "typed in the editor") || strings.Contains(after, "from the web") {
		t.Errorf("file changed:\n%s", after)
	}

	// Declined: questionnaire null again, nothing else changed, nothing committed.
	e.git(t, e.clone, "checkout", "--", "answers/reflection.yaml")
	e.f.state(func() {
		e.f.qCreate = func(map[string]any) map[string]any { return map[string]any{"status": "declined", "endedAt": at} }
	})
	head := e.git(t, e.clone, "rev-parse", "HEAD")
	e.k(t, e.clone, "questionnaire", "create", "--from", "answers/reflection.yaml", "--wait", "--no-open")
	rf, err := manifest.ParseAnswerFile([]byte(readFile(t, filepath.Join(e.clone, "answers", "reflection.yaml"))))
	if err != nil || rf.Questionnaire != "" || rf.HasAnswers() || e.git(t, e.clone, "rev-parse", "HEAD") != head {
		t.Errorf("declined: %+v %v", rf, err)
	}

	// Another quiz: get --write refuses, file unchanged.
	var predID string
	e.f.state(func() {
		for id, q := range e.f.qs {
			if q["quiz"] == "prediction" {
				predID = id
			}
		}
	})
	before := readFile(t, filepath.Join(e.clone, "answers", "reflection.yaml"))
	if _, stderr, code := run(t, Env{Dir: e.clone}, "questionnaire", "get", predID, "--write", "answers/reflection.yaml"); code != 1 || !strings.Contains(stderr, "is the answer file of the quiz reflection") {
		t.Errorf("mismatch: %d %s", code, stderr)
	}
	if readFile(t, filepath.Join(e.clone, "answers", "reflection.yaml")) != before {
		t.Error("mismatch changed the file")
	}

	// Not in a git working tree.
	loose := t.TempDir()
	if err := os.WriteFile(filepath.Join(loose, "prediction.yaml"), []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := run(t, Env{Dir: loose}, "questionnaire", "get", predID, "--write", "prediction.yaml"); code != 1 || !strings.Contains(stderr, "not in a git working tree") {
		t.Errorf("not in git: %d %s", code, stderr)
	}
}

// The journal: a submitted ad-hoc questionnaire is written to journal/ of the workspace clone and
// committed there alone; outside a workspace nothing is created.
func TestQuizJournal(t *testing.T) {
	e := newQuizEnv(t)
	maps := "title: \"Go maps: where am I?\"\nquestions:\n  - {id: nil-write, type: scale, min: 1, max: 5, prompt: \"How sure are you what happens when you write to a nil map?\"}\n"
	if err := os.WriteFile(filepath.Join(e.ws, "maps.yaml"), []byte(maps), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 29, 11, 23, 2, 0, time.UTC)
	e.f.state(func() {
		e.f.qCreate = func(map[string]any) map[string]any {
			return map[string]any{"id": "7c2d9e41-0a5b-4f3e-8d2c-6b1e9a7f0c33", "status": "submitted", "submittedAt": at, "endedAt": at,
				"title": "Go maps: where am I?", "createdAt": at.Add(-3 * time.Minute),
				"questions": []any{map[string]any{"id": "nil-write", "type": "scale", "required": false, "prompt": "How sure are you what happens when you write to a nil map?", "min": 1, "max": 5}},
				"answers":   map[string]any{"nil-write": 5}}
		}
	})
	// Untracked work in the workspace stays untouched.
	if err := os.WriteFile(filepath.Join(e.ws, "notes.txt"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.k(t, e.ws, "questionnaire", "create", "maps.yaml", "--journal", "--topic", "go-maps", "--wait", "--no-open")
	const entry = "journal/2026-11-29-7c2d9e41-go-maps-where-am-i.yaml"
	if got := e.git(t, e.ws, "log", "-1", "--format=%s"); got != "Journal: Go maps: where am I?" {
		t.Errorf("commit %q", got)
	}
	if got := e.git(t, e.ws, "show", "--name-only", "--format=", "HEAD"); got != entry {
		t.Errorf("commit files %q", got)
	}
	j, err := manifest.ParseJournalEntry([]byte(readFile(t, filepath.Join(e.ws, entry))))
	if err != nil || len(j.Topics) != 1 || j.Topics[0] != "go-maps" || j.Client != "Claude Code" || string(j.Questions[0].Answer) != "5" {
		t.Errorf("entry %+v %v", j, err)
	}
	if st := mustGit(t, e.g, e.ws, "status", "--porcelain"); !strings.Contains(st, "?? notes.txt") || !strings.Contains(st, "?? maps.yaml") {
		t.Errorf("workspace status:\n%s", st)
	}

	// Outside a workspace: not_in_workspace before any api request.
	elsewhere := t.TempDir()
	if err := os.WriteFile(filepath.Join(elsewhere, "maps.yaml"), []byte(maps), 0o644); err != nil {
		t.Fatal(err)
	}
	var n int
	e.f.state(func() { n = len(e.f.qPosted) })
	if _, stderr, code := run(t, Env{Dir: elsewhere}, "questionnaire", "create", "maps.yaml", "--journal"); code != 1 || !strings.Contains(stderr, "not_in_workspace") {
		t.Errorf("outside: %d %s", code, stderr)
	}
	e.f.state(func() {
		if len(e.f.qPosted) != n {
			t.Error("a questionnaire was created outside a workspace")
		}
	})
}

// Quiz checks in status and submit: problems with file, line and question; due quizzes named;
// submit never refuses because of them.
func TestQuizChecksInStatusAndSubmit(t *testing.T) {
	e := newQuizEnv(t)
	e.k(t, e.ws, "start", "katalog/go-worker-pool")

	// Prediction missing: submit warns, names the command, and submits.
	stdout, stderr, code := run(t, Env{Dir: e.clone}, "submit", "--no-wait")
	if code != 0 || !strings.Contains(stderr, "quiz prediction") || !strings.Contains(stderr, "katalog questionnaire create --from answers/prediction.yaml") {
		t.Fatalf("submit unanswered: %d\n%s%s", code, stdout, stderr)
	}
	e.f.state(func() {
		if len(e.f.attempts[0].subs) != 1 {
			t.Error("not submitted")
		}
	})

	// Prediction answered, reflection empty before any pass: no quiz named.
	e.submitted(map[string]any{"panics": "a", "why": "nil map"}, time.Now().UTC())
	e.k(t, e.clone, "questionnaire", "create", "--from", "answers/prediction.yaml", "--wait", "--no-open")
	stdout, stderr, code = run(t, Env{Dir: e.clone}, "submit", "--no-wait")
	if code != 0 || strings.Contains(stdout+stderr, "quiz ") {
		t.Errorf("submit answered: %d\n%s%s", code, stdout, stderr)
	}
	var js struct{ Quizzes []quizCheck }
	stdout, _, _ = run(t, Env{Dir: e.clone}, "status", "--json")
	if json.Unmarshal([]byte(stdout), &js) != nil || len(js.Quizzes) != 2 || js.Quizzes[0].State != "answered" || js.Quizzes[1].State != "unanswered" || js.Quizzes[1].Due {
		t.Errorf("status --json quizzes: %s", stdout)
	}

	// Problem in an edited file: status names the file, the line and panics; exit 0.
	p := filepath.Join(e.clone, "answers", "prediction.yaml")
	if err := os.WriteFile(p, []byte(strings.Replace(readFile(t, p), "    answer: a\n", "    answer: d\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = run(t, Env{Dir: e.clone}, "status")
	if code != 0 || !strings.Contains(stdout, `answers/prediction.yaml:`) || !strings.Contains(stdout, `: panics: "d" is not an option (a, b, c)`) {
		t.Errorf("status: %d\n%s%s", code, stdout, stderr)
	}
}
