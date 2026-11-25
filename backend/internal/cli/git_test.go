package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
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
		if got != "\n!katalog git-credential\n" {
			t.Fatalf("helper lines = %q", got)
		}
	}
	check()
	if err := c.configureHelper(dst, origin); err != nil { // idempotent
		t.Fatal(err)
	}
	check()
	if cfg, _ := os.ReadFile(filepath.Join(dst, ".git", "config")); !strings.Contains(string(cfg), "!katalog git-credential") {
		t.Fatal("not in .git/config")
	}
}
