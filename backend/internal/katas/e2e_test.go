package katas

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
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// TestPublishWithGit is the worked example of design.md "Testing": real git, real gitserver, real
// repos and katas on a test database. Only the token description endpoint and the user injection
// are fake. It fails, never skips, without git on PATH.
func TestPublishWithGit(t *testing.T) {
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
	s := New(gdb, rs)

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
	katasMux := http.NewServeMux()
	Mount(katasMux, s)
	apiMux.Handle("/api/v1/katas", withUser(bearer, katasMux))
	apiMux.Handle("/api/v1/katas/", withUser(bearer, katasMux))

	call := func(method, path, token string, body any, want int) []byte {
		t.Helper()
		var rd bytes.Buffer
		if body != nil {
			json.NewEncoder(&rd).Encode(body)
		}
		req, _ := http.NewRequest(method, apiSrv.URL+path, &rd)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out bytes.Buffer
		out.ReadFrom(res.Body)
		if res.StatusCode != want {
			t.Fatalf("%s %s: status %d, want %d\n%s", method, path, res.StatusCode, want, out.String())
		}
		return out.Bytes()
	}

	host := strings.TrimPrefix(gitSrv.URL, "http://")
	remote := func(token string) string { return "http://x:" + token + "@" + host + "/git/alice/go-worker-pool.git" }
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
	fails := func(want []string, args ...string) {
		t.Helper()
		out, err := git(args...)
		if err == nil {
			t.Fatalf("git %v: want failure, got success\n%s", args, out)
		}
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Fatalf("git %v: output lacks %q\n%s", args, w, out)
			}
		}
	}
	commitAll := func(msg string) {
		t.Helper()
		ok("-C", "a", "add", "-A")
		ok("-C", "a", "commit", "-q", "-m", msg)
	}
	tags := func() string { return ok("ls-remote", "--tags", remote("alice-token")) }
	a := filepath.Join(work, "a")

	// Alice creates the kata: a private draft Bob cannot even see.
	call("POST", "/api/v1/katas", "alice-token", map[string]string{"name": "go-worker-pool"}, http.StatusCreated)
	fails([]string{"not found"}, "ls-remote", remote("bob-token"))

	// main with a broken manifest is fine; v1.0.0 on it is rejected, one line per manifest error.
	ok("clone", "-q", remote("alice-token"), "a")
	if err := os.CopyFS(a, os.DirFS(exampleDir)); err != nil {
		t.Fatal(err)
	}
	replaceIn(t, filepath.Join(a, "katalog.yaml"), "license: MIT", "license: mit")
	if err := os.Remove(filepath.Join(a, "TEACHER.md")); err != nil {
		t.Fatal(err)
	}
	commitAll("broken manifest")
	ok("-C", "a", "push", "-q", "origin", "HEAD:refs/heads/main")
	ok("-C", "a", "tag", "v1.0.0")
	out, err := git("-C", "a", "push", "origin", "v1.0.0")
	if err == nil || strings.Count(out, "remote: katalog: refs/tags/v1.0.0: katalog.yaml:") != 2 {
		t.Fatalf("bad v1.0.0: want two manifest rejections, got err=%v\n%s", err, out)
	}
	if got := tags(); strings.Contains(got, "v1.0.0") {
		t.Fatalf("rejected v1.0.0 reached the repo:\n%s", got)
	}

	// Fixed, v1.0.0 is accepted and the kata is published.
	replaceIn(t, filepath.Join(a, "katalog.yaml"), "license: mit", "license: MIT")
	teacher, err := os.ReadFile(filepath.Join(exampleDir, "TEACHER.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a, "TEACHER.md"), teacher, 0o644); err != nil {
		t.Fatal(err)
	}
	commitAll("fix manifest")
	ok("-C", "a", "push", "-q", "origin", "HEAD:refs/heads/main")
	ok("-C", "a", "tag", "-f", "v1.0.0")
	ok("-C", "a", "push", "-q", "origin", "v1.0.0")

	latest := func() string {
		t.Helper()
		var list struct {
			Katas []Summary `json:"katas"`
		}
		if err := json.Unmarshal(call("GET", "/api/v1/katas", "", nil, http.StatusOK), &list); err != nil {
			t.Fatal(err)
		}
		if len(list.Katas) != 1 || list.Katas[0].Owner != "alice" || list.Katas[0].Name != "go-worker-pool" ||
			list.Katas[0].Draft || list.Katas[0].LatestVersion == nil {
			t.Fatalf("anonymous list: %+v", list.Katas)
		}
		return list.Katas[0].LatestVersion.Version
	}
	if v := latest(); v != "v1.0.0" {
		t.Fatalf("latest version %s, want v1.0.0", v)
	}

	// Published means readable by every signed-in user.
	ok("clone", "-q", remote("bob-token"), "b")
	if _, err := os.Stat(filepath.Join(work, "b", "katalog.yaml")); err != nil {
		t.Fatalf("Bob's clone: %v", err)
	}

	// A published version never moves, and only plain vMAJOR.MINOR.PATCH tags are versions.
	if err := os.WriteFile(filepath.Join(a, "CHANGES.md"), []byte("v1.0.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	commitAll("changes")
	ok("-C", "a", "tag", "-f", "v1.0.0")
	fails([]string{"remote: katalog: refs/tags/v1.0.0: protected ref"}, "-C", "a", "push", "--force", "origin", "v1.0.0")
	ok("-C", "a", "tag", "v1.0.0-rc1")
	fails([]string{"remote: katalog: refs/tags/v1.0.0-rc1:"}, "-C", "a", "push", "origin", "v1.0.0-rc1")

	ok("-C", "a", "tag", "v1.0.1")
	ok("-C", "a", "push", "-q", "origin", "HEAD:refs/heads/main", "v1.0.1")
	if v := latest(); v != "v1.0.1" {
		t.Fatalf("latest version %s, want v1.0.1", v)
	}

	// Files through the real git binary: work in progress on main, a link, a binary, a directory.
	if err := os.Symlink("pool.go", filepath.Join(a, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(a, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a, "docs", "x.bin"), []byte{1, 0, 2}, 0o644); err != nil {
		t.Fatal(err)
	}
	commitAll("wip")
	ok("-C", "a", "push", "-q", "origin", "HEAD:refs/heads/main")
	head := ok("-C", "a", "rev-parse", "HEAD")
	get := func(path string, want int) map[string]any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal(call("GET", path, "bob-token", nil, want), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	kp := "/api/v1/katas/alice/go-worker-pool/"
	if m := get(kp+"tree?ref=main", http.StatusOK); m["commit"] != head || !strings.Contains(paths(m), "docs/x.bin:3:file") ||
		!strings.Contains(paths(m), "link:7:symlink") {
		t.Fatalf("main tree: %v", m)
	}
	if m := get(kp+"tree?ref=v1.0.0", http.StatusOK); strings.Contains(paths(m), "CHANGES.md") || !strings.Contains(paths(m), "pool.go") {
		t.Fatalf("v1.0.0 tree: %v", m)
	}
	if m := get(kp+"files/link?ref=main", http.StatusOK); m["kind"] != "symlink" || m["content"] != "pool.go" {
		t.Fatalf("link: %v", m)
	}
	if m := get(kp+"files/docs/x.bin?ref=main", http.StatusOK); m["binary"] != true || m["content"] != nil {
		t.Fatalf("binary: %v", m)
	}
	get(kp+"files/docs?ref=main", http.StatusNotFound)
	if m := get(kp+"files/pool.go", http.StatusOK); m["ref"] != "v1.0.1" || !strings.Contains(m["content"].(string), "package workerpool") {
		t.Fatalf("pool.go: %v", m)
	}
	call("POST", "/api/v1/katas", "alice-token", map[string]string{"name": "empty"}, http.StatusCreated)
	if got := string(call("GET", "/api/v1/katas/alice/empty/tree", "alice-token", nil, http.StatusOK)); got != `{"ref":"main","commit":null,"entries":[]}`+"\n" {
		t.Fatalf("empty draft: %s", got)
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
