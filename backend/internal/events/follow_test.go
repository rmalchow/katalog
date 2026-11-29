package events

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// fakePresence records the presence calls of following streams.
type fakePresence struct {
	mu    sync.Mutex
	calls []string
}

func (p *fakePresence) add(c string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, c)
}

func (p *fakePresence) Open(_ context.Context, _, _ uuid.UUID) error { p.add("open"); return nil }
func (p *fakePresence) Touch(_ context.Context, _ uuid.UUID) error   { p.add("touch"); return nil }
func (p *fakePresence) Close(_ context.Context, _ uuid.UUID) error   { p.add("close"); return nil }

func (p *fakePresence) has(c string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, x := range p.calls {
		if x == c {
			return true
		}
	}
	return false
}

// openQuery opens a stream at srv with the given query, like open.
func openQuery(t *testing.T, srv *httptest.Server, query string, user uuid.UUID) *stream {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), "GET", srv.URL+query, nil)
	req.Header.Set("X-User", user.String())
	req.Header.Set("X-Session", uuid.NewString())
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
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

func helloFollow(t *testing.T, rec string) bool {
	t.Helper()
	data, ok := strings.CutPrefix(rec, "event: hello\ndata: ")
	if !ok {
		t.Fatalf("got %q, want hello", rec)
	}
	var v struct{ Follow bool }
	if err := json.Unmarshal([]byte(data), &v); err != nil {
		t.Fatal(err)
	}
	return v.Follow
}

func TestStreamFollowFlagAndNavigate(t *testing.T) {
	t.Parallel()
	h := idleHub()
	p := &fakePresence{}
	f := &fakeSessions{dead: map[uuid.UUID]bool{}}
	srv := httptest.NewServer(Handler(h, f, p, 50*time.Millisecond))
	t.Cleanup(srv.Close)
	bob := uuid.New()

	following := openQuery(t, srv, "?follow=1", bob)
	following.next(t)
	if !helloFollow(t, following.next(t)) {
		t.Fatal("hello of ?follow=1 says follow false")
	}
	normal := openQuery(t, srv, "", bob)
	normal.next(t)
	if helloFollow(t, normal.next(t)) {
		t.Fatal("hello without follow says follow true")
	}

	nav := Delivery{Type: Navigate, Data: json.RawMessage(`{"path":"/dashboard","label":"Dashboard","client":null}`)}
	h.deliver([]uuid.UUID{bob}, nav)
	h.deliver([]uuid.UUID{bob}, Delivery{Type: "review.posted", Data: json.RawMessage(`{}`)})

	want := "event: navigate\ndata: {\"path\":\"/dashboard\",\"label\":\"Dashboard\",\"client\":null}\n"
	for r := following.next(t); r != want; r = following.next(t) {
		if !strings.HasPrefix(r, ": ping") {
			t.Fatalf("following stream got %q, want navigate", r)
		}
	}
	for r := normal.next(t); !strings.HasPrefix(r, "event: review.posted"); r = normal.next(t) {
		if strings.Contains(r, "navigate") {
			t.Fatalf("normal stream carried %q", r)
		}
	}

	deadline := time.Now().Add(5 * time.Second)
	for !(p.has("open") && p.has("touch")) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !p.has("open") || !p.has("touch") {
		t.Fatalf("presence calls %v, want open and touch", p.calls)
	}
	_ = following.resp.Body.Close()
	deadline = time.Now().Add(5 * time.Second)
	for !p.has("close") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !p.has("close") {
		t.Fatal("presence not closed when the stream ended")
	}
}
