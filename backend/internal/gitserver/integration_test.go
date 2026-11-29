package gitserver

import (
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestSmartHTTPWithGit drives the real git client against the real handler and a fake api.
// It fails, never skips, without git on PATH, so CI cannot silently stop testing git hosting.
func TestSmartHTTPWithGit(t *testing.T) {
	t.Parallel()
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("git is required on PATH: %v", err)
	}
	alice := fakeUser{uuid.Must(uuid.NewV7()), "alice"}
	bob := fakeUser{uuid.Must(uuid.NewV7()), "bob"}
	f := &gitAPI{
		tokens: map[string]struct {
			user   fakeUser
			scopes []string
		}{
			"alice-write": {alice, []string{"git:write"}},
			"bob-read":    {bob, []string{"git:read"}},
			"bob-write":   {bob, []string{"git:write"}},
			"alice-mcp":   {alice, []string{"katalog"}},
		},
		repos: map[string]fakeRepo{
			"alice/go-worker-pool": {uuid.Must(uuid.NewV7()), alice, false},
			"alice/diary":          {uuid.Must(uuid.NewV7()), alice, true},
		},
		redirects: map[string]string{"alice/worker-pool": "go-worker-pool", "alice/old-diary": "diary"},
	}
	api := newGitAPI(t, f)
	s, err := New(Options{RepoRoot: t.TempDir(), APIURL: api.URL, Secret: testSecret,
		MaxPushBytes: 2 << 20, HookCommand: []string{os.Args[0], "hook"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for _, r := range f.repos {
		if w := put(s, r.id.String(), testSecret); w.Code != 201 {
			t.Fatalf("create repo: %d %s", w.Code, w.Body)
		}
	}
	ts := httptest.NewServer(s.Mux())
	t.Cleanup(ts.Close)
	host := strings.TrimPrefix(ts.URL, "http://")
	url := func(token, path string) string {
		if token == "" {
			return "http://" + host + "/git/" + path
		}
		return "http://x:" + token + "@" + host + "/git/" + path
	}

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
		if err == nil || !strings.Contains(out, want) {
			t.Fatalf("git %v: want failure with %q, got err=%v\n%s", args, want, err, out)
		}
	}
	commit := func(dir, file string, data []byte) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(work, dir, file), data, 0o644); err != nil {
			t.Fatal(err)
		}
		ok("-C", dir, "add", file)
		ok("-C", dir, "commit", "-q", "-m", file)
		return ok("-C", dir, "rev-parse", "HEAD")
	}
	random := func(n int) []byte { b := make([]byte, n); rand.Read(b); return b }
	remoteMain := func() string {
		t.Helper()
		out := ok("ls-remote", url("alice-write", "alice/go-worker-pool.git"), "refs/heads/main")
		return strings.Fields(out + " -")[0]
	}

	// Alice: clone the empty repo, commit, push.
	ok("clone", "-q", url("alice-write", "alice/go-worker-pool.git"), "a")
	first := commit("a", "README.md", []byte("# go-worker-pool\n"))
	ok("-C", "a", "push", "-q", "origin", "HEAD:refs/heads/main")

	// Bob reads through the .git-less URL and sees the commit, but cannot push.
	ok("clone", "-q", url("bob-read", "alice/go-worker-pool"), "b")
	if got := ok("-C", "b", "rev-parse", "HEAD"); got != first {
		t.Fatalf("second clone at %s, want %s", got, first)
	}
	commit("b", "bob.txt", []byte("bob\n"))
	fails("403", "-C", "b", "push", "origin", "HEAD:refs/heads/main")
	fails("403", "-C", "b", "push", url("bob-write", "alice/go-worker-pool.git"), "HEAD:refs/heads/main")

	// Authentication, scope, and not found.
	fails("terminal prompts disabled", "ls-remote", url("", "alice/go-worker-pool.git"))
	fails("Authentication failed", "ls-remote", url("nope", "alice/go-worker-pool.git"))
	fails("403", "ls-remote", url("alice-mcp", "alice/go-worker-pool.git"))
	fails("not found", "ls-remote", url("bob-read", "alice/diary.git"))
	fails("not found", "ls-remote", url("bob-read", "alice/no-such-repo.git"))
	ok("ls-remote", url("alice-write", "alice/diary.git"))

	// A tag may be created but not moved.
	ok("-C", "a", "tag", "v1.0")
	ok("-C", "a", "push", "-q", "origin", "v1.0")
	commit("a", "CHANGES.md", []byte("v1.1\n"))
	ok("-C", "a", "tag", "-f", "v1.0")
	fails("remote: katalog: refs/tags/v1.0: protected ref", "-C", "a", "push", "--force", "origin", "v1.0")

	// 1.5 MiB of incompressible data (above git's 1 MiB postBuffer: a chunked upload) fits in 2 MiB.
	big := commit("a", "big.bin", random(3<<19))
	ok("-C", "a", "push", "-q", "origin", "HEAD:refs/heads/main")
	if got := remoteMain(); got != big {
		t.Fatalf("remote main %s, want %s", got, big)
	}
	// 3 MiB exceeds receive.maxInputSize: the push fails and main stays where it was.
	commit("a", "huge.bin", random(3<<20))
	fails("pack exceeds maximum allowed size", "-C", "a", "push", "origin", "HEAD:refs/heads/main")
	if got := remoteMain(); got != big {
		t.Fatalf("remote main moved to %s after a rejected push", got)
	}

	// The hooks reported every push that reached them, with the right ids and updates.
	repoID := f.repos["alice/go-worker-pool"].id.String()
	pre, post := f.bodies()
	if len(pre) != 4 || len(post) != 3 {
		t.Fatalf("hook calls: %d pre, %d post\npre %+v\npost %+v", len(pre), len(post), pre, post)
	}
	firstPush := pushBody{repoID, alice.id.String(), []update{{"refs/heads/main", zero, first}}, ""}
	for _, b := range []pushBody{pre[0], post[0]} {
		if b.RepositoryID != firstPush.RepositoryID || b.UserID != firstPush.UserID ||
			len(b.Updates) != 1 || b.Updates[0] != firstPush.Updates[0] {
			t.Fatalf("first push body %+v, want %+v", b, firstPush)
		}
	}
	if u := pre[2].Updates; len(u) != 1 || u[0].Ref != "refs/tags/v1.0" || u[0].Old == zero {
		t.Fatalf("tag move body %+v", pre[2])
	}
	if u := post[2].Updates; len(u) != 1 || u[0] != (update{"refs/heads/main", first, big}) {
		t.Fatalf("big push body %+v", post[2])
	}

	// An old name redirects: git follows the 302 of info/refs, warns, and talks to the new URL.
	redirected := func(newPath string, args ...string) {
		t.Helper()
		out := ok(args...)
		if want := "warning: redirecting to http://" + host + "/git/" + newPath + "/"; !strings.Contains(out, want) {
			t.Fatalf("git %v: no %q in\n%s", args, want, out)
		}
	}
	redirected("alice/go-worker-pool.git", "clone", url("bob-read", "alice/worker-pool.git"), "c")
	if got := ok("-C", "c", "rev-parse", "HEAD"); got != big {
		t.Fatalf("clone through old URL at %s, want %s", got, big)
	}
	redirected("alice/go-worker-pool", "-C", "c", "fetch", url("bob-read", "alice/worker-pool"))
	redirected("alice/go-worker-pool.git", "-C", "a", "push", url("alice-write", "alice/worker-pool.git"), big+":refs/heads/renamed")
	if got := strings.Fields(ok("ls-remote", url("bob-read", "alice/go-worker-pool.git"), "refs/heads/renamed") + " -")[0]; got != big {
		t.Fatalf("push through old URL: renamed at %s, want %s", got, big)
	}
	// Unreadable target: as missing. The owner is redirected.
	fails("not found", "ls-remote", url("bob-read", "alice/old-diary.git"))
	redirected("alice/diary.git", "ls-remote", url("alice-write", "alice/old-diary.git"))

	// The normal CLI flow: no credentials in the URL, a credential helper answers git's 401. git (2.56)
	// applies a redirect only to a first attempt, so after the authenticated retry of info/refs it POSTs
	// to the old name, which is served as for the current name.
	helper := func(token string, args ...string) []string {
		return append([]string{"-c", "credential.helper=!f() { echo username=x; echo password=" + token + "; }; f"}, args...)
	}
	ok(helper("bob-read", "clone", "-q", url("", "alice/worker-pool.git"), "d")...)
	if got := ok("-C", "d", "rev-parse", "HEAD"); got != big {
		t.Fatalf("helper clone through old URL at %s, want %s", got, big)
	}
	ok(helper("bob-read", "-C", "d", "fetch", "-q", url("", "alice/worker-pool"))...)
	ok(helper("alice-write", "-C", "a", "push", "-q", url("", "alice/worker-pool.git"), big+":refs/heads/via-helper")...)
	if got := strings.Fields(ok("ls-remote", url("bob-read", "alice/go-worker-pool.git"), "refs/heads/via-helper") + " -")[0]; got != big {
		t.Fatalf("helper push through old URL: via-helper at %s, want %s", got, big)
	}
	fails("403", helper("bob-write", "-C", "d", "push", url("", "alice/worker-pool.git"), big+":refs/heads/bob")...)

	// The 302 keeps the query. A POST to an old name gets the current name's authentication and
	// authorization: anonymous 401, unreadable target 404, no write 403.
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, c := range []struct {
		method, path, token string
		status              int
		location            string
	}{
		{"GET", "alice/worker-pool.git/info/refs?service=git-receive-pack", "bob-write", 302, "/git/alice/go-worker-pool.git/info/refs?service=git-receive-pack"},
		{"GET", "alice/worker-pool/info/refs?service=git-upload-pack", "bob-write", 302, "/git/alice/go-worker-pool/info/refs?service=git-upload-pack"},
		{"POST", "alice/worker-pool.git/git-upload-pack", "", 401, ""},
		{"POST", "alice/old-diary.git/git-upload-pack", "bob-read", 404, ""},
		{"POST", "alice/worker-pool.git/git-receive-pack", "bob-read", 403, ""},
		{"POST", "alice/worker-pool.git/git-receive-pack", "bob-write", 403, ""},
	} {
		req, _ := http.NewRequest(c.method, ts.URL+"/git/"+c.path, nil)
		if c.token != "" {
			req.SetBasicAuth("x", c.token)
		}
		resp, err := noFollow.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != c.status || resp.Header.Get("Location") != c.location {
			t.Fatalf("%s %s as %q: %d %q, want %d %q", c.method, c.path, c.token, resp.StatusCode, resp.Header.Get("Location"), c.status, c.location)
		}
	}
}
