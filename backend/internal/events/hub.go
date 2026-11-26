package events

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// bufferSize is how many deliveries a subscription holds before it overflows into a Resync.
const bufferSize = 64

// Delivery is what a subscription receives: an event's type and data, or a Resync.
type Delivery struct {
	Type string // an event type, or Resync
	Data json.RawMessage
}

// Sub is one subscription to a user's events. Receive from C until Done is closed.
type Sub struct {
	C    <-chan Delivery
	Done <-chan struct{}

	c    chan Delivery
	done chan struct{}
	hub  *Hub
	user uuid.UUID
}

// Close ends the subscription. It is safe to call more than once and after Hub.Shutdown.
func (s *Sub) Close() {
	h := s.hub
	h.mu.Lock()
	defer h.mu.Unlock()
	if subs, ok := h.subs[s.user]; ok && subs[s] {
		delete(subs, s)
		if len(subs) == 0 {
			delete(h.subs, s.user)
		}
		close(s.done)
	}
}

// Hub listens on Channel with its own database connection and hands each event to the local
// subscriptions of its recipients. It is safe for concurrent use.
type Hub struct {
	url string
	log *slog.Logger

	minBackoff, maxBackoff time.Duration

	mu     sync.Mutex
	subs   map[uuid.UUID]map[*Sub]bool
	closed bool
}

// NewHub returns a hub that listens through databaseURL once Run is called.
func NewHub(databaseURL string, log *slog.Logger) *Hub {
	return &Hub{
		url:        databaseURL,
		log:        log,
		minBackoff: time.Second,
		maxBackoff: 30 * time.Second,
		subs:       map[uuid.UUID]map[*Sub]bool{},
	}
}

// Subscribe returns a new subscription to user's events; a user may hold any number. After
// Shutdown it returns a subscription whose Done is already closed.
func (h *Hub) Subscribe(user uuid.UUID) *Sub {
	s := &Sub{c: make(chan Delivery, bufferSize), done: make(chan struct{}), hub: h, user: user}
	s.C, s.Done = s.c, s.done
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		close(s.done)
		return s
	}
	if h.subs[user] == nil {
		h.subs[user] = map[*Sub]bool{}
	}
	h.subs[user][s] = true
	return s
}

// Shutdown closes every subscription's Done and refuses new subscriptions.
func (h *Hub) Shutdown() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for _, subs := range h.subs {
		for s := range subs {
			close(s.done)
		}
	}
	h.subs = map[uuid.UUID]map[*Sub]bool{}
}

// Run listens until ctx ends. When the connection fails it reconnects with backoff (doubling up to
// maxBackoff) and, once listening again, sends Resync to every subscription: notifications sent in
// between are lost.
func (h *Hub) Run(ctx context.Context) {
	backoff := h.minBackoff
	for ctx.Err() == nil {
		err := h.listen(ctx, func() { backoff = h.minBackoff })
		if ctx.Err() != nil {
			return
		}
		h.log.Warn("events: listener failed, reconnecting", "err", err, "in", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(2*backoff, h.maxBackoff)
	}
}

// listen runs one connection's LISTEN loop until it fails or ctx ends. listening is called once
// the connection is listening.
func (h *Hub) listen(ctx context.Context, listening func()) error {
	conn, err := pgx.Connect(ctx, h.url)
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()
	if _, err := conn.Exec(ctx, "LISTEN "+Channel); err != nil {
		return err
	}
	listening()
	// ponytail: also on the first connect; at startup there are no subscriptions, and streams
	// opened while the listener was down do need it.
	h.resyncAll()
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		var p payload
		if err := json.Unmarshal([]byte(n.Payload), &p); err != nil || p.Type == "" {
			h.log.Warn("events: skipping malformed notification", "payload", n.Payload, "err", err)
			continue
		}
		h.deliver(p.Users, Delivery{Type: p.Type, Data: p.Data})
	}
}

func (h *Hub) deliver(users []uuid.UUID, d Delivery) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, u := range users {
		for s := range h.subs[u] {
			s.send(d)
		}
	}
}

func (h *Hub) resyncAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, subs := range h.subs {
		for s := range subs {
			s.send(Delivery{Type: Resync})
		}
	}
}

// send never blocks. On a full buffer it drops what is buffered and leaves a single Resync, which
// subsumes it. Only the hub sends, under h.mu, so after the drain the Resync fits.
func (s *Sub) send(d Delivery) {
	select {
	case s.c <- d:
		return
	default:
	}
drain:
	for {
		select {
		case <-s.c:
		default:
			break drain
		}
	}
	s.c <- Delivery{Type: Resync}
}
