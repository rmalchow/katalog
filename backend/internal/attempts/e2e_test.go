package attempts

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/gitserver"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// TestE2EAttemptWithGit is design.md Decision 13's end-to-end scenario (the worked example): real
// git, real gitserver, real repos, katas and attempts on a test database. Only the token
// description endpoint and the user injection are fake. It fails, never skips, without git on PATH.
func TestE2EAttemptWithGit(t *testing.T) {
	t.Parallel()
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("git is required on PATH: %v", err)
	}
	const secret = "0123456789abcdef0123456789abcdef"
	gdb := dbtest.New(t)
	alice := createUser(t, gdb, "alice", identity.RoleUser)
	bob := createUser(t, gdb, "bob", identity.RoleUser)
	tokens := map[string]*identity.User{"alice-token": alice, "bob-token": bob}

	// The api server starts empty: gitserver needs its URL, and repos needs gitserver's.
	apiMux := http.NewServeMux()
	apiSrv := httptest.NewServer(apiMux)
	t.Cleanup(apiSrv.Close)
	gs, err := gitserver.New(gitserver.Options{RepoRoot: t.TempDir(), APIURL: apiSrv.URL, Secret: secret,
		MaxPushBytes: 2 << 20, HookCommand: []string{os.Args[0], "hook"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { gs.Close() })
	gitSrv := httptest.NewServer(gs.Mux())
	t.Cleanup(gitSrv.Close)

	rs := repos.New(gdb, repos.Config{PublicURL: "https://www.katalog.test", GitInternalURL: gitSrv.URL, InternalSecret: secret})
	ks := katas.New(gdb, rs)
	as := New(gdb, rs)

	bearer := func(r *http.Request) *identity.User {
		return tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	}
	apiMux.HandleFunc("GET /api/v1/auth/token", func(w http.ResponseWriter, r *http.Request) {
		u := bearer(r)
		if u == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"kind": "pat",
			"user": map[string]any{"id": u.ID, "handle": u.Handle}, "scopes": []string{"katalog", "git:write"}})
	})
	repos.MountInternal(apiMux, rs)
	inner := http.NewServeMux()
	katas.Mount(inner, ks)
	Mount(inner, as)
	for _, p := range []string{"/api/v1/katas", "/api/v1/katas/", "/api/v1/attempts", "/api/v1/attempts/", "/api/v1/submissions/"} {
		apiMux.Handle(p, withUser(bearer, inner))
	}

	call := func(method, path, token string, body any, want int, out any) {
		t.Helper()
		var rd bytes.Buffer
		if body != nil {
			json.NewEncoder(&rd).Encode(body)
		}
		req, _ := http.NewRequest(method, apiSrv.URL+path, &rd)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var buf bytes.Buffer
		buf.ReadFrom(res.Body)
		if res.StatusCode != want {
			t.Fatalf("%s %s: status %d, want %d\n%s", method, path, res.StatusCode, want, buf.String())
		}
		if out != nil {
			if err := json.Unmarshal(buf.Bytes(), out); err != nil {
				t.Fatalf("%s %s: %v\n%s", method, path, err, buf.String())
			}
		}
	}

	host := strings.TrimPrefix(gitSrv.URL, "http://")
	remote := func(token, path string) string { return "http://x:" + token + "@" + host + "/git/" + path + ".git" }
	work, home := t.TempDir(), t.TempDir()
	hermetic := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS="}
	git := func(args ...string) (string, error) {
		cmd := exec.Command(gitBin, append([]string{"-c", "credential.helper=", "-c", "user.name=Test",
			"-c", "user.email=test@example.org", "-c", "init.defaultBranch=main", "-c", "protocol.version=2"}, args...)...)
		cmd.Dir, cmd.Env = work, hermetic
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	ok := func(args ...string) string {
		t.Helper()
		out, err := git(args...)
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(out)
	}
	fails := func(want string, args ...string) {
		t.Helper()
		out, err := git(args...)
		if err == nil {
			t.Fatalf("git %v: want failure, got success\n%s", args, out)
		}
		if !strings.Contains(out, want) {
			t.Fatalf("git %v: output lacks %q\n%s", args, want, out)
		}
	}
	commit := func(dir, file, content, msg string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(work, dir, file), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		ok("-C", dir, "add", "-A")
		ok("-C", dir, "commit", "-q", "-m", msg)
		return ok("-C", dir, "rev-parse", "HEAD")
	}
	var detail Detail
	expect := func(id string, status Status, met int) {
		t.Helper()
		call("GET", "/api/v1/attempts/"+id, "bob-token", nil, http.StatusOK, &detail)
		if detail.Status != status || detail.Progress != (Progress{Met: met, Total: 3}) {
			t.Fatalf("attempt: status %s progress %+v, want %s %d of 3", detail.Status, detail.Progress, status, met)
		}
	}
	review := func(subID, verdict string, cancelMet bool) {
		t.Helper()
		call("POST", "/api/v1/submissions/"+subID+"/reviews", "bob-token", map[string]any{
			"reviewerKind": "ai", "verdict": verdict, "summary": "AI review",
			"objectives": []map[string]any{{"id": "bounded-concurrency", "met": true},
				{"id": "all-results", "met": true}, {"id": "clean-cancellation", "met": cancelMet}},
		}, http.StatusCreated, nil)
	}
	submit := func(id, sha string, want int, out any) {
		t.Helper()
		call("POST", "/api/v1/attempts/"+id+"/submissions", "bob-token", map[string]string{"commit": sha}, want, out)
	}

	// Alice creates and publishes go-worker-pool v1.0.0 from the example kata.
	call("POST", "/api/v1/katas", "alice-token", map[string]string{"name": "go-worker-pool"}, http.StatusCreated, nil)
	ok("clone", "-q", remote("alice-token", "alice/go-worker-pool"), "a")
	if err := os.CopyFS(filepath.Join(work, "a"), os.DirFS("../../../examples/katas/go-worker-pool")); err != nil {
		t.Fatal(err)
	}
	ok("-C", "a", "add", "-A")
	ok("-C", "a", "commit", "-q", "-m", "kata")
	v100 := ok("-C", "a", "rev-parse", "HEAD")
	ok("-C", "a", "tag", "v1.0.0")
	ok("-C", "a", "push", "-q", "origin", "HEAD:refs/heads/main", "v1.0.0")

	// Bob starts an attempt: a fresh repository whose main is the version commit.
	var started Detail
	call("POST", "/api/v1/attempts", "bob-token", map[string]string{"kata": "alice/go-worker-pool"}, http.StatusCreated, &started)
	if started.Name != "go-worker-pool-1" || started.Version != "v1.0.0" || started.Branch != "main" ||
		started.CloneURL != "https://www.katalog.test/git/bob/go-worker-pool-1.git" {
		t.Fatalf("started attempt: %+v", started.Item)
	}
	id := started.ID.String()
	expect(id, StatusInProgress, 0)
	ok("clone", "-q", remote("bob-token", "bob/go-worker-pool-1"), "b")
	if head := ok("-C", "b", "rev-parse", "HEAD"); head != v100 {
		t.Fatalf("attempt main is %s, want the v1.0.0 commit %s", head, v100)
	}

	// Saving work is a plain push; a submission tag cannot be pushed.
	commit("b", "pool.go", "package pool // WIP\n", "WIP: workers")
	ok("-C", "b", "push", "-q", "origin", "main")
	ok("-C", "b", "tag", "submission/1")
	fails("remote: katalog: refs/tags/submission/1: submission tags are set by the server; submit with katalog submit",
		"-C", "b", "push", "origin", "submission/1")
	ok("-C", "b", "tag", "-d", "submission/1")

	// Submitting needs the commit on the server: unpushed is unknown_commit, pushed is submission/1.
	first := commit("b", "pool.go", "package pool // workers\n", "workers")
	var errBody struct {
		Error struct{ Code string } `json:"error"`
	}
	submit(id, first, http.StatusUnprocessableEntity, &errBody)
	if errBody.Error.Code != "unknown_commit" {
		t.Fatalf("unpushed submit: code %q, want unknown_commit", errBody.Error.Code)
	}
	ok("-C", "b", "push", "-q", "origin", "main")
	var sub1 SubmissionView
	submit(id, first, http.StatusCreated, &sub1)
	if sub1.Number != 1 || sub1.Tag != "submission/1" || sub1.Commit != first {
		t.Fatalf("submission 1: %+v", sub1)
	}
	lsRemote := func(ref string) string {
		return ok("ls-remote", remote("bob-token", "bob/go-worker-pool-1"), ref)
	}
	if got := lsRemote("refs/tags/submission/1"); got != first+"\trefs/tags/submission/1" {
		t.Fatalf("ls-remote submission/1: %q", got)
	}
	expect(id, StatusSubmitted, 0)

	review(sub1.ID.String(), "needs_work", false)
	expect(id, StatusNeedsCorrections, 2)

	// Fix, push, submit again: submission/2; progress still comes from submission 1.
	second := commit("b", "pool.go", "package pool // fixed\n", "fix cancellation")
	ok("-C", "b", "push", "-q", "origin", "main")
	var sub2 SubmissionView
	submit(id, second, http.StatusCreated, &sub2)
	if sub2.Number != 2 || sub2.Tag != "submission/2" {
		t.Fatalf("submission 2: %+v", sub2)
	}
	if got := lsRemote("refs/tags/submission/2"); got != second+"\trefs/tags/submission/2" {
		t.Fatalf("ls-remote submission/2: %q", got)
	}
	expect(id, StatusSubmitted, 2)

	// A server-set submission tag never moves.
	ok("-C", "b", "tag", "-f", "submission/1")
	fails("remote: katalog: refs/tags/submission/1: protected ref", "-C", "b", "push", "--force", "origin", "submission/1")
	if got := lsRemote("refs/tags/submission/1"); got != first+"\trefs/tags/submission/1" {
		t.Fatalf("submission/1 moved: %q", got)
	}

	// Bob asks alice for a human review; his own AI review leaves the request open.
	call("POST", "/api/v1/submissions/"+sub2.ID.String()+"/review-requests", "bob-token",
		map[string]string{"message": "Is the feeder leak real?"}, http.StatusCreated, nil)
	review(sub2.ID.String(), "passed", true)
	expect(id, StatusPassed, 3)
	if detail.PassedAt == nil {
		t.Fatal("passed attempt without passedAt")
	}

	// A second attempt at the same kata gets the next number.
	var again Detail
	call("POST", "/api/v1/attempts", "bob-token", map[string]string{"kata": "alice/go-worker-pool"}, http.StatusCreated, &again)
	if again.Name != "go-worker-pool-2" {
		t.Fatalf("second attempt named %q, want go-worker-pool-2", again.Name)
	}

	// The author sees the counts.
	var kataAttempts struct {
		Started, Passed int
		Attempts        []Item
	}
	call("GET", "/api/v1/katas/alice/go-worker-pool/attempts", "alice-token", nil, http.StatusOK, &kataAttempts)
	if kataAttempts.Started != 2 || kataAttempts.Passed != 1 || len(kataAttempts.Attempts) != 2 {
		t.Fatalf("kata attempts: %+v", kataAttempts)
	}
	// The kata detail carries the same counts, to anonymous visitors too.
	var kd katas.Detail
	call("GET", "/api/v1/katas/alice/go-worker-pool", "", nil, http.StatusOK, &kd)
	if kd.Stats != (katas.Stats{AttemptsStarted: kataAttempts.Started, AttemptsPassed: kataAttempts.Passed, OpenReviewRequests: 1}) {
		t.Fatalf("kata stats %+v, attempts list %d/%d", kd.Stats, kataAttempts.Started, kataAttempts.Passed)
	}

	// Alice publishes v1.1.0; Bob merges it from upstream into his first attempt (Decision 11).
	commit("a", "CHANGES.md", "v1.1.0: more hints\n", "v1.1.0")
	ok("-C", "a", "tag", "v1.1.0")
	ok("-C", "a", "push", "-q", "origin", "HEAD:refs/heads/main", "v1.1.0")
	ok("-C", "b", "remote", "add", "upstream", remote("bob-token", "alice/go-worker-pool"))
	ok("-C", "b", "fetch", "-q", "upstream", "tag", "v1.1.0")
	ok("-C", "b", "merge", "-q", "--no-edit", "v1.1.0")
	ok("-C", "b", "push", "-q", "origin", "main", "v1.1.0")
	if got := lsRemote("refs/heads/main"); got != ok("-C", "b", "rev-parse", "HEAD")+"\trefs/heads/main" {
		t.Fatalf("merge not pushed: %q", got)
	}
	expect(id, StatusPassed, 3)
	if detail.Version != "v1.0.0" {
		t.Fatalf("attempt version after merge %s, want v1.0.0", detail.Version)
	}
}

// withUser stands in for the api's authentication: the bearer token's user, if any, signs the request in.
func withUser(user func(*http.Request) *identity.User, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := user(r); u != nil {
			r = r.WithContext(identity.WithUser(r.Context(), u))
		}
		next.ServeHTTP(w, r)
	})
}
