package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"slices"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		args     []string
		pos      []string
		language string
		json     bool
	}{
		{[]string{"go", "channels", "--language", "go"}, []string{"go", "channels"}, "go", false},
		{[]string{"--language", "go", "go", "channels"}, []string{"go", "channels"}, "go", false},
		{[]string{"go", "--language=go", "--json", "channels"}, []string{"go", "channels"}, "go", true},
		{[]string{"--", "--weird"}, []string{"--weird"}, "", false},
		{[]string{"a", "--", "--language", "x"}, []string{"a", "--language", "x"}, "", false},
		{nil, nil, "", false},
	}
	for _, tc := range cases {
		c := &ctx{}
		fs := newFlags(c, "search")
		language := fs.String("language", "", "")
		pos, err := parseArgs(fs, tc.args)
		if err != nil || !slices.Equal(pos, tc.pos) || *language != tc.language || c.json != tc.json {
			t.Errorf("%q: got %q language=%q json=%v err=%v", tc.args, pos, *language, c.json, err)
		}
	}

	var e *Error
	if _, err := parseArgs(newFlags(&ctx{}, "x"), []string{"a", "--bogus"}); !errors.As(err, &e) || e.Exit != 2 || e.Code != "usage" {
		t.Errorf("unknown flag: %v", err)
	}
	if _, err := parseArgs(newFlags(&ctx{}, "x"), []string{"a", "--help"}); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("--help: %v", err)
	}
}

func TestParseKataRef(t *testing.T) {
	t.Parallel()
	o, n, v, err := parseKataRef("alice/go-worker-pool@v1.0.0")
	if err != nil || o != "alice" || n != "go-worker-pool" || v != "v1.0.0" {
		t.Errorf("got %q %q %q %v", o, n, v, err)
	}
	if _, _, v, err := parseKataRef("katalog/go-worker-pool"); err != nil || v != "" {
		t.Errorf("no version: %q %v", v, err)
	}
	for _, bad := range []string{"Alice/x", "a/b@1.0", "a/b@v01.0.0", "a", "a/b/c", "a/-b", "/b", "a/b@", "a/" + strings.Repeat("x", 101)} {
		var e *Error
		if _, _, _, err := parseKataRef(bad); !errors.As(err, &e) || e.Exit != 2 {
			t.Errorf("%q: want usage error, got %v", bad, err)
		}
	}
}

func TestMultiFlag(t *testing.T) {
	t.Parallel()
	var m multiFlag
	fs := newFlags(&ctx{}, "x")
	fs.Var(&m, "met", "")
	if _, err := parseArgs(fs, []string{"--met", "a", "--met=b"}); err != nil || !slices.Equal(m, multiFlag{"a", "b"}) {
		t.Errorf("got %q %v", m, err)
	}
}

func TestDispatch(t *testing.T) {
	commands["test-fail"] = command{usage: "<thing>\tfail on purpose", run: func(c *ctx, args []string) error {
		fs := newFlags(c, "test-fail")
		fs.Bool("loud", false, "be loud")
		if _, err := parseArgs(fs, args); err != nil {
			return err
		}
		return failErr("already_submitted", "already there").withHint("commit first")
	}}
	commands["grp sub"] = command{usage: "\ta sub-command", run: func(c *ctx, args []string) error {
		_, err := parseArgs(newFlags(c, "grp sub"), args)
		return err
	}}
	t.Cleanup(func() { delete(commands, "test-fail"); delete(commands, "grp sub") })

	cases := []struct {
		args               []string
		code               int
		stdout, stderr     string // substrings
		noStdout, noStderr bool
	}{
		{args: []string{"frobnicate"}, code: 2, stderr: "usage: " + progName + " <command>", noStdout: true},
		{args: []string{"test-fail", "--help"}, code: 0, stdout: "-loud", noStderr: true},
		{args: []string{"help", "test-fail"}, code: 0, stdout: "usage: " + progName + " test-fail <thing> [flags]"},
		{args: []string{"test-fail", "--nope"}, code: 2, stderr: "-loud", noStdout: true},
		{args: []string{"test-fail"}, code: 1, stderr: "katalog: already there\nhint: commit first\n", noStdout: true},
		{args: []string{"--json", "test-fail"}, code: 2, stderr: "put flags after the command", stdout: `"code":"usage"`},
		{args: nil, code: 0, stdout: "test-fail"},
		{args: []string{"grp"}, code: 2, stderr: "grp sub"},
		{args: []string{"grp", "--help"}, code: 0, stdout: "grp sub"},
		{args: []string{"grp", "sub"}, code: 0},
		{args: []string{"grp", "nope"}, code: 2, stderr: `unknown command "grp nope"`},
		{args: []string{"version"}, code: 0, stdout: progName + " dev\n"},
		{args: []string{"version", "--json"}, code: 0, stdout: `{"version":"dev"}` + "\n"},
	}
	for _, tc := range cases {
		stdout, stderr, code := run(t, Env{}, tc.args...)
		if code != tc.code || !strings.Contains(stdout, tc.stdout) || !strings.Contains(stderr, tc.stderr) ||
			(tc.noStdout && stdout != "") || (tc.noStderr && stderr != "") {
			t.Errorf("%q: code %d\nstdout: %s\nstderr: %s", tc.args, code, stdout, stderr)
		}
	}

	// --json error envelope: one value on stdout, with the HTTP status when there was one.
	commands["test-fail"] = command{run: func(c *ctx, args []string) error {
		if _, err := parseArgs(newFlags(c, "test-fail"), args); err != nil {
			return err
		}
		e := failErr("already_submitted", "already there")
		e.Status = 409
		return e
	}}
	stdout, _, code := run(t, Env{}, "test-fail", "--json")
	var got map[string]map[string]any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil || code != 1 || len(got) != 1 ||
		got["error"]["code"] != "already_submitted" || got["error"]["message"] != "already there" || got["error"]["status"] != 409.0 {
		t.Errorf("envelope: code %d %q %v", code, stdout, err)
	}
}

// The command listing ends with the uninstall command of the instance the CLI would use.
func TestHelpUninstall(t *testing.T) {
	t.Parallel()
	env := Env{Getenv: func(k string) string {
		return map[string]string{"KATALOG_INSTANCE": "https://www.katalog.acmealias.org"}[k]
	}}
	stdout, _, code := run(t, env, "help")
	if code != 0 || !strings.Contains(stdout, "curl -fsSL https://www.katalog.acmealias.org/uninstall.sh | sh") {
		t.Fatalf("code %d: %s", code, stdout)
	}
	stdout, _, _ = run(t, Env{Getenv: func(string) string { return "" }}, "help")
	if !strings.Contains(stdout, "curl -fsSL <instance>/uninstall.sh | sh") {
		t.Fatalf("no instance: %s", stdout)
	}
	if stdout, stderr, _ := run(t, env, "kata"); !strings.Contains(stdout+stderr, "kata init") || strings.Contains(stdout+stderr, "uninstall") {
		t.Fatalf("group listing: %s%s", stdout, stderr)
	}
}
