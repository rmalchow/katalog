package cli

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/oauth"
	"gitlab.rand0m.me/share/katalog/backend/internal/questionnaires"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// fakeQuestionnaireAPI serves attempts and the questionnaire endpoints. result is what GET
// …/result answers (after delay, or until the request is cancelled); every request is recorded.
type fakeQuestionnaireAPI struct {
	*httptest.Server
	mu     sync.Mutex
	posted []map[string]any // POST /api/v1/questionnaires bodies
	reqs   []string         // "METHOD path?query"
	result map[string]any
	delay  time.Duration
	list   map[string]any
}

const fqID = "9a3f0c00-0000-7000-8000-000000000001"

func newFakeQuestionnaireAPI(t *testing.T) *fakeQuestionnaireAPI {
	f := &fakeQuestionnaireAPI{result: map[string]any{"id": fqID, "status": "open", "expiresAt": time.Now().Add(time.Hour)}}
	item := map[string]any{"id": "0193d1aa-0000-7000-8000-000000000001", "learner": "bob", "name": "go-worker-pool-1", "branch": "main",
		"kata": map[string]any{"owner": "katalog", "name": "go-worker-pool"}, "version": "v1.0.0", "status": "started"}
	q := func() map[string]any {
		return map[string]any{"id": fqID, "url": "https://k.example/q/" + fqID, "title": "Before we start", "status": "open", "client": nil,
			"questions": []any{map[string]any{"id": "goroutines"}, map[string]any{"id": "focus"}},
			"createdAt": time.Now(), "expiresAt": time.Now().Add(24 * time.Hour)}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.reqs = append(f.reqs, r.Method+" "+r.URL.RequestURI())
		f.mu.Unlock()
		http.NotFound(w, r)
	})
	rec := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			f.reqs = append(f.reqs, r.Method+" "+r.URL.RequestURI())
			f.mu.Unlock()
			h(w, r)
		}
	}
	mux.HandleFunc("GET /api/v1/attempts", rec(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"attempts": []any{item}})
	}))
	mux.HandleFunc("POST /api/v1/questionnaires", rec(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.mu.Lock()
		f.posted = append(f.posted, b)
		f.mu.Unlock()
		if b["title"] == "bad" {
			fakeErr(w, 400, "bad_request", "questions[0].options: at most 20 options")
			return
		}
		writeJSON(w, 201, q())
	}))
	mux.HandleFunc("GET /api/v1/questionnaires", rec(func(w http.ResponseWriter, r *http.Request) {
		if f.list != nil {
			writeJSON(w, 200, f.list)
			return
		}
		a := q()
		a["client"] = "Claude Code"
		writeJSON(w, 200, map[string]any{"items": []any{a}, "total": 1, "nextOffset": nil})
	}))
	mux.HandleFunc("GET /api/v1/questionnaires/{id}", rec(func(w http.ResponseWriter, r *http.Request) {
		a := q()
		a["status"] = "submitted"
		a["submittedAt"] = time.Now()
		a["answers"] = map[string]any{"focus": []string{"channels", "ctx"}, "goroutines": 2, "notes": map[string]any{"other": "Python"}}
		writeJSON(w, 200, a)
	}))
	mux.HandleFunc("GET /api/v1/questionnaires/{id}/result", rec(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(f.delay):
		case <-r.Context().Done():
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, 200, f.result)
	}))
	mux.HandleFunc("POST /api/v1/questionnaires/{id}/cancel", rec(func(w http.ResponseWriter, r *http.Request) {
		a := q()
		a["status"] = "cancelled"
		writeJSON(w, 200, a)
	}))
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func (f *fakeQuestionnaireAPI) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.reqs...)
}

func (f *fakeQuestionnaireAPI) hasRequest(prefix string) bool {
	for _, r := range f.requests() {
		if strings.HasPrefix(r, prefix) {
			return true
		}
	}
	return false
}

const qYAML = `title: Before we start
intro: A few questions.
expiresIn: 2h
questions:
  - id: goroutines
    type: scale
    prompt: How comfortable are you with goroutines?
    min: 1
    max: 5
  - id: focus
    type: multiple
    prompt: What should we focus on?
    options:
      - {id: channels, label: Channels}
      - {id: ctx, label: Context}
`

func writeTemp(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestQuestionnaireCreateYAML(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	dir := t.TempDir()
	writeTemp(t, dir, "concurrency.yaml", qYAML)
	env := loggedIn(t, f.URL)
	env.Dir = dir
	opened := ""
	env.Browser = func(u string) error { opened = u; return nil }
	stdout, stderr, code := run(t, env, "questionnaire", "create", "concurrency.yaml")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "https://k.example/q/"+fqID) || !strings.Contains(stdout, "2 questions") || !strings.Contains(stdout, fqID) {
		t.Errorf("stdout %q", stdout)
	}
	if opened != "https://k.example/q/"+fqID {
		t.Errorf("browser opened %q", opened)
	}
	if len(f.posted) != 1 {
		t.Fatalf("posted %v", f.posted)
	}
	b := f.posted[0]
	qs, _ := b["questions"].([]any)
	if b["title"] != "Before we start" || b["expiresIn"] != "2h" || len(qs) != 2 {
		t.Errorf("api got %v", b)
	}
	if q0, _ := qs[0].(map[string]any); q0["max"] != float64(5) || q0["type"] != "scale" {
		t.Errorf("first question %v", qs[0])
	}
	if _, ok := b["attempt"]; ok {
		t.Errorf("unexpected attempt link: %v", b)
	}
}

func TestQuestionnaireCreateNoOpen(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	dir := t.TempDir()
	writeTemp(t, dir, "q.json", `{"title":"t","questions":[]}`)
	env := loggedIn(t, f.URL)
	env.Dir = dir
	env.Browser = func(string) error { t.Error("browser opened despite --no-open"); return nil }
	if _, stderr, code := run(t, env, "questionnaire", "create", "q.json", "--no-open"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}

func TestQuestionnaireBrowserFailureIsANote(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	env := loggedIn(t, f.URL)
	env.Stdin = strings.NewReader(`{"title":"t"}`)
	env.Browser = func(string) error { return errors.New("no local graphical session") }
	stdout, stderr, code := run(t, env, "questionnaire", "create", "-")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "no local graphical session") || !strings.Contains(stderr, "/q/"+fqID) || !strings.Contains(stdout, "/q/"+fqID) {
		t.Errorf("stdout %q stderr %q", stdout, stderr)
	}
}

func TestQuestionnaireCreateAttemptWins(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	env := loggedIn(t, f.URL)
	env.Stdin = strings.NewReader("title: Reflection\nkata: alice/other\nattempt: 0193d1aa-0000-7000-8000-0000000000ff\nquestions: []\n")
	_, stderr, code := run(t, env, "questionnaire", "create", "-", "--attempt", "go-worker-pool-1", "--no-open")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	b := f.posted[0]
	if b["attempt"] != "0193d1aa-0000-7000-8000-000000000001" {
		t.Errorf("attempt %v", b["attempt"])
	}
	if _, ok := b["kata"]; ok {
		t.Errorf("the file's kata link stayed: %v", b)
	}
}

func TestQuestionnaireInvalidInput(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	dir := t.TempDir()
	writeTemp(t, dir, "bad.yaml", "title: [unclosed\n  - : :\n")
	writeTemp(t, dir, "bad.json", `{"title": `)
	for _, tc := range []struct{ name, stdin string }{{"bad.yaml", ""}, {"bad.json", ""}, {"missing.yaml", ""}, {"-", "- just\n- a list\n"}} {
		env := loggedIn(t, f.URL)
		env.Dir = dir
		env.Stdin = strings.NewReader(tc.stdin)
		_, stderr, code := run(t, env, "questionnaire", "create", tc.name, "--no-open")
		if code != 2 {
			t.Errorf("%s: exit %d: %s", tc.name, code, stderr)
		}
	}
	if reqs := f.requests(); len(reqs) != 0 {
		t.Errorf("api requests for invalid input: %v", reqs)
	}
}

func TestQuestionnaireCreateRefused(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	env := loggedIn(t, f.URL)
	env.Stdin = strings.NewReader(`{"title":"bad"}`)
	_, stderr, code := run(t, env, "questionnaire", "create", "-", "--no-open")
	if code != 1 || !strings.Contains(stderr, "questions[0].options: at most 20 options") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

func TestQuestionnaireCreateWaitJSON(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	f.result = map[string]any{"id": fqID, "status": "submitted", "submittedAt": time.Now(), "answers": map[string]any{"goroutines": 3}}
	env := loggedIn(t, f.URL)
	env.Stdin = strings.NewReader(`{"title":"t"}`)
	stdout, stderr, code := run(t, env, "questionnaire", "create", "-", "--wait", "--json", "--no-open")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not one JSON value: %q", stdout)
	}
	if got["status"] != "submitted" || got["answers"].(map[string]any)["goroutines"] != float64(3) {
		t.Errorf("stdout %v", got)
	}
	if !f.hasRequest("GET /api/v1/questionnaires/" + fqID + "/result?wait=") {
		t.Errorf("requests %v", f.requests())
	}
}

func TestQuestionnaireGet(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	stdout, stderr, code := run(t, loggedIn(t, f.URL), "questionnaire", "get", fqID)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	// answers in question order, then the rest sorted; lists joined, "other" marked
	i, j, k := strings.Index(stdout, "goroutines  2"), strings.Index(stdout, "focus"), strings.Index(stdout, "notes")
	if !strings.HasPrefix(stdout, "Submitted ") || i < 0 || j < i || k < j ||
		!strings.Contains(stdout, "channels, ctx") || !strings.Contains(stdout, "other: Python") {
		t.Errorf("stdout %q", stdout)
	}
	stdout, _, _ = run(t, loggedIn(t, f.URL), "questionnaire", "get", fqID, "--json")
	if !strings.Contains(stdout, `"answers"`) || !strings.Contains(stdout, `"status":"submitted"`) {
		t.Errorf("json %q", stdout)
	}
}

func TestQuestionnaireList(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	stdout, stderr, code := run(t, loggedIn(t, f.URL), "questionnaire", "list", "--attempt", "go-worker-pool-1", "--status", "submitted", "--limit", "5")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	want := "GET /api/v1/questionnaires?attempt=0193d1aa-0000-7000-8000-000000000001&limit=5&status=submitted"
	if !f.hasRequest(want) {
		t.Errorf("requests %v, want %s", f.requests(), want)
	}
	if !strings.Contains(stdout, fqID) || !strings.Contains(stdout, "Before we start") || !strings.Contains(stdout, "Claude Code") {
		t.Errorf("stdout %q", stdout)
	}
	f.list = map[string]any{"items": []any{}, "total": 0, "nextOffset": nil}
	stdout, _, _ = run(t, loggedIn(t, f.URL), "questionnaire", "list")
	if stdout != "No questionnaires.\n" {
		t.Errorf("empty list %q", stdout)
	}
}

func TestQuestionnaireWaitStillOpen(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	f.delay = 300 * time.Millisecond
	start := time.Now()
	stdout, stderr, code := run(t, loggedIn(t, f.URL), "questionnaire", "wait", fqID, "--timeout", "2s")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if el := time.Since(start); el < 2*time.Second {
		t.Errorf("returned after %s, before the timeout", el)
	}
	if !strings.HasPrefix(stdout, "Not answered yet") {
		t.Errorf("stdout %q", stdout)
	}
	stdout, _, code = run(t, loggedIn(t, f.URL), "questionnaire", "wait", fqID, "--timeout", "1s", "--json")
	if code != 0 || !strings.Contains(stdout, `"status":"open"`) {
		t.Errorf("json exit %d: %q", code, stdout)
	}
	// each round asks for at most 50 s, and the last for what is left of the timeout
	for _, r := range f.requests() {
		if strings.Contains(r, "wait=") && !strings.Contains(r, "wait=1") && !strings.Contains(r, "wait=2") {
			t.Errorf("round %s", r)
		}
	}
}

func TestQuestionnaireWaitDefaultRound(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	f.result = map[string]any{"id": fqID, "status": "declined", "endedAt": time.Now()}
	stdout, _, code := run(t, loggedIn(t, f.URL), "questionnaire", "wait", fqID)
	if code != 0 || !strings.HasPrefix(stdout, "Declined") {
		t.Errorf("exit %d: %q", code, stdout)
	}
	if !f.hasRequest("GET /api/v1/questionnaires/" + fqID + "/result?wait=50") {
		t.Errorf("requests %v", f.requests())
	}
}

func TestQuestionnaireWaitInterrupted(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	f.delay = time.Minute
	ctx, cancel := context.WithCancel(t.Context())
	env := loggedIn(t, f.URL)
	env.Ctx = ctx
	time.AfterFunc(300*time.Millisecond, cancel)
	_, stderr, code := run(t, env, "questionnaire", "wait", fqID)
	if code != 130 {
		t.Errorf("exit %d: %s", code, stderr)
	}
	for _, r := range f.requests() {
		if strings.Contains(r, "cancel") {
			t.Errorf("Ctrl-C cancelled the questionnaire: %v", f.requests())
		}
	}
}

func TestQuestionnaireCancel(t *testing.T) {
	t.Parallel()
	f := newFakeQuestionnaireAPI(t)
	stdout, stderr, code := run(t, loggedIn(t, f.URL), "questionnaire", "cancel", fqID)
	if code != 0 || !strings.Contains(stdout, "Cancelled") || !f.hasRequest("POST /api/v1/questionnaires/"+fqID+"/cancel") {
		t.Errorf("exit %d: %q %s", code, stdout, stderr)
	}
}

func TestQuestionnaireNeedsLogin(t *testing.T) {
	t.Parallel()
	_, _, code := run(t, Env{Stdin: strings.NewReader(`{"title":"t"}`)}, "questionnaire", "create", "-")
	if code == 0 {
		t.Error("create without a login succeeded")
	}
}

func TestQuestionnaireHelp(t *testing.T) {
	t.Parallel()
	for _, sub := range []string{"create", "get", "list", "wait", "cancel"} {
		stdout, stderr, code := run(t, Env{}, "questionnaire", sub, "--help")
		if code != 0 || !strings.Contains(stdout, "usage: "+progName+" questionnaire "+sub) || !strings.Contains(stdout, "-json") {
			t.Errorf("%s --help: exit %d %q %q", sub, code, stdout, stderr)
		}
	}
	stdout, _, code := run(t, Env{}, "questionnaire", "--help")
	if code != 0 || !strings.Contains(stdout, "questionnaire wait") {
		t.Errorf("group help: %d %q", code, stdout)
	}
}

// TestQuestionnaireReal runs create, a learner's submit and wait through the CLI against the real
// questionnaires handlers on a test database (only authentication is faked).
func TestQuestionnaireReal(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	bob := &identity.User{Handle: "bob", Role: identity.RoleUser, Status: identity.StatusActive}
	if err := gdb.Create(bob).Error; err != nil {
		t.Fatal(err)
	}
	api := http.NewServeMux()
	svc := questionnaires.New(gdb, nil, repos.New(gdb, repos.Config{}), "https://k.example")
	inner := http.NewServeMux()
	questionnaires.Mount(inner, svc)
	signedIn := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "Bearer katalog_at_1" {
				ctx := identity.WithUser(r.Context(), bob)
				r = r.WithContext(oauth.WithCredential(ctx, &oauth.Credential{Kind: "oauth", ClientName: "Katalog CLI"}))
			}
			next.ServeHTTP(w, r)
		})
	}
	api.Handle("/api/v1/questionnaires", signedIn(inner))
	api.Handle("/api/v1/questionnaires/", signedIn(inner))
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	cfg := t.TempDir()
	storeLoginAs(t, cfg, srv.URL, "bob")
	env := func() Env {
		return Env{Getenv: func(k string) string {
			if k == "KATALOG_CONFIG_DIR" {
				return cfg
			}
			return os.Getenv(k)
		}}
	}

	e := env()
	e.Stdin = strings.NewReader(qYAML)
	stdout, stderr, code := run(t, e, "questionnaire", "create", "-", "--json", "--no-open")
	if code != 0 {
		t.Fatalf("create: exit %d: %s%s", code, stdout, stderr)
	}
	var created struct{ ID, URL, Status string }
	if err := json.Unmarshal([]byte(stdout), &created); err != nil || created.Status != "open" || created.URL != "https://k.example/q/"+created.ID {
		t.Fatalf("create answered %q (%v)", stdout, err)
	}

	// The learner answers and submits through the service, as the session user.
	id := uuid.MustParse(created.ID)
	for qid, v := range map[string]string{"goroutines": "3", "focus": `["channels","ctx"]`} {
		if _, err := svc.SaveAnswer(t.Context(), bob, id, qid, json.RawMessage(v)); err != nil {
			t.Fatalf("answer %s: %v", qid, err)
		}
	}
	if _, err := svc.Submit(t.Context(), bob, id); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code = run(t, env(), "questionnaire", "wait", created.ID, "--json")
	if code != 0 {
		t.Fatalf("wait: exit %d: %s%s", code, stdout, stderr)
	}
	var res struct {
		Status  string
		Answers map[string]any
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || res.Status != "submitted" {
		t.Fatalf("wait answered %q (%v)", stdout, err)
	}
	if res.Answers["goroutines"] != float64(3) || len(res.Answers["focus"].([]any)) != 2 {
		t.Errorf("answers %v", res.Answers)
	}
}
