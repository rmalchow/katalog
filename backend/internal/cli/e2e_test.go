package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestE2E runs the learner's flow against fakeAPI with real git: clone with the helper
// configuration, the test binary as git's credential helper, push through git http-backend
// (design.md Decision 19).
func TestE2E(t *testing.T) {
	g, _ := gitCtx(t) // skips without git; hermetic global config and a git identity
	execPath := strings.TrimSpace(mustGit(t, g, "", "--exec-path"))
	if _, err := os.Stat(filepath.Join(execPath, "git-http-backend")); err != nil {
		t.Skip("git http-backend not installed")
	}
	f := newFakeAPI(t)

	// The credential helper "!katalog git-credential" is this test binary (main_test.go).
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(exe, filepath.Join(bin, "katalog")); err != nil {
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
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".katalog"), 0o755); err != nil {
		t.Fatal(err)
	}
	wsJSON := `{"formatVersion":1,"instanceUrl":"` + f.URL + `","workspace":"bob/my-workspace"}`
	if err := os.WriteFile(filepath.Join(ws, ".katalog", "workspace.json"), []byte(wsJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	k := func(dir string, args ...string) string {
		t.Helper()
		stdout, stderr, code := run(t, Env{Dir: dir}, args...)
		if code != 0 {
			t.Fatalf("katalog %v: exit %d\n%s%s", args, code, stdout, stderr)
		}
		return stdout
	}

	if out := k(ws, "whoami"); !strings.Contains(out, "bob (Bob Example) on "+f.URL) {
		t.Errorf("whoami: %s", out)
	}
	if out := k(ws, "search", "worker", "pool"); !strings.Contains(out, "katalog/go-worker-pool") {
		t.Errorf("search: %s", out)
	}

	// start clones into the workspace with the helper lines and no token in .git/config.
	k(ws, "start", "katalog/go-worker-pool")
	clone := filepath.Join(ws, "attempts", "go-worker-pool-1")
	if !exists(filepath.Join(clone, "README.md")) {
		t.Fatalf("no clone at %s", clone)
	}
	if got := mustGit(t, g, clone, "config", "--get-all", "credential."+f.URL+".helper"); got != "\n"+helperValue+"\n" {
		t.Errorf("helper config %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(clone, ".git", "config")); strings.Contains(string(b), "katalog_") {
		t.Errorf(".git/config holds a token:\n%s", b)
	}

	// commit, submit: the push goes through the helper, the fake api gets the full id.
	commit := func(dir, file string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(file+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, g, dir, "add", file)
		mustGit(t, g, dir, "commit", "-q", "-m", "add "+file)
		return strings.TrimSpace(mustGit(t, g, dir, "rev-parse", "HEAD"))
	}
	head := commit(clone, "pool.go")
	k(clone, "submit")
	f.state(func() {
		if len(f.attempts) != 1 || len(f.attempts[0].subs) != 1 || f.attempts[0].subs[0].commit != head {
			t.Fatalf("submission not recorded as %s", head)
		}
	})

	var st struct {
		Attempt struct{ Status string }
		Local   struct{ Branch string }
	}
	if out := k(clone, "status", "--json"); json.Unmarshal([]byte(out), &st) != nil || st.Attempt.Status != "submitted" || st.Local.Branch != "main" {
		t.Errorf("status --json: %s", out)
	}

	k(clone, "review", "post", "--verdict", "needs_work", "--summary", "leaks on cancel",
		"--met", "bounded-concurrency", "--unmet", "clean-cancellation=feeder blocks")
	f.state(func() {
		if len(f.reviews) != 1 || f.reviews[0]["reviewerKind"] != "ai" || f.reviews[0]["verdict"] != "needs_work" {
			t.Errorf("reviews %v", f.reviews)
		}
	})

	// submit on another branch is refused locally.
	mustGit(t, g, clone, "switch", "-q", "-c", "other")
	stdout, _, code := run(t, Env{Dir: clone}, "submit", "--json")
	var e struct{ Error struct{ Code string } }
	if code != 1 || json.Unmarshal([]byte(stdout), &e) != nil || e.Error.Code != "wrong_branch" {
		t.Errorf("submit on other branch: exit %d %s", code, stdout)
	}
	mustGit(t, g, clone, "switch", "-q", "main")

	// resume fast-forwards a commit pushed to the bare repository from elsewhere.
	other := filepath.Join(t.TempDir(), "other")
	mustGit(t, g, "", "clone", "-q", f.repo("bob", "go-worker-pool-1"), other)
	remote := commit(other, "elsewhere.go")
	mustGit(t, g, other, "push", "-q", "origin", "main")
	k(ws, "resume", "go-worker-pool-1")
	if got := strings.TrimSpace(mustGit(t, g, clone, "rev-parse", "HEAD")); got != remote {
		t.Errorf("resume left HEAD at %s, want %s", got, remote)
	}

	// A plain git push after the stored token expired: the helper refreshes it.
	creds, err := loadCredentials(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	creds.Instances[f.URL].ExpiresAt = time.Now().Add(-time.Minute)
	if err := saveCredentials(cfg, creds); err != nil {
		t.Fatal(err)
	}
	head = commit(clone, "cancel.go")
	mustGit(t, g, clone, "push", "-q", "origin", "main")
	if got := strings.TrimSpace(mustGit(t, g, "", "--git-dir", f.repo("bob", "go-worker-pool-1"), "rev-parse", "main")); got != head {
		t.Errorf("bare main %s, want %s", got, head)
	}
	stored := loadEntry(t, cfg, f.URL)
	f.state(func() {
		if f.refreshes != 1 || stored.AccessToken != f.access || f.access == "katalog_at_1" {
			t.Errorf("refreshes %d, stored %s, current %s", f.refreshes, stored.AccessToken, f.access)
		}
	})

	// kata create clones the new (empty) kata repository with the same helper configuration.
	authoring := t.TempDir()
	k(authoring, "kata", "create", "my-kata")
	if got := mustGit(t, g, filepath.Join(authoring, "my-kata"), "config", "--get-all", "credential."+f.URL+".helper"); got != "\n"+helperValue+"\n" {
		t.Errorf("kata create helper config %q", got)
	}
}

// TestSearchPaging covers design.md Decision 8 against the fake api's 61 katas.
func TestSearchPaging(t *testing.T) {
	gitCtx(t) // newFakeAPI commits a seed: hermetic git config and identity
	f := newFakeAPI(t)
	t.Setenv("KATALOG_CONFIG_DIR", t.TempDir())
	search := func(args ...string) string {
		t.Helper()
		out, errOut, code := run(t, Env{Dir: t.TempDir()}, append([]string{"search", "--instance", f.URL}, args...)...)
		if code != 0 {
			t.Fatalf("search %v: exit %d\n%s%s", args, code, out, errOut)
		}
		return out
	}
	cases := []struct {
		args       []string
		want, deny []string
	}{
		{[]string{"--language", "go"}, []string{"katas 1–20 of 61 (semantic search: off)", "more results: --offset 20"}, []string{"no further"}},
		{[]string{"--offset", "60"}, []string{"katas 61–61 of 61"}, []string{"more results", "no further"}},
		{[]string{"--offset", "480"}, []string{"katas 481–500 of 700", "no further pages; narrow the search to see the rest"}, []string{"more results"}},
		{[]string{"--offset", "200"}, []string{"no katas found", "0 of 61 katas at offset 200"}, []string{"more results"}},
	}
	for _, tc := range cases {
		out := search(tc.args...)
		for _, w := range tc.want {
			if !strings.Contains(out, w) {
				t.Errorf("%v: missing %q in\n%s", tc.args, w, out)
			}
		}
		for _, d := range tc.deny {
			if strings.Contains(out, d) {
				t.Errorf("%v: unexpected %q in\n%s", tc.args, d, out)
			}
		}
	}

	search("--language", "go", "--offset", "20", "--sort", "title")
	if q := f.searchQuery; q.Get("language") != "go" || q.Get("offset") != "20" || q.Get("sort") != "title" {
		t.Errorf("forwarded %v", q)
	}
	search()
	if q := f.searchQuery; q.Has("offset") || q.Has("sort") {
		t.Errorf("unset flags sent: %v", q)
	}

	var res struct {
		Total      int
		NextOffset *int
	}
	if err := json.Unmarshal([]byte(search("--json", "go")), &res); err != nil || res.Total != 61 || res.NextOffset == nil || *res.NextOffset != 20 {
		t.Errorf("--json: %+v %v", res, err)
	}

	helpOut, helpErr, _ := run(t, Env{Dir: t.TempDir()}, "search", "--help")
	helpErr += helpOut
	for _, w := range []string{"-offset results", "skip this many results (0–500)", "-sort string", "newest (default), title or popular"} {
		if !strings.Contains(helpErr, w) {
			t.Errorf("--help lacks %q:\n%s", w, helpErr)
		}
	}
}
