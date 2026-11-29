package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func gitCtx(t *testing.T) (*ctx, *bytes.Buffer) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	for _, k := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+k+"_NAME", "T")
		t.Setenv("GIT_"+k+"_EMAIL", "t@example.com")
	}
	var errb bytes.Buffer
	return &ctx{Env: Env{Stderr: &errb, Ctx: t.Context()}}, &errb
}

func mustGit(t *testing.T, c *ctx, dir string, args ...string) string {
	t.Helper()
	out, err := c.git(dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

func TestParseOrigin(t *testing.T) {
	t.Parallel()
	const inst = "https://k.example"
	for _, tc := range []struct {
		url, owner, name string
		ok               bool
	}{
		{inst + "/git/alice/kata", "alice", "kata", true},
		{inst + "/git/alice/kata.git", "alice", "kata", true},
		{"https://other.example/git/alice/kata", "", "", false},
		{inst + "/repos/alice/kata", "", "", false},
		{inst + "/git/alice", "", "", false},
		{inst + "/git/alice/a/b", "", "", false},
	} {
		o, n, ok := parseOrigin(inst+"/", tc.url)
		if o != tc.owner || n != tc.name || ok != tc.ok {
			t.Errorf("%s: got %q %q %v", tc.url, o, n, ok)
		}
	}
	if got := originOf("http://localhost:8080/x"); got != "http://localhost:8080" {
		t.Errorf("originOf = %q", got)
	}
}

func TestLocalState(t *testing.T) {
	c, _ := gitCtx(t)
	root := t.TempDir()
	bare, work := filepath.Join(root, "bare.git"), filepath.Join(root, "work")
	mustGit(t, c, "", "init", "-q", "--bare", "-b", "main", bare)
	mustGit(t, c, "", "clone", "-q", bare, work)
	os.WriteFile(filepath.Join(work, "a"), []byte("a"), 0o644)
	mustGit(t, c, work, "add", "a")
	mustGit(t, c, work, "commit", "-q", "-m", "one")
	mustGit(t, c, work, "push", "-q", "-u", "origin", "main")

	if s, err := c.localState(work); err != nil || s != (localState{branch: "main"}) {
		t.Fatalf("clean: %+v %v", s, err)
	}
	mustGit(t, c, work, "commit", "-q", "--allow-empty", "-m", "two")
	if s, _ := c.localState(work); s.ahead != 1 || s.behind != 0 || s.dirty != 0 {
		t.Fatalf("ahead: %+v", s)
	}
	os.WriteFile(filepath.Join(work, "b"), []byte("b"), 0o644)
	if s, _ := c.localState(work); s.dirty != 1 {
		t.Fatalf("dirty: %+v", s)
	}
}

func TestCloneRepoWritesHelper(t *testing.T) {
	c, _ := gitCtx(t)
	root := t.TempDir()
	bare, dst := filepath.Join(root, "bare.git"), filepath.Join(root, "dst")
	mustGit(t, c, "", "init", "-q", "--bare", bare)
	origin := "https://k.example"
	if err := c.cloneRepo(origin, bare, dst); err != nil {
		t.Fatal(err)
	}
	want := "credential." + origin + ".helper"
	check := func() {
		t.Helper()
		got := mustGit(t, c, dst, "config", "--local", "--get-all", want)
		if got != "\n"+helperValue+"\n" {
			t.Fatalf("helper lines = %q", got)
		}
	}
	check()
	if err := c.configureHelper(dst, origin); err != nil { // idempotent
		t.Fatal(err)
	}
	check()
	if cfg, _ := os.ReadFile(filepath.Join(dst, ".git", "config")); !strings.Contains(string(cfg), helperValue) {
		t.Fatal("not in .git/config")
	}
}

// fakeGit puts a git on a PATH of its own that prints versionLine for --version.
func fakeGit(t *testing.T, versionLine string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\necho '"+versionLine+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestGitPreflight(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // no git
	cfg, work := t.TempDir(), t.TempDir()
	env := Env{Dir: work, Getenv: func(k string) string { return map[string]string{"KATALOG_CONFIG_DIR": cfg}[k] }}
	empty := func() {
		t.Helper()
		for _, d := range []string{cfg, work} {
			if e, _ := os.ReadDir(d); len(e) > 0 {
				t.Errorf("%s not empty: %v", d, e)
			}
		}
	}

	out, errOut, code := run(t, env, "setup", "bob/my-go-workspace", "--instance", "https://k.example", "--json")
	if code != 1 || !strings.Contains(errOut, "git_missing") || !strings.Contains(errOut, "hint: install git") ||
		!strings.Contains(out, `"code":"git_missing"`) {
		t.Errorf("setup without git: exit %d\n%s%s", code, out, errOut)
	}
	empty()
	if _, errOut, code := run(t, env, "start", "katalog/go-worker-pool"); code != 1 || !strings.Contains(errOut, "git_missing") {
		t.Errorf("start without git (and without login): exit %d\n%s", code, errOut)
	}

	fakeGit(t, "git version 2.10.0")
	_, errOut, code = run(t, env, "setup-git", "--instance", "https://k.example")
	if code != 1 || !strings.Contains(errOut, "git_too_old") || !strings.Contains(errOut, "git 2.10.0 is too old; katalog needs 2.11") ||
		!strings.Contains(errOut, "hint: upgrade git") {
		t.Errorf("setup-git with git 2.10.0: exit %d\n%s", code, errOut)
	}
	empty()
	for _, s := range []string{"go install", "golang"} {
		if strings.Contains(errOut, s) {
			t.Errorf("message mentions %q: %s", s, errOut)
		}
	}
}

func TestCheckGitVersions(t *testing.T) {
	for line, want := range map[string]string{
		"git version 2.39.3 (Apple Git-146)": "",
		"git version 2.43.0.windows.1":       "",
		"git version 2.11.0":                 "",
		"git version 3.0.0":                  "",
		"git version 2.10.5":                 "git_too_old",
		"git version 1.9.5":                  "git_too_old",
	} {
		fakeGit(t, line)
		err := checkGit(t.Context(), "linux", "/nonexistent")
		got := ""
		var e *Error
		if errors.As(err, &e) {
			got = e.Code
		} else if err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("%q: %v, want %q", line, err, want)
		}
	}
}

func TestGitHint(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for i, tc := range []struct{ goos, osRelease, want string }{
		{"darwin", "", "xcode-select --install (or: brew install git)"},
		{"windows", "", "https://git-scm.com/downloads"},
		{"linux", "ID=ubuntu\nID_LIKE=debian\n", "sudo apt install git"},
		{"linux", "NAME=\"Linux Mint\"\nID=linuxmint\nID_LIKE=\"ubuntu debian\"\n", "sudo apt install git"},
		{"linux", "ID=fedora\n", "sudo dnf install git"},
		{"linux", "ID=\"rhel\"\nID_LIKE=\"fedora\"\n", "sudo dnf install git"},
		{"linux", "ID=arch\n", "sudo pacman -S git"},
		{"linux", "ID=alpine\n", "https://git-scm.com/downloads"},
		{"linux", "", "https://git-scm.com/downloads"}, // no os-release file
	} {
		p := filepath.Join(dir, tc.goos+strconv.Itoa(i))
		if tc.osRelease != "" {
			if err := os.WriteFile(p, []byte(tc.osRelease), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if got := gitHint(tc.goos, p); got != tc.want {
			t.Errorf("%s %q: %q, want %q", tc.goos, tc.osRelease, got, tc.want)
		}
	}
}
