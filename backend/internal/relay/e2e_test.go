//go:build relaye2e

// The relay against the running development stack (tasks.md 5.1): a real tunnel through Traefik
// with a real session, the real api, git and mcp behind the bridge. Not part of `dev test`:
//
//	KATALOG_RELAY_E2E_SESSION=<katalog_session of a *.localhost e2e user> \
//	  go test -tags relaye2e -run E2E -v ./internal/relay/
//
// KATALOG_RELAY_E2E_BASE (default https://www.katalog.localhost) names the site; the e2e user must
// be one the suite created (never a real account). KATALOG_RELAY_E2E_OFFLINE=1 skips the internet.
package relay

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func e2eEnv(t *testing.T) (base, sess string, hc *http.Client) {
	sess = os.Getenv("KATALOG_RELAY_E2E_SESSION")
	if sess == "" {
		t.Skip("KATALOG_RELAY_E2E_SESSION is not set")
	}
	base = os.Getenv("KATALOG_RELAY_E2E_BASE")
	if base == "" {
		base = "https://www.katalog.localhost"
	}
	// Traefik serves its default certificate on katalog.localhost.
	hc = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	return base, sess, hc
}

// direct calls the site as the browser would, with the session cookie.
func direct(t *testing.T, hc *http.Client, base, sess, method, path string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, base+path, nil)
	req.Header.Set("Cookie", sessionCookieName+"="+sess)
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

func workbenchListed(t *testing.T, hc *http.Client, base, sess string) bool {
	_, m := direct(t, hc, base, sess, "GET", "/api/v1/me/applications")
	apps, _ := m["applications"].([]any)
	for _, a := range apps {
		if a.(map[string]any)["clientId"] == workbenchClientID {
			return true
		}
	}
	return false
}

// adapter is a local TCP listener whose every connection becomes a stream to katalog.internal:80,
// so real git can talk through the tunnel.
func adapter(t *testing.T, c *wispClient) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s := c.open(streamTCP, internalHost, 80)
			go func() { _, _ = io.Copy(s, conn); _ = s.Close() }()
			go func() { _, _ = io.Copy(conn, s); conn.Close() }()
		}
	}()
	return ln.Addr().String()
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestE2E(t *testing.T) {
	base, sess, hc := e2eEnv(t)
	wsURL := "wss" + strings.TrimPrefix(base, "https") + "/relay/wisp?tunnel="
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	code, me := direct(t, hc, base, sess, "GET", "/api/v1/me")
	if code != 200 {
		t.Fatalf("the session is not signed in: %d", code)
	}
	handle := me["handle"]

	// Refusals before any upgrade.
	for name, tc := range map[string]struct {
		h    http.Header
		want int
	}{
		"anonymous":    {hdr(base, ""), 401},
		"foreign page": {hdr("https://evil.example", sess), 403},
	} {
		_, resp, err := dialWisp(ctx, wsURL+uuid.NewString(), tc.h, hc)
		if err == nil || resp == nil || resp.StatusCode != tc.want {
			t.Errorf("%s: %v %v", name, resp, err)
		}
	}

	c, resp, err := dialWisp(ctx, wsURL+uuid.NewString(), hdr(base, sess), hc)
	if err != nil {
		t.Fatalf("open: %v %v", resp, err)
	}
	t.Logf("tunnel open, initial buffer %d", c.initial)
	if !workbenchListed(t, hc, base, sess) {
		t.Error("Browser workbench is not among the connected applications while a tunnel is open")
	}
	bc := c.httpClient()

	// The bridge: GET /api/v1/me as the session's user, whatever the guest sends.
	r, e := bridgeDo(t, bc, "GET", "/api/v1/me", nil, "Authorization", "Bearer katalog_pat_x", "Cookie", "katalog_session=nope")
	var who map[string]any
	if r.StatusCode != 200 {
		t.Fatalf("bridge /api/v1/me: %d", r.StatusCode)
	}
	_ = e
	req, _ := http.NewRequest("GET", "http://katalog.internal/api/v1/me", nil)
	r2, err := bc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewDecoder(r2.Body).Decode(&who)
	r2.Body.Close()
	if who["handle"] != handle {
		t.Fatalf("bridge /api/v1/me is %v, want %v", who["handle"], handle)
	}
	t.Logf("GET http://katalog.internal/api/v1/me through the tunnel: 200, handle %v", who["handle"])
	if r, e := bridgeDo(t, bc, "PUT", "/api/v1/questionnaires/00000000-0000-0000-0000-000000000000/answers/x", strings.NewReader("{}"),
		"Content-Type", "application/json"); r.StatusCode != 403 || e.Error.Code != "session_required" {
		t.Errorf("session-only endpoint through the bridge: %d %q", r.StatusCode, e.Error.Code)
	}
	if r, _ := bridgeDo(t, bc, "GET", "/admin/", nil); r.StatusCode != 404 {
		t.Errorf("/admin/ through the bridge: %d", r.StatusCode)
	}

	// Egress: refused hosts and ports.
	for name, tc := range map[string]struct {
		host string
		port uint16
		want byte
	}{
		"not listed":    {"example.org", 443, reasonBlocked},
		"listed, :80":   {"api.anthropic.com", 80, reasonBlocked},
		"loopback name": {"localhost", 443, reasonBlocked},
		"internal :22":  {internalHost, 22, reasonRefused},
	} {
		if r, err := c.open(streamTCP, tc.host, tc.port).waitClose(15 * time.Second); err != nil || r != tc.want {
			t.Errorf("%s: %#x %v, want %#x", name, r, err, tc.want)
		}
	}
	// Egress: an allowed host, TLS and HTTP through the stream.
	if os.Getenv("KATALOG_RELAY_E2E_OFFLINE") == "" {
		s := c.open(streamTCP, "api.anthropic.com", 443)
		tc := tls.Client(s, &tls.Config{ServerName: "api.anthropic.com"})
		if err := tc.HandshakeContext(ctx); err != nil {
			t.Fatalf("TLS to api.anthropic.com through the tunnel: %v", err)
		}
		fmt.Fprintf(tc, "GET / HTTP/1.1\r\nHost: api.anthropic.com\r\nConnection: close\r\n\r\n")
		line, err := bufio.NewReader(tc).ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "HTTP/1.1 ") {
			t.Fatalf("api.anthropic.com: %q %v", line, err)
		}
		t.Logf("api.anthropic.com:443 through the tunnel: %s", strings.TrimSpace(line))
		tc.Close()
	}

	// git through the bridge: clone the seeded kata, start an attempt, clone it and push to it.
	addr := adapter(t, c)
	dir := t.TempDir()
	gitRun(t, dir, "clone", "-q", "http://"+addr+"/git/katalog/go-worker-pool.git", "kata")
	t.Logf("cloned katalog/go-worker-pool through the bridge")
	r, err = bc.Post("http://katalog.internal/api/v1/attempts", "application/json", strings.NewReader(`{"kata":"katalog/go-worker-pool"}`))
	if err != nil {
		t.Fatal(err)
	}
	var att map[string]any
	_ = json.NewDecoder(r.Body).Decode(&att)
	r.Body.Close()
	clone, _ := att["cloneUrl"].(string)
	if r.StatusCode != 201 || clone == "" {
		t.Fatalf("start attempt: %d %v", r.StatusCode, att)
	}
	i := strings.Index(clone, "/git/")
	local := "http://" + addr + clone[i:]
	gitRun(t, dir, "clone", "-q", local, "attempt")
	work := filepath.Join(dir, "attempt")
	if err := os.WriteFile(filepath.Join(work, "RELAY-E2E.md"), []byte("pushed through the relay\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, work, "add", "-A")
	gitRun(t, work, "-c", "user.name=e2e", "-c", "user.email=e2e@e2e.katalog.test", "commit", "-q", "-m", "relay e2e")
	gitRun(t, work, "push", "-q", "origin", "HEAD")
	t.Logf("pushed to %s through the bridge", clone[i:])

	// Closing the tab revokes the token: the application disappears once no tunnel holds one.
	c.close()
	eventually(t, "the workbench token revoked", func() bool { return !workbenchListed(t, hc, base, sess) })
}
