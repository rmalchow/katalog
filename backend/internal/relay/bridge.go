package relay

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

// bridge answers katalog.internal:80 inside the relay (design.md Decision 5): each guest stream
// becomes a connection of an in-process HTTP server, which forwards /api/, /git/ and /mcp to the
// internal services with the tunnel's workbench token.
type bridge struct {
	srv           *http.Server
	ln            *chanListener
	publicHost    string
	api, git, mcp *httputil.ReverseProxy
	log           *slog.Logger
}

type ctxKey int

const (
	tunnelKey ctxKey = iota
	bearerKey
)

// tunnelConn is the bridge's side of a guest stream, carrying the tunnel it came through.
type tunnelConn struct {
	net.Conn
	t *tunnel
}

func newBridge(publicHost, apiURL, gitURL, mcpURL string, logger *slog.Logger) (*bridge, error) {
	b := &bridge{ln: newChanListener(), publicHost: publicHost, log: logger}
	var err error
	if b.api, err = b.proxy(apiURL, false); err != nil {
		return nil, err
	}
	if b.git, err = b.proxy(gitURL, true); err != nil {
		return nil, err
	}
	if b.mcp, err = b.proxy(mcpURL, false); err != nil {
		return nil, err
	}
	b.srv = &http.Server{
		Handler:           http.HandlerFunc(b.serveHTTP),
		ReadHeaderTimeout: 30 * time.Second,
		IdleTimeout:       5 * time.Minute,
		ErrorLog:          log.New(discard{}, "", 0),
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			if tc, ok := c.(*tunnelConn); ok {
				return context.WithValue(ctx, tunnelKey, tc.t)
			}
			return ctx
		},
	}
	go func() { _ = b.srv.Serve(b.ln) }()
	return b, nil
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

// connect hands one end of a pipe to the HTTP server and returns the other as the stream's far end.
func (b *bridge) connect(t *tunnel) net.Conn {
	guest, server := net.Pipe()
	if !b.ln.push(&tunnelConn{Conn: server, t: t}) {
		guest.Close()
		server.Close()
	}
	return guest
}

func (b *bridge) close() { _ = b.srv.Close() }

// proxy forwards to target with the request's bearer token: as a bearer header, or for git as
// the HTTP Basic password. The guest's credentials and forwarding headers never pass.
func (b *bridge) proxy(target string, basic bool) (*httputil.ReverseProxy, error) {
	u, err := url.Parse(target)
	if err != nil || u.Host == "" {
		return nil, errors.New("relay: bad internal URL " + target)
	}
	return &httputil.ReverseProxy{
		// Rewrite (not Director) also drops the guest's Forwarded and X-Forwarded-* headers.
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(u)
			pr.Out.Host = b.publicHost
			h := pr.Out.Header
			h.Del("Authorization")
			h.Del("Cookie")
			h.Set("X-Forwarded-Proto", "https")
			h.Set("X-Forwarded-Host", b.publicHost)
			t := pr.In.Context().Value(tunnelKey).(*tunnel)
			if t.ip != "" {
				h.Set("X-Forwarded-For", t.ip)
			}
			h.Set("Authorization", authorization(pr.In.Context().Value(bearerKey).(string), basic))
		},
		Transport: &rejectedTransport{base: http.DefaultTransport, basic: basic},
		ModifyResponse: func(r *http.Response) error {
			r.Header.Del("Set-Cookie")
			return nil
		},
		FlushInterval: -1, // long polls and SSE reach the guest as they are written
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if !errors.Is(err, context.Canceled) {
				b.log.Warn("bridge upstream failed", "path", r.URL.Path, "err", err)
			}
			httpx.Error(w, http.StatusBadGateway, "bad_gateway", "Katalog is not reachable from the relay")
		},
		ErrorLog: log.New(discard{}, "", 0),
	}, nil
}

// authorization is the Authorization header carrying a workbench token: Bearer, or for git HTTP
// Basic with the token as password.
func authorization(tok string, basic bool) string {
	if basic {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte("katalog:"+tok))
	}
	return "Bearer " + tok
}

// rejectedTransport handles an upstream 401: the token was revoked (the api revokes a user's
// workbench tokens when a session of theirs ends) or expired. The tunnel re-checks its session at
// once: signed out, the guest gets the bridge's 401 session_expired; still signed in (a session in
// another browser ended), the tunnel takes a new token, and a request without a body is sent again
// with it (UAT round 2, finding 4).
type rejectedTransport struct {
	base  http.RoundTripper
	basic bool
}

func (rt *rejectedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := rt.base.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	t, _ := req.Context().Value(tunnelKey).(*tunnel)
	used, _ := req.Context().Value(bearerKey).(string)
	if t == nil {
		return resp, nil
	}
	tok, rerr := t.rejected(req.Context(), used)
	switch {
	case errors.Is(rerr, errSessionExpired):
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		resp.Body.Close()
		return sessionExpiredResponse(req), nil
	case rerr != nil || (req.Body != nil && req.Body != http.NoBody):
		return resp, nil
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	resp.Body.Close()
	again := req.Clone(req.Context())
	again.Header.Set("Authorization", authorization(tok, rt.basic))
	return rt.base.RoundTrip(again)
}

const sessionExpiredMessage = "your Katalog session ended: sign in again in the workbench tab"

// sessionExpiredResponse is the bridge's own 401 session_expired, as an upstream response.
func sessionExpiredResponse(req *http.Request) *http.Response {
	rec := httptest.NewRecorder()
	httpx.Error(rec, http.StatusUnauthorized, "session_expired", sessionExpiredMessage)
	resp := rec.Result()
	resp.Request = req
	return resp
}

// route picks the upstream for a guest path: /api/…, /git/…, /mcp and /mcp/…; nil otherwise.
func (b *bridge) route(p string) *httputil.ReverseProxy {
	switch {
	case strings.HasPrefix(p, "/api/"):
		return b.api
	case strings.HasPrefix(p, "/git/"):
		return b.git
	case p == "/mcp" || strings.HasPrefix(p, "/mcp/"):
		return b.mcp
	}
	return nil
}

func (b *bridge) serveHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	sw := &statusWriter{ResponseWriter: w}
	t, _ := r.Context().Value(tunnelKey).(*tunnel)
	defer func() {
		if t != nil {
			t.log.Info("bridge request", "method", r.Method, "path", r.URL.Path, "status", sw.status(),
				"duration", time.Since(start).Round(time.Millisecond))
		}
	}()
	p := r.URL.Path
	if t == nil || strings.Contains(p, "/../") || strings.HasSuffix(p, "/..") {
		httpx.Error(sw, http.StatusNotFound, "not_found", "not found")
		return
	}
	proxy := b.route(p)
	if proxy == nil {
		httpx.Error(sw, http.StatusNotFound, "not_found", "katalog.internal serves /api/, /git/ and /mcp only")
		return
	}
	tok, err := t.bearer(r.Context())
	switch {
	case errors.Is(err, errSessionExpired):
		httpx.Error(sw, http.StatusUnauthorized, "session_expired", sessionExpiredMessage)
		return
	case err != nil:
		b.log.Warn("bridge token", "tunnel", t.id, "err", err)
		httpx.Error(sw, http.StatusBadGateway, "bad_gateway", "Katalog is not reachable from the relay")
		return
	}
	proxy.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), bearerKey, tok)))
}

// statusWriter records the status for the request log; Unwrap keeps flushing working.
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(code int) {
	if s.code == 0 {
		s.code = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.code == 0 {
		s.code = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (s *statusWriter) status() int {
	if s.code == 0 {
		return http.StatusOK
	}
	return s.code
}

// chanListener is a net.Listener fed by connect instead of a socket.
type chanListener struct {
	ch     chan net.Conn
	done   chan struct{}
	closed sync.Once
}

func newChanListener() *chanListener {
	return &chanListener{ch: make(chan net.Conn), done: make(chan struct{})}
}

func (l *chanListener) push(c net.Conn) bool {
	select {
	case l.ch <- c:
		return true
	case <-l.done:
		return false
	}
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *chanListener) Close() error {
	l.closed.Do(func() { close(l.done) })
	return nil
}

func (l *chanListener) Addr() net.Addr { return bridgeAddr{} }

type bridgeAddr struct{}

func (bridgeAddr) Network() string { return "wisp" }
func (bridgeAddr) String() string  { return internalHost + ":80" }
