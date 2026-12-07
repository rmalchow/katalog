package relay

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// fakeAPI stands in for the api: sessions are cookie values mapped to users; tokens are issued,
// checked and revoked in memory. Requests below /api/ other than its own echo what they received.
type fakeAPI struct {
	mu       sync.Mutex
	sessions map[string]uuid.UUID // katalog_session value → user
	handles  map[uuid.UUID]string
	tokens   map[string]uuid.UUID // live workbench tokens
	revoked  []string
	issued   int
	ttl      time.Duration
	down     bool
	hosts    []string // Host headers of the token requests
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{sessions: map[string]uuid.UUID{}, handles: map[uuid.UUID]string{}, tokens: map[string]uuid.UUID{}, ttl: time.Hour}
}

// user signs a new user in and returns the session cookie value.
func (f *fakeAPI) user(handle string) (uuid.UUID, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := uuid.New()
	f.handles[id] = handle
	return id, f.signIn(id)
}

func (f *fakeAPI) signIn(id uuid.UUID) string {
	sess := "sess-" + uuid.NewString()
	f.sessions[sess] = id
	return sess
}

func (f *fakeAPI) signOut(sess string) {
	f.mu.Lock()
	delete(f.sessions, sess)
	f.mu.Unlock()
}

func (f *fakeAPI) live(tok string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.tokens[tok]
	return ok
}

func (f *fakeAPI) sessionUser(r *http.Request) (uuid.UUID, bool) {
	for _, c := range r.CookiesNamed(sessionCookieName) {
		if id, ok := f.sessions[c.Value]; ok {
			return id, true
		}
	}
	return uuid.Nil, false
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	down := f.down
	f.mu.Unlock()
	if down {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	switch {
	case r.Method == "POST" && r.URL.Path == "/api/v1/me/workbench/token":
		f.mu.Lock()
		defer f.mu.Unlock()
		f.hosts = append(f.hosts, r.Host)
		if r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		id, ok := f.sessionUser(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.issued++
		tok := "katalog_at_" + uuid.NewString()
		f.tokens[tok] = id
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"accessToken": tok, "expiresAt": time.Now().Add(f.ttl), "userId": id, "handle": f.handles[id]})
	case r.Method == "GET" && r.URL.Path == "/api/v1/me" && r.Header.Get("Authorization") == "":
		f.mu.Lock()
		_, ok := f.sessionUser(r)
		f.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	case r.Method == "POST" && r.URL.Path == "/oauth/revoke":
		_ = r.ParseForm()
		if r.PostForm.Get("client_id") == workbenchClientID {
			f.mu.Lock()
			delete(f.tokens, r.PostForm.Get("token"))
			f.revoked = append(f.revoked, r.PostForm.Get("token"))
			f.mu.Unlock()
		}
	default:
		// A workbench token the api no longer knows is refused, as the real api does.
		if a, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && strings.HasPrefix(a, "katalog_at_") && !f.live(a) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		echo(w, r)
	}
}

// revokeAll drops every workbench token of the user, as the api does when a session of theirs ends.
func (f *fakeAPI) revokeAll(user uuid.UUID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for tok, id := range f.tokens {
		if id == user {
			delete(f.tokens, tok)
		}
	}
}

// echo answers with what arrived: method, path, host, headers and the body's length. A
// long-poll query (?wait=<duration>) waits that long first, after sending the headers.
func echo(w http.ResponseWriter, r *http.Request) {
	n, _ := io.Copy(io.Discard, r.Body)
	http.SetCookie(w, &http.Cookie{Name: "upstream", Value: "x"})
	w.Header().Set("Content-Type", "application/json")
	if d, err := time.ParseDuration(r.URL.Query().Get("wait")); err == nil {
		w.WriteHeader(http.StatusOK)
		http.NewResponseController(w).Flush()
		time.Sleep(d)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"method": r.Method, "path": r.URL.Path, "host": r.Host,
		"header": r.Header, "bodyBytes": n, "chunked": len(r.TransferEncoding) > 0})
}

type harness struct {
	t     *testing.T
	api   *fakeAPI
	relay *Server
	http  *httptest.Server
	url   string // ws://…/relay/wisp
	echo  net.Listener
	dials chan string // addresses the policy dialled
}

const testOrigin = "https://www.katalog.test"

func testLimits() *Limits {
	l := DefaultLimits()
	l.PingInterval = 0
	return &l
}

func newHarness(t *testing.T, lim *Limits) *harness {
	t.Helper()
	if lim == nil {
		lim = testLimits()
	}
	h := &harness{t: t, api: newFakeAPI(), dials: make(chan string, 1000)}
	api := httptest.NewServer(h.api)
	git := httptest.NewServer(http.HandlerFunc(echo))
	mcp := httptest.NewServer(http.HandlerFunc(echo))
	t.Cleanup(api.Close)
	t.Cleanup(git.Close)
	t.Cleanup(mcp.Close)
	s, err := New(Options{PublicURL: testOrigin, ExtraOrigins: []string{"https://www.katalog.localhost"},
		APIInternalURL: api.URL, GitInternalURL: git.URL, MCPInternalURL: mcp.URL,
		Egress: []string{"api.anthropic.com", "*.example.net", "private.example.com"}, Limits: lim,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	h.relay = s
	// An echo server stands in for the internet; names resolve as the table says.
	h.echo, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.echo.Close() })
	go func() {
		for {
			c, err := h.echo.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(c, c); c.Close() }()
		}
	}()
	s.policy.Resolve = func(_ context.Context, host string) ([]netip.Addr, error) {
		switch host {
		case "private.example.com":
			return []netip.Addr{netip.MustParseAddr("10.0.0.5")}, nil
		case "slow.example.net":
			return []netip.Addr{netip.MustParseAddr("93.184.215.15")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("2606:2800:21f:cb07:6820:80da:af6b:8b2c"), netip.MustParseAddr("93.184.215.14")}, nil
	}
	var d net.Dialer
	s.policy.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		h.dials <- addr
		if strings.HasPrefix(addr, "93.184.215.15:") { // never answers
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return d.DialContext(ctx, network, h.echo.Addr().String())
	}
	mux := http.NewServeMux()
	s.Mount(mux)
	h.http = httptest.NewServer(mux)
	t.Cleanup(func() {
		h.http.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.Shutdown(ctx)
	})
	h.url = "ws" + strings.TrimPrefix(h.http.URL, "http") + "/relay/wisp?tunnel="
	return h
}

func hdr(origin, sess string) http.Header {
	h := http.Header{}
	if origin != "" {
		h.Set("Origin", origin)
	}
	if sess != "" {
		h.Set("Cookie", "other=1; "+sessionCookieName+"="+sess)
	}
	return h
}

// open opens a tunnel for the session or fails the test.
func (h *harness) open(sess string) (*wispClient, uuid.UUID) {
	h.t.Helper()
	id := uuid.New()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := dialWisp(ctx, h.url+id.String(), hdr(testOrigin, sess), nil)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(c.close)
	return c, id
}

// status opens a tunnel expecting refusal and returns the HTTP status.
func (h *harness) status(url string, header http.Header) int {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, resp, err := dialWisp(ctx, url, header, nil)
	if err == nil {
		c.close()
		return http.StatusSwitchingProtocols
	}
	if resp == nil {
		h.t.Fatal(err)
	}
	return resp.StatusCode
}

// tunnelToken is the token a tunnel holds.
func (h *harness) tunnelToken(id uuid.UUID) string {
	h.relay.mu.Lock()
	t := h.relay.tunnels[id]
	h.relay.mu.Unlock()
	if t == nil {
		return ""
	}
	t.amu.Lock()
	defer t.amu.Unlock()
	return t.tok.Access
}

// eventually polls cond for up to 5 s.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}
