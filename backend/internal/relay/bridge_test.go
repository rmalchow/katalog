package relay

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type echoed struct {
	Method    string                `json:"method"`
	Path      string                `json:"path"`
	Host      string                `json:"host"`
	Header    map[string][]string   `json:"header"`
	BodyBytes int64                 `json:"bodyBytes"`
	Chunked   bool                  `json:"chunked"`
	Error     struct{ Code string } `json:"error"` // the bridge's own answers
}

func bridgeDo(t *testing.T, hc *http.Client, method, path string, body io.Reader, header ...string) (*http.Response, echoed) {
	t.Helper()
	req, err := http.NewRequest(method, "http://katalog.internal"+path, body)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var e echoed
	_ = json.Unmarshal(b, &e)
	return resp, e
}

func TestBridgeForwarding(t *testing.T) {
	t.Parallel()
	h := newHarness(t, nil)
	_, sess := h.api.user("bob")
	c, id := h.open(sess)
	hc := c.httpClient()
	tok := h.tunnelToken(id)

	// Guest-sent credentials and forwarding headers are dropped; the workbench token is added.
	resp, e := bridgeDo(t, hc, "GET", "/api/v1/katas?x=1", nil, "Authorization", "Bearer katalog_pat_x",
		"Cookie", sessionCookieName+"=stolen", "X-Forwarded-For", "6.6.6.6", "X-Forwarded-Host", "evil.example", "Forwarded", "for=6.6.6.6")
	if resp.StatusCode != 200 || e.Path != "/api/v1/katas" || e.Host != "www.katalog.test" {
		t.Fatalf("api: %d %+v", resp.StatusCode, e)
	}
	hd := http.Header(e.Header)
	if hd.Get("Authorization") != "Bearer "+tok || hd.Get("Cookie") != "" || hd.Get("Forwarded") != "" ||
		hd.Get("X-Forwarded-Proto") != "https" || hd.Get("X-Forwarded-Host") != "www.katalog.test" ||
		strings.Contains(hd.Get("X-Forwarded-For"), "6.6.6.6") {
		t.Fatalf("api headers %v", hd)
	}
	if resp.Header.Get("Set-Cookie") != "" {
		t.Fatal("Set-Cookie reached the guest")
	}

	// git: Basic with the token as password.
	resp, e = bridgeDo(t, hc, "POST", "/git/bob/go-worker-pool-1.git/git-receive-pack", strings.NewReader("pack"))
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("katalog:"+tok))
	if resp.StatusCode != 200 || e.Path != "/git/bob/go-worker-pool-1.git/git-receive-pack" || http.Header(e.Header).Get("Authorization") != want {
		t.Fatalf("git: %d %+v", resp.StatusCode, e)
	}
	// mcp: /mcp and below.
	for _, p := range []string{"/mcp", "/mcp/x"} {
		resp, e = bridgeDo(t, hc, "POST", p, strings.NewReader("{}"))
		if resp.StatusCode != 200 || e.Path != p || http.Header(e.Header).Get("Authorization") != "Bearer "+tok {
			t.Fatalf("mcp %s: %d %+v", p, resp.StatusCode, e)
		}
	}
	// Everything else: 404, nothing forwarded.
	for _, p := range []string{"/admin/", "/", "/mcpx", "/oauth/token", "/api/../admin", "/git/../oauth/revoke"} {
		resp, e = bridgeDo(t, hc, "GET", p, nil)
		if resp.StatusCode != 404 || e.Method != "" || e.Error.Code != "not_found" {
			t.Errorf("%s: %d %+v", p, resp.StatusCode, e)
		}
	}
}

// A chunked 5 MiB request body streams through to the git service.
func TestBridgeLargeChunkedBody(t *testing.T) {
	t.Parallel()
	h := newHarness(t, nil)
	_, sess := h.api.user("bob")
	c, _ := h.open(sess)
	const size = 5 << 20
	body := io.LimitReader(rand.Reader, size)
	resp, e := bridgeDo(t, c.httpClient(), "POST", "/git/bob/x.git/git-receive-pack", io.NopCloser(body)) // NopCloser: unknown length, chunked
	if resp.StatusCode != 200 || e.BodyBytes != size || !e.Chunked {
		t.Fatalf("%d %+v", resp.StatusCode, e)
	}
}

// A long poll of 60 s is not cut by the bridge (questionnaire wait).
func TestBridgeLongPoll(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("61 s")
	}
	h := newHarness(t, nil)
	_, sess := h.api.user("bob")
	c, _ := h.open(sess)
	start := time.Now()
	resp, e := bridgeDo(t, c.httpClient(), "GET", "/api/v1/questionnaires/x/wait?wait=61s", nil)
	if resp.StatusCode != 200 || e.Path != "/api/v1/questionnaires/x/wait" || time.Since(start) < 61*time.Second {
		t.Fatalf("%d %+v after %v", resp.StatusCode, e, time.Since(start))
	}
}

func TestBridgeSessionLifecycle(t *testing.T) {
	t.Parallel()
	lim := testLimits()
	lim.SessionCheck = 0 // check on every bridged request
	h := newHarness(t, lim)
	bob, sess := h.api.user("bob")
	c, id := h.open(sess)
	hc := c.httpClient()
	first := h.tunnelToken(id)

	// Egress stream that must survive the session's end.
	eg := c.open(streamTCP, "api.anthropic.com", 443)
	_, _ = eg.Write([]byte("a"))
	if _, err := io.ReadFull(eg, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}

	h.api.signOut(sess)
	resp, e := bridgeDo(t, hc, "GET", "/api/v1/me", nil)
	if resp.StatusCode != 401 || e.Method != "" || e.Error.Code != "session_expired" {
		t.Fatalf("after sign-out: %d %+v", resp.StatusCode, e)
	}
	eventually(t, "the old token revoked", func() bool { return !h.api.live(first) })
	_, _ = eg.Write([]byte("b"))
	if b := make([]byte, 1); func() error { _, err := io.ReadFull(eg, b); return err }() != nil || b[0] != 'b' {
		t.Fatal("egress stream did not survive the session's end")
	}

	post := func(id, sess, origin string) int {
		req, _ := http.NewRequest("POST", h.http.URL+"/relay/v1/tunnels/"+id+"/session", nil)
		for k, v := range hdr(origin, sess) {
			req.Header[k] = v
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	_, alice := h.api.user("alice")
	h.api.mu.Lock()
	again := h.api.signIn(bob)
	h.api.mu.Unlock()
	for name, tc := range map[string]struct {
		id, sess, origin string
		want             int
	}{
		"foreign origin": {id.String(), again, "https://evil.example", 403},
		"unknown tunnel": {uuid.NewString(), again, testOrigin, 404},
		"bad id":         {"nope", again, testOrigin, 404},
		"no session":     {id.String(), "", testOrigin, 401},
		"another user":   {id.String(), alice, testOrigin, 409},
	} {
		if got := post(tc.id, tc.sess, tc.origin); got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
	}
	// Still bob's tunnel, still signed out.
	if resp, _ := bridgeDo(t, hc, "GET", "/api/v1/me", nil); resp.StatusCode != 401 {
		t.Fatalf("after 409: %d", resp.StatusCode)
	}
	if got := post(id.String(), again, testOrigin); got != 204 {
		t.Fatalf("re-attach: %d", got)
	}
	resp, e = bridgeDo(t, hc, "GET", "/api/v1/me", nil)
	if resp.StatusCode != 200 || http.Header(e.Header).Get("Authorization") != "Bearer "+h.tunnelToken(id) {
		t.Fatalf("after re-attach: %d %+v", resp.StatusCode, e)
	}
}

// A sign-out revokes the user's workbench tokens in the api: the bridge's next request, well inside
// SessionCheck, answers session_expired (UAT round 2, finding 4).
func TestBridgeRevokedTokenSignedOut(t *testing.T) {
	t.Parallel()
	h := newHarness(t, nil) // SessionCheck: a minute
	bob, sess := h.api.user("bob")
	c, _ := h.open(sess)
	hc := c.httpClient()
	if resp, _ := bridgeDo(t, hc, "GET", "/api/v1/me", nil); resp.StatusCode != 200 {
		t.Fatalf("before: %d", resp.StatusCode)
	}
	h.api.signOut(sess)
	h.api.revokeAll(bob)
	resp, e := bridgeDo(t, hc, "GET", "/api/v1/me", nil)
	if resp.StatusCode != 401 || e.Error.Code != "session_expired" {
		t.Fatalf("after sign-out: %d %+v", resp.StatusCode, e)
	}
	// From now on the bridge answers itself, without asking the api.
	resp, e = bridgeDo(t, hc, "POST", "/api/v1/attempts", strings.NewReader("{}"))
	if resp.StatusCode != 401 || e.Error.Code != "session_expired" || e.Method != "" {
		t.Fatalf("next: %d %+v", resp.StatusCode, e)
	}
}

// Tokens revoked while this tab's session lives on (a session in another browser ended): a request
// without a body is retried with a new token; one with a body gets the 401, the next one works.
func TestBridgeRevokedTokenStillSignedIn(t *testing.T) {
	t.Parallel()
	h := newHarness(t, nil)
	bob, sess := h.api.user("bob")
	c, id := h.open(sess)
	hc := c.httpClient()
	first := h.tunnelToken(id)
	h.api.revokeAll(bob)
	resp, e := bridgeDo(t, hc, "GET", "/api/v1/me", nil)
	second := h.tunnelToken(id)
	if resp.StatusCode != 200 || second == first || http.Header(e.Header).Get("Authorization") != "Bearer "+second {
		t.Fatalf("GET after revocation: %d %+v", resp.StatusCode, e)
	}
	h.api.revokeAll(bob)
	if resp, _ := bridgeDo(t, hc, "POST", "/api/v1/attempts", strings.NewReader("{}")); resp.StatusCode != 401 {
		t.Fatalf("POST after revocation: %d", resp.StatusCode)
	}
	if resp, _ := bridgeDo(t, hc, "POST", "/api/v1/attempts", strings.NewReader("{}")); resp.StatusCode != 200 {
		t.Fatalf("POST after renewal: %d", resp.StatusCode)
	}
}

func TestBridgeRenewsToken(t *testing.T) {
	t.Parallel()
	h := newHarness(t, nil)
	h.api.ttl = 4 * time.Minute // below RenewBefore: every bridged request renews
	_, sess := h.api.user("bob")
	c, id := h.open(sess)
	first := h.tunnelToken(id)
	resp, e := bridgeDo(t, c.httpClient(), "GET", "/api/v1/me", nil)
	second := h.tunnelToken(id)
	if resp.StatusCode != 200 || second == first || http.Header(e.Header).Get("Authorization") != "Bearer "+second {
		t.Fatalf("%d %+v", resp.StatusCode, e)
	}
	eventually(t, "the replaced token revoked", func() bool { return !h.api.live(first) })
}

func TestPing(t *testing.T) {
	t.Parallel()
	h := newHarness(t, nil)
	resp, err := http.Get(h.http.URL + "/relay/v1/ping")
	if err != nil || resp.StatusCode != 204 {
		t.Fatal(resp, err)
	}
}
