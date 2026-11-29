package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// layoutFixture: bob logged in, katalog/go-worker-pool published, the workspaces go-practice and
// rust-practice set up under ~/Katalog of a temp home.
type layoutFixture struct {
	t    *testing.T
	f    *fakeAPI
	home string
	l    layout
	env  func(dir string) Env
}

func newLayoutFixture(t *testing.T) *layoutFixture {
	f, cfg, _ := setupFixture(t)
	storeLoginAs(t, cfg, f.URL, "bob")
	f.addKata()
	x := &layoutFixture{t: t, f: f, home: t.TempDir()}
	x.l = newLayout(filepath.Join(x.home, "Katalog"), f.URL)
	x.env = func(dir string) Env { return Env{Dir: dir, Stdin: noStdin{t}, Getenv: homeEnv(x.home)} }
	for _, ws := range []string{"go-practice", "rust-practice"} {
		f.addWorkspace(ws, "Claude Code")
		x.k(x.home, "setup", "bob/"+ws)
	}
	return x
}

func (x *layoutFixture) ws(name string) string { return filepath.Join(x.l.workspaces("bob"), name) }

func (x *layoutFixture) ref() string { return filepath.Join(x.l.katas("katalog"), "go-worker-pool") }

// k runs katalog in dir and wants exit 0.
func (x *layoutFixture) k(dir string, args ...string) (string, string) {
	x.t.Helper()
	out, errOut, code := run(x.t, x.env(dir), args...)
	if code != 0 {
		x.t.Fatalf("katalog %v: exit %d\n%s%s", args, code, out, errOut)
	}
	return out, errOut
}

// git runs git in dir; failures come back as an error.
func (x *layoutFixture) git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (x *layoutFixture) mustGit(dir string, args ...string) string {
	x.t.Helper()
	out, err := x.git(dir, args...)
	if err != nil {
		x.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return out
}

func (x *layoutFixture) wantRef(tags []string, head string) {
	x.t.Helper()
	if got := strings.Fields(x.mustGit(x.ref(), "tag")); !slices.Equal(got, tags) {
		x.t.Errorf("reference tags %v, want %v", got, tags)
	}
	if got := x.mustGit(x.ref(), "describe", "--tags", "--exact-match", "HEAD"); got != head {
		x.t.Errorf("reference HEAD at %q, want %q", got, head)
	}
	if _, err := x.git(x.ref(), "symbolic-ref", "-q", "HEAD"); err == nil {
		x.t.Error("reference HEAD is on a branch")
	}
	if refs := x.mustGit(x.ref(), "for-each-ref", "--format=%(refname)"); strings.Contains(refs, "heads/") || strings.Contains(refs, "remotes/") || strings.Contains(refs, "held") {
		x.t.Errorf("reference holds more than version tags:\n%s", refs)
	}
}

func TestAttemptsInLayout(t *testing.T) {
	x := newLayoutFixture(t)
	goWS, rustWS := x.ws("go-practice"), x.ws("rust-practice")
	attempt := filepath.Join(x.l.attempts("bob"), "go-worker-pool-1")

	// First attempt: cloned into the attempts folder, reached through the workspace link, and
	// the kata reference at v1.0.0.
	out, _ := x.k(goWS, "start", "katalog/go-worker-pool")
	wantAll(t, "start", out, "Kata reference: "+x.ref()+" (v1.0.0, read-only).")
	if !exists(filepath.Join(attempt, "README.md")) || !exists(filepath.Join(goWS, "attempts", "go-worker-pool-1", "README.md")) {
		t.Fatal("attempt not in the layout")
	}
	x.wantRef([]string{"v1.0.0"}, "v1.0.0")
	if got, err := x.git(x.ref(), "config", "--get-all", "remote.origin.fetch"); err == nil {
		t.Errorf("remote.origin.fetch = %q", got)
	}
	if err := os.WriteFile(filepath.Join(x.ref(), "mine.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	x.mustGit(x.ref(), "add", "mine.txt")
	if out, err := x.git(x.ref(), "commit", "-m", "mine"); err == nil || !strings.Contains(out, "read-only reference of katalog/go-worker-pool") {
		t.Errorf("commit in the reference: %v %s", err, out)
	}
	x.mustGit(x.ref(), "reset", "-q", "--hard")
	os.Remove(filepath.Join(x.ref(), "mine.txt"))

	// status names the reference.
	out, _ = x.k(attempt, "status")
	wantAll(t, "status", out, "Kata reference: "+x.ref()+"\n")
	out, _ = x.k(attempt, "status", "--json")
	var st struct{ KataDir string }
	if json.Unmarshal([]byte(out), &st) != nil || st.KataDir != x.ref() {
		t.Errorf("status --json: %s", out)
	}

	// Another workspace under the same base already has it: resume fast-forwards, clones nothing.
	if !exists(filepath.Join(rustWS, "attempts", "go-worker-pool-1", "README.md")) {
		t.Error("attempt not visible from the second workspace")
	}
	_, errOut := x.k(rustWS, "resume", "go-worker-pool-1")
	if strings.Contains(errOut, "Cloning into") {
		t.Errorf("resume cloned again:\n%s", errOut)
	}
	if e, _ := os.ReadDir(x.l.attempts("bob")); len(e) != 1 {
		t.Errorf("attempts folder: %v", e)
	}

	// A newer version adds its tag and moves the clean reference.
	x.k(goWS, "start", "katalog/go-worker-pool@v1.2.0")
	x.wantRef([]string{"v1.0.0", "v1.2.0"}, "v1.2.0")

	// A changed reference: the tag is fetched, the checkout and the change stay, with a warning.
	x.k(goWS, "start", "katalog/go-worker-pool@v1.0.0") // back at v1.0.0
	if err := os.WriteFile(filepath.Join(x.ref(), "README.md"), []byte("my notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	x.mustGit(x.f.repo("katalog", "go-worker-pool"), "tag", "v1.3.0", "v1.2.0")
	_, errOut = x.k(goWS, "start", "katalog/go-worker-pool@v1.3.0")
	wantAll(t, "dirty warning", errOut, "warning: kata reference "+x.ref()+" has changes")
	if got := strings.Fields(x.mustGit(x.ref(), "tag")); !slices.Contains(got, "v1.3.0") {
		t.Errorf("v1.3.0 not fetched: %v", got)
	}
	if got := x.mustGit(x.ref(), "describe", "--tags", "--exact-match", "HEAD"); got != "v1.0.0" {
		t.Errorf("dirty reference moved to %s", got)
	}
	if b, _ := os.ReadFile(filepath.Join(x.ref(), "README.md")); string(b) != "my notes\n" {
		t.Errorf("change lost: %q", b)
	}

	// The kata became private: no request to its repository, the reference stays, exit 0.
	x.f.state(func() { x.f.kataPrivate, x.f.gitReqs = true, nil })
	_, errOut = x.k(rustWS, "resume", "go-worker-pool-2")
	wantAll(t, "private", errOut, "warning: kata reference skipped: katalog/go-worker-pool is not available")
	x.f.state(func() {
		for _, p := range x.f.gitReqs {
			if strings.Contains(p, "/git/katalog/") {
				t.Errorf("request to the kata's repository: %s", p)
			}
		}
	})
	if !exists(filepath.Join(x.ref(), "README.md")) {
		t.Error("reference removed")
	}
}

func TestOwnKataInLayout(t *testing.T) {
	x := newLayoutFixture(t)

	// kata create clones into the owner's katas folder.
	x.k(x.home, "kata", "create", "http-retry")
	own := filepath.Join(x.l.katas("bob"), "http-retry")
	if !exists(filepath.Join(own, ".git")) {
		t.Fatalf("kata not cloned into %s", own)
	}
	if err := os.WriteFile(filepath.Join(own, "draft.md"), []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(x.home, "http-retry")) {
		t.Error("also cloned into the working directory")
	}
	// Its folder is visible from the workspace through the link.
	if !exists(filepath.Join(x.ws("go-practice"), "katas", "http-retry", "draft.md")) {
		t.Error("kata not reachable through the workspace link")
	}

	// Attempting it leaves the authoring clone untouched.
	x.k(x.ws("go-practice"), "start", "bob/http-retry")
	if b, _ := os.ReadFile(filepath.Join(own, "draft.md")); string(b) != "wip\n" || exists(filepath.Join(own, ".git", "hooks", "pre-commit")) {
		t.Error("own kata touched")
	}
	if out, _ := x.git(own, "config", "--get", "katalog.reference"); out != "" {
		t.Errorf("own kata marked as reference: %q", out)
	}
}

func TestAttemptsWithoutBase(t *testing.T) {
	f, cfg, _ := setupFixture(t)
	storeLoginAs(t, cfg, f.URL, "bob")
	f.addKata()
	home, ws := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".katalog"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".katalog", "workspace.json"), []byte(`{"formatVersion":1,"instanceUrl":"`+f.URL+`","workspace":"bob/w"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	env := Env{Dir: ws, Stdin: noStdin{t}, Getenv: homeEnv(home)}
	if out, errOut, code := run(t, env, "start", "katalog/go-worker-pool"); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if fi, err := os.Lstat(filepath.Join(ws, "attempts", "go-worker-pool-1")); err != nil || !fi.IsDir() {
		t.Errorf("not cloned into the workspace: %v", err)
	}
	if e, _ := os.ReadDir(home); len(e) != 0 {
		t.Errorf("home changed: %v", e)
	}

	// KATALOG_BASE_DIR alone is a known base.
	base := t.TempDir()
	env.Getenv = func(k string) string {
		if k == "KATALOG_BASE_DIR" {
			return base
		}
		return homeEnv(home)(k)
	}
	if out, errOut, code := run(t, env, "start", "katalog/go-worker-pool"); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !exists(filepath.Join(base, hostDir(f.URL), "bob", "attempts", "go-worker-pool-2", "README.md")) {
		t.Error("not cloned under KATALOG_BASE_DIR")
	}
}
