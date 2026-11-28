package events

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

// Heartbeat is how often a stream sends ": ping" and re-checks its session: below the 30-60 s idle
// timeouts common in proxies.
const Heartbeat = 25 * time.Second

// SessionEnded is the event type that makes streams re-check their session at once. It is
// published when sessions are deleted or a user disabled, and on the wire only for a dead session.
const SessionEnded = "session.ended"

const (
	maxStreams   = 16               // per user per process
	writeTimeout = 10 * time.Second // a client that does not read for this long is dropped
)

// Sessions is what the stream needs from identity, without importing it.
type Sessions interface {
	// Current returns the user and session of a session-authenticated request.
	Current(r *http.Request) (user, session uuid.UUID, ok bool)
	// Alive reports whether the session exists, is unexpired and its user active,
	// without sliding its expiry.
	Alive(ctx context.Context, session uuid.UUID) (bool, error)
}

// Handler serves GET /api/v1/events: a Server-Sent Events stream of the session user's events.
// With ?follow=1 the stream is following (follow-agent design.md Decision 2): it records its
// presence through presence (nil records nothing) and is the only kind that writes navigate events.
// heartbeat is normally Heartbeat; tests shorten it.
func Handler(hub *Hub, sessions Sessions, presence Presence, heartbeat time.Duration) http.Handler {
	var mu sync.Mutex
	open := map[uuid.UUID]int{}
	acquire := func(u uuid.UUID) bool {
		mu.Lock()
		defer mu.Unlock()
		if open[u] >= maxStreams {
			return false
		}
		open[u]++
		return true
	}
	release := func(u uuid.UUID) {
		mu.Lock()
		defer mu.Unlock()
		if open[u]--; open[u] == 0 {
			delete(open, u)
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, session, ok := sessions.Current(r)
		if !ok {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "sign-in required")
			return
		}
		if !acquire(user) {
			httpx.Error(w, http.StatusTooManyRequests, "too_many_streams", fmt.Sprintf("at most %d open streams per user", maxStreams))
			return
		}
		defer release(user)

		sub := hub.Subscribe(user)
		defer sub.Close()

		rc := http.NewResponseController(w)
		// The server may one day set a WriteTimeout, which would kill every stream; send sets a
		// deadline per write instead.
		_ = rc.SetWriteDeadline(time.Time{})
		h := w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)

		send := func(record string) bool {
			if err := rc.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
				return false
			}
			if _, err := fmt.Fprint(w, record); err != nil {
				return false
			}
			return rc.Flush() == nil
		}
		follow := r.URL.Query().Get("follow") == "1"
		stream := uuid.New()
		hello := fmt.Sprintf("event: hello\ndata: {\"stream\":%q,\"follow\":%t}\n\n", stream.String(), follow)
		// alive treats a failed check as alive: a database hiccup must not sign every tab out.
		alive := func() bool {
			ok, err := sessions.Alive(r.Context(), session)
			if err != nil {
				if r.Context().Err() == nil {
					slog.Warn("events: session check failed", "err", err)
				}
				return true
			}
			return ok
		}
		ended := func() { send("event: " + SessionEnded + "\ndata: {}\n\n") }

		if !send("retry: 5000\n\n" + hello) {
			return
		}
		// Presence failures are logged, never fatal: the stream works, "shown" may be wrong a while.
		presenceDo := func(what string, f func(context.Context) error) {
			if presence == nil || !follow {
				return
			}
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
			defer cancel()
			if err := f(ctx); err != nil {
				slog.Warn("events: presence "+what+" failed", "err", err)
			}
		}
		presenceDo("open", func(ctx context.Context) error { return presence.Open(ctx, user, stream) })
		defer presenceDo("close", func(ctx context.Context) error { return presence.Close(ctx, stream) })
		tick := time.NewTicker(heartbeat)
		defer tick.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-sub.Done:
				return
			case <-tick.C:
				if !alive() {
					ended()
					return
				}
				if !send(": ping\n\n") {
					return
				}
				presenceDo("touch", func(ctx context.Context) error { return presence.Touch(ctx, stream) })
			case d := <-sub.C:
				var record string
				switch d.Type {
				case Resync:
					record = hello
				case SessionEnded:
					if !alive() {
						ended()
						return
					}
					continue
				case Navigate:
					if !follow {
						continue
					}
					fallthrough
				default:
					// One line: a raw NOTIFY could carry pretty-printed JSON, which would break the record.
					var data bytes.Buffer
					if json.Compact(&data, d.Data) != nil {
						data.Reset()
						data.WriteString("{}")
					}
					record = fmt.Sprintf("event: %s\ndata: %s\n\n", d.Type, data.Bytes())
				}
				if !send(record) {
					return
				}
			}
		}
	})
}
