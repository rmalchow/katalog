package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeRequestAPI serves attempts (with or without a submission) and the review-request endpoints.
func fakeRequestAPI(t *testing.T, submitted bool, answer int, code string, got *[]string) *httptest.Server {
	subs := []any{}
	if submitted {
		subs = []any{
			map[string]any{"id": "0193d4aa-0000-7000-8000-000000000001", "number": 1, "tag": "submission/1", "commit": "a1", "submittedAt": time.Now()},
			map[string]any{"id": "0193d4aa-0000-7000-8000-000000000002", "number": 2, "tag": "submission/2", "commit": "b2", "submittedAt": time.Now()}}
	}
	item := map[string]any{"id": "0193d1aa-0000-7000-8000-000000000001", "learner": "bob", "name": "go-worker-pool-1", "branch": "main",
		"kata": map[string]any{"owner": "katalog", "name": "go-worker-pool"}, "version": "v1.0.0", "status": "submitted"}
	detail := map[string]any{"objectives": []any{}, "submissions": subs}
	for k, v := range item {
		detail[k] = v
	}
	// the real item shape (attempts.RequestItem)
	reqItem := map[string]any{"id": "0193d5aa-0000-7000-8000-000000000001", "state": "open", "message": "is the leak real?\nsecond line",
		"createdAt": time.Now().Add(-3 * time.Hour), "closedAt": nil, "learner": "bob",
		"attempt":    map[string]any{"id": "0193d1aa-0000-7000-8000-000000000001", "name": "go-worker-pool-1"},
		"submission": map[string]any{"id": "0193d4aa-0000-7000-8000-000000000002", "number": 2},
		"kata":       map[string]any{"owner": "alice", "name": "go-worker-pool", "title": "Worker pool"}}
	reqs := map[string]any{"items": []any{reqItem}, "next": nil}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/attempts", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"attempts": []any{item}})
	})
	mux.HandleFunc("GET /api/v1/attempts/{id}", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, detail) })
	mux.HandleFunc("POST /api/v1/submissions/{id}/review-requests", func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		*got = append(*got, r.PathValue("id")+" "+b["message"].(string))
		if answer != 201 {
			fakeErr(w, answer, code, "refused")
			return
		}
		writeJSON(w, 201, reqItem)
	})
	mux.HandleFunc("GET /api/v1/review-requests", func(w http.ResponseWriter, r *http.Request) {
		*got = append(*got, "GET "+r.URL.RawQuery)
		writeJSON(w, 200, reqs)
	})
	mux.HandleFunc("GET /api/v1/katas/{owner}/{name}/review-requests", func(w http.ResponseWriter, r *http.Request) {
		*got = append(*got, "GET "+r.URL.Path+"?"+r.URL.RawQuery)
		writeJSON(w, 200, reqs)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestReviewRequest(t *testing.T) {
	t.Parallel()
	var got []string
	srv := fakeRequestAPI(t, true, 201, "", &got)
	stdout, stderr, code := run(t, loggedIn(t, srv.URL), "review", "request", "go-worker-pool-1", "--message", "second opinion please")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if want := "Requested a human review of submission/2 of go-worker-pool-1. The kata's authors were notified.\n"; stdout != want {
		t.Errorf("stdout %q", stdout)
	}
	if len(got) != 1 || got[0] != "0193d4aa-0000-7000-8000-000000000002 second opinion please" {
		t.Errorf("api got %v", got)
	}
	stdout, _, code = run(t, loggedIn(t, srv.URL), "review", "request", "go-worker-pool-1", "--json")
	if code != 0 || !strings.Contains(stdout, `"state":"open"`) && !strings.Contains(stdout, `"state": "open"`) {
		t.Errorf("json exit %d: %s", code, stdout)
	}
}

func TestReviewRequestRefused(t *testing.T) {
	t.Parallel()
	var got []string
	srv := fakeRequestAPI(t, false, 201, "", &got)
	_, stderr, code := run(t, loggedIn(t, srv.URL), "review", "request", "go-worker-pool-1")
	if code != 1 || !strings.Contains(stderr, "submit first") || len(got) != 0 {
		t.Errorf("nothing submitted: exit %d %q %v", code, stderr, got)
	}
	srv = fakeRequestAPI(t, true, 409, "already_reviewed", &got)
	_, stderr, code = run(t, loggedIn(t, srv.URL), "review", "request", "go-worker-pool-1")
	if code != 1 || !strings.Contains(stderr, "refused") {
		t.Errorf("409: exit %d %q", code, stderr)
	}
}

func TestReviewRequestsList(t *testing.T) {
	t.Parallel()
	var got []string
	srv := fakeRequestAPI(t, true, 201, "", &got)
	stdout, stderr, code := run(t, loggedIn(t, srv.URL), "review", "requests")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if want := "alice/go-worker-pool  @bob  go-worker-pool-1  submission/2  3h  is the leak real?\n"; stdout != want {
		t.Errorf("stdout %q, want %q", stdout, want)
	}
	if _, _, code = run(t, loggedIn(t, srv.URL), "review", "requests", "--kata", "alice/go-worker-pool", "--json"); code != 0 {
		t.Fatalf("kata exit %d", code)
	}
	if len(got) != 2 || got[0] != "GET for=me" || got[1] != "GET /api/v1/katas/alice/go-worker-pool/review-requests?state=open" {
		t.Errorf("api got %v", got)
	}
	if _, _, code = run(t, loggedIn(t, srv.URL), "review", "requests", "--kata", "Bad"); code != 2 {
		t.Errorf("bad kata exit %d", code)
	}
}
