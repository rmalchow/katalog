package repos

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const forkCommit = "7d1e04aa7d1e04aa7d1e04aa7d1e04aa7d1e04aa"

// writeGit answers PUT with 201 and every POST with postStatus and postBody, recording the POST bodies.
type writeGit struct {
	postStatus int
	postBody   string
	calls      []string // "METHOD path"
	bodies     []map[string]string
}

func (g *writeGit) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.calls = append(g.calls, r.Method+" "+r.URL.Path)
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusCreated)
		return
	}
	var b map[string]string
	data, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(data, &b)
	g.bodies = append(g.bodies, b)
	w.WriteHeader(g.postStatus)
	_, _ = io.WriteString(w, g.postBody)
}

func TestFork(t *testing.T) {
	t.Parallel()
	git := &writeGit{postStatus: http.StatusCreated, postBody: `{"created":true}`}
	s := newTestService(t, git)
	bob := createUser(t, s, "bob")
	source := &Repository{}
	source.ID = uuid.New()
	r, err := s.Fork(t.Context(), bob, "go-worker-pool-1", KindAttempt, VisibilitySignedIn, source, forkCommit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.byID(t.Context(), r.ID); err != nil {
		t.Fatalf("row: %v", err)
	}
	want := []string{"PUT " + repoPath(r.ID, ""), "POST " + repoPath(r.ID, "/fetch")}
	if strings.Join(git.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls = %q, want %q", git.calls, want)
	}
	b := git.bodies[0]
	if b["source"] != source.ID.String() || b["object"] != forkCommit || b["ref"] != "refs/heads/main" || len(b) != 3 {
		t.Fatalf("fetch body = %v", b)
	}
}

func TestForkFetchFailure(t *testing.T) {
	t.Parallel()
	git := &writeGit{}
	s := newTestService(t, git)
	bob := createUser(t, s, "bob")
	source := &Repository{}
	source.ID = uuid.New()
	fork := func(name string) error {
		_, err := s.Fork(t.Context(), bob, name, KindAttempt, VisibilitySignedIn, source, forkCommit)
		return err
	}

	git.postStatus = http.StatusServiceUnavailable
	if err := fork("a"); !errors.Is(err, ErrGitUnavailable) {
		t.Errorf("503: err = %v", err)
	}
	git.postStatus, git.postBody = http.StatusUnprocessableEntity, `{"error":{"code":"not_a_commit","message":"x"}}`
	if err := fork("b"); err == nil || errors.Is(err, ErrGitUnavailable) {
		t.Errorf("422: err = %v, want a plain error", err)
	}
	if n := countRepos(t, s); n != 0 {
		t.Errorf("rows = %d, want 0", n)
	}
}

func TestForkTransportFailure(t *testing.T) {
	t.Parallel()
	// The git binary dies after the PUT: the fetch hits a closed connection.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			hj, _ := w.(http.Hijacker)
			conn, _, _ := hj.Hijack()
			conn.Close()
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(srv.Close)
	s := newTestService(t, http.NotFoundHandler())
	s.git.baseURL = srv.URL
	bob := createUser(t, s, "bob")
	source := &Repository{}
	source.ID = uuid.New()
	if _, err := s.Fork(t.Context(), bob, "a", KindAttempt, VisibilitySignedIn, source, forkCommit); !errors.Is(err, ErrGitUnavailable) {
		t.Errorf("err = %v", err)
	}
	if n := countRepos(t, s); n != 0 {
		t.Errorf("rows = %d, want 0", n)
	}
}

func TestCreateRef(t *testing.T) {
	t.Parallel()
	git := &writeGit{}
	s := newTestService(t, git)
	id := uuid.New()
	cases := []struct {
		status  int
		body    string
		created bool
		err     error
	}{
		{http.StatusCreated, `{"created":true}`, true, nil},
		{http.StatusOK, `{"created":false}`, false, nil},
		{http.StatusConflict, `{"error":{"code":"ref_exists"}}`, false, ErrRefExists},
		{http.StatusUnprocessableEntity, `{"error":{"code":"not_a_commit"}}`, false, ErrNotCommit},
		{http.StatusUnprocessableEntity, `{"error":{"code":"not_reachable"}}`, false, ErrNotReachable},
		{http.StatusInternalServerError, `{"error":{"code":"internal"}}`, false, ErrGitUnavailable},
	}
	for _, c := range cases {
		git.postStatus, git.postBody = c.status, c.body
		created, err := s.CreateRef(t.Context(), id, "refs/tags/submission/1", forkCommit, "refs/heads/main")
		if created != c.created || !errors.Is(err, c.err) || (c.err == nil) != (err == nil) {
			t.Errorf("%d %s: created = %v, err = %v", c.status, c.body, created, err)
		}
	}
	if b := git.bodies[0]; b["ref"] != "refs/tags/submission/1" || b["object"] != forkCommit || b["reachableFrom"] != "refs/heads/main" {
		t.Errorf("body = %v", b)
	}
	if git.calls[0] != "POST "+repoPath(id, "/refs") {
		t.Errorf("call = %q", git.calls[0])
	}
	if _, err := newTestService(t, nil).CreateRef(t.Context(), id, "refs/tags/x", forkCommit, ""); !errors.Is(err, ErrGitUnavailable) {
		t.Errorf("disabled: err = %v", err)
	}
}
