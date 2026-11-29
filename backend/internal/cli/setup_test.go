package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// noStdin fails the test when read: setup runs with </dev/null under the install script.
type noStdin struct{ t *testing.T }

func (r noStdin) Read([]byte) (int, error) { r.t.Error("setup read stdin"); return 0, io.EOF }

// setupFixture is fakeAPI with a hermetic global git config (its path returned), the test binary
// on PATH as katalog (git's credential helper, as in e2e_test.go) and an empty credentials dir.
func setupFixture(t *testing.T) (f *fakeAPI, cfg, gitconfig string) {
	t.Helper()
	gitCtx(t) // skips without git
	f = newFakeAPI(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// PATH is only katalog and git (plus fakes tests add with fakeBin): no real harness or editor
	// of the machine running the tests is found, and none of their configuration is touched.
	bin := t.TempDir()
	if err := os.Symlink(exe, filepath.Join(bin, progName)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(f.git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, k := range []string{"VISUAL", "EDITOR", "CLAUDE_CONFIG_DIR", "CODEX_HOME", "KATALOG_BASE_DIR", "KATALOG_INSTANCE"} {
		t.Setenv(k, "")
	}
	cfg = t.TempDir()
	t.Setenv("KATALOG_CONFIG_DIR", cfg)
	return f, cfg, os.Getenv("GIT_CONFIG_GLOBAL")
}

// fakeBin puts an executable name on PATH (the first entry, setupFixture's) that appends its
// working directory and arguments, one per line, to name.log beside it.
func fakeBin(t *testing.T, name string) (log string) {
	t.Helper()
	dir := filepath.SplitList(os.Getenv("PATH"))[0]
	log = filepath.Join(dir, name+".log")
	script := "#!/bin/sh\n{ pwd; for a in \"$@\"; do echo \"$a\"; done; } >>'" + log + "'\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return log
}

func storeLoginAs(t *testing.T, cfg, inst, handle string) {
	t.Helper()
	if err := saveCredentials(cfg, &credentials{FormatVersion: 1, Current: inst, Instances: map[string]*entry{inst: {
		Handle: handle, Kind: "oauth", AccessToken: "katalog_at_1", RefreshToken: "katalog_rt_1",
		ExpiresAt: time.Now().Add(time.Hour), Scopes: []string{"katalog", "git:write"}}}}); err != nil {
		t.Fatal(err)
	}
}

// homeEnv is the process environment with HOME set to home.
func homeEnv(home string) func(string) string {
	return func(k string) string {
		if k == "HOME" {
			return home
		}
		return os.Getenv(k)
	}
}

func readlink(t *testing.T, p string) string {
	t.Helper()
	got, err := os.Readlink(p)
	if err != nil {
		t.Errorf("readlink: %v", err)
	}
	return got
}

func wantAll(t *testing.T, what, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("%s lacks %q:\n%s", what, w, got)
		}
	}
}

func TestSetup(t *testing.T) {
	f, cfg, gitconfig := setupFixture(t)
	f.addWorkspace("my-go-workspace", "Claude Code")
	f.state(func() { f.cliVersion = "v9.9.9" })
	dir, home := t.TempDir(), t.TempDir()
	env := Env{Dir: dir, Stdin: noStdin{t}, Getenv: homeEnv(home)}
	base := filepath.Join(home, "Katalog")
	clone := filepath.Join(base, hostDir(f.URL), "bob", "workspaces", "my-go-workspace")

	// Fresh machine: device login, git config, base folder, clone with links, final line.
	out, errOut, code := run(t, env, "setup", "bob/my-go-workspace", "--instance", f.URL)
	if code != 0 {
		t.Fatalf("fresh: exit %d\n%s%s", code, out, errOut)
	}
	wantAll(t, "fresh stderr", errOut, f.URL+"/device", "WDJB-MJHT")
	wantAll(t, "fresh stdout", out, "Logged in to "+f.URL+" as bob.\n", "Configured git to use katalog for "+f.URL,
		"Base folder: "+base+" (remembered for "+f.URL+").\n",
		"Cloned bob/my-go-workspace into "+clone+".\n", "Linked attempts and katas in the workspace.\n",
		"\nDone. "+clone+" is ready for Claude Code. Start it there, or run: "+progName+" learn\n",
		wantNote(f.URL, "v9.9.9"))
	if b, _ := os.ReadFile(gitconfig); !strings.Contains(string(b), helperValue) {
		t.Errorf("~/.gitconfig:\n%s", b)
	}
	if !exists(filepath.Join(clone, "README.md")) {
		t.Fatal("not cloned")
	}
	if creds, _ := loadCredentials(cfg, nil); creds.Current != f.URL || creds.Instances[f.URL].Handle != "bob" {
		t.Errorf("credentials: %+v", creds)
	}
	if b, _ := os.ReadFile(filepath.Join(cfg, credentialsFile)); strings.Contains(string(b), "baseDir") {
		t.Errorf("credentials.json holds the base:\n%s", b)
	}
	if conf, err := loadConfig(cfg); err != nil || conf.Instances[f.URL] == nil || conf.Instances[f.URL].BaseDir != base {
		t.Errorf("config.json: %+v %v", conf, err)
	}
	if !exists(filepath.Join(base, baseMarker)) {
		t.Error("no base marker")
	}
	if got := readlink(t, filepath.Join(clone, "attempts")); got != "../../attempts" {
		t.Errorf("attempts link -> %q", got)
	}
	if got := readlink(t, filepath.Join(clone, "katas")); got != "../../katas" {
		t.Errorf("katas link -> %q", got)
	}
	if fi, err := os.Stat(filepath.Join(clone, "attempts")); err != nil || !fi.IsDir() {
		t.Errorf("attempts link does not reach a folder: %v", err)
	}

	// Run again: every step skipped, no login started.
	out, errOut, code = run(t, env, "setup", "bob/my-go-workspace", "--instance", f.URL)
	if code != 0 || strings.Contains(errOut, "WDJB-MJHT") {
		t.Fatalf("again: exit %d\n%s%s", code, out, errOut)
	}
	wantAll(t, "again stdout", out, "Already logged in to "+f.URL+" as bob.\n", "git already uses katalog for "+f.URL+".\n",
		"Base folder: "+base+" (already remembered for "+f.URL+").\n",
		clone+" is already a clone of bob/my-go-workspace; skipped", "Done. "+clone+" is ready for Claude Code")
	f.state(func() {
		if f.deviceAuths != 1 {
			t.Errorf("device authorizations: %d", f.deviceAuths)
		}
	})

	if strings.Contains(out, "Linked") {
		t.Errorf("again: links made twice:\n%s", out)
	}

	// --dir: exactly there, no links.
	flagDir := filepath.Join(dir, "flag")
	if out, errOut, code = run(t, env, "setup", "bob/my-go-workspace", "--dir", flagDir); code != 0 {
		t.Fatalf("--dir: exit %d\n%s%s", code, out, errOut)
	}
	if !exists(filepath.Join(flagDir, "README.md")) || exists(filepath.Join(flagDir, "attempts")) {
		t.Errorf("--dir: clone or links wrong")
	}

	// --json, into an existing empty directory (allowed), instance from the stored login.
	other := filepath.Join(dir, "other")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	out, errOut, code = run(t, env, "setup", "bob/my-go-workspace", "other", "--json")
	var res struct {
		Instance, Handle, Login, Git, Dir string
		Cloned                            bool
		Workspace                         struct {
			Name  string
			Agent struct{ Title string }
		}
	}
	if code != 0 || json.Unmarshal([]byte(out), &res) != nil {
		t.Fatalf("json: exit %d\n%s%s", code, out, errOut)
	}
	if res.Instance != f.URL || res.Handle != "bob" || res.Login != "existing" || res.Git != "unchanged" || res.Dir != other ||
		!res.Cloned || res.Workspace.Name != "my-go-workspace" || res.Workspace.Agent.Title != "Claude Code" {
		t.Errorf("json: %s", out)
	}
	if !exists(filepath.Join(other, "README.md")) {
		t.Error("not cloned into the empty directory")
	}
}

// TestSetupWithoutWorkspace: without a terminal and without a workspace to take, setup logs in and
// configures git, then fails with needs_answer naming --workspace and --create.
func TestSetupWithoutWorkspace(t *testing.T) {
	f, _, gitconfig := setupFixture(t)
	env := Env{Dir: t.TempDir(), Stdin: noStdin{t}}
	home := t.TempDir()
	env.Getenv = homeEnv(home)
	for _, n := range []int{0, 2} {
		if n == 2 {
			f.addWorkspace("one", "Claude Code")
			f.addWorkspace("two", "Claude Code")
		}
		out, errOut, code := run(t, env, "setup", "--json", "--instance", f.URL)
		if code != 2 || !strings.Contains(out, `"code":"needs_answer"`) {
			t.Fatalf("%d workspaces: exit %d\n%s%s", n, code, out, errOut)
		}
		wantAll(t, "stderr", errOut, "--workspace", "--create")
	}
	if b, _ := os.ReadFile(gitconfig); !strings.Contains(string(b), helperValue) {
		t.Errorf("~/.gitconfig:\n%s", b)
	}
}

func TestSetupOtherAccount(t *testing.T) {
	f, cfg, gitconfig := setupFixture(t)
	f.addWorkspace("my-go-workspace", "Claude Code")
	f.state(func() { f.handle = "alice" })
	storeLoginAs(t, cfg, f.URL, "alice")
	dir := t.TempDir()
	_, errOut, code := run(t, Env{Dir: dir, Stdin: noStdin{t}}, "setup", "bob/my-go-workspace", "--instance", f.URL)
	if code != 1 {
		t.Errorf("exit %d\n%s", code, errOut)
	}
	wantAll(t, "stderr", errOut, "belongs to bob", "as alice", "katalog logout")
	if exists(gitconfig) || exists(filepath.Join(dir, "my-go-workspace")) {
		t.Error("git config or directory changed")
	}
}

func TestSetupFailures(t *testing.T) {
	f, cfg, _ := setupFixture(t)
	storeLoginAs(t, cfg, f.URL, "bob")
	dir, home := t.TempDir(), t.TempDir()
	env := Env{Dir: dir, Stdin: noStdin{t}, Getenv: homeEnv(home)}

	out, errOut, code := run(t, env, "setup", "bob/nope", "--json")
	if code != 1 || !strings.Contains(out, `"code":"not_found"`) || !strings.Contains(errOut, "You have no workspace bob/nope on "+f.URL) {
		t.Errorf("unknown workspace: exit %d\n%s%s", code, out, errOut)
	}

	f.addWorkspace("my-go-workspace", "Claude Code")
	taken := filepath.Join(home, "Katalog", hostDir(f.URL), "bob", "workspaces", "my-go-workspace")
	if err := os.MkdirAll(taken, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(taken, "notes.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errOut, code = run(t, env, "setup", "bob/my-go-workspace", "--json")
	if code != 1 || !strings.Contains(out, `"code":"dir_exists"`) {
		t.Errorf("directory taken: exit %d\n%s%s", code, out, errOut)
	}
	if e, _ := os.ReadDir(taken); len(e) != 1 {
		t.Errorf("directory changed: %v", e)
	}

	for _, args := range [][]string{{"setup", "Bob/x"}, {"setup", "bob"}, {"setup", "bob/x", "d", "extra"},
		{"setup", "bob/x", "d", "--dir", "e"}, {"setup", "--dir", "d"}} {
		if _, _, code := run(t, env, args...); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

// TestSetupBase: the base comes from --base-dir, KATALOG_BASE_DIR, this instance's memory, another
// instance's memory, a marker, else ~/Katalog; setup remembers it and a second instance shares it.
func TestSetupBase(t *testing.T) {
	f, cfg, _ := setupFixture(t)
	f.addWorkspace("my-go-workspace", "Claude Code")
	storeLoginAs(t, cfg, f.URL, "bob")
	home := t.TempDir()
	env := Env{Dir: t.TempDir(), Stdin: noStdin{t}, Getenv: homeEnv(home)}

	// Nothing remembered, a marker in ~/Documents/Katalog: that base.
	docs := filepath.Join(home, "Documents", "Katalog")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, baseMarker), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// Another instance remembered: its base wins over the marker.
	shared := filepath.Join(home, "shared")
	if err := rememberBase(cfg, "https://www.ktlg.dev", shared, time.Now); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := run(t, env, "setup", "bob/my-go-workspace")
	if code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !exists(filepath.Join(shared, hostDir(f.URL), "bob", "workspaces", "my-go-workspace", "README.md")) {
		t.Errorf("not cloned under the shared base:\n%s", out)
	}
	conf, _ := loadConfig(cfg)
	if conf.Instances[f.URL].BaseDir != shared || conf.Instances["https://www.ktlg.dev"].BaseDir != shared {
		t.Errorf("config: %+v %+v", conf.Instances[f.URL], conf.Instances["https://www.ktlg.dev"])
	}

	// --base-dir re-remembers.
	moved := filepath.Join(home, "moved")
	if out, errOut, code = run(t, env, "setup", "bob/my-go-workspace", "--base-dir", moved); code != 0 {
		t.Fatalf("--base-dir: exit %d\n%s%s", code, out, errOut)
	}
	if conf, _ := loadConfig(cfg); conf.Instances[f.URL].BaseDir != moved || !exists(filepath.Join(moved, baseMarker)) {
		t.Errorf("--base-dir not remembered: %+v", conf.Instances[f.URL])
	}
}
