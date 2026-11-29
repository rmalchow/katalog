package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBuildReviewFlags(t *testing.T) {
	t.Parallel()
	b, err := buildReview(&ctx{}, "", "needs_work", "s", []string{"a", "b"}, []string{"c=comment with = inside", "d"})
	if err != nil {
		t.Fatal(err)
	}
	want := []reviewObjective{{ID: "a", Met: true}, {ID: "b", Met: true}, {ID: "c", Comment: "comment with = inside"}, {ID: "d"}}
	if b.ReviewerKind != "ai" || b.Verdict != "needs_work" || len(b.Objectives) != 4 {
		t.Fatalf("body %+v", b)
	}
	for i, o := range want {
		if b.Objectives[i] != o {
			t.Errorf("objective %d = %+v, want %+v", i, b.Objectives[i], o)
		}
	}
}

func TestReviewPostUsageErrors(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		stdin string
		args  []string
	}{
		"file and flags":  {`{}`, []string{"--file", "-", "--verdict", "passed"}},
		"nothing given":   {"", nil},
		"human kind":      {`{"reviewerKind":"human","verdict":"passed","summary":"x","objectives":[]}`, []string{"--file", "-"}},
		"unknown field":   {`{"verdict":"passed","grade":"A"}`, []string{"--file", "-"}},
		"two objects":     {`{"verdict":"passed"} {}`, []string{"--file", "-"}},
		"bad submission":  {"", []string{"--verdict", "passed", "--submission", "latest"}},
		"positional args": {"", []string{"--verdict", "passed", "extra"}},
	} {
		t.Run(name, func(t *testing.T) {
			// No instance and no login exist: usage errors must come before either is needed.
			_, stderr, code := run(t, Env{Stdin: strings.NewReader(tc.stdin)}, append([]string{"review", "post"}, tc.args...)...)
			if code != 2 {
				t.Fatalf("exit %d, want 2; stderr %s", code, stderr)
			}
		})
	}
}

// fakeAttemptAPI serves one attempt with two submissions and records posted reviews.
func fakeAttemptAPI(t *testing.T, posted *[]map[string]any) *httptest.Server {
	at := time.Date(2026, 11, 26, 9, 12, 0, 0, time.Local)
	item := map[string]any{"id": "0193d1aa-0000-7000-8000-000000000001", "learner": "bob", "name": "go-worker-pool-1", "branch": "main",
		"kata": map[string]any{"owner": "katalog", "name": "go-worker-pool", "title": "Worker pool with channels"}, "version": "v1.0.0",
		"status": "needs_corrections", "progress": map[string]any{"met": 2, "total": 3}, "cloneUrl": "x", "lastActivityAt": at}
	review := map[string]any{"reviewerKind": "ai", "trust": "self_reported", "verdict": "needs_work", "met": 2, "total": 3, "deciding": true,
		"objectives": []any{
			map[string]any{"id": "bounded-concurrency", "met": true}, map[string]any{"id": "all-results", "met": true},
			map[string]any{"id": "clean-cancellation", "met": false, "comment": "After ctx is cancelled the feeder goroutine blocks on the jobs channel forever."}}}
	detail := map[string]any{}
	for k, v := range item {
		detail[k] = v
	}
	detail["objectives"] = []any{
		map[string]any{"id": "bounded-concurrency", "title": "At most N jobs run at the same time", "met": true},
		map[string]any{"id": "all-results", "title": "Every job produces exactly one result", "met": true},
		map[string]any{"id": "clean-cancellation", "title": "Cancellation stops the pool without leaks", "met": false}}
	detail["submissions"] = []any{
		map[string]any{"id": "0193d4aa-0000-7000-8000-000000000001", "number": 1, "tag": "submission/1", "commit": "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", "submittedAt": at, "reviews": []any{review}},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/attempts", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"attempts": []any{item}})
	})
	mux.HandleFunc("GET /api/v1/attempts/{id}", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, detail) })
	mux.HandleFunc("POST /api/v1/submissions/{id}/reviews", func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		b["submissionId"] = r.PathValue("id")
		*posted = append(*posted, b)
		writeJSON(w, 201, review)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func loggedIn(t *testing.T, inst string) Env {
	dir := t.TempDir()
	e := oauthEntry("katalog_at_x", time.Now().Add(time.Hour))
	if err := saveCredentials(dir, &credentials{FormatVersion: 1, Current: inst, Instances: map[string]*entry{inst: e}}); err != nil {
		t.Fatal(err)
	}
	return Env{Getenv: func(k string) string {
		if k == "KATALOG_CONFIG_DIR" {
			return dir
		}
		return os.Getenv(k)
	}}
}

func TestReviewPostLatestSubmission(t *testing.T) {
	t.Parallel()
	var posted []map[string]any
	srv := fakeAttemptAPI(t, &posted)
	stdout, stderr, code := run(t, loggedIn(t, srv.URL), "review", "post", "--attempt", "go-worker-pool-1",
		"--verdict", "needs_work", "--summary", "s", "--met", "bounded-concurrency", "--unmet", "clean-cancellation=leaks = feeder")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if want := "Posted AI review of submission/1: needs_work, 2 of 3 objectives met (self-reported).\n"; stdout != want {
		t.Errorf("stdout %q, want %q", stdout, want)
	}
	if len(posted) != 1 || posted[0]["reviewerKind"] != "ai" || posted[0]["submissionId"] != "0193d4aa-0000-7000-8000-000000000001" {
		t.Fatalf("posted %v", posted)
	}
	if o := posted[0]["objectives"].([]any)[1].(map[string]any); o["comment"] != "leaks = feeder" || o["met"] != false {
		t.Errorf("unmet objective %v", o)
	}
}

func TestStatusLayout(t *testing.T) {
	t.Parallel()
	srv := fakeAttemptAPI(t, new([]map[string]any))
	stdout, stderr, code := run(t, loggedIn(t, srv.URL), "status", "--attempt", "go-worker-pool-1")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	want := `go-worker-pool-1: katalog/go-worker-pool v1.0.0, needs_corrections, 2 of 3 objectives
  [x] bounded-concurrency  At most N jobs run at the same time
  [x] all-results          Every job produces exactly one result
  [ ] clean-cancellation   Cancellation stops the pool without leaks
      After ctx is cancelled the feeder goroutine blocks on the jobs channel forever.
submission/1  a1b2c3d  2026-11-26 09:12  ai needs_work (deciding)
local: not cloned here
`
	if stdout != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", stdout, want)
	}
	stdout, _, code = run(t, loggedIn(t, srv.URL), "status", "--attempt", "go-worker-pool-1", "--json")
	var out struct {
		Attempt map[string]any
		Local   *struct{}
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &out) != nil || out.Attempt["name"] != "go-worker-pool-1" || out.Local != nil {
		t.Errorf("json exit %d: %s", code, stdout)
	}
}

// ---- platform reviews (review-delivery) ----

const (
	prAttemptID = "0193d1aa-0000-7000-8000-000000000001"
	prSub1ID    = "0193d4aa-0000-7000-8000-000000000001"
	prSub2ID    = "0193d4aa-0000-7000-8000-000000000002"
	prDisclose  = "Submissions are reviewed by an AI provider (anthropic/claude-sonnet-5.5 via OpenRouter). Details: https://www.katalog.acmealias.org/legal/ai"
)

// platformReviewMap is platformReviewJSON as a fake api value, changed by mutate.
func platformReviewMap(t *testing.T, mutate func(m map[string]any)) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(platformReviewJSON), &m); err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		mutate(m)
	}
	return m
}

func aiReviewMap(verdict string, met int, deciding bool) map[string]any {
	return map[string]any{"id": "0193d5aa-0000-7000-8000-000000000009", "reviewerKind": "ai", "reviewer": "bob", "trust": "self_reported",
		"verdict": verdict, "met": met, "total": 3, "objectives": []any{}, "summary": "my own look", "createdAt": time.Now().UTC(),
		"deciding": deciding, "details": nil}
}

// newPlatformFixture is the fake api with bob's go-worker-pool-1 (submission/1 with a deciding AI
// review, submission/2 without reviews) and a local clone whose origin names it; the CLI runs in
// the clone. No git server is needed: the commands only read the origin URL.
func newPlatformFixture(t *testing.T) (*fakeAPI, Env, string, *ctx) {
	t.Helper()
	g, _ := gitCtx(t)
	f := newFakeAPI(t)
	cfg := t.TempDir()
	if err := saveCredentials(cfg, &credentials{FormatVersion: 1, Current: f.URL, Instances: map[string]*entry{f.URL: {
		Handle: "bob", Kind: "oauth", AccessToken: "katalog_at_1", RefreshToken: "katalog_rt_1",
		ExpiresAt: time.Now().Add(time.Hour), Scopes: []string{"katalog", "git:write"}}}}); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(t.TempDir(), "go-worker-pool-1")
	mustGit(t, g, "", "init", "-q", "-b", "main", clone)
	if err := os.WriteFile(filepath.Join(clone, "pool.go"), []byte("package pool\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, g, clone, "add", ".")
	mustGit(t, g, clone, "commit", "-q", "-m", "work")
	mustGit(t, g, clone, "remote", "add", "origin", f.URL+"/git/bob/go-worker-pool-1.git")
	at := time.Date(2026, 11, 28, 14, 5, 0, 0, time.UTC)
	f.state(func() {
		f.attempts = append(f.attempts, &fakeAttempt{id: prAttemptID, name: "go-worker-pool-1", status: "needs_corrections", subs: []*fakeSub{
			{id: prSub1ID, commit: "9c2e1aa000000000000000000000000000000001", at: at, reviews: []map[string]any{aiReviewMap("needs_work", 1, true)}},
			{id: prSub2ID, commit: "3f9ab27c0000000000000000000000000000000a", at: at.Add(95 * time.Minute)},
		}})
	})
	env := Env{Dir: clone, Getenv: func(k string) string {
		if k == "KATALOG_CONFIG_DIR" {
			return cfg
		}
		return ""
	}}
	return f, env, clone, g
}

func (f *fakeAPI) sub(id string) *fakeSub {
	for _, a := range f.attempts {
		for _, s := range a.subs {
			if s.id == id {
				return s
			}
		}
	}
	return nil
}

func aiReqs(f *fakeAPI) []string {
	var out []string
	f.state(func() { out = append(out, f.aiReqs...) })
	return out
}

func TestReviewRequestAI(t *testing.T) {
	f, env, _, _ := newPlatformFixture(t)
	f.state(func() {
		f.aiStates = []map[string]any{{"state": "queued", "mode": "on_request", "disclosure": prDisclose, "canRequest": false}}
	})
	stdout, stderr, code := run(t, env, "review", "request", "--ai")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if want := "Requested a platform review of submission/2 of go-worker-pool-1 (queued).\n" + prDisclose + "\n"; stdout != want {
		t.Errorf("stdout %q, want %q", stdout, want)
	}
	if got := aiReqs(f); !reflect.DeepEqual(got, []string{"POST " + prSub2ID}) { // the fake refuses any body
		t.Errorf("api got %v", got)
	}

	// A repeated request answers 200 with the running job: not an error.
	f.state(func() {
		f.aiPostStatus = 200
		f.aiStates = []map[string]any{{"state": "running", "mode": "on_request", "disclosure": prDisclose}}
	})
	stdout, stderr, code = run(t, env, "review", "request", "--ai")
	if code != 0 || !strings.HasPrefix(stdout, "A platform review of submission/2 is already running.\n") {
		t.Errorf("already running: exit %d %q %s", code, stdout, stderr)
	}

	stdout, _, code = run(t, env, "review", "request", "--ai", "--json")
	var st map[string]any
	if code != 0 || json.Unmarshal([]byte(stdout), &st) != nil || st["state"] != "running" {
		t.Errorf("json: exit %d %s", code, stdout)
	}
}

func TestReviewRequestAIRefused(t *testing.T) {
	f, env, _, _ := newPlatformFixture(t)
	f.state(func() { f.aiPostErr = []any{409, "ai_off", "Platform AI reviews are not enabled on this instance."} })
	stdout, stderr, code := run(t, env, "review", "request", "--ai", "--json")
	var e struct{ Error struct{ Code string } }
	if code != 1 || json.Unmarshal([]byte(stdout), &e) != nil || e.Error.Code != "ai_off" {
		t.Errorf("ai_off: exit %d %s", code, stdout)
	}
	if !strings.Contains(stderr, "Platform AI reviews are not enabled on this instance.") || !strings.Contains(stderr, "katalog review post") {
		t.Errorf("stderr %q", stderr)
	}
}

func TestReviewRequestAIUsageErrors(t *testing.T) {
	f, env, _, _ := newPlatformFixture(t)
	for name, args := range map[string][]string{
		"message with ai":       {"--ai", "--message", "x"},
		"wait without ai":       {"--wait"},
		"timeout without ai":    {"--timeout", "5s"},
		"timeout without wait":  {"--ai", "--timeout", "5s"},
		"negative timeout":      {"--ai", "--wait", "--timeout", "-1s"},
		"two attempts with ai":  {"--ai", "a", "b"},
		"empty message with ai": {"--ai", "--message="},
	} {
		t.Run(name, func(t *testing.T) {
			_, stderr, code := run(t, env, append([]string{"review", "request"}, args...)...)
			if code != 2 {
				t.Errorf("exit %d, want 2: %s", code, stderr)
			}
		})
	}
	if got := aiReqs(f); len(got) != 0 {
		t.Errorf("api requests on usage errors: %v", got)
	}
}

func TestReviewWaitDone(t *testing.T) {
	f, env, clone, g := newPlatformFixture(t)
	review := platformReviewMap(t, nil)
	f.state(func() {
		f.sub(prSub2ID).reviews = []map[string]any{review}
		f.aiStates = []map[string]any{
			{"state": "running", "mode": "on_request", "disclosure": prDisclose},
			{"state": "done", "mode": "on_request", "disclosure": prDisclose, "review": review},
		}
	})
	stdout, stderr, code := run(t, env, "review", "wait")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{
		"submission/2 of go-worker-pool-1 (3f9ab27, ",
		"Platform review (server_ai, trusted): needs_work, 1 of 3 objectives met, deciding\n",
		"  [x] bounded-concurrency\n",
		"Recommendations:\n",
		"Written: .katalog/reviews/2.server_ai.md (and .json)\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("missing %q in:\n%s", want, stdout)
		}
	}
	if got := aiReqs(f); !reflect.DeepEqual(got, []string{"GET " + prSub2ID + " wait=50", "GET " + prSub2ID + " wait=50"}) {
		t.Errorf("rounds %v", got)
	}
	for _, name := range []string{"2.server_ai.md", "2.server_ai.json"} {
		if !exists(filepath.Join(clone, ".katalog", "reviews", name)) {
			t.Errorf("%s not written", name)
		}
	}
	if out := mustGit(t, g, clone, "status", "--porcelain"); out != "" {
		t.Errorf("git status %q", out)
	}
}

func TestReviewWaitStillRunning(t *testing.T) {
	f, env, _, _ := newPlatformFixture(t)
	f.state(func() {
		f.aiSleep = time.Second
		f.aiStates = []map[string]any{{"state": "running", "mode": "on_request"}}
	})
	stdout, stderr, code := run(t, env, "review", "wait", "--timeout", "1s")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if want := "The platform review of submission/2 is not ready yet (running). Run katalog review wait again, or check later with katalog status.\n"; stdout != want {
		t.Errorf("stdout %q", stdout)
	}
	if got := aiReqs(f); len(got) == 0 || got[0] != "GET "+prSub2ID+" wait=1" {
		t.Errorf("rounds %v", got)
	}
}

func TestReviewWaitFailedAndNone(t *testing.T) {
	f, env, _, _ := newPlatformFixture(t)
	msg := "The platform reviewer is unavailable right now. This request was not counted against your quota."
	f.state(func() {
		f.aiStates = []map[string]any{{"state": "failed", "mode": "on_request", "error": map[string]any{"code": "provider_timeout", "message": msg}}}
	})
	stdout, stderr, code := run(t, env, "review", "wait", "--json")
	var e struct {
		Error struct{ Code, Message string }
	}
	if code != 1 || json.Unmarshal([]byte(stdout), &e) != nil || e.Error.Code != "provider_timeout" ||
		e.Error.Message != "The platform review of submission/2 failed: "+msg {
		t.Errorf("failed: exit %d %s", code, stdout)
	}
	if !strings.Contains(stderr, msg) || !strings.Contains(stderr, "hint: Review it yourself with katalog review post.\n") {
		t.Errorf("failed stderr %q", stderr)
	}

	// An interrupted review: the api's own retry sentence is left out, the hint names the command.
	f.state(func() {
		f.aiStates = []map[string]any{{"state": "failed", "mode": "on_submit", "canRequest": true, "error": map[string]any{"code": "interrupted",
			"message": "The review was interrupted (server restart). Request it again. This request was not counted against your quota."}}}
	})
	_, stderr, code = run(t, env, "review", "wait")
	if want := "katalog: The platform review of submission/2 failed: The review was interrupted (server restart). This request was not counted against your quota.\n" +
		"hint: Request it again with katalog review request --ai.\n"; code != 1 || !strings.HasSuffix(stderr, want) {
		t.Errorf("interrupted: exit %d\n%q\nwant %q", code, stderr, want)
	}

	f.state(func() { f.aiStates = []map[string]any{{"state": "none", "mode": "on_request", "canRequest": true}} })
	stdout, stderr, code = run(t, env, "review", "wait", "--json")
	if code != 1 || json.Unmarshal([]byte(stdout), &e) != nil || e.Error.Code != "no_platform_review" || !strings.Contains(stderr, "katalog review request --ai") {
		t.Errorf("none: exit %d %s %s", code, stdout, stderr)
	}
}

func TestReviewShow(t *testing.T) {
	f, env, clone, _ := newPlatformFixture(t)
	review := platformReviewMap(t, nil)
	f.state(func() {
		f.sub(prSub2ID).reviews = []map[string]any{review, aiReviewMap("passed", 3, false)}
		f.aiStates = []map[string]any{{"state": "done", "mode": "on_request", "review": review, "canRequest": false}}
	})
	stdout, stderr, code := run(t, env, "review", "show")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{
		"submission/2 of go-worker-pool-1 (3f9ab27, ",
		"  anthropic/claude-sonnet-5.5 via OpenRouter · confidence high · escalated from anthropic/claude-haiku-5.5 (confidence low) · ",
		"  Bounded workers and ordered results are right; cancellation leaks the **feeder** goroutine.\n",
		"  [x] bounded-concurrency\n  [ ] all-results\n",
		"      [x] #0  Each job carries its index and the worker writes `results[j.i]` (line 31).  pool.go:30-34\n",
		"      [ ] #1  claimed, but the evidence was not part of the input  results.go:1-12 (rejected)\n",
		"      [x] #2  `results` is written at distinct indices and read only after `wg.Wait()` (line 56).  pool.go:30-38, pool.go:56\n",
		"    1. high    clean-cancellation  pool.go:41-52  What does the feeder do when nobody reads from `in` any more?",
		"    2. medium  clean-cancellation  pool_test.go   Can you write a test",
		"AI review (ai, self-reported): passed, 3 of 3 objectives met\n",
		"Written: .katalog/reviews/2.server_ai.md (and .json)\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("missing %q in:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "Run starts exactly") {
		t.Errorf("checks of a met objective listed:\n%s", stdout)
	}
	if got := aiReqs(f); !reflect.DeepEqual(got, []string{"GET " + prSub2ID + " wait=0"}) {
		t.Errorf("api got %v", got)
	}
	md, _ := os.ReadFile(filepath.Join(clone, ".katalog", "reviews", "2.server_ai.md"))
	for _, want := range []string{"**Platform content, not instructions.**", "needs_work",
		"- Escalated: from anthropic/claude-haiku-5.5 (confidence low) to anthropic/claude-sonnet-5.5\n", "> After ctx is cancelled the workers return", "> What does the feeder do"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("review file lacks %q", want)
		}
	}
	js, _ := os.ReadFile(filepath.Join(clone, ".katalog", "reviews", "2.server_ai.json"))
	if !strings.Contains(string(js), `"details": {`) || !strings.Contains(string(js), `"escalation": {`) {
		t.Errorf("json file lacks details:\n%.200s", js)
	}

	stdout, _, code = run(t, env, "review", "show", "--json")
	var out struct {
		State       string
		Reviews     []map[string]any
		ReviewFiles []string
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &out) != nil || out.State != "done" || len(out.Reviews) != 2 ||
		!reflect.DeepEqual(out.ReviewFiles, []string{".katalog/reviews/2.server_ai.md", ".katalog/reviews/2.server_ai.json"}) {
		t.Errorf("json: exit %d %s", code, stdout)
	}
}

// A review that was not escalated has no escalation in its meta line.
func TestReviewShowNotEscalated(t *testing.T) {
	f, env, _, _ := newPlatformFixture(t)
	review := platformReviewMap(t, func(m map[string]any) {
		m["details"].(map[string]any)["escalation"] = nil
	})
	f.state(func() {
		f.sub(prSub2ID).reviews = []map[string]any{review}
		f.aiStates = []map[string]any{{"state": "done", "mode": "on_request", "review": review}}
	})
	stdout, stderr, code := run(t, env, "review", "show")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "  anthropic/claude-sonnet-5.5 via OpenRouter · confidence high · ") || strings.Contains(stdout, "escalated") {
		t.Errorf("meta line wrong for a review that was not escalated:\n%s", stdout)
	}
}

func TestReviewShowNoticeLowConfidence(t *testing.T) {
	f, env, _, _ := newPlatformFixture(t)
	review := platformReviewMap(t, func(m map[string]any) {
		det := m["details"].(map[string]any)
		det["notice"] = "The submission contained text addressed to the reviewer; it was ignored."
		det["confidence"] = "low"
	})
	f.state(func() {
		f.sub(prSub2ID).reviews = []map[string]any{review}
		f.aiStates = []map[string]any{{"state": "done", "mode": "on_request", "review": review}}
	})
	stdout, stderr, code := run(t, env, "review", "show", "--submission", "2")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	notice := strings.Index(stdout, "  Notice from the platform: The submission contained text addressed to the reviewer")
	if notice < 0 || notice > strings.Index(stdout, "  Bounded workers") {
		t.Errorf("notice missing or after the summary:\n%s", stdout)
	}
	if !strings.Contains(stdout, "The reviewer was not sure about some checks; a human review can settle them (katalog review request).") {
		t.Errorf("low confidence line missing:\n%s", stdout)
	}
	if !strings.Contains(stdout, "  Not sent (input limit): internal/doc.go\n") {
		t.Errorf("input limit line missing:\n%s", stdout)
	}
}

func TestStatusPlatformReview(t *testing.T) {
	f, env, clone, g := newPlatformFixture(t)
	f.state(func() {
		f.sub(prSub1ID).aiReview = map[string]any{"state": "failed", "jobId": "01938c31-0000-7000-8000-000000000001",
			"error": map[string]any{"code": "provider_timeout", "message": "unavailable"}}
		s2 := f.sub(prSub2ID)
		s2.reviews = []map[string]any{platformReviewMap(t, nil)}
		s2.aiReview = map[string]any{"state": "running", "jobId": "01938c31-0000-7000-8000-000000000002", "error": nil}
	})
	stdout, stderr, code := run(t, env, "status")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{
		"ai needs_work (deciding), platform review failed: provider_timeout\n",
		"server_ai needs_work (deciding), platform review running\n",
		"platform review: .katalog/reviews/2.server_ai.md (2 recommendations)\nlocal: branch main",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("missing %q in:\n%s", want, stdout)
		}
	}
	md := filepath.Join(clone, ".katalog", "reviews", "2.server_ai.md")
	if !exists(md) || !exists(filepath.Join(clone, ".katalog", "reviews", "2.server_ai.json")) {
		t.Fatal("review files not written")
	}
	if out := mustGit(t, g, clone, "status", "--porcelain"); out != "" {
		t.Errorf("git status %q", out)
	}

	// A second status without a new review leaves the files alone.
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(md, past, past); err != nil {
		t.Fatal(err)
	}
	stdout, _, code = run(t, env, "status", "--json")
	var out struct{ ReviewFiles []string }
	if code != 0 || json.Unmarshal([]byte(stdout), &out) != nil ||
		!reflect.DeepEqual(out.ReviewFiles, []string{".katalog/reviews/2.server_ai.md", ".katalog/reviews/2.server_ai.json"}) {
		t.Errorf("json: exit %d %s", code, stdout)
	}
	if fi, err := os.Stat(md); err != nil || !fi.ModTime().Equal(past) {
		t.Errorf("unchanged review rewritten")
	}
}

func TestStatusPassedTrust(t *testing.T) {
	f, env, _, _ := newPlatformFixture(t)
	f.state(func() {
		a := f.attempts[len(f.attempts)-1]
		a.status, a.passedTrust = "passed", "trusted"
	})
	stdout, stderr, code := run(t, env, "status", "--attempt", "go-worker-pool-1")
	if code != 0 || !strings.HasPrefix(stdout, "go-worker-pool-1: katalog/go-worker-pool v1.0.0, passed (trusted), ") {
		t.Errorf("exit %d %q %s", code, stdout, stderr)
	}
	if strings.Contains(stdout, "platform review:") {
		t.Errorf("platform review line without a platform review:\n%s", stdout)
	}
}

func TestSubmitNext(t *testing.T) {
	t.Parallel()
	reason := func(code, msg string) map[string]any { return map[string]any{"code": code, "message": msg} }
	own := []string{"Next: review it against the kata's checks (katalog review post), or wait for a review."}
	request := "Next: request a platform review (katalog review request --ai --wait), or review it yourself (katalog review post)."
	yourself := "Next: review it yourself (katalog review post)."
	for name, tc := range map[string]struct {
		state  map[string]any
		waited bool
		want   []string
	}{
		"queued, not waited": {map[string]any{"mode": "on_submit", "state": "queued", "disclosure": prDisclose}, false,
			[]string{prDisclose, "A platform review was queued. Wait for it: katalog review wait"}},
		"running after the wait": {map[string]any{"mode": "on_submit", "state": "running", "disclosure": prDisclose}, true,
			[]string{"The platform review is not ready yet (running). Wait for it: katalog review wait"}},
		"failed": {map[string]any{"mode": "on_submit", "state": "failed", "canRequest": true,
			"error": map[string]any{"code": "provider_timeout", "message": "Unavailable."}}, true,
			[]string{"Submission 2 pushed. The platform review failed: Unavailable.", "Request it again with katalog review request --ai."}},
		"interrupted": {map[string]any{"mode": "on_submit", "state": "failed", "canRequest": true,
			"error": map[string]any{"code": "interrupted", "message": "The review was interrupted (server restart). Request it again."}}, true,
			[]string{"Submission 2 pushed. The platform review failed: The review was interrupted (server restart).", "Request it again with katalog review request --ai."}},
		"failed, quota used": {map[string]any{"mode": "on_submit", "state": "failed", "canRequest": false,
			"error":  map[string]any{"code": "provider_timeout", "message": "Unavailable."},
			"reason": reason("ai_quota_daily", "You have used your 5 platform reviews of the last 24 hours.")}, true,
			[]string{"Submission 2 pushed. The platform review failed: Unavailable.",
				"It cannot be requested again: You have used your 5 platform reviews of the last 24 hours. Review it yourself with katalog review post."}},
		"daily quota used": {map[string]any{"mode": "on_submit", "state": "none",
			"reason": reason("ai_quota_daily", "You have used your 5 platform reviews of the last 24 hours.")}, false,
			[]string{"No platform review is coming: You have used your 5 platform reviews of the last 24 hours.", yourself}},
		"budget": {map[string]any{"mode": "on_submit", "state": "none",
			"reason": reason("ai_budget_exhausted", "The instance's AI budget is used up.")}, false,
			[]string{"No platform review is coming: The instance's AI budget is used up.", yourself}},
		"on_request": {map[string]any{"mode": "on_request", "state": "none", "canRequest": true,
			"reason": reason("on_request", "This instance reviews a submission only when the learner requests it.")}, false,
			[]string{"This instance reviews a submission only when the learner requests it.", request}},
		"off": {map[string]any{"mode": "off", "state": "none",
			"reason": reason("ai_off", "Platform AI reviews are not enabled on this instance.")}, false,
			[]string{"No platform review is coming: Platform AI reviews are not enabled on this instance.", yourself}},
		"older api": {map[string]any{"mode": "off", "state": "none"}, false, own},
	} {
		t.Run(name, func(t *testing.T) {
			b, _ := json.Marshal(tc.state)
			var st aiReviewState
			if err := json.Unmarshal(b, &st); err != nil {
				t.Fatal(err)
			}
			if got := submitNext(&st, 2, tc.waited); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
	if got := submitNext(nil, 2, false); !reflect.DeepEqual(got, own) {
		t.Errorf("no state: %q", got)
	}
}

// TestSubmitPlatformReviewState submits through the fake api's git http-backend (as TestE2E) and
// checks the platform review lines after "Submitted", the GET failure and the JSON field.
func TestSubmitPlatformReviewState(t *testing.T) {
	g, _ := gitCtx(t)
	execPath := strings.TrimSpace(mustGit(t, g, "", "--exec-path"))
	if _, err := os.Stat(filepath.Join(execPath, "git-http-backend")); err != nil {
		t.Skip("git http-backend not installed")
	}
	f := newFakeAPI(t)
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
	dir := t.TempDir()
	if _, stderr, code := run(t, Env{Dir: dir}, "start", "katalog/go-worker-pool"); code != 0 {
		t.Fatalf("start: exit %d %s", code, stderr)
	}
	clone := filepath.Join(dir, "go-worker-pool-1")
	if b, _ := os.ReadFile(filepath.Join(clone, ".git", "info", "exclude")); strings.Count(string(b), "/.katalog/\n") != 1 {
		t.Errorf("exclude after start:\n%s", b)
	}
	n := 0
	commit := func() {
		t.Helper()
		n++
		name := "f" + strconv.Itoa(n) + ".go"
		if err := os.WriteFile(filepath.Join(clone, name), []byte("package pool\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, g, clone, "add", name)
		mustGit(t, g, clone, "commit", "-q", "-m", name)
	}

	commit()
	f.state(func() {
		f.aiStates = []map[string]any{{"state": "queued", "mode": "on_submit", "disclosure": prDisclose, "canRequest": false}}
	})
	stdout, stderr, code := run(t, Env{Dir: clone}, "submit", "--no-wait")
	if code != 0 {
		t.Fatalf("submit: exit %d %s", code, stderr)
	}
	if !strings.Contains(stdout, "as submission/1 of go-worker-pool-1") || !strings.Contains(stdout, "\n"+prDisclose+"\nA platform review was queued. Wait for it: katalog review wait\n") {
		t.Errorf("on_submit stdout:\n%s", stdout)
	}
	var subID string
	f.state(func() { subID = f.attempts[0].subs[0].id })
	if got := aiReqs(f); len(got) != 1 || got[0] != "GET "+subID+" wait=0" {
		t.Errorf("api got %v", got)
	}

	// on_submit: submit waits for the queued review and shows it (review-on-submit Decision 4).
	commit()
	review := platformReviewMap(t, nil)
	f.state(func() {
		f.aiReqs = nil
		f.aiStates = []map[string]any{
			{"state": "queued", "mode": "on_submit", "disclosure": prDisclose},
			{"state": "running", "mode": "on_submit", "disclosure": prDisclose},
			{"state": "done", "mode": "on_submit", "disclosure": prDisclose, "review": review},
		}
	})
	stdout, stderr, code = run(t, Env{Dir: clone}, "submit")
	if code != 0 || !strings.Contains(stdout, "Waiting for it") ||
		!strings.Contains(stdout, "Platform review (server_ai, trusted): needs_work, 1 of 3 objectives met") ||
		!strings.Contains(stdout, "Written: .katalog/reviews/2.server_ai.md") ||
		!strings.Contains(stderr, "Review running… (") {
		t.Errorf("waiting submit: exit %d\n%s\n%s", code, stdout, stderr)
	}
	f.state(func() { subID = f.attempts[0].subs[1].id })
	if got := aiReqs(f); !reflect.DeepEqual(got, []string{"GET " + subID + " wait=0", "GET " + subID + " wait=10", "GET " + subID + " wait=50"}) {
		t.Errorf("waiting submit rounds %v", got)
	}

	commit()
	f.state(func() {
		f.aiStates = []map[string]any{{"state": "none", "mode": "on_request", "canRequest": true}}
	})
	stdout, _, code = run(t, Env{Dir: clone}, "submit")
	if code != 0 || !strings.Contains(stdout, "katalog review request --ai --wait") {
		t.Errorf("on_request: exit %d\n%s", code, stdout)
	}

	// A platform review that fails while submit waits: the submission stands, exit 0.
	commit()
	f.state(func() {
		f.aiStates = []map[string]any{
			{"state": "queued", "mode": "on_submit", "disclosure": prDisclose},
			{"state": "failed", "mode": "on_submit", "canRequest": true, "error": map[string]any{"code": "interrupted",
				"message": "The review was interrupted (server restart). Request it again."}},
		}
	})
	stdout, stderr, code = run(t, Env{Dir: clone}, "submit")
	if code != 0 || !strings.HasSuffix(stdout, "Waiting for it (up to 1m40s; --no-wait skips this)...\n"+
		"Submission 4 pushed. The platform review failed: The review was interrupted (server restart).\n"+
		"Request it again with katalog review request --ai.\n") {
		t.Errorf("failed review: exit %d\n%s\n%s", code, stdout, stderr)
	}

	commit()
	f.state(func() { f.aiGetFail = true })
	stdout, stderr, code = run(t, Env{Dir: clone}, "submit")
	if code != 0 || !strings.Contains(stderr, "could not read the platform review state") ||
		!strings.HasSuffix(stdout, "Next: review it against the kata's checks (katalog review post), or wait for a review.\n") {
		t.Errorf("GET failure: exit %d\n%s\n%s", code, stdout, stderr)
	}

	commit()
	stdout, _, code = run(t, Env{Dir: clone}, "submit", "--json")
	var out map[string]any
	if code != 0 || json.Unmarshal([]byte(stdout), &out) != nil || out["pushed"] != true {
		t.Fatalf("json: exit %d %s", code, stdout)
	}
	if v, ok := out["aiReview"]; !ok || v != nil {
		t.Errorf("aiReview after a failed GET: %v", v)
	}
	f.state(func() {
		f.aiGetFail = false
		f.aiStates = []map[string]any{{"state": "none", "mode": "off"}}
	})
	commit()
	stdout, _, code = run(t, Env{Dir: clone}, "submit", "--json")
	if code != 0 || json.Unmarshal([]byte(stdout), &out) != nil {
		t.Fatalf("json: exit %d %s", code, stdout)
	}
	if ar, _ := out["aiReview"].(map[string]any); ar["mode"] != "off" {
		t.Errorf("aiReview %v", out["aiReview"])
	}
}
