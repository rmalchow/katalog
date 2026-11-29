package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConfigFile(t *testing.T) {
	dir := t.TempDir()
	c, err := loadConfig(dir)
	if err != nil || c.FormatVersion != 1 || len(c.Instances) != 0 {
		t.Fatalf("missing file: %+v %v", c, err)
	}

	// Fields this client does not know survive a rewrite, at both levels.
	in := `{"formatVersion":1,"future":{"x":1},"instances":{"https://www.ktlg.dev":{"baseDir":"/b","harness":"katalog/claude-code"}}}`
	if err := os.WriteFile(filepath.Join(dir, configFile), []byte(in), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := rememberBase(dir, "http://localhost:8080", "/c", time.Now); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, configFile))
	var got struct {
		FormatVersion int
		Future        map[string]int
		Instances     map[string]map[string]any
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.FormatVersion != 1 || got.Future["x"] != 1 || got.Instances["https://www.ktlg.dev"]["harness"] != "katalog/claude-code" ||
		got.Instances["https://www.ktlg.dev"]["baseDir"] != "/b" || got.Instances["http://localhost:8080"]["baseDir"] != "/c" {
		t.Errorf("rewritten:\n%s", b)
	}
	if fi, _ := os.Stat(filepath.Join(dir, configFile)); fi.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}

	for _, bad := range []string{`{"formatVersion":2,"instances":{}}`, `{`} {
		if err := os.WriteFile(filepath.Join(dir, configFile), []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := loadConfig(dir); err == nil || !strings.Contains(err.Error(), filepath.Join(dir, configFile)) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestHostDir(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.ktlg.dev":              "ktlg.dev",
		"https://www.katalog.acmealias.org": "katalog.acmealias.org",
		"http://localhost:8080":             "localhost_8080",
		"https://WWW.Example.org:8443":      "example.org_8443",
		"https://www.www.example.org":       "www.example.org",
		"https://ktlg.dev":                  "ktlg.dev",
	} {
		if got := hostDir(in); got != want {
			t.Errorf("hostDir(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveBase(t *testing.T) {
	const inst, other = "https://www.ktlg.dev", "https://www.katalog.acmealias.org"
	home, cfg := t.TempDir(), t.TempDir()
	env := map[string]string{"HOME": home, "XDG_CONFIG_HOME": filepath.Join(home, "xdg")}
	c := &ctx{Env: Env{Dir: filepath.Join(home, "cwd"), Getenv: func(k string) string { return env[k] }}}
	resolve := func(flag string, guess bool) (string, string) {
		t.Helper()
		base, from, err := c.resolveBase(cfg, inst, flag, guess)
		if err != nil {
			t.Fatal(err)
		}
		return base, from
	}
	mark := func(dir string) {
		t.Helper()
		if err := ensureBase(dir); err != nil {
			t.Fatal(err)
		}
	}
	want := func(what, gotBase, gotFrom, base, from string) {
		t.Helper()
		if gotBase != base || gotFrom != from {
			t.Errorf("%s: %q (%s), want %q (%s)", what, gotBase, gotFrom, base, from)
		}
	}

	b, f := resolve("", false)
	want("no guess", b, f, "", baseFromNowhere)
	b, f = resolve("", true)
	want("default", b, f, filepath.Join(home, "Katalog"), baseFromDefault)

	// Markers, in order: ~/Documents/Katalog, the XDG documents dir, ~/katalog, ~/Katalog.
	mark(filepath.Join(home, "Documents", "Katalog"))
	b, f = resolve("", true)
	want("documents marker", b, f, filepath.Join(home, "Documents", "Katalog"), baseFromMarker)
	if err := os.MkdirAll(env["XDG_CONFIG_HOME"], 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env["XDG_CONFIG_HOME"], "user-dirs.dirs"), []byte("# x\nXDG_DOCUMENTS_DIR=\"$HOME/Dokumente\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mark(filepath.Join(home, "Dokumente", "Katalog"))
	b, f = resolve("", true)
	want("xdg marker", b, f, filepath.Join(home, "Dokumente", "Katalog"), baseFromMarker)
	mark(filepath.Join(home, "katalog"))
	b, f = resolve("", true)
	want("lowercase marker", b, f, filepath.Join(home, "katalog"), baseFromMarker)

	// Another instance's memory beats markers; the most recently written one.
	if err := rememberBase(cfg, "https://old.example", "/old", func() time.Time { return time.Now().Add(-time.Hour) }); err != nil {
		t.Fatal(err)
	}
	if err := rememberBase(cfg, other, "/shared", time.Now); err != nil {
		t.Fatal(err)
	}
	b, f = resolve("", true)
	want("other instance", b, f, "/shared", baseFromOther)
	b, _ = resolve("", false)
	want("other instance, no guess", b, "", "", "")

	// This instance's memory, then the environment, then the flag.
	if err := rememberBase(cfg, inst, "/mine", time.Now); err != nil {
		t.Fatal(err)
	}
	b, f = resolve("", false)
	want("remembered", b, f, "/mine", baseFromConfig)
	env["KATALOG_BASE_DIR"] = "~/env"
	b, f = resolve("", false)
	want("env", b, f, filepath.Join(home, "env"), baseFromEnv)
	b, f = resolve("rel", true)
	want("flag", b, f, filepath.Join(home, "cwd", "rel"), baseFromFlag)
}

func TestEnsureLinks(t *testing.T) {
	var errb bytes.Buffer
	c := &ctx{Env: Env{Stderr: &errb}}
	l := newLayout(t.TempDir(), "https://www.ktlg.dev")
	ws := filepath.Join(l.workspaces("bob"), "go-practice")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if !inLayoutWorkspace(l, "bob", ws) || inLayoutWorkspace(l, "alice", ws) || inLayoutWorkspace(l, "bob", l.workspaces("bob")) {
		t.Error("inLayoutWorkspace")
	}
	for i, want := range []bool{true, false} { // idempotent
		created, err := c.ensureLinks(l, "bob", ws)
		if err != nil || created != want {
			t.Fatalf("run %d: created %v, %v", i, created, err)
		}
	}
	for _, n := range []string{"attempts", "katas"} {
		if got, _ := os.Readlink(filepath.Join(ws, n)); got != "../../"+n {
			t.Errorf("%s -> %q", n, got)
		}
	}
	if errb.Len() > 0 {
		t.Errorf("warnings: %s", errb.String())
	}

	// A real directory is left alone and reported.
	ws2 := filepath.Join(l.workspaces("bob"), "old")
	if err := os.MkdirAll(filepath.Join(ws2, "attempts", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ensureLinks(l, "bob", ws2); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(filepath.Join(ws2, "attempts")); err != nil || !fi.IsDir() || !exists(filepath.Join(ws2, "attempts", "x")) {
		t.Errorf("directory touched: %v", err)
	}
	if !strings.Contains(errb.String(), "attempts in "+ws2+" is a directory, not the shared folder") {
		t.Errorf("warning: %q", errb.String())
	}
	if got, _ := os.Readlink(filepath.Join(ws2, "katas")); got != "../../katas" {
		t.Errorf("katas next to a directory: %q", got)
	}
}
