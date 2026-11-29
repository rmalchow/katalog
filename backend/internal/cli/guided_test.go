package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// execRec records the harness start instead of replacing the test process.
type execRec struct {
	mu    sync.Mutex
	calls []execCall
}

type execCall struct {
	path      string
	argv, env []string
	dir       string
}

func (r *execRec) exec(path string, argv, env []string, dir string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, execCall{path, argv, env, dir})
	return nil
}

func (r *execRec) last(t *testing.T) execCall {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.calls) == 0 {
		t.Fatal("no harness started")
	}
	return r.calls[len(r.calls)-1]
}

func (r *execRec) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

// terminalEnv is a run Env on a fake terminal answering with the lines of script.
func terminalEnv(home, dir string, rec *execRec, script ...string) Env {
	in := ""
	if len(script) > 0 {
		in = strings.Join(script, "\n") + "\n"
	}
	return Env{Dir: dir, Stdin: strings.NewReader(in), Getenv: homeEnv(home), Terminal: func() bool { return true }, Exec: rec.exec}
}

// waitFile waits up to 5 s for p to hold want (the editor is started detached).
func waitFile(t *testing.T, p, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, _ := os.ReadFile(p)
		if strings.Contains(string(b), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s lacks %q:\n%s", p, want, b)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func readJSON(t *testing.T, p string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s: %v\n%s", p, err, b)
	}
	return m
}

// TestGuidedSetupFreshMachine is the worked example of design.md: five questions, the workspace
// created, cloned, granted and trusted, VS Code opened and Claude Code started; then a re-run asks
// nothing and writes nothing, and katalog learn and work go straight in.
func TestGuidedSetupFreshMachine(t *testing.T) {
	f, cfg, _ := setupFixture(t)
	fakeBin(t, "claude")
	codeLog := fakeBin(t, "code")
	home, dir := t.TempDir(), t.TempDir()
	rec := &execRec{}
	env := terminalEnv(home, dir, rec, "", "", "go-practice", "3", "learn Go concurrency", "", "")
	out, errOut, code := run(t, env, "setup", "--instance", f.URL)
	if code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	host := filepath.Join(home, "Katalog", hostDir(f.URL))
	clone := filepath.Join(host, "bob", "workspaces", "go-practice")
	wantAll(t, "questions", errOut, "Where should Katalog keep your work?", "~/Katalog", "Which coding agent should run your lessons?",
		"Claude Code", "claude, found", "not installed: npm install -g @openai/codex", "You have no workspace on "+f.URL+" yet. Name for a new one? [my-workspace]",
		"Teaching style?", "Socratic questioner", "What do you want to achieve?", "Which editor should open the workspace?", "VS Code (code)",
		"git push origin main", "reach your attempts and katas under ~/Katalog/"+hostDir(f.URL), "[Y/n]")
	wantAll(t, "stdout", out, "Created workspace bob/go-practice (persona Socratic questioner, agent Claude Code).",
		"Cloned bob/go-practice into "+clone, "Allowed the commands above in .claude/settings.local.json; trusted the folder for Claude Code.",
		"Opening VS Code (code)... Starting Claude Code.")
	f.state(func() {
		if len(f.wsReqs) != 1 || f.wsReqs[0] != `POST {"agent":"katalog/claude-code","name":"go-practice","objective":"learn Go concurrency","persona":"katalog/socratic-questioner"}` {
			t.Errorf("requests %q", f.wsReqs)
		}
	})
	call := rec.last(t)
	if call.path != filepath.Join(filepath.SplitList(os.Getenv("PATH"))[0], "claude") || call.dir != clone ||
		!slices.Equal(call.argv, []string{call.path, firstMessageNew}) {
		t.Errorf("exec %+v", call)
	}
	waitFile(t, codeLog, clone+"\n"+clone+"\n") // cwd and argument

	// The grant: entries, the extra directory, the exclude line, the trust flag.
	local := readJSON(t, filepath.Join(clone, claudeLocal))
	perms, _ := local["permissions"].(map[string]any)
	allow, _ := perms["allow"].([]any)
	for _, want := range []string{"Bash(katalog:*)", "Bash(git commit:*)", "Bash(git push origin main)"} {
		if !slices.Contains(allow, any(want)) {
			t.Errorf("allow lacks %s: %v", want, allow)
		}
	}
	if dirs, _ := perms["additionalDirectories"].([]any); len(dirs) != 1 || dirs[0] != host {
		t.Errorf("additionalDirectories %v", dirs)
	}
	if b, _ := os.ReadFile(filepath.Join(clone, ".git", "info", "exclude")); !strings.Contains(string(b), "/"+claudeLocal+"\n") {
		t.Errorf("exclude:\n%s", b)
	}
	if st, _ := (&ctx{Env: Env{Dir: clone, Getenv: os.Getenv, Ctx: t.Context(), Stderr: io.Discard}}).git(clone, "status", "--porcelain"); strings.Contains(st, "settings") {
		t.Errorf("git status: %q", st)
	}
	claudeJSON := filepath.Join(home, ".claude.json")
	projects, _ := readJSON(t, claudeJSON)["projects"].(map[string]any)
	if p, _ := projects[clone].(map[string]any); p["hasTrustDialogAccepted"] != true {
		t.Errorf("~/.claude.json projects %v", projects)
	}
	conf, _ := loadConfig(cfg)
	e := conf.Instances[f.URL]
	if e == nil || e.Harness != "katalog/claude-code" || e.Editor != "code" || e.Workspace != "go-practice" || e.Grant == nil || !*e.Grant ||
		e.BaseDir != filepath.Join(home, "Katalog") {
		t.Errorf("config %+v", e)
	}

	// Run again: no question (stdin is empty, a question would fail), nothing written, started.
	stamp := func() (s []string) {
		for _, p := range []string{filepath.Join(clone, claudeLocal), claudeJSON, filepath.Join(cfg, configFile)} {
			fi, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			s = append(s, fi.ModTime().String())
		}
		return s
	}
	before := stamp()
	f.state(func() {
		f.attempts = append(f.attempts, &fakeAttempt{id: "a1", name: "go-worker-pool-1", status: "open"})
	})
	out, errOut, code = run(t, terminalEnv(home, dir, rec), "setup", "--instance", f.URL)
	if code != 0 || strings.Contains(errOut, "?") {
		t.Fatalf("again: exit %d\n%s%s", code, out, errOut)
	}
	if strings.Contains(out, "Allowed") || strings.Contains(out, "Created") {
		t.Errorf("again wrote:\n%s", out)
	}
	if call := rec.last(t); rec.count() != 2 || call.argv[1] != "Let's continue my attempt go-worker-pool-1." {
		t.Errorf("again: %d starts, %+v", rec.count(), call)
	}
	f.state(func() {
		if f.deviceAuths != 1 || len(f.wsReqs) != 1 {
			t.Errorf("again: %d logins, requests %q", f.deviceAuths, f.wsReqs)
		}
	})

	// The next morning: katalog learn anywhere, and work, start without writing.
	for i, args := range [][]string{{"learn"}, {"work", "go-practice"}} {
		out, errOut, code = run(t, terminalEnv(home, t.TempDir(), rec), args...)
		if code != 0 {
			t.Fatalf("%v: exit %d\n%s%s", args, code, out, errOut)
		}
		if call := rec.last(t); rec.count() != 3+i || call.dir != clone || call.argv[1] != "Let's continue my attempt go-worker-pool-1." {
			t.Errorf("%v: %+v", args, call)
		}
		if strings.Contains(out, "Cloned") || strings.Contains(out, "Allowed") || strings.Contains(out, "Linked") {
			t.Errorf("%v wrote:\n%s", args, out)
		}
	}
	if !slices.Equal(stamp(), before) {
		t.Error("a re-run rewrote a file")
	}

	// learn without a terminal starts nothing and names katalog learn; inside the clone too.
	out, _, code = run(t, Env{Dir: clone, Getenv: homeEnv(home), Exec: rec.exec}, "learn")
	if code != 0 || rec.count() != 4 || !strings.HasSuffix(strings.TrimSpace(out), progName+" learn") {
		t.Errorf("learn without terminal: exit %d, %d starts\n%s", code, rec.count(), out)
	}

	// Not logged in: exit 3, nothing started.
	_, errOut, code = run(t, Env{Dir: dir, Getenv: func(k string) string {
		if k == "KATALOG_CONFIG_DIR" {
			return t.TempDir()
		}
		return homeEnv(home)(k)
	}, Terminal: func() bool { return true }, Exec: rec.exec}, "learn", "--instance", f.URL)
	if code != 3 || rec.count() != 4 {
		t.Errorf("not logged in: exit %d\n%s", code, errOut)
	}
}

// TestGuidedSetupWorkspaceFromPage: the positional workspace answers question 3; declining the
// grant writes nothing and still starts the harness.
func TestGuidedSetupWorkspaceFromPage(t *testing.T) {
	f, cfg, _ := setupFixture(t)
	f.addWorkspace("go-practice", "Claude Code")
	storeLoginAs(t, cfg, f.URL, "bob")
	fakeBin(t, "claude")
	home := t.TempDir()
	rec := &execRec{}
	out, errOut, code := run(t, terminalEnv(home, t.TempDir(), rec, "", "", "", "n"), "setup", "bob/go-practice")
	if code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	wantAll(t, "questions", errOut, "Where should Katalog keep your work?", "Which coding agent", "Which editor", "[Y/n]")
	if strings.Contains(errOut, "Which workspace?") || strings.Contains(errOut, "Name for") {
		t.Errorf("asked for the workspace:\n%s", errOut)
	}
	clone := filepath.Join(home, "Katalog", hostDir(f.URL), "bob", "workspaces", "go-practice")
	if exists(filepath.Join(clone, claudeLocal)) || exists(filepath.Join(home, ".claude.json")) {
		t.Error("grant declined but written")
	}
	if rec.count() != 1 || rec.last(t).dir != clone {
		t.Errorf("not started")
	}
	if e, _ := instanceSettings(cfg, f.URL); e.Grant == nil || *e.Grant || e.Editor != editorNone {
		t.Errorf("config %+v", e)
	}
}

// TestGuidedSetupScripted: no terminal, every answer a flag; nothing started.
func TestGuidedSetupScripted(t *testing.T) {
	f, cfg, _ := setupFixture(t)
	storeLoginAs(t, cfg, f.URL, "bob")
	fakeBin(t, "claude")
	home := t.TempDir()
	rec := &execRec{}
	env := Env{Dir: t.TempDir(), Stdin: noStdin{t}, Getenv: homeEnv(home), Exec: rec.exec}
	args := []string{"setup", "--create", "ci-ws", "--persona", "katalog/beginner-coach", "--harness", "none", "--yes"}
	for i := range 2 { // the second run finds ci-ws and creates nothing
		out, errOut, code := run(t, env, args...)
		if code != 0 {
			t.Fatalf("exit %d\n%s%s", code, out, errOut)
		}
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if !strings.Contains(lines[len(lines)-1], progName+" learn") {
			t.Errorf("last line %q", lines[len(lines)-1])
		}
		if i == 0 {
			wantAll(t, "stdout", out, "Created workspace bob/ci-ws")
		}
	}
	f.state(func() {
		if len(f.wsReqs) != 1 || !strings.Contains(f.wsReqs[0], `"persona":"katalog/beginner-coach"`) || !strings.Contains(f.wsReqs[0], `"agent":"katalog/claude-code"`) {
			t.Errorf("requests %q", f.wsReqs)
		}
	})
	clone := filepath.Join(home, "Katalog", hostDir(f.URL), "bob", "workspaces", "ci-ws")
	if !exists(filepath.Join(clone, "README.md")) || exists(filepath.Join(clone, claudeLocal)) || exists(filepath.Join(home, ".claude.json")) {
		t.Error("clone or grant wrong")
	}
	if rec.count() != 0 {
		t.Error("started without a terminal")
	}
	if e, _ := instanceSettings(cfg, f.URL); e.Harness != harnessNone || e.Workspace != "ci-ws" {
		t.Errorf("config %+v", e)
	}

	// --json: the answers in the result, nothing asked.
	out, errOut, code := run(t, env, "setup", "--workspace", "ci-ws", "--harness", "claude-code", "--grant", "--json")
	var res map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &res) != nil {
		t.Fatalf("json: exit %d\n%s%s", code, out, errOut)
	}
	if res["harness"] != "katalog/claude-code" || res["grant"] != true || res["dir"] != clone || res["created"] != false {
		t.Errorf("json %s", out)
	}
	if !exists(filepath.Join(clone, claudeLocal)) || rec.count() != 0 {
		t.Error("--grant not written, or started")
	}
}

// TestGuidedSetupHarnessNotInstalled: missing harnesses are shown with their install line and
// cannot be chosen.
func TestGuidedSetupHarnessNotInstalled(t *testing.T) {
	f, cfg, _ := setupFixture(t)
	f.addWorkspaceFor("cx", "codex", "Codex")
	storeLoginAs(t, cfg, f.URL, "bob")
	fakeBin(t, "codex")
	home := t.TempDir()
	t.Setenv("CODEX_HOME", filepath.Join(home, "codexhome"))
	rec := &execRec{}
	out, errOut, code := run(t, terminalEnv(home, t.TempDir(), rec, "", "2", "1", "", "y"), "setup", "bob/cx")
	if code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	wantAll(t, "questions", errOut, "1) Codex", "2) Claude Code", "not installed: curl -fsSL https://claude.ai/install.sh | bash",
		"not installed: curl -fsSL https://opencode.ai/install | bash", "Claude Code cannot be chosen", "Let Codex work in this workspace")
	clone := filepath.Join(home, "Katalog", hostDir(f.URL), "bob", "workspaces", "cx")
	call := rec.last(t)
	host := filepath.Join(home, "Katalog", hostDir(f.URL))
	if !slices.Equal(call.argv[1:], []string{"--add-dir", host, firstMessageNew}) || call.dir != clone {
		t.Errorf("exec %+v", call)
	}
	b, _ := os.ReadFile(filepath.Join(home, "codexhome", "config.toml"))
	if want := codexMarker + clone + "\n[projects." + tomlString(clone) + "]\ntrust_level = \"trusted\"\n"; string(b) != want {
		t.Errorf("config.toml:\n%s\nwant\n%s", b, want)
	}
	if exists(filepath.Join(clone, claudeLocal)) || exists(filepath.Join(clone, opencodeLocal)) {
		t.Error("command entries written for Codex")
	}
}

// TestGuidedSetupOtherAgent: a workspace for another, installed agent switches the harness; for a
// missing one setup offers to regenerate it.
func TestGuidedSetupOtherAgent(t *testing.T) {
	f, cfg, _ := setupFixture(t)
	f.addWorkspaceFor("cx", "codex", "Codex")
	f.addWorkspaceFor("oc", "opencode", "opencode")
	storeLoginAs(t, cfg, f.URL, "bob")
	fakeBin(t, "claude")
	fakeBin(t, "codex")
	home := t.TempDir()
	t.Setenv("CODEX_HOME", filepath.Join(home, "codexhome"))
	rec := &execRec{}
	base := []string{"--harness", "claude-code", "--editor", "none", "--no-grant", "--base-dir", filepath.Join(home, "K")}

	out, errOut, code := run(t, terminalEnv(home, t.TempDir(), rec), append([]string{"setup", "bob/cx"}, base...)...)
	if code != 0 || !strings.Contains(errOut, "cx is a workspace for Codex; using Codex.") || filepath.Base(rec.last(t).path) != "codex" {
		t.Fatalf("switch: exit %d\n%s%s", code, out, errOut)
	}

	out, errOut, code = run(t, terminalEnv(home, t.TempDir(), rec, "y"), append([]string{"setup", "bob/oc"}, base...)...)
	if code != 0 || !strings.Contains(errOut, "Regenerate oc for Claude Code? It changes the workspace on every computer. [y/N]") {
		t.Fatalf("regenerate: exit %d\n%s%s", code, out, errOut)
	}
	f.state(func() {
		if len(f.regens) != 1 || f.regens[0] != `{"agent":"katalog/claude-code"}` {
			t.Errorf("regenerate requests %q", f.regens)
		}
	})
	if filepath.Base(rec.last(t).path) != "claude" {
		t.Errorf("exec %+v", rec.last(t))
	}
}

func TestPrompts(t *testing.T) {
	var errb strings.Builder
	c := &ctx{Env: Env{Stdin: strings.NewReader("\nx\n9\n2\n3\nmaybe\nY\nname\n"), Stderr: &errb}}
	opts := []choice{{label: "a"}, {label: "b", note: "not installed: x", disabled: true}, {label: "c"}}
	if i, err := c.choose("Q?", opts, 0); err != nil || i != 0 {
		t.Errorf("default: %d %v", i, err)
	}
	if i, err := c.choose("Q?", opts, 0); err != nil || i != 2 {
		t.Errorf("after invalid and disabled: %d %v", i, err)
	}
	if ok, err := c.confirm("Sure?", false); err != nil || !ok {
		t.Errorf("confirm: %v %v", ok, err)
	}
	if s, err := c.ask("Name?", "def"); err != nil || s != "name" {
		t.Errorf("ask: %q %v", s, err)
	}
	wantAll(t, "stderr", errb.String(), "  2) b  not installed: x", "Type a number from 1 to 3.", "b cannot be chosen", "Type y or n.", "Name? [def] ")
	if _, err := c.ask("More?", ""); err == nil || err.(*Error).Code != "no_answer" {
		t.Errorf("end of input: %v", err)
	}
}

func TestHarnessStartArgs(t *testing.T) {
	ws := t.TempDir()
	for _, tc := range []struct {
		id   string
		want []string
	}{
		{"claude-code", []string{"/bin/claude", "hi"}},
		{"codex", []string{"/bin/codex", "--add-dir", "/b/ktlg.dev", "hi"}},
		{"opencode", []string{"/bin/opencode", "--prompt", "hi"}},
	} {
		h, _ := harnessFor(tc.id)
		if argv, env := h.startArgs("/bin/"+h.command, ws, "/b/ktlg.dev", "hi"); !slices.Equal(argv, tc.want) || len(env) != 0 {
			t.Errorf("%s: %q %q", tc.id, argv, env)
		}
	}
	h, _ := harnessFor("katalog/opencode")
	if _, err := writeGrants(h, ws, "/b/ktlg.dev"); err != nil {
		t.Fatal(err)
	}
	if _, env := h.startArgs("/bin/opencode", ws, "", "hi"); !slices.Equal(env, []string{"OPENCODE_CONFIG=" + filepath.Join(ws, opencodeLocal)}) {
		t.Errorf("opencode env %q", env)
	}
	oc := readJSON(t, filepath.Join(ws, opencodeLocal))
	perm, _ := oc["permission"].(map[string]any)
	bash, _ := perm["bash"].(map[string]any)
	ext, _ := perm["external_directory"].(map[string]any)
	if bash["git push origin main"] != "allow" || bash["katalog *"] != "allow" || ext["/b/ktlg.dev/*"] != "allow" {
		t.Errorf("opencode.json %v", oc)
	}
	if _, ok := harnessFor("alice/my-agent"); ok {
		t.Error("community agent in the table")
	}

	// Claude Code's local install is found without PATH.
	t.Setenv("PATH", t.TempDir())
	home := t.TempDir()
	cc, _ := harnessFor("claude-code")
	getenv := func(k string) string { return map[string]string{"HOME": home}[k] }
	if cc.find(getenv) != "" {
		t.Error("found without an install")
	}
	local := filepath.Join(home, ".claude", "local", "claude")
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if cc.find(getenv) != local {
		t.Error("~/.claude/local/claude not found")
	}
}

func TestEditors(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, n := range []string{"vim", "code", "myedit"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := map[string]string{"EDITOR": "myedit -w"}
	got := editorCandidates(func(k string) string { return env[k] })
	if len(got) < 3 || !slices.Equal(got[:3], []string{"myedit", "code", "vim"}) {
		t.Errorf("candidates %q", got)
	}
	if defaultEditor(got) != "code" || defaultEditor([]string{"vim"}) != editorNone {
		t.Error("default editor")
	}
	if isGUIEditor("vim") || !isGUIEditor("code") || !isGUIEditor("open -a Zed") {
		t.Error("GUI editors")
	}
	var errb strings.Builder
	(&ctx{Env: Env{Stderr: &errb}}).openEditor("vim", t.TempDir()) // a terminal editor is not started
	if errb.Len() != 0 {
		t.Error(errb.String())
	}
}

// claudeJSONFixture is ~/.claude.json as Claude Code writes it (JSON.stringify(v, null, 2)).
const claudeJSONFixture = `{
  "numStartups": 42,
  "theme": "dark",
  "projects": {
    "/home/bob/other": {
      "allowedTools": [],
      "hasTrustDialogAccepted": true,
      "lastCost": 0.5
    },
    "/home/bob/Katalog/ktlg.dev/bob/workspaces/go-practice": {
      "allowedTools": [
        "Bash(ls:*)"
      ],
      "hasTrustDialogAccepted": false
    }
  },
  "userID": "abc<&>",
  "oauthAccount": {
    "emailAddress": "bob@example.org"
  }
}
`

func TestTrustClaude(t *testing.T) {
	const ws = "/home/bob/Katalog/ktlg.dev/bob/workspaces/go-practice"
	p := filepath.Join(t.TempDir(), ".claude.json")
	if err := os.WriteFile(p, []byte(claudeJSONFixture), 0o640); err != nil {
		t.Fatal(err)
	}
	if changed, err := trustClaude(p, ws); err != nil || !changed {
		t.Fatalf("%v %v", changed, err)
	}
	b, _ := os.ReadFile(p)
	if want := strings.Replace(claudeJSONFixture, `"hasTrustDialogAccepted": false`, `"hasTrustDialogAccepted": true`, 1); string(b) != want {
		t.Errorf("got\n%s\nwant\n%s", b, want)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", fi.Mode())
	}
	if changed, err := trustClaude(p, ws); err != nil || changed {
		t.Errorf("second time: %v %v", changed, err)
	}

	// A new project is appended; nothing else changes.
	if _, err := trustClaude(p, "/tmp/new"); err != nil {
		t.Fatal(err)
	}
	b2, _ := os.ReadFile(p)
	if !strings.Contains(string(b2), "    \"/tmp/new\": {\n      \"hasTrustDialogAccepted\": true\n    }\n  },\n  \"userID\": \"abc<&>\"") {
		t.Errorf("new project:\n%s", b2)
	}

	// A missing file is created with mode 0600; an invalid one is left untouched with a warning.
	home := t.TempDir()
	var errb strings.Builder
	c := &ctx{Env: Env{Stderr: &errb, Getenv: func(k string) string { return map[string]string{"HOME": home}[k] }}}
	cc, _ := harnessFor("claude-code")
	if ok, err := c.trustFolder(cc, ws); err != nil || !ok {
		t.Fatalf("missing file: %v %v", ok, err)
	}
	if fi, _ := os.Stat(filepath.Join(home, ".claude.json")); fi.Mode().Perm() != 0o600 {
		t.Errorf("new mode %v", fi.Mode())
	}
	bad := []byte(`{"projects": [1, 2`)
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), bad, 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := c.trustFolder(cc, ws); err != nil || ok || !strings.Contains(errb.String(), "left unchanged") {
		t.Errorf("invalid: %v %v %q", ok, err, errb.String())
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".claude.json")); string(b) != string(bad) {
		t.Error("invalid file changed")
	}

	// CLAUDE_CONFIG_DIR is honoured.
	cd := t.TempDir()
	c.Getenv = func(k string) string { return map[string]string{"HOME": home, "CLAUDE_CONFIG_DIR": cd}[k] }
	if ok, _ := c.trustFolder(cc, ws); !ok || !exists(filepath.Join(cd, ".claude.json")) {
		t.Error("CLAUDE_CONFIG_DIR not used")
	}
}

// allowedBy is a Claude Code Bash rule match: "Bash(x:*)" a prefix, "Bash(x)" exact.
func allowedBy(rules []any, cmd string) bool {
	for _, r := range rules {
		s, _ := r.(string)
		inner, ok := strings.CutPrefix(s, "Bash(")
		if !ok {
			continue
		}
		inner = strings.TrimSuffix(inner, ")")
		if p, ok := strings.CutSuffix(inner, ":*"); ok && (cmd == p || strings.HasPrefix(cmd, p+" ")) || inner == cmd {
			return true
		}
	}
	return false
}

func TestClaudeGrantsMerge(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, ".git", "info"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".git", "info", "exclude"), []byte("# git ls-files --others --exclude-from=.git/info/exclude"), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := `{"model": "opus", "permissions": {"allow": ["Bash(go test:*)", "Bash(git status:*)"], "deny": ["Bash(rm:*)"]}}`
	if err := os.WriteFile(filepath.Join(ws, claudeLocal), []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	cc, _ := harnessFor("claude-code")
	if f, err := writeGrants(cc, ws, "/b/ktlg.dev"); err != nil || f != claudeLocal {
		t.Fatalf("%q %v", f, err)
	}
	m := readJSON(t, filepath.Join(ws, claudeLocal))
	perms := m["permissions"].(map[string]any)
	allow := perms["allow"].([]any)
	if m["model"] != "opus" || len(perms["deny"].([]any)) != 1 || allow[0] != "Bash(go test:*)" || len(allow) != 1+len(claudeAllow) {
		t.Errorf("merged %v", m)
	}
	for cmd, want := range map[string]bool{"git push origin main": true, "git push origin v1.0.0": false, "git push": false,
		"git commit -m x": true, "git reset --hard": false, "katalog submit": true, "git pull --ff-only": true, "git pull": false} {
		if allowedBy(allow, cmd) != want {
			t.Errorf("%q allowed = %v", cmd, !want)
		}
	}
	if fi, _ := os.Stat(filepath.Join(ws, claudeLocal)); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	if f, err := writeGrants(cc, ws, "/b/ktlg.dev"); err != nil || f != "" {
		t.Errorf("second time: %q %v", f, err)
	}
	b, _ := os.ReadFile(filepath.Join(ws, ".git", "info", "exclude"))
	if strings.Count(string(b), claudeLocal) != 1 || !strings.HasPrefix(string(b), "# git ls-files --others --exclude-from=.git/info/exclude\n") {
		t.Errorf("exclude:\n%s", b)
	}
}

func TestTrustCodex(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	orig := "model = \"o3\"\n[projects.\"/home/bob/other\"]\ntrust_level = \"trusted\""
	if err := os.WriteFile(p, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	const ws = `/home/bob/K/ktlg.dev/bob/workspaces/go "x"`
	if ok, err := trustCodex(p, ws); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if ok, err := trustCodex(p, ws); err != nil || ok {
		t.Errorf("second time: %v %v", ok, err)
	}
	if ok, _ := trustCodex(p, "/home/bob/other"); ok {
		t.Error("existing project appended again")
	}
	b, _ := os.ReadFile(p)
	want := orig + "\n\n# added by katalog for " + ws + "\n[projects.\"/home/bob/K/ktlg.dev/bob/workspaces/go \\\"x\\\"\"]\ntrust_level = \"trusted\"\n"
	if string(b) != want {
		t.Errorf("got\n%s\nwant\n%s", b, want)
	}
}

func TestConfigAnswers(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, configFile), []byte(`{"formatVersion":1,"instances":{"https://x":{"baseDir":"/b","future":1}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	err := rememberInstance(dir, "https://x", time.Now, func(e *instanceConfig) {
		e.Harness, e.Editor, e.Workspace, e.Grant = "katalog/codex", "zed", "go-practice", boolPtr(false)
	})
	if err != nil {
		t.Fatal(err)
	}
	e, err := instanceSettings(dir, "https://x")
	if err != nil || e.BaseDir != "/b" || e.Harness != "katalog/codex" || e.Editor != "zed" || e.Workspace != "go-practice" || e.Grant == nil || *e.Grant {
		t.Errorf("%+v %v", e, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, configFile)); !strings.Contains(string(b), `"future": 1`) || !strings.Contains(string(b), `"grant": false`) {
		t.Errorf("config.json:\n%s", b)
	}
}
