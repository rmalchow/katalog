package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBuildReviewFlags(t *testing.T) {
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
