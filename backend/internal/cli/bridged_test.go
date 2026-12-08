package cli

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// publicURL is the instance in the bridged tests: never dialled, every request goes to the bridge.
const publicURL = "https://www.katalog.test"

// fakeBridge stands in for the relay's auth bridge (workbench-relay design.md Decision 5): it adds
// the access token to /api/ (Bearer) and /git/ (Basic) requests and forwards them to f. Guest
// requests carrying credentials are recorded; expired makes it answer 401 session_expired.
type fakeBridge struct {
	*httptest.Server
	expired  atomic.Bool
	mu       sync.Mutex
	withAuth []string // "METHOD path" of guest requests that carried Authorization
	paths    []string // every guest request path
}

func newFakeBridge(t *testing.T, f *fakeAPI) *fakeBridge {
	t.Helper()
	target, _ := url.Parse(f.URL)
	proxy := httputil.NewSingleHostReverseProxy(target)
	b := &fakeBridge{}
	b.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		b.paths = append(b.paths, r.URL.Path)
		if r.Header.Get("Authorization") != "" {
			b.withAuth = append(b.withAuth, r.Method+" "+r.URL.Path)
		}
		b.mu.Unlock()
		if b.expired.Load() {
			fakeErr(w, 401, "session_expired", "the session in the browser ended")
			return
		}
		f.mu.Lock()
		tok := f.access
		f.mu.Unlock()
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/"):
			r.Header.Set("Authorization", "Bearer "+tok)
		case strings.HasPrefix(r.URL.Path, "/git/"):
			r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("katalog:"+tok)))
		default:
			http.NotFound(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(b.Close)
	return b
}

// bridgedFixture is setupFixture with the machine's environment: KATALOG_INSTANCE public,
// KATALOG_BRIDGE the fake bridge, KATALOG_BASE_DIR a fresh folder, no credentials file.
func bridgedFixture(t *testing.T) (f *fakeAPI, b *fakeBridge, cfg, gitconfig, base string) {
	t.Helper()
	f, cfg, gitconfig = setupFixture(t)
	f.public = publicURL
	b = newFakeBridge(t, f)
	base = t.TempDir()
	t.Setenv("KATALOG_INSTANCE", publicURL)
	t.Setenv("KATALOG_BRIDGE", b.URL+"/")
	t.Setenv("KATALOG_BASE_DIR", base)
	if err := os.WriteFile(gitconfig, []byte("[user]\n\tname = T\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return f, b, cfg, gitconfig, base
}

func TestBridgedEnv(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"":                            "",
		"http://katalog.internal":     "http://katalog.internal",
		"http://Katalog.Internal/":    "http://katalog.internal",
		"https://relay.example/b/":    "https://relay.example/b",
		"katalog.internal":            "error",
		"ftp://katalog.internal":      "error",
		"http://u:p@katalog.internal": "error",
		"http://katalog.internal/?x":  "error",
	} {
		got, err := bridgeEnv(func(string) string { return raw })
		if want == "error" {
			if err == nil || !strings.Contains(err.Error(), "KATALOG_BRIDGE") {
				t.Errorf("%q: err %v", raw, err)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", raw, got, err, want)
		}
	}
}

func TestBridgedInvalid(t *testing.T) {
	t.Setenv("KATALOG_BRIDGE", "katalog.internal")
	_, errOut, code := run(t, Env{}, "whoami")
	if code != 2 || !strings.Contains(errOut, "KATALOG_BRIDGE") {
		t.Errorf("exit %d\n%s", code, errOut)
	}
}

// TestBridged walks the machine's flow: setup, start, plain git commit and push, status, submit,
// the refused credential commands and an ended browser session.
func TestBridged(t *testing.T) {
	f, b, cfg, gitconfig, base := bridgedFixture(t)
	f.addWorkspace("go-practice", "Claude Code")
	f.addKata()
	home := t.TempDir()
	env := Env{Stdin: noStdin{t}, Getenv: homeEnv(home)}
	gitBefore, _ := os.ReadFile(gitconfig)
	k := func(dir string, args ...string) string {
		t.Helper()
		e := env
		e.Dir = dir
		out, errOut, code := run(t, e, args...)
		if code != 0 {
			t.Fatalf("katalog %v: exit %d\n%s%s", args, code, out, errOut)
		}
		return out
	}
	g, _ := gitCtx(t)
	host := filepath.Join(base, hostDir(publicURL), "bob")

	// whoami: the bridge's user, kind bridged.
	out := k("", "whoami")
	wantAll(t, "whoami", out, "bob (Bob Example) on "+publicURL+"\n", "token: bridged")
	var who struct {
		Token struct{ Kind string }
	}
	if err := json.Unmarshal([]byte(k("", "whoami", "--json")), &who); err != nil || who.Token.Kind != "bridged" {
		t.Errorf("whoami --json: %+v %v", who, err)
	}

	// setup as the page runs it: no login, no global git change, clone rewritten to the bridge.
	out = k("", "setup", "bob/go-practice", "--harness", "claude-code", "--grant", "--yes", "--no-start")
	wantAll(t, "setup", out, "Signed in to "+publicURL+" as bob through your browser.")
	wsClone := filepath.Join(host, "workspaces", "go-practice")
	if !exists(filepath.Join(wsClone, "README.md")) {
		t.Fatalf("workspace not cloned:\n%s", out)
	}
	wantBridgedClone(t, g, wsClone, b.URL)
	if conf, _ := loadConfig(cfg); conf.Instances[publicURL] == nil || conf.Instances[publicURL].Editor != editorNone {
		t.Errorf("config.json editor: %+v", conf.Instances[publicURL])
	}

	// start: the attempt clone in the layout, origin public, rewritten to the bridge.
	k("", "start", "katalog/go-worker-pool", "--no-editor")
	clone := filepath.Join(host, "attempts", "go-worker-pool-1")
	if !exists(filepath.Join(clone, "README.md")) {
		t.Fatalf("no clone at %s", clone)
	}
	if got := strings.TrimSpace(mustGit(t, g, clone, "config", "--get", "remote.origin.url")); got != publicURL+"/git/bob/go-worker-pool-1.git" {
		t.Errorf("origin %q", got)
	}
	wantBridgedClone(t, g, clone, b.URL)

	// The agent's plain git: commit and push origin main without the CLI.
	if err := os.WriteFile(filepath.Join(clone, "pool.txt"), []byte("pool\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, g, clone, "add", ".")
	mustGit(t, g, clone, "commit", "-q", "-m", "pool")
	if _, err := g.git(clone, "push", "-q", "origin", "main"); err != nil {
		t.Fatalf("plain git push: %v", err)
	}
	head := strings.TrimSpace(mustGit(t, g, clone, "rev-parse", "HEAD"))
	if got, err := f.run(f.repo("bob", "go-worker-pool-1"), "rev-parse", "main"); err != nil || strings.TrimSpace(got) != head {
		t.Errorf("pushed main %q %v, want %s", got, err, head)
	}

	// status and submit in the clone.
	wantAll(t, "status", k(clone, "status"), "go-worker-pool-1")
	k(clone, "submit")

	// resume repairs a clone configured the laptop way into the bridged way.
	mustGit(t, g, clone, "config", "--unset-all", "url."+b.URL+"/git/.insteadOf")
	mustGit(t, g, clone, "config", "--add", "credential."+publicURL+".helper", helperValue)
	k("", "resume", "go-worker-pool-1", "--no-editor")
	wantBridgedClone(t, g, clone, b.URL)

	// git-credential answers quit=1.
	e := env
	e.Stdin = strings.NewReader("protocol=https\nhost=www.katalog.test\n\n")
	if out, _, code := run(t, e, "git-credential", "get"); code != 0 || out != "quit=1\n" {
		t.Errorf("git-credential get: exit %d %q", code, out)
	}

	// Credentials commands are refused before any effect.
	for _, cmd := range [][]string{{"login"}, {"logout"}, {"setup-git"}, {"update"}} {
		out, errOut, code := run(t, env, append(cmd, "--json")...)
		if code != 1 || !strings.Contains(out, `"code":"bridged"`) {
			t.Errorf("%v: exit %d\n%s%s", cmd, code, out, errOut)
		}
	}
	if code := f.deviceAuths; code != 0 {
		t.Errorf("device authorizations: %d", code)
	}

	// Nothing ever carried credentials, nothing was stored, the global git config is unchanged.
	b.mu.Lock()
	if len(b.withAuth) > 0 {
		t.Errorf("guest requests with Authorization: %v", b.withAuth)
	}
	if len(b.paths) == 0 {
		t.Error("no request reached the bridge")
	}
	b.mu.Unlock()
	if exists(filepath.Join(cfg, credentialsFile)) {
		t.Error("credentials.json was written")
	}
	if after, _ := os.ReadFile(gitconfig); string(after) != string(gitBefore) {
		t.Errorf("global git config changed:\n%s", after)
	}

	// The browser session ends: session_expired, exit 3.
	b.expired.Store(true)
	e = env
	e.Dir = clone
	out, errOut, code := run(t, e, "submit", "--json")
	if code != 3 || !strings.Contains(out, `"code":"session_expired"`) || !strings.Contains(errOut, "session in the browser ended") {
		t.Errorf("expired submit: exit %d\n%s%s", code, out, errOut)
	}
}

// wantBridgedClone: dir's own config rewrites the instance's /git/ to the bridge and has no
// helper entry for the instance.
func wantBridgedClone(t *testing.T, g *ctx, dir, bridge string) {
	t.Helper()
	if got := mustGit(t, g, dir, "config", "--local", "--get-all", "url."+bridge+"/git/.insteadOf"); got != publicURL+"/git/\n" {
		t.Errorf("%s: insteadOf %q", dir, got)
	}
	if got, _ := g.quietGit(dir, "config", "--local", "--get-all", "credential."+publicURL+".helper"); got != "" {
		t.Errorf("%s: helper entries %q", dir, got)
	}
}

// TestConfigureCloneUnbridged: a laptop CLI turns a bridged clone back into a helper clone.
func TestConfigureCloneUnbridged(t *testing.T) {
	g, _ := gitCtx(t)
	dir := t.TempDir()
	mustGit(t, g, dir, "init", "-q")
	mustGit(t, g, dir, "config", "url.http://katalog.internal/git/.insteadOf", publicURL+"/git/")
	mustGit(t, g, dir, "config", "--add", "url.http://other/git/.insteadOf", "https://elsewhere/git/")
	if err := g.configureClone(dir, publicURL); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, ".git", "config"))
	if strings.Contains(string(cfg), "katalog.internal") || !strings.Contains(string(cfg), "http://other/git/") || !strings.Contains(string(cfg), helperValue) {
		t.Errorf(".git/config:\n%s", cfg)
	}
}
