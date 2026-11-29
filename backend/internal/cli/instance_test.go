package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeInstance(t *testing.T) {
	t.Parallel()
	ok := map[string]string{
		"katalog.acmealias.org":          "https://katalog.acmealias.org",
		"https://katalog.acmealias.org/": "https://katalog.acmealias.org",
		"http://127.0.0.1:8080":          "http://127.0.0.1:8080",
		"http://localhost:3000/":         "http://localhost:3000",
		"http://[::1]:8080":              "http://[::1]:8080",
	}
	for in, want := range ok {
		if got, err := normalizeInstance(in); err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"http://example.org", "https://example.org/api", "https://example.org/?a=b", "ftp://example.org", ""} {
		if got, err := normalizeInstance(in); err == nil {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}

func writeWS(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".katalog"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".katalog", "workspace.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInstanceOrder(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeWS(t, root, `{"formatVersion":1,"instanceUrl":"ws.example.org","workspace":"a/b"}`)
	deep := filepath.Join(root, "attempts", "x", "sub", "dir")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	c := &ctx{Env: Env{Dir: deep, Getenv: func(k string) string { return env[k] }}}
	step := func(want string) {
		t.Helper()
		if got, err := c.instance("cur.example.org"); err != nil || got != want {
			t.Fatalf("got %q, %v; want %q", got, err, want)
		}
	}
	c.instanceFlag, env["KATALOG_INSTANCE"] = "flag.example.org", "env.example.org"
	step("https://flag.example.org")
	c.instanceFlag = ""
	step("https://env.example.org")
	delete(env, "KATALOG_INSTANCE")
	step("https://ws.example.org")
	c.Dir = t.TempDir()
	step("https://cur.example.org")
	if _, err := c.instance(""); err == nil || err.(*Error).Exit != 2 || err.(*Error).Code != "no_instance" {
		t.Fatalf("want no_instance exit 2, got %v", err)
	}
}

func TestFindWorkspaceBroken(t *testing.T) {
	t.Parallel()
	for _, body := range []string{`{`, `{"formatVersion":2,"instanceUrl":"x"}`, `{"formatVersion":1}`} {
		d := t.TempDir()
		writeWS(t, d, body)
		_, _, err := findWorkspace(d)
		if e, ok := err.(*Error); !ok || e.Exit != 1 {
			t.Errorf("%s: want exit 1, got %v", body, err)
		}
	}
	if root, ws, err := findWorkspace(t.TempDir()); root != "" || ws != nil || err != nil {
		t.Errorf("none: %q %v %v", root, ws, err)
	}
}
