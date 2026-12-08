package relay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

// internalHost is the name the guest reaches Katalog by; port 80 of it is the auth bridge.
const internalHost = "katalog.internal"

// transport carries Wisp packets: one binary WebSocket message each. *websocket.Conn behind
// wsTransport in production, channels in tests.
type transport interface {
	Read(ctx context.Context) ([]byte, error)
	Write(ctx context.Context, b []byte) error
	Ping(ctx context.Context) error
	Close(reason string) error
}

// tunnel is one WebSocket from one tab, carrying many streams (design.md Context).
type tunnel struct {
	id       uuid.UUID
	userID   uuid.UUID
	handle   string
	ip       string // the browser's address as the relay saw it, for X-Forwarded-For on bridged requests
	srv      *Server
	lim      Limits
	log      *slog.Logger
	opened   time.Time
	tr       transport
	ctx      context.Context
	cancel   context.CancelCauseFunc
	up       *rate.Limiter // guest → internet
	down     *rate.Limiter // internet → guest
	lastData atomic.Int64  // unix nanoseconds of the last DATA either way

	smu     sync.Mutex
	streams map[uint32]*stream

	// The learner's session and the token obtained with it (Decisions 4 and 7). In memory only.
	amu          sync.Mutex
	cookie       string
	tok          token
	needsSignIn  bool
	sessionCheck time.Time
}

func newTunnel(s *Server, id uuid.UUID, t token, cookie, ip string) *tunnel {
	burst := s.lim.BytesPerSecond
	tu := &tunnel{
		id: id, userID: t.UserID, handle: t.Handle, ip: ip, srv: s, lim: s.lim, opened: time.Now(),
		up:      rate.NewLimiter(rate.Limit(s.lim.BytesPerSecond), burst),
		down:    rate.NewLimiter(rate.Limit(s.lim.BytesPerSecond), burst),
		streams: map[uint32]*stream{},
		cookie:  cookie, tok: t, sessionCheck: time.Now(),
	}
	tu.log = s.log.With("tunnel", id, "user", t.UserID)
	tu.lastData.Store(time.Now().UnixNano())
	return tu
}

var (
	errIdle     = errors.New("idle")
	errLifetime = errors.New("lifetime reached")
	errShutdown = errors.New("relay shutting down")
)

// serve runs the tunnel until the client goes away or a limit closes it.
func (t *tunnel) serve(parent context.Context, tr transport) {
	t.tr = tr
	t.ctx, t.cancel = context.WithCancelCause(parent)
	defer t.cancel(nil)
	if err := t.send(encodeContinue(0, t.lim.Credit)); err != nil {
		return
	}
	go t.watch()
	err := t.readLoop()
	cause := context.Cause(t.ctx)
	if cause == nil {
		cause = err
	}
	t.cancel(cause)
	t.closeStreams()
	reason := "client closed"
	switch {
	case errors.Is(cause, errIdle):
		reason = "idle"
	case errors.Is(cause, errLifetime):
		reason = "lifetime reached"
	case errors.Is(cause, errShutdown):
		reason = "relay shutting down"
	}
	_ = tr.Close(reason)
	t.log.Info("tunnel closed", "reason", reason, "duration", time.Since(t.opened).Round(time.Millisecond))
}

// watch closes the tunnel when idle or past its lifetime, and pings to keep proxies from
// dropping a quiet WebSocket.
func (t *tunnel) watch() {
	tick := t.lim.IdleTimeout / 4
	if t.lim.PingInterval > 0 && t.lim.PingInterval < tick {
		tick = t.lim.PingInterval
	}
	tk := time.NewTicker(tick)
	defer tk.Stop()
	life := time.NewTimer(t.lim.Lifetime)
	defer life.Stop()
	lastPing := time.Now()
	for {
		select {
		case <-t.ctx.Done():
			return
		case <-life.C:
			t.cancel(errLifetime)
			return
		case now := <-tk.C:
			if now.Sub(time.Unix(0, t.lastData.Load())) >= t.lim.IdleTimeout {
				t.cancel(errIdle)
				return
			}
			if t.lim.PingInterval > 0 && now.Sub(lastPing) >= t.lim.PingInterval {
				lastPing = now
				go func() {
					ctx, cancel := context.WithTimeout(t.ctx, t.lim.PingInterval)
					defer cancel()
					_ = t.tr.Ping(ctx)
				}()
			}
		}
	}
}

func (t *tunnel) send(b []byte) error { return t.tr.Write(t.ctx, b) }

func (t *tunnel) touch() { t.lastData.Store(time.Now().UnixNano()) }

func (t *tunnel) readLoop() error {
	for {
		b, err := t.tr.Read(t.ctx)
		if err != nil {
			return err
		}
		p, err := decodePacket(b)
		if err != nil {
			continue
		}
		switch p.Type {
		case typeConnect:
			t.connect(p)
		case typeData:
			t.smu.Lock()
			st := t.streams[p.Stream]
			t.smu.Unlock()
			if st == nil {
				continue
			}
			t.touch()
			if len(p.Payload) > 0 {
				if err := t.up.WaitN(t.ctx, min(len(p.Payload), t.up.Burst())); err != nil {
					return err
				}
			}
			st.push(p.Payload)
		case typeClose:
			t.smu.Lock()
			st := t.streams[p.Stream]
			t.smu.Unlock()
			if st != nil {
				st.clientClose()
			}
		}
		// CONTINUE from a client means nothing in v1; unknown types are ignored.
	}
}

func (t *tunnel) connect(p packet) {
	ci, err := decodeConnect(p.Payload)
	if err != nil || p.Stream == 0 {
		_ = t.send(encodeClose(p.Stream, reasonInvalid))
		return
	}
	if ci.Type != streamTCP {
		_ = t.send(encodeClose(p.Stream, reasonInvalid))
		return
	}
	t.smu.Lock()
	if _, dup := t.streams[p.Stream]; dup {
		t.smu.Unlock()
		return
	}
	if len(t.streams) >= t.lim.StreamsPerTunnel {
		t.smu.Unlock()
		t.log.Info("stream refused", "host", ci.Host, "port", ci.Port, "close", fmt.Sprintf("%#02x", reasonThrottled))
		_ = t.send(encodeClose(p.Stream, reasonThrottled))
		return
	}
	st := &stream{t: t, id: p.Stream, host: normalizeHost(ci.Host), port: ci.Port, started: time.Now(),
		queue: make(chan []byte, t.lim.QueueCap), done: make(chan struct{})}
	st.credit.Store(int64(t.lim.Credit))
	t.streams[p.Stream] = st
	t.smu.Unlock()
	go st.run()
}

func (t *tunnel) closeStreams() {
	t.smu.Lock()
	all := make([]*stream, 0, len(t.streams))
	for _, st := range t.streams {
		all = append(all, st)
	}
	t.smu.Unlock()
	for _, st := range all {
		st.finish(reasonNetwork, false)
	}
}

// dial opens the far end of a stream: the bridge for katalog.internal:80, the egress policy
// otherwise. The second result is the close reason when there is no connection.
func (t *tunnel) dial(ctx context.Context, host string, port uint16) (net.Conn, byte) {
	if host == internalHost {
		if port != 80 {
			return nil, reasonRefused
		}
		return t.srv.bridge.connect(t), 0
	}
	ctx, cancel := context.WithTimeout(ctx, t.lim.ConnectTimeout)
	defer cancel()
	return t.srv.policy.Connect(ctx, host, port)
}

// stream is one guest TCP connection.
type stream struct {
	t       *tunnel
	id      uint32
	host    string
	port    uint16
	started time.Time

	queue    chan []byte  // DATA from the client not yet written to the far end
	inClosed bool         // the client sent CLOSE; queue is closed (read loop only)
	credit   atomic.Int64 // what the client may still send, as far as the relay knows

	mu   sync.Mutex
	conn net.Conn
	done chan struct{}
	once sync.Once

	bytesUp, bytesDown atomic.Int64
}

// push queues DATA from the client (read loop only). A client that sends beyond its credit is
// closed 0x49 rather than blocking the tunnel's other streams.
func (s *stream) push(b []byte) {
	if s.inClosed {
		return
	}
	s.credit.Add(-1)
	select {
	case s.queue <- b:
	default:
		s.finish(reasonThrottled, true)
	}
}

// clientClose handles CLOSE from the client (read loop only): what is queued is still written,
// then the far end is closed.
func (s *stream) clientClose() {
	if !s.inClosed {
		s.inClosed = true
		close(s.queue)
	}
}

func (s *stream) run() {
	ctx, cancel := context.WithCancel(s.t.ctx)
	go func() {
		select {
		case <-s.done:
		case <-ctx.Done():
		}
		cancel()
	}()
	conn, reason := s.t.dial(ctx, s.host, s.port)
	cancel()
	if conn == nil {
		s.finish(reason, true)
		return
	}
	s.mu.Lock()
	select {
	case <-s.done: // closed while dialling
		s.mu.Unlock()
		conn.Close()
		return
	default:
	}
	s.conn = conn
	s.mu.Unlock()
	go s.pumpDown(conn)
	s.pumpUp(conn)
}

// pumpUp writes the client's DATA to the far end and refills the client's credit.
func (s *stream) pumpUp(conn net.Conn) {
	half := int64(s.t.lim.Credit / 2)
	for {
		select {
		case <-s.done:
			return
		case b, ok := <-s.queue:
			if !ok {
				s.finish(reasonVoluntary, false)
				return
			}
			if _, err := conn.Write(b); err != nil {
				s.finish(reasonNetwork, true)
				return
			}
			s.bytesUp.Add(int64(len(b)))
			// credit is an upper bound on DATA still to arrive under every CONTINUE sent so far, so it
			// is added to, never stored: a store would forget grants in flight and the read loop's
			// concurrent decrements, and refills sent before the client saw the last one would
			// each be spent in full (the client overwrites its credit) and overflow the queue. A
			// refill at credit < half then keeps the queue below Credit + half.
			if s.credit.Load() < half {
				if n := int64(s.t.lim.Credit) - int64(len(s.queue)); n > 0 {
					s.credit.Add(n)
					if err := s.t.send(encodeContinue(s.id, uint32(n))); err != nil {
						return
					}
				}
			}
		}
	}
}

// pumpDown sends what the far end writes to the client.
func (s *stream) pumpDown(conn net.Conn) {
	buf := make([]byte, 32<<10)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			if werr := s.t.down.WaitN(s.t.ctx, n); werr != nil {
				s.finish(reasonNetwork, false)
				return
			}
			s.t.touch()
			if werr := s.t.send(encodePacket(typeData, s.id, buf[:n])); werr != nil {
				s.finish(reasonNetwork, false)
				return
			}
			s.bytesDown.Add(int64(n))
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				s.finish(reasonVoluntary, true)
			} else {
				s.finish(reasonNetwork, true)
			}
			return
		}
	}
}

// finish closes the stream once: the far end, the table entry, a CLOSE to the client when notify,
// and the stream's log line (Decision 9: no payload, no credentials).
func (s *stream) finish(reason byte, notify bool) {
	s.once.Do(func() {
		s.mu.Lock()
		close(s.done)
		conn := s.conn
		s.mu.Unlock()
		if conn != nil {
			conn.Close()
		}
		s.t.smu.Lock()
		if s.t.streams[s.id] == s {
			delete(s.t.streams, s.id)
		}
		s.t.smu.Unlock()
		if notify && s.t.ctx.Err() == nil {
			_ = s.t.send(encodeClose(s.id, reason))
		}
		s.t.log.Info("stream closed", "stream", s.id, "host", s.host, "port", s.port,
			"bytes_up", s.bytesUp.Load(), "bytes_down", s.bytesDown.Load(),
			"duration", time.Since(s.started).Round(time.Millisecond), "close", fmt.Sprintf("%#02x", reason))
	})
}

// bearer returns the tunnel's workbench token for a bridged request, renewing it when less than
// RenewBefore is left and re-checking the session at most every SessionCheck, so a sign-out stops
// the bridge within that interval. errSessionExpired once the session has ended.
func (t *tunnel) bearer(ctx context.Context) (string, error) {
	t.amu.Lock()
	defer t.amu.Unlock()
	if t.needsSignIn {
		return "", errSessionExpired
	}
	now := time.Now()
	if t.tok.ExpiresAt.Sub(now) < t.lim.RenewBefore {
		nt, err := t.srv.tokens.issue(ctx, t.cookie)
		switch {
		case errors.Is(err, errSignedOut):
			t.signedOutLocked()
			return "", errSessionExpired
		case err != nil:
			if t.tok.ExpiresAt.After(now) {
				return t.tok.Access, nil
			}
			return "", err
		case nt.UserID != t.userID: // cannot happen with the same cookie; never mix users
			t.srv.revokeLater(nt.Access)
			t.signedOutLocked()
			return "", errSessionExpired
		}
		t.srv.revokeLater(t.tok.Access)
		t.tok, t.sessionCheck = nt, now
		return t.tok.Access, nil
	}
	if now.Sub(t.sessionCheck) >= t.lim.SessionCheck {
		ok, err := t.srv.tokens.signedIn(ctx, t.cookie)
		switch {
		case err != nil: // api unreachable: the token is still valid, the request will tell
		case !ok:
			t.signedOutLocked()
			return "", errSessionExpired
		default:
			t.sessionCheck = now
		}
	}
	return t.tok.Access, nil
}

// rejected is called when the api or git refused the token used for a bridged request. The session
// is re-checked at once: errSessionExpired when it ended; otherwise the token in use (a new one if
// used was still current) for a retry. Another error when the api cannot be asked.
func (t *tunnel) rejected(ctx context.Context, used string) (string, error) {
	t.amu.Lock()
	defer t.amu.Unlock()
	if t.needsSignIn {
		return "", errSessionExpired
	}
	if t.tok.Access != used && t.tok.Access != "" {
		return t.tok.Access, nil // renewed meanwhile
	}
	nt, err := t.srv.tokens.issue(ctx, t.cookie)
	switch {
	case errors.Is(err, errSignedOut):
		t.signedOutLocked()
		return "", errSessionExpired
	case err != nil:
		return "", err
	case nt.UserID != t.userID:
		t.srv.revokeLater(nt.Access)
		t.signedOutLocked()
		return "", errSessionExpired
	}
	t.srv.revokeLater(t.tok.Access)
	t.tok, t.sessionCheck = nt, time.Now()
	return t.tok.Access, nil
}

// signedOutLocked marks the tunnel as needing sign-in and drops its token (amu held).
func (t *tunnel) signedOutLocked() {
	if !t.needsSignIn {
		t.log.Info("tunnel session ended; bridge answers session_expired until re-attached")
	}
	t.needsSignIn = true
	t.srv.revokeLater(t.tok.Access)
	t.tok = token{}
	t.cookie = ""
}

// reattach replaces the tunnel's session and token after the learner signed in again.
func (t *tunnel) reattach(cookie string, nt token) {
	t.amu.Lock()
	old := t.tok.Access
	t.cookie, t.tok, t.needsSignIn, t.sessionCheck = cookie, nt, false, time.Now()
	t.amu.Unlock()
	t.srv.revokeLater(old)
	t.log.Info("tunnel re-attached to a new session")
}

// dropToken takes the token for revocation when the tunnel closes.
func (t *tunnel) dropToken() string {
	t.amu.Lock()
	defer t.amu.Unlock()
	a := t.tok.Access
	t.tok, t.cookie = token{}, ""
	return a
}
