package events

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
)

// fakeSessions authenticates by the X-User / X-Session headers; a session is alive unless killed.
type fakeSessions struct {
	mu   sync.Mutex
	dead map[uuid.UUID]bool
}

func (f *fakeSessions) Current(r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	u, err1 := uuid.Parse(r.Header.Get("X-User"))
	s, err2 := uuid.Parse(r.Header.Get("X-Session"))
	return u, s, err1 == nil && err2 == nil
}

func (f *fakeSessions) Alive(_ context.Context, s uuid.UUID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.dead[s], nil
}

func (f *fakeSessions) kill(s uuid.UUID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dead[s] = true
}

func newStreamServer(t *testing.T, h *Hub, heartbeat time.Duration) (*httptest.Server, *fakeSessions) {
	t.Helper()
	f := &fakeSessions{dead: map[uuid.UUID]bool{}}
	srv := httptest.NewServer(Handler(h, f, nil, heartbeat))
	t.Cleanup(srv.Close)
	return srv, f
}

func get(t *testing.T, srv *httptest.Server, user, session uuid.UUID) *http.Response {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), "GET", srv.URL, nil)
	if user != uuid.Nil {
		req.Header.Set("X-User", user.String())
		req.Header.Set("X-Session", session.String())
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

// stream is an open response, read record by record (a record ends with a blank line).
type stream struct {
	resp    *http.Response
	records chan string // closed when the response ends
}

func open(t *testing.T, srv *httptest.Server, user, session uuid.UUID) *stream {
	t.Helper()
	resp := get(t, srv, user, session)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	s := &stream{resp: resp, records: make(chan string, 64)}
	go func() {
		defer close(s.records)
		br := bufio.NewReader(resp.Body)
		var rec strings.Builder
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				return
			}
			if line == "\n" {
				s.records <- rec.String()
				rec.Reset()
				continue
			}
			rec.WriteString(line)
		}
	}()
	return s
}

func (s *stream) next(t *testing.T) string {
	t.Helper()
	select {
	case r, ok := <-s.records:
		if !ok {
			t.Fatal("stream ended")
		}
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("no record within 5 s")
		return ""
	}
}

func (s *stream) ends(t *testing.T) {
	t.Helper()
	select {
	case r, ok := <-s.records:
		if ok {
			t.Fatalf("got %q, want the end of the stream", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stream did not end within 5 s")
	}
}

// hello checks rec is a hello record and returns its stream id.
func hello(t *testing.T, rec string) string {
	t.Helper()
	data, ok := strings.CutPrefix(rec, "event: hello\ndata: ")
	if !ok {
		t.Fatalf("got %q, want hello", rec)
	}
	var v struct{ Stream uuid.UUID }
	if err := json.Unmarshal([]byte(data), &v); err != nil || v.Stream == uuid.Nil {
		t.Fatalf("hello data %q: %v", data, err)
	}
	return v.Stream.String()
}

func errorCode(t *testing.T, resp *http.Response, status int) string {
	t.Helper()
	if resp.StatusCode != status {
		t.Fatalf("status %d, want %d", resp.StatusCode, status)
	}
	var e struct{ Error struct{ Code string } }
	if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
		t.Fatal(err)
	}
	return e.Error.Code
}

func idleHub() *Hub { return NewHub("", slog.New(slog.DiscardHandler)) }

func TestStreamOpensAndCarriesEvents(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	h, _ := startHub(t, gdb)
	srv, _ := newStreamServer(t, h, time.Hour)
	bob := uuid.New()
	s := open(t, srv, bob, uuid.New())

	for k, want := range map[string]string{"Content-Type": "text/event-stream", "Cache-Control": "no-store", "X-Accel-Buffering": "no"} {
		if got := s.resp.Header.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if r := s.next(t); r != "retry: 5000\n" {
		t.Fatalf("first record %q, want retry: 5000", r)
	}
	hello(t, s.next(t))

	attempt := uuid.New()
	publish(t, gdb, Event{Type: "someone.else", Users: []uuid.UUID{uuid.New()}})
	publish(t, gdb, Event{Type: "review.posted", Users: []uuid.UUID{bob}, Data: map[string]any{"attempt": attempt}})
	want := fmt.Sprintf("event: review.posted\ndata: {\"attempt\":%q}\n", attempt)
	if r := s.next(t); r != want {
		t.Fatalf("got %q, want %q", r, want) // also proves: no id: line, nothing for others
	}
}

func TestStreamAnonymous(t *testing.T) {
	t.Parallel()
	srv, _ := newStreamServer(t, idleHub(), time.Hour)
	if code := errorCode(t, get(t, srv, uuid.Nil, uuid.Nil), http.StatusUnauthorized); code != "unauthorized" {
		t.Fatalf("code %q", code)
	}
}

func TestStreamSeventeenth(t *testing.T) {
	t.Parallel()
	srv, _ := newStreamServer(t, idleHub(), time.Hour)
	bob := uuid.New()
	var first *stream
	for i := range maxStreams {
		s := open(t, srv, bob, uuid.New())
		s.next(t)
		hello(t, s.next(t))
		if i == 0 {
			first = s
		}
	}
	if code := errorCode(t, get(t, srv, bob, uuid.New()), http.StatusTooManyRequests); code != "too_many_streams" {
		t.Fatalf("code %q", code)
	}
	open(t, srv, uuid.New(), uuid.New()).next(t) // another user is not limited

	_ = first.resp.Body.Close() // a closed stream frees its slot
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp := get(t, srv, bob, uuid.New())
		if resp.StatusCode == http.StatusOK {
			return
		}
		_ = resp.Body.Close()
		if time.Now().After(deadline) {
			t.Fatal("slot not released")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestStreamPingAndSessionCheck(t *testing.T) {
	t.Parallel()
	srv, f := newStreamServer(t, idleHub(), 20*time.Millisecond)
	session := uuid.New()
	s := open(t, srv, uuid.New(), session)
	s.next(t)
	hello(t, s.next(t))
	for range 2 {
		if r := s.next(t); r != ": ping\n" {
			t.Fatalf("got %q, want ping", r)
		}
	}
	f.kill(session)
	for {
		r := s.next(t)
		if r == ": ping\n" { // one may be in flight
			continue
		}
		if r != "event: session.ended\ndata: {}\n" {
			t.Fatalf("got %q, want session.ended", r)
		}
		break
	}
	s.ends(t)
}

func TestStreamSessionEndedOnlyForDeadSession(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	h, _ := startHub(t, gdb)
	srv, f := newStreamServer(t, h, time.Hour)
	bob, gone, kept := uuid.New(), uuid.New(), uuid.New()
	sGone, sKept := open(t, srv, bob, gone), open(t, srv, bob, kept)
	for _, s := range []*stream{sGone, sKept} {
		s.next(t)
		hello(t, s.next(t))
	}

	f.kill(gone)
	publish(t, gdb, Event{Type: SessionEnded, Users: []uuid.UUID{bob}})
	if r := sGone.next(t); r != "event: session.ended\ndata: {}\n" {
		t.Fatalf("got %q, want session.ended", r)
	}
	sGone.ends(t)
	m := marker(t, gdb, bob)
	if r := sKept.next(t); r != "event: "+m+"\ndata: {}\n" {
		t.Fatalf("surviving stream got %q, want only the marker", r)
	}
}

func TestStreamResyncSendsHelloAgain(t *testing.T) {
	t.Parallel()
	h := idleHub()
	srv, _ := newStreamServer(t, h, time.Hour)
	s := open(t, srv, uuid.New(), uuid.New())
	s.next(t)
	id := hello(t, s.next(t))
	h.resyncAll()
	if again := hello(t, s.next(t)); again != id {
		t.Fatalf("resync hello names stream %s, want %s", again, id)
	}
}

func TestStreamEndsOnShutdown(t *testing.T) {
	t.Parallel()
	h := idleHub()
	srv, _ := newStreamServer(t, h, time.Hour)
	s := open(t, srv, uuid.New(), uuid.New())
	s.next(t)
	hello(t, s.next(t))
	h.Shutdown()
	s.ends(t)
}
