package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/gitserver"
)

// TestMain lets the test binary act as the CLI when started through a symlink named progName
// (katalog, or katalog-dev under -tags katalogdev): e2e_test.go puts one on PATH so git's helper
// "!<progName> git-credential" runs this code.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == "hook" { // the real git service's hook, see e2e_real_test.go
		os.Exit(gitserver.RunHook(os.Args[2], os.Stdin, os.Stderr, os.Getenv, nil))
	}
	if filepath.Base(os.Args[0]) == progName {
		os.Exit(Main(os.Args[1:], OS()))
	}
	os.Exit(m.Run())
}

func TestVersionStamped(t *testing.T) {
	old := version
	version = "dev-20261125T101200-a1b2c3d"
	t.Cleanup(func() { version = old })
	if out, _, code := run(t, Env{}, "version"); code != 0 || out != progName+" dev-20261125T101200-a1b2c3d\n" {
		t.Errorf("exit %d: %q", code, out)
	}
}

func TestVersionCheck(t *testing.T) {
	old := version
	version = "v0.3.0"
	t.Cleanup(func() { version = old })
	var served atomic.Value
	served.Store(`{"name":"Katalog","cliVersion":"v0.4.0","installScript":"BASE/install.sh"}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/instance" || r.Header.Get("Authorization") != "" {
			t.Errorf("request %s %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, strings.ReplaceAll(served.Load().(string), "BASE", "http://"+r.Host))
	}))
	t.Cleanup(srv.Close)
	env := Env{Getenv: func(k string) string { return map[string]string{"KATALOG_INSTANCE": srv.URL}[k] }}

	out, errOut, code := run(t, env, "version", "--check")
	if code != 0 || out != progName+" v0.3.0\n"+wantNote(srv.URL, "v0.4.0")+"\n" {
		t.Errorf("exit %d: %q %s", code, out, errOut)
	}
	out, _, _ = run(t, env, "version", "--check", "--json")
	if want := `{"instance":{"cliVersion":"v0.4.0","url":"` + srv.URL + `"},"version":"v0.3.0"}` + "\n"; out != want {
		t.Errorf("json %q, want %q", out, want)
	}

	served.Store(`{"cliVersion":null,"installScript":null}`)
	if out, _, _ = run(t, env, "version", "--check", "--json"); !strings.Contains(out, `"cliVersion":null`) {
		t.Errorf("null cliVersion: %q", out)
	}

	// No instance known: no usage error, just the version.
	out, errOut, code = run(t, Env{Getenv: func(string) string { return "" }}, "version", "--check", "--json")
	if code != 0 || out != `{"instance":null,"version":"v0.3.0"}`+"\n" {
		t.Errorf("no instance: exit %d %q %s", code, out, errOut)
	}
}
