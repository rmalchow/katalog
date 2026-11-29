package questionnaires

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/oauth"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// waitAsync starts GET …/{id}/result?wait=n on s as u with cred and ctx; the answer arrives on the
// returned channel (Code 0 when the handler returned without writing).
func waitAsync(t *testing.T, ctx context.Context, s *Service, u *identity.User, cred *oauth.Credential, id string, n int) <-chan res {
	t.Helper()
	out := make(chan res, 1)
	go func() {
		out <- callCtx(t, ctx, s, u, cred, "GET", fmt.Sprintf("%s/%s/result?wait=%d", base, id, n))
	}()
	return out
}

func callCtx(t *testing.T, ctx context.Context, s *Service, u *identity.User, cred *oauth.Credential, method, path string) res {
	if cred != nil {
		ctx = oauth.WithCredential(ctx, cred)
	}
	return callSvc(t, s, u, nil, method, path, "", ctx)
}

// waiting blocks until s holds n waiting requests of u.
func waiting(t *testing.T, s *Service, u *identity.User, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.waitMu.Lock()
		got := s.waits[u.ID]
		s.waitMu.Unlock()
		if got == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d waiting requests, want %d", got, n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func recvRes(t *testing.T, c <-chan res, within time.Duration) res {
	t.Helper()
	select {
	case r := <-c:
		return r
	case <-time.After(within):
		t.Fatalf("no answer within %s", within)
		return res{}
	}
}

func pending(t *testing.T, c <-chan res, d time.Duration) {
	t.Helper()
	select {
	case r := <-c:
		t.Fatalf("answered early: %d %s", r.Code, r.Raw)
	case <-time.After(d):
	}
}

func TestWaitImmediate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.s.hub = startHub(t, f.db)
	id := f.create(t, f.bob, claudeCode, "")

	// wait=0 and no wait answer the current state at once.
	for _, q := range []string{"", "?wait=0"} {
		if r := f.call(t, f.bob, claudeCode, "GET", base+"/"+id+"/result"+q, ""); r.Code != 200 || r.str("status") != "open" {
			t.Fatalf("%q: %d %s", q, r.Code, r.Raw)
		}
	}
	for _, q := range []string{"120", "-1", "x"} {
		if r := f.call(t, f.bob, claudeCode, "GET", base+"/"+id+"/result?wait="+q, ""); r.Code != 400 || r.errCode() != "bad_request" {
			t.Errorf("wait=%s: %d %s", q, r.Code, r.Raw)
		}
	}
	// Final: answered at once even with a long wait.
	f.call(t, f.bob, nil, "POST", base+"/"+id+"/decline", "")
	start := time.Now()
	if r := f.call(t, f.bob, claudeCode, "GET", base+"/"+id+"/result?wait=50", ""); r.str("status") != "declined" || time.Since(start) > 2*time.Second {
		t.Fatalf("final: %s after %s", r.Raw, time.Since(start))
	}
	// Not answered in time: open with the expiry.
	id = f.create(t, f.bob, claudeCode, "")
	r := recvRes(t, waitAsync(t, t.Context(), f.s, f.bob, claudeCode, id, 1), 5*time.Second)
	if r.str("status") != "open" || r.str("expiresAt") == "" {
		t.Fatalf("timed out: %s", r.Raw)
	}
	waiting(t, f.s, f.bob, 0)
	// Not the caller's.
	if r := f.call(t, f.alice, nil, "GET", base+"/"+id+"/result?wait=5", ""); r.Code != 404 {
		t.Fatalf("alice: %d", r.Code)
	}
}

// The wait sits on process A; drafts and the submit go through process B with its own hub.
func TestWaitAcrossProcesses(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := New(f.db, startHub(t, f.db), repos.New(f.db, repos.Config{}), publicURL)
	b := New(f.db, startHub(t, f.db), repos.New(f.db, repos.Config{}), publicURL)
	id := f.create(t, f.bob, claudeCode, "")

	c := waitAsync(t, t.Context(), a, f.bob, claudeCode, id, 50)
	waiting(t, a, f.bob, 1)
	for q, v := range map[string]string{"goroutines": "2", "focus": `["channels","ctx"]`} {
		if r := callSvc(t, b, f.bob, nil, "PUT", base+"/"+id+"/answers/"+q, `{"value":`+v+`}`); r.Code != 200 {
			t.Fatalf("draft %d %s", r.Code, r.Raw)
		}
	}
	pending(t, c, 500*time.Millisecond) // a draft does not end the wait
	if r := callSvc(t, b, f.bob, nil, "POST", base+"/"+id+"/submit", ""); r.Code != 200 {
		t.Fatalf("submit %d %s", r.Code, r.Raw)
	}
	submitted := time.Now()
	r := recvRes(t, c, 5*time.Second)
	if time.Since(submitted) > time.Second {
		t.Errorf("answered %s after the submit", time.Since(submitted))
	}
	answers, _ := r.Body["answers"].(map[string]any)
	if r.str("status") != "submitted" || r.str("submittedAt") == "" || len(answers) != 2 {
		t.Fatalf("result %s", r.Raw)
	}
	waiting(t, a, f.bob, 0)
}

func TestWaitExpires(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.s.hub = startHub(t, f.db)
	id := f.create(t, f.bob, claudeCode, "")
	f.exec(t, `UPDATE questionnaires SET expires_at = now() + interval '1500 milliseconds' WHERE id = ?`, id)
	start := time.Now()
	r := recvRes(t, waitAsync(t, t.Context(), f.s, f.bob, claudeCode, id, 50), 10*time.Second)
	if r.str("status") != "expired" || r.str("endedAt") == "" {
		t.Fatalf("result %s", r.Raw)
	}
	if d := time.Since(start); d < time.Second || d > 4*time.Second {
		t.Errorf("answered after %s, want about 1.5 s", d)
	}
}

// A Resync (here: the hub's listener reconnects) makes the wait re-read, so a change whose event
// was lost still ends it.
func TestWaitResync(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	u, err := url.Parse(dbtest.URL(t, f.db))
	if err != nil {
		t.Fatal(err)
	}
	app := "katalog-q-hub-" + uuid.NewString()[:8]
	q := u.Query()
	q.Set("application_name", app)
	u.RawQuery = q.Encode()
	hub := events.NewHub(u.String(), slog.New(slog.DiscardHandler))
	probe := hub.Subscribe(uuid.New())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { hub.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	if d := <-probe.C; d.Type != events.Resync {
		t.Fatalf("probe %s", d.Type)
	}
	probe.Close()
	f.s.hub = hub

	id := f.create(t, f.bob, claudeCode, "")
	c := waitAsync(t, t.Context(), f.s, f.bob, claudeCode, id, 50)
	waiting(t, f.s, f.bob, 1)
	time.Sleep(100 * time.Millisecond) // past the subscription and the first read
	// A change without an event, then the listener's connection drops.
	f.exec(t, `UPDATE questionnaires SET status = 'cancelled', ended_at = now() WHERE id = ?`, id)
	pending(t, c, 300*time.Millisecond)
	f.exec(t, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE application_name = ?`, app)
	if r := recvRes(t, c, 10*time.Second); r.str("status") != "cancelled" {
		t.Fatalf("result %s", r.Raw)
	}
}

func TestWaitEndsOnShutdown(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.s.hub = startHub(t, f.db)
	id := f.create(t, f.bob, claudeCode, "")
	c := waitAsync(t, t.Context(), f.s, f.bob, claudeCode, id, 50)
	waiting(t, f.s, f.bob, 1)
	time.Sleep(100 * time.Millisecond)
	f.s.hub.Shutdown()
	if r := recvRes(t, c, 2*time.Second); r.Code != 200 || r.str("status") != "open" {
		t.Fatalf("result %d %s", r.Code, r.Raw)
	}
	waiting(t, f.s, f.bob, 0)
}

func TestWaitLimitAndDisconnect(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.s.hub = startHub(t, f.db)
	id := f.create(t, f.bob, claudeCode, "")
	ctx, cancel := context.WithCancel(t.Context())
	var waits []<-chan res
	for range maxWaitsPerUser {
		waits = append(waits, waitAsync(t, ctx, f.s, f.bob, claudeCode, id, 50))
	}
	waiting(t, f.s, f.bob, maxWaitsPerUser)
	r := f.call(t, f.bob, claudeCode, "GET", base+"/"+id+"/result?wait=50", "")
	if r.Code != 429 || r.errCode() != "too_many_waits" {
		t.Fatalf("17th: %d %s", r.Code, r.Raw)
	}
	// Other users and wait=0 are not limited.
	if r := f.call(t, f.bob, claudeCode, "GET", base+"/"+id+"/result", ""); r.Code != 200 {
		t.Fatalf("wait=0: %d", r.Code)
	}
	// The clients go away: every slot is released, and nothing was written.
	cancel()
	for _, c := range waits {
		if r := recvRes(t, c, 2*time.Second); r.Code != 200 || r.Raw != "" {
			// httptest's recorder reports 200 with an empty body when nothing was written.
			t.Fatalf("after disconnect: %d %q", r.Code, r.Raw)
		}
	}
	waiting(t, f.s, f.bob, 0)
	if r := recvRes(t, waitAsync(t, t.Context(), f.s, f.bob, claudeCode, id, 1), 5*time.Second); r.Code != 200 {
		t.Fatalf("after release: %d %s", r.Code, r.Raw)
	}
}
