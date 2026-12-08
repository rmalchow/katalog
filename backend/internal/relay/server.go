package relay

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

// Options configures a Server; the URLs come from config.Relay.
type Options struct {
	PublicURL      string   // https://www.<domain>, no trailing slash
	ExtraOrigins   []string // further page origins, lowercased, like the api's KATALOG_EXTRA_ORIGINS
	APIInternalURL string
	GitInternalURL string
	MCPInternalURL string
	Egress         []string // allowlist; empty means DefaultEgress
	Limits         *Limits  // nil means DefaultLimits
	Log            *slog.Logger
}

// Server is the relay: tunnels, their registry and the bridge.
type Server struct {
	origins    map[string]bool
	publicHost string
	lim        Limits
	log        *slog.Logger
	policy     *Policy
	tokens     *tokenClient
	bridge     *bridge

	ctx    context.Context // parent of every tunnel; cancelled by Shutdown
	cancel context.CancelCauseFunc

	mu      sync.Mutex
	tunnels map[uuid.UUID]*tunnel
	perUser map[uuid.UUID]int
	wg      sync.WaitGroup // open tunnels and pending revocations
}

func New(o Options) (*Server, error) {
	pu, err := url.Parse(o.PublicURL)
	if err != nil || pu.Host == "" {
		return nil, errors.New("relay: bad public URL")
	}
	lim := DefaultLimits()
	if o.Limits != nil {
		lim = *o.Limits
	}
	logger := o.Log
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		origins:    map[string]bool{strings.ToLower(pu.Scheme + "://" + pu.Host): true},
		publicHost: pu.Host,
		lim:        lim,
		log:        logger,
		policy:     NewPolicy(o.Egress),
		tokens: &tokenClient{api: strings.TrimRight(o.APIInternalURL, "/"), publicHost: pu.Host,
			http: &http.Client{Timeout: 15 * time.Second}},
		tunnels: map[uuid.UUID]*tunnel{},
		perUser: map[uuid.UUID]int{},
	}
	for _, x := range o.ExtraOrigins {
		s.origins[strings.ToLower(strings.TrimRight(x, "/"))] = true
	}
	if s.bridge, err = newBridge(pu.Host, o.APIInternalURL, o.GitInternalURL, o.MCPInternalURL, logger); err != nil {
		return nil, err
	}
	s.ctx, s.cancel = context.WithCancelCause(context.Background())
	return s, nil
}

// Mount registers the relay's routes.
func (s *Server) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET /relay/wisp", s.serveWisp)
	mux.HandleFunc("POST /relay/v1/tunnels/{id}/session", s.serveReattach)
	mux.HandleFunc("GET /relay/v1/ping", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	})
}

// Shutdown closes every tunnel and waits (until ctx ends) for their tokens to be revoked.
func (s *Server) Shutdown(ctx context.Context) {
	s.cancel(errShutdown)
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
	s.bridge.close()
}

func (s *Server) originAllowed(r *http.Request) bool {
	o := strings.ToLower(r.Header.Get("Origin"))
	return o != "" && s.origins[o]
}

// clientIP is the browser's address: the last hop Traefik appended, else the peer.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return ""
	}
	return host
}

// serveWisp is GET /relay/wisp?tunnel=<uuid>: admission (design.md Decision 3), then the tunnel.
func (s *Server) serveWisp(w http.ResponseWriter, r *http.Request) {
	if !s.originAllowed(r) {
		httpx.Error(w, http.StatusForbidden, "forbidden_origin", "tunnels open only from Katalog's own pages")
		return
	}
	id, err := uuid.Parse(r.URL.Query().Get("tunnel"))
	if err != nil || id == uuid.Nil || s.inUse(id) {
		httpx.Error(w, http.StatusBadRequest, "bad_tunnel", "tunnel must be a fresh UUID")
		return
	}
	cookie := sessionCookies(r)
	tok, err := s.tokens.issue(r.Context(), cookie)
	switch {
	case errors.Is(err, errSignedOut):
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "sign in to open the workbench network")
		return
	case err != nil:
		s.log.Warn("tunnel admission: api unavailable", "err", err)
		httpx.Error(w, http.StatusServiceUnavailable, "unavailable", "Katalog is not reachable from the relay")
		return
	}
	t := newTunnel(s, id, tok, cookie, clientIP(r))
	if status := s.admit(t); status != 0 {
		s.revokeLater(tok.Access)
		if status == http.StatusTooManyRequests {
			s.log.Info("tunnel refused: too many tunnels", "user", tok.UserID)
			httpx.Error(w, status, "too_many_tunnels", "close the workbench in another tab first")
		} else {
			httpx.Error(w, status, "bad_tunnel", "tunnel must be a fresh UUID")
		}
		return
	}
	// The origin was checked above, against more than the Host.
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		s.release(t)
		return
	}
	c.SetReadLimit(1 << 20)
	t.log.Info("tunnel opened", "handle", tok.Handle)
	t.serve(s.ctx, wsTransport{c})
	s.release(t)
}

func (s *Server) inUse(id uuid.UUID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tunnels[id] != nil
}

// admit registers t, or returns the status it is refused with.
func (s *Server) admit(t *tunnel) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.ctx.Err() != nil:
		return http.StatusServiceUnavailable
	case s.tunnels[t.id] != nil:
		return http.StatusBadRequest
	case s.perUser[t.userID] >= s.lim.TunnelsPerUser:
		return http.StatusTooManyRequests
	}
	s.tunnels[t.id] = t
	s.perUser[t.userID]++
	s.wg.Add(1)
	return 0
}

// release unregisters a closed tunnel and revokes its token.
func (s *Server) release(t *tunnel) {
	s.mu.Lock()
	if s.tunnels[t.id] == t {
		delete(s.tunnels, t.id)
		if s.perUser[t.userID]--; s.perUser[t.userID] <= 0 {
			delete(s.perUser, t.userID)
		}
	}
	s.mu.Unlock()
	s.revokeLater(t.dropToken())
	s.wg.Done()
}

// revokeLater revokes a token in the background; Shutdown waits for it.
func (s *Server) revokeLater(access string) {
	if access == "" {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.tokens.revoke(ctx, access)
	}()
}

// serveReattach is POST /relay/v1/tunnels/{id}/session (design.md Decision 7).
func (s *Server) serveReattach(w http.ResponseWriter, r *http.Request) {
	if !s.originAllowed(r) {
		httpx.Error(w, http.StatusForbidden, "forbidden_origin", "only Katalog's own pages may re-attach a tunnel")
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	var t *tunnel
	if err == nil {
		s.mu.Lock()
		t = s.tunnels[id]
		s.mu.Unlock()
	}
	if t == nil {
		httpx.NotFound(w, r)
		return
	}
	cookie := sessionCookies(r)
	tok, err := s.tokens.issue(r.Context(), cookie)
	switch {
	case errors.Is(err, errSignedOut):
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "sign in first")
		return
	case err != nil:
		httpx.Error(w, http.StatusServiceUnavailable, "unavailable", "Katalog is not reachable from the relay")
		return
	case tok.UserID != t.userID:
		s.revokeLater(tok.Access)
		httpx.Error(w, http.StatusConflict, "other_user", "this machine belongs to another account")
		return
	}
	t.reattach(cookie, tok)
	w.WriteHeader(http.StatusNoContent)
}

// wsTransport is a tunnel's WebSocket.
type wsTransport struct{ c *websocket.Conn }

func (w wsTransport) Read(ctx context.Context) ([]byte, error) {
	for {
		typ, b, err := w.c.Read(ctx)
		if err != nil {
			return nil, err
		}
		if typ == websocket.MessageBinary {
			return b, nil
		}
	}
}

func (w wsTransport) Write(ctx context.Context, b []byte) error {
	return w.c.Write(ctx, websocket.MessageBinary, b)
}

func (w wsTransport) Ping(ctx context.Context) error { return w.c.Ping(ctx) }

func (w wsTransport) Close(reason string) error {
	return w.c.Close(websocket.StatusNormalClosure, reason)
}
