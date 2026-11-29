package downloads

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const (
	instA = "https://www.katalog.acmealias.org"
	instB = "http://localhost:8280"
)

// stubKatalog answers version like the CLI and records every other call.
const stubKatalog = `#!/bin/sh
if [ "$1" = version ]; then echo "katalog v0.3.0"; exit 0; fi
echo "$0 $* cfg=$KATALOG_CONFIG_DIR" >> "$KATALOG_TEST_LOG"
`

// urig is one uninstaller run against a throwaway HOME: a shim PATH with real git, grep and file
// tools, a global git config in HOME (GIT_CONFIG_GLOBAL), and katalog stubs in the install
// directory and in a second directory on PATH (an old "go install").
type urig struct {
	t                       *testing.T
	shims, home, bin, gobin string
	cfg, gitconfig, log     string
	script                  []byte
	env                     map[string]string
}

func newURig(t *testing.T) *urig {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	home := t.TempDir()
	r := &urig{t: t, shims: t.TempDir(), home: home, bin: filepath.Join(home, ".local", "bin"), gobin: filepath.Join(home, "go", "bin"),
		cfg: filepath.Join(home, ".config", "katalog"), gitconfig: filepath.Join(home, ".gitconfig"), log: filepath.Join(t.TempDir(), "calls.log"),
		env: map[string]string{}}
	var err error
	if r.script, err = RenderUninstall(testURL, "katalog"); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"git", "grep", "mktemp", "cat", "rm", "rmdir"} {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Skip("no " + tool)
		}
		if err := os.Symlink(p, filepath.Join(r.shims, tool)); err != nil {
			t.Fatal(err)
		}
	}
	r.file(filepath.Join(r.shims, "uname"), "#!/bin/sh\necho \"${FAKE_UNAME_S:-Linux}\"\n", 0o755)
	r.file(filepath.Join(r.bin, "katalog"), stubKatalog, 0o755)
	r.file(filepath.Join(r.gobin, "katalog"), stubKatalog, 0o755)

	// What install.sh and katalog setup leave behind.
	r.credentials(r.cfg)
	r.config(r.cfg, filepath.Join(home, "Katalog"))
	r.file(filepath.Join(home, ".codex", "config.toml"), codexBefore(home), 0o600)
	r.file(filepath.Join(home, ".claude.json"), claudeJSON, 0o600)
	r.gitSet("user.name", "Bob")
	r.gitSet("credential.https://github.com.helper", "store")
	for _, o := range []string{instA, instB} { // what (*ctx).globalHelper writes
		r.gitSet("--replace-all", "credential."+o+".helper", "")
		r.gitSet("--add", "credential."+o+".helper", "!katalog git-credential")
	}
	r.file(filepath.Join(home, ".bashrc"), "alias ll='ls -l'\nexport PATH=\"$HOME/.local/bin:$PATH\" # added by the Katalog installer\nexport EDITOR=vi\n", 0o644)
	r.file(filepath.Join(home, ".config", "fish", "conf.d", "katalog.fish"), "fish_add_path \"$HOME/.local/bin\" # added by the Katalog installer\n", 0o644)
	return r
}

func (r *urig) file(p, body string, mode os.FileMode) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		r.t.Fatal(err)
	}
}

// credentials writes dir/credentials.json the way the CLI does (json.MarshalIndent, two spaces).
func (r *urig) credentials(dir string) {
	r.t.Helper()
	e := map[string]any{"handle": "bob", "kind": "oauth", "accessToken": "a", "refreshToken": "r"}
	b, err := json.MarshalIndent(map[string]any{"formatVersion": 1, "current": instA, "instances": map[string]any{instA: e, instB: e}}, "", "  ")
	if err != nil {
		r.t.Fatal(err)
	}
	r.file(filepath.Join(dir, "credentials.json"), string(b)+"\n", 0o600)
}

// config writes dir/config.json the way the CLI does, with base as both instances' base.
func (r *urig) config(dir, base string) {
	r.t.Helper()
	e := map[string]any{"baseDir": base, "harness": "katalog/codex", "grant": true, "updatedAt": "2026-11-29T10:00:00Z"}
	b, err := json.MarshalIndent(map[string]any{"formatVersion": 1, "instances": map[string]any{instA: e, instB: e}}, "", "  ")
	if err != nil {
		r.t.Fatal(err)
	}
	r.file(filepath.Join(dir, "config.json"), string(b)+"\n", 0o644)
}

const claudeJSON = `{"projects": {"/home/bob/Katalog/katalog.acmealias.org/bob/workspaces/go": {"hasTrustDialogAccepted": true}}}` + "\n"

// codexEntry is a trusted-project entry as the client called name appends it (cli trustCodex).
func codexEntry(name, ws string) string {
	return "\n# added by " + name + " for " + ws + "\n[projects.\"" + ws + "\"]\ntrust_level = \"trusted\"\n"
}

// codexBefore is a Codex config.toml with the user's own lines, two entries of katalog and one
// of katalog-dev; codexAfter is what remains of it after katalog's uninstall.
func codexBefore(home string) string {
	return codexAfter(home)[:len(codexUser)] + codexEntry("katalog", filepath.Join(home, "Katalog", "katalog.acmealias.org", "bob", "workspaces", "go")) +
		codexEntry("katalog-dev", filepath.Join(home, "Katalog", "localhost_8280", "bob", "workspaces", "go")) +
		codexEntry("katalog", filepath.Join(home, "Katalog", "katalog.acmealias.org", "bob", "workspaces", "rust"))
}

const codexUser = "model = \"o3\"\n\n[projects.\"/home/bob/own\"]\ntrust_level = \"trusted\"\n"

func codexAfter(home string) string {
	return codexUser + codexEntry("katalog-dev", filepath.Join(home, "Katalog", "localhost_8280", "bob", "workspaces", "go"))
}

func (r *urig) codex() string {
	b, _ := os.ReadFile(filepath.Join(r.home, ".codex", "config.toml"))
	return string(b)
}

func (r *urig) environ() []string {
	env := []string{"PATH=" + r.shims + ":" + r.gobin, "HOME=" + r.home, "GIT_CONFIG_GLOBAL=" + r.gitconfig, "GIT_CONFIG_NOSYSTEM=1",
		"KATALOG_TEST_LOG=" + r.log, "SHELL=/bin/bash"}
	for k, v := range r.env {
		env = append(env, k+"="+v)
	}
	return env
}

func (r *urig) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Env = r.environ()
	out, _ := cmd.Output() // --get-all and --list exit 1 when there is nothing
	return string(out)
}

func (r *urig) gitSet(args ...string) {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"config", "--global"}, args...)...)
	cmd.Env = r.environ()
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git config %v: %v %s", args, err, out)
	}
}

// run feeds the script to `sh -s -- args` on stdin, as curl | sh does, with no terminal.
func (r *urig) run(script []byte, args ...string) (string, int) {
	r.t.Helper()
	sh, _ := exec.LookPath("sh")
	cmd := exec.Command(sh, append([]string{"-s", "--"}, args...)...)
	cmd.Stdin = strings.NewReader(string(script))
	cmd.Env = r.environ()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		r.t.Fatal(err)
	}
	return string(out), code
}

func (r *urig) calls() string {
	b, _ := os.ReadFile(r.log)
	return string(b)
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func (r *urig) bashrc() string {
	b, _ := os.ReadFile(filepath.Join(r.home, ".bashrc"))
	return string(b)
}

// untouched checks that a dry run or --keep-config left logins, git and shell files alone.
func (r *urig) untouched(out string) {
	r.t.Helper()
	if !exists(filepath.Join(r.cfg, "credentials.json")) {
		r.t.Errorf("credentials removed: %s", out)
	}
	if g := r.git("config", "--global", "--get-all", "credential."+instA+".helper"); !strings.Contains(g, "!katalog git-credential") {
		r.t.Errorf("git helper removed: %q", g)
	}
	if !strings.Contains(r.bashrc(), "Katalog installer") || !exists(filepath.Join(r.home, ".config", "fish", "conf.d", "katalog.fish")) {
		r.t.Errorf("PATH lines removed: %s", out)
	}
	if !exists(filepath.Join(r.cfg, "config.json")) || r.codex() != codexBefore(r.home) {
		r.t.Errorf("config.json or Codex entries removed: %s", out)
	}
}

func TestUninstallEndpoint(t *testing.T) {
	rec := serve(t, t.TempDir(), "GET", "/uninstall.sh") // no build: still served
	body, h := rec.Body.String(), rec.Header()
	if rec.Code != 200 || h.Get("Content-Type") != "text/plain; charset=utf-8" || h.Get("Cache-Control") != "no-cache" {
		t.Fatalf("%d %v", rec.Code, h)
	}
	if !strings.Contains(body, "instance='"+testURL+"'") || !strings.HasSuffix(body, "\nmain \"$@\"\n") {
		t.Fatalf("body: %s", body)
	}
	if _, err := RenderUninstall("https://x'; rm -rf /", "katalog"); err == nil {
		t.Fatal("quote accepted")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	p := filepath.Join(t.TempDir(), "uninstall.sh")
	write(t, p, body)
	if out, err := exec.Command("sh", "-n", p).CombinedOutput(); err != nil {
		t.Fatalf("sh -n: %v %s", err, out)
	}
	if _, err := RenderUninstall(testURL, "evil"); err == nil {
		t.Fatal("bad name accepted")
	}
	// With a dev build current, the endpoint renders the katalog-dev uninstaller.
	dir, _ := release(t, testVersion)
	if b := serve(t, dir, "GET", "/uninstall.sh").Body.String(); !strings.Contains(b, "name='katalog-dev'") || !strings.Contains(b, "other='katalog'") {
		t.Fatalf("dev uninstaller: %s", b[:200])
	}
	if rec := serve(t, "", http.MethodPost, "/uninstall.sh"); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST %d", rec.Code)
	}
}

func TestUninstallAll(t *testing.T) {
	r := newURig(t)
	out, code := r.run(r.script)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	calls := r.calls()
	for _, inst := range []string{instA, instB} {
		if !strings.Contains(calls, "logout --instance "+inst+" cfg="+r.cfg+"\n") {
			t.Errorf("no logout of %s: %q", inst, calls)
		}
	}
	if g := r.git("config", "--global", "--list"); strings.Contains(g, "katalog") || strings.Contains(g, instA) || strings.Contains(g, instB) ||
		!strings.Contains(g, "user.name=Bob") || !strings.Contains(g, "credential.https://github.com.helper=store") {
		t.Errorf("global git config: %q", g)
	}
	if b := r.bashrc(); b != "alias ll='ls -l'\nexport EDITOR=vi\n" {
		t.Errorf(".bashrc: %q", b)
	}
	for _, p := range []string{filepath.Join(r.home, ".config", "fish", "conf.d", "katalog.fish"), r.cfg, filepath.Join(r.bin, "katalog"), filepath.Join(r.gobin, "katalog")} {
		if exists(p) {
			t.Errorf("%s still exists", p)
		}
	}
	if c := r.codex(); c != codexAfter(r.home) {
		t.Errorf("codex config.toml:\n%s", c)
	}
	if b, _ := os.ReadFile(filepath.Join(r.home, ".claude.json")); string(b) != claudeJSON {
		t.Errorf(".claude.json changed: %s", b)
	}
	for _, want := range []string{"Your work in " + filepath.Join(r.home, "Katalog") + " was not touched.", "trusted project " + filepath.Join(r.home, "Katalog", "katalog.acmealias.org", "bob", "workspaces", "rust"), "Done."} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q: %s", want, out)
		}
	}
	// A second run finds nothing left and still succeeds.
	out, code = r.run(r.script)
	if code != 0 || !strings.Contains(out, "No katalog binary found") || !strings.Contains(out, "not logged in anywhere") {
		t.Fatalf("second run %d: %s", code, out)
	}
}

func TestUninstallDryRun(t *testing.T) {
	r := newURig(t)
	out, code := r.run(r.script, "--dry-run")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if c := r.calls(); c != "" {
		t.Errorf("ran %q", c)
	}
	r.untouched(out)
	if !exists(filepath.Join(r.bin, "katalog")) || !exists(filepath.Join(r.gobin, "katalog")) {
		t.Errorf("binary removed: %s", out)
	}
	for _, want := range []string{"Would run katalog logout --instance " + instA, "Would remove credential." + instB + ".helper",
		"Would remove the line(s) above from " + filepath.Join(r.home, ".bashrc"), "Would remove " + filepath.Join(r.bin, "katalog"),
		"Would remove the entries above from " + filepath.Join(r.home, ".codex", "config.toml"), "Would remove " + filepath.Join(r.cfg, "config.json"),
		"Your work in " + filepath.Join(r.home, "Katalog") + " was not touched."} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q: %s", want, out)
		}
	}
}

func TestUninstallKeepConfig(t *testing.T) {
	r := newURig(t)
	out, code := r.run(r.script, "--keep-config")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if c := r.calls(); c != "" {
		t.Errorf("ran %q", c)
	}
	r.untouched(out)
	if exists(filepath.Join(r.bin, "katalog")) || exists(filepath.Join(r.gobin, "katalog")) {
		t.Errorf("binary kept: %s", out)
	}
}

// KATALOG_CONFIG_DIR may point at a shared directory: only the CLI's own files go.
func TestUninstallConfigDirKept(t *testing.T) {
	r := newURig(t)
	shared := filepath.Join(r.home, "shared")
	r.credentials(shared)
	r.config(shared, filepath.Join(r.home, "work"))
	r.file(filepath.Join(shared, "notes.txt"), "mine\n", 0o644)
	r.env["KATALOG_CONFIG_DIR"] = shared
	out, code := r.run(r.script)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if !strings.Contains(r.calls(), "cfg="+shared+"\n") || exists(filepath.Join(shared, "credentials.json")) || exists(filepath.Join(shared, "config.json")) ||
		!exists(filepath.Join(shared, "notes.txt")) || !strings.Contains(out, "Your work in "+filepath.Join(r.home, "work")+" was not touched.") {
		t.Fatalf("calls %q: %s", r.calls(), out)
	}
	if !strings.Contains(out, "Kept "+shared) {
		t.Errorf("output: %s", out)
	}
}

func TestUninstallDarwinConfigDir(t *testing.T) {
	r := newURig(t)
	mac := filepath.Join(r.home, "Library", "Application Support", "katalog")
	r.credentials(mac)
	r.env["FAKE_UNAME_S"] = "Darwin"
	out, code := r.run(r.script)
	if code != 0 || !strings.Contains(r.calls(), "cfg="+mac+"\n") || exists(mac) {
		t.Fatalf("exit %d calls %q: %s", code, r.calls(), out)
	}
}

func TestUninstallXDGConfigHome(t *testing.T) {
	r := newURig(t)
	xdg := filepath.Join(r.home, "xdg")
	r.credentials(filepath.Join(xdg, "katalog"))
	r.env["XDG_CONFIG_HOME"] = xdg
	out, code := r.run(r.script)
	if code != 0 || !strings.Contains(r.calls(), "cfg="+filepath.Join(xdg, "katalog")+"\n") || exists(filepath.Join(xdg, "katalog")) {
		t.Fatalf("exit %d calls %q: %s", code, r.calls(), out)
	}
}

func TestUninstallTruncatedAndUsage(t *testing.T) {
	r := newURig(t)
	s := strings.TrimRight(string(r.script), "\n")
	s = s[:strings.LastIndex(s, "\n")+1] // drop `main "$@"`
	if out, code := r.run([]byte(s)); code != 0 || strings.TrimSpace(out) != "" {
		t.Fatalf("truncated: exit %d: %s", code, out)
	}
	if out, code := r.run(r.script, "--force"); code != 2 || !strings.Contains(out, "usage:") {
		t.Fatalf("unknown flag: exit %d: %s", code, out)
	}
	r.untouched("")
	if !exists(filepath.Join(r.bin, "katalog")) {
		t.Fatal("binary removed")
	}
}

// Offline or a gone instance: logout fails, the script goes on and the login file still goes.
func TestUninstallLogoutFails(t *testing.T) {
	r := newURig(t)
	r.file(filepath.Join(r.bin, "katalog"), stubKatalog+"exit 1\n", 0o755)
	out, code := r.run(r.script)
	if code != 0 || strings.Count(r.calls(), "logout") != 2 || exists(r.cfg) || !strings.Contains(out, "logging out of "+instA+" failed") {
		t.Fatalf("exit %d calls %q: %s", code, r.calls(), out)
	}
}

// The dev stack's uninstaller removes katalog-dev, its configuration and its helper entries only;
// the official katalog, its logins, its helper and the shared PATH line stay.
func TestUninstallDevOnly(t *testing.T) {
	r := newURig(t)
	devCfg := filepath.Join(r.home, ".config", "katalog-dev")
	r.credentials(devCfg)
	r.file(filepath.Join(r.bin, "katalog-dev"), strings.Replace(stubKatalog, `"katalog v0.3.0"`, `"katalog-dev dev-20261201T140512-a1b2c3d"`, 1), 0o755)
	r.gitSet("--replace-all", "credential."+instB+".helper", "")
	r.gitSet("--add", "credential."+instB+".helper", "!katalog-dev git-credential")
	var err error
	if r.script, err = RenderUninstall(testURL, "katalog-dev"); err != nil {
		t.Fatal(err)
	}
	out, code := r.run(r.script)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if c := r.calls(); !strings.Contains(c, "katalog-dev logout --instance "+instA+" cfg="+devCfg+"\n") || strings.Contains(c, "/katalog logout") {
		t.Errorf("calls %q", c)
	}
	if exists(filepath.Join(r.bin, "katalog-dev")) || exists(devCfg) {
		t.Errorf("katalog-dev left: %s", out)
	}
	if g := r.git("config", "--global", "--list"); strings.Contains(g, "katalog-dev") || !strings.Contains(g, "credential."+instA+".helper=!katalog git-credential") {
		t.Errorf("global git config: %q", g)
	}
	if !exists(filepath.Join(r.bin, "katalog")) || !exists(filepath.Join(r.cfg, "credentials.json")) || !strings.Contains(r.bashrc(), "Katalog installer") {
		t.Errorf("official CLI touched: %s", out)
	}
	if !strings.Contains(out, "Kept the installer's PATH line: katalog is still installed") {
		t.Errorf("output: %s", out)
	}
	want := strings.Replace(codexBefore(r.home), codexEntry("katalog-dev", filepath.Join(r.home, "Katalog", "localhost_8280", "bob", "workspaces", "go")), "", 1)
	if c := r.codex(); c != want {
		t.Errorf("codex config.toml:\n%s\nwant:\n%s", c, want)
	}
}

// Codex entries: CODEX_HOME is followed, an entry changed since setup wrote it is kept and
// reported, a file without entries is not rewritten, and nothing but marked entries goes.
func TestUninstallCodex(t *testing.T) {
	r := newURig(t)
	ch := filepath.Join(r.home, "codex-home")
	r.env["CODEX_HOME"] = ch
	changed := "# added by katalog for /w/changed\n[projects.\"/w/changed\"]\ntrust_level = \"untrusted\"\n"
	before := "# added by katalog for /w/first\n[projects.\"/w/first\"]\ntrust_level = \"trusted\"\n\n" + changed + codexEntry("katalog", "/w/last") + "\n\n# trailing comment"
	r.file(filepath.Join(ch, "config.toml"), before, 0o600)
	out, code := r.run(r.script)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(ch, "config.toml")); string(b) != "\n"+changed+"\n\n# trailing comment\n" {
		t.Errorf("config.toml: %q", b)
	}
	if !strings.Contains(out, "kept the entry for /w/changed") || r.codex() != codexBefore(r.home) {
		t.Errorf("output: %s", out)
	}
	// No entries: reported, file unchanged.
	out, code = r.run(r.script)
	if code != 0 || !strings.Contains(out, "kept the entry for /w/changed") {
		t.Fatalf("second run %d: %s", code, out)
	}
}
