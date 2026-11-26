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
	bin := t.TempDir()
	if err := os.Symlink(exe, filepath.Join(bin, "katalog")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cfg = t.TempDir()
	t.Setenv("KATALOG_CONFIG_DIR", cfg)
	return f, cfg, os.Getenv("GIT_CONFIG_GLOBAL")
}

func storeLoginAs(t *testing.T, cfg, inst, handle string) {
	t.Helper()
	if err := saveCredentials(cfg, &credentials{FormatVersion: 1, Current: inst, Instances: map[string]*entry{inst: {
		Handle: handle, Kind: "oauth", AccessToken: "katalog_at_1", RefreshToken: "katalog_rt_1",
		ExpiresAt: time.Now().Add(time.Hour), Scopes: []string{"katalog", "git:write"}}}}); err != nil {
		t.Fatal(err)
	}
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
	dir := t.TempDir()
	env := Env{Dir: dir, Stdin: noStdin{t}}
	clone := filepath.Join(dir, "my-go-workspace")

	// Fresh machine: device login, git config, clone, final line.
	out, errOut, code := run(t, env, "setup", "bob/my-go-workspace", "--instance", f.URL)
	if code != 0 {
		t.Fatalf("fresh: exit %d\n%s%s", code, out, errOut)
	}
	wantAll(t, "fresh stderr", errOut, f.URL+"/device", "WDJB-MJHT")
	wantAll(t, "fresh stdout", out, "Logged in to "+f.URL+" as bob.\n", "Configured git to use katalog for "+f.URL,
		"Cloned bob/my-go-workspace into "+clone+".\n",
		"\nDone. Open "+clone+" in Claude Code and say: \"start a kata\".\n",
		f.URL+" serves katalog v9.9.9. To update: curl -fsSL "+f.URL+"/install.sh | sh")
	if b, _ := os.ReadFile(gitconfig); !strings.Contains(string(b), helperValue) {
		t.Errorf("~/.gitconfig:\n%s", b)
	}
	if !exists(filepath.Join(clone, "README.md")) {
		t.Fatal("not cloned")
	}
	if creds, _ := loadCredentials(cfg, nil); creds.Current != f.URL || creds.Instances[f.URL].Handle != "bob" {
		t.Errorf("credentials: %+v", creds)
	}

	// Run again: every step skipped, no login started.
	out, errOut, code = run(t, env, "setup", "bob/my-go-workspace", "--instance", f.URL)
	if code != 0 || strings.Contains(errOut, "WDJB-MJHT") {
		t.Fatalf("again: exit %d\n%s%s", code, out, errOut)
	}
	wantAll(t, "again stdout", out, "Already logged in to "+f.URL+" as bob.\n", "git already uses katalog for "+f.URL+".\n",
		clone+" is already a clone of bob/my-go-workspace; skipped", "Done. Open "+clone+" in Claude Code")
	f.state(func() {
		if f.deviceAuths != 1 {
			t.Errorf("device authorizations: %d", f.deviceAuths)
		}
	})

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

func TestSetupWithoutWorkspace(t *testing.T) {
	f, _, gitconfig := setupFixture(t)
	env := Env{Dir: t.TempDir(), Stdin: noStdin{t}}
	out, errOut, code := run(t, env, "setup", "--json", "--instance", f.URL)
	var res map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &res) != nil {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	want := map[string]any{"instance": f.URL, "handle": "bob", "login": "new", "git": "configured", "workspace": nil, "dir": nil, "cloned": false}
	if len(res) != len(want) {
		t.Errorf("json %s", out)
	}
	for k, v := range want {
		if res[k] != v {
			t.Errorf("%s = %v, want %v", k, res[k], v)
		}
	}
	if b, _ := os.ReadFile(gitconfig); !strings.Contains(string(b), helperValue) {
		t.Errorf("~/.gitconfig:\n%s", b)
	}
	out, _, code = run(t, env, "setup")
	wantAll(t, "stdout", out, "Done. Create a workspace at "+f.URL+"/workspaces/new, then run katalog setup bob/<name>.")
	if code != 0 {
		t.Errorf("exit %d", code)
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
	dir := t.TempDir()
	env := Env{Dir: dir, Stdin: noStdin{t}}

	out, errOut, code := run(t, env, "setup", "bob/nope", "--json")
	if code != 1 || !strings.Contains(out, `"code":"not_found"`) || !strings.Contains(errOut, "You have no workspace bob/nope on "+f.URL) {
		t.Errorf("unknown workspace: exit %d\n%s%s", code, out, errOut)
	}

	f.addWorkspace("my-go-workspace", "Claude Code")
	taken := filepath.Join(dir, "my-go-workspace")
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

	for _, args := range [][]string{{"setup", "Bob/x"}, {"setup", "bob"}, {"setup", "bob/x", "d", "extra"}} {
		if _, _, code := run(t, env, args...); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}
