//go:build bridgede2e

// Bridged mode against the running development stack (workbench-bridged-cli tasks.md 4.1): a
// local reverse proxy adds a real workbench token the way the relay's bridge does, and the CLI,
// without a credentials file, sets up a workspace, starts an attempt, pushes with plain git and
// reads it back. Not part of `dev test`:
//
//	KATALOG_BRIDGED_E2E_SESSION=<katalog_session of a *.localhost e2e user> \
//	  go test -tags bridgede2e -run BridgedE2E -v ./internal/cli/
//
// KATALOG_BRIDGED_E2E_BASE (default https://www.katalog.localhost) names the site; the e2e user
// must be one created for tests (never a real account).
package cli

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestBridgedE2E(t *testing.T) {
	sess := os.Getenv("KATALOG_BRIDGED_E2E_SESSION")
	if sess == "" {
		t.Skip("KATALOG_BRIDGED_E2E_SESSION is not set")
	}
	base := os.Getenv("KATALOG_BRIDGED_E2E_BASE")
	if base == "" {
		base = "https://www.katalog.localhost"
	}
	// Traefik serves its default certificate on katalog.localhost.
	tr := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	hc := &http.Client{Transport: tr}
	call := func(method, path string, body io.Reader, hdr ...string) (int, []byte) {
		t.Helper()
		req, _ := http.NewRequest(method, base+path, body)
		req.Header.Set("Cookie", "katalog_session="+sess)
		req.Header.Set("Origin", base)
		for i := 0; i+1 < len(hdr); i += 2 {
			req.Header.Set(hdr[i], hdr[i+1])
		}
		resp, err := hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}

	var inst struct{ URLs struct{ Public string } }
	if _, b := call("GET", "/api/v1/instance", nil); json.Unmarshal(b, &inst) != nil || inst.URLs.Public == "" {
		t.Fatalf("instance: %s", b)
	}
	var tok struct{ AccessToken, Handle string }
	if code, b := call("POST", "/api/v1/me/workbench/token", nil); code != 201 || json.Unmarshal(b, &tok) != nil {
		t.Fatalf("workbench token: %d", code)
	}
	handle := tok.Handle

	// The bridge: guest credentials dropped, the token added per path, forwarded to the site.
	target, _ := url.Parse(base)
	var mu sync.Mutex
	var guestAuth []string
	proxy := &httputil.ReverseProxy{Transport: tr, Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.Out.Host = target.Host
		r.Out.Header.Del("Cookie")
		switch p := r.In.URL.Path; {
		case strings.HasPrefix(p, "/git/"):
			r.Out.SetBasicAuth("katalog", tok.AccessToken)
		default:
			r.Out.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		}
	}}
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			mu.Lock()
			guestAuth = append(guestAuth, r.Method+" "+r.URL.Path)
			mu.Unlock()
		}
		p := r.URL.Path
		if !strings.HasPrefix(p, "/api/") && !strings.HasPrefix(p, "/git/") && p != "/mcp" && !strings.HasPrefix(p, "/mcp/") {
			http.NotFound(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(bridge.Close)

	// The machine: public instance, the bridge, a base folder, no credentials, hermetic git.
	g, _ := gitCtx(t)
	gitconfig := os.Getenv("GIT_CONFIG_GLOBAL")
	if err := os.WriteFile(gitconfig, []byte("[init]\n\tdefaultBranch = main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitBefore, _ := os.ReadFile(gitconfig)
	work, cfg, home := t.TempDir(), t.TempDir(), t.TempDir()
	env := map[string]string{"KATALOG_INSTANCE": inst.URLs.Public, "KATALOG_BRIDGE": bridge.URL,
		"KATALOG_BASE_DIR": work, "KATALOG_CONFIG_DIR": cfg, "HOME": home, "KATALOG_MCP_URL": bridge.URL + "/mcp"}
	for _, k := range []string{"VISUAL", "EDITOR", "CLAUDE_CONFIG_DIR"} {
		t.Setenv(k, "")
	}
	k := func(dir string, args ...string) string {
		t.Helper()
		out, errOut, code := run(t, Env{Dir: dir, Stdin: strings.NewReader(""), Getenv: func(n string) string {
			if v, ok := env[n]; ok {
				return v
			}
			return os.Getenv(n)
		}}, args...)
		if code != 0 {
			t.Fatalf("katalog %v: exit %d\n%s%s", args, code, out, errOut)
		}
		t.Logf("katalog %s:\n%s%s", strings.Join(args, " "), out, errOut)
		return out
	}

	if out := k(work, "whoami"); !strings.Contains(out, handle+" ") || !strings.Contains(out, "token: bridged") {
		t.Errorf("whoami: %s", out)
	}
	k(work, "setup", "--create", "go-practice", "--harness", "claude-code", "--grant", "--yes", "--no-start")
	host := filepath.Join(work, hostDir(inst.URLs.Public), handle)
	ws := filepath.Join(host, "workspaces", "go-practice")
	mcp, err := os.ReadFile(filepath.Join(ws, ".mcp.json"))
	if err != nil || !strings.Contains(string(mcp), `"${KATALOG_MCP_URL:-`+inst.URLs.Public+`/mcp}"`) {
		t.Errorf(".mcp.json: %s %v", mcp, err)
	}

	k(work, "start", "katalog/go-worker-pool", "--no-editor")
	clone := filepath.Join(host, "attempts", "go-worker-pool-1")
	if got := strings.TrimSpace(mustGit(t, g, clone, "config", "--get", "remote.origin.url")); got != inst.URLs.Public+"/git/"+handle+"/go-worker-pool-1.git" {
		t.Errorf("origin %s", got)
	}
	if err := os.WriteFile(filepath.Join(clone, "NOTES.md"), []byte("through the bridge\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, g, clone, "add", "NOTES.md")
	mustGit(t, g, clone, "commit", "-q", "-m", "bridged commit")
	mustGit(t, g, clone, "push", "-q", "origin", "main") // plain git, as the agent runs it
	head := strings.TrimSpace(mustGit(t, g, clone, "rev-parse", "HEAD"))
	if out := mustGit(t, g, clone, "ls-remote", "origin", "refs/heads/main"); !strings.HasPrefix(out, head) {
		t.Errorf("main on Katalog %q, want %s", out, head)
	}
	if out := k(clone, "status"); !strings.Contains(out, "go-worker-pool-1") {
		t.Errorf("status: %s", out)
	}
	k(clone, "questionnaire", "list")

	// The commit is on Katalog, as the browser sees it.
	if code, b := call("GET", "/api/v1/attempts", nil); code != 200 || !strings.Contains(string(b), "go-worker-pool-1") {
		t.Errorf("attempts: %d %s", code, b)
	}

	// MCP initialize through the bridge, as Claude Code would with KATALOG_MCP_URL.
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"bridged-e2e","version":"0"}}}`
	req, _ := http.NewRequest("POST", env["KATALOG_MCP_URL"], bytes.NewBufferString(init))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), `"serverInfo"`) {
		t.Errorf("mcp initialize: %d %s", resp.StatusCode, body)
	} else {
		t.Logf("mcp initialize through the bridge: %d", resp.StatusCode)
	}

	mu.Lock()
	if len(guestAuth) > 0 {
		t.Errorf("guest requests with credentials: %v", guestAuth)
	}
	mu.Unlock()
	if exists(filepath.Join(cfg, credentialsFile)) {
		t.Error("credentials.json was written")
	}
	if after, _ := os.ReadFile(gitconfig); !bytes.Equal(after, gitBefore) {
		t.Errorf("global git config changed:\n%s", after)
	}
}
