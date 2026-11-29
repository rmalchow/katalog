package ai

import (
	"context"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// A job whose model call is cut off by the worker's context (shutdown) fails at once as
// interrupted; the call is recorded as interrupted, not as a provider failure (ai-cleanups
// Decision 1).
func TestInterruptedOnShutdown(t *testing.T) {
	t.Parallel()
	registerTestKinds()
	s, f := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, "")
	user := createUser(t, s.DB, identity.RoleUser)
	j := enqueue(t, s, kindFail, &user.ID, "x")
	f.Push(provider.FakeStep{Delay: time.Minute, Response: provider.Response{}})
	ctx, cancel := context.WithCancel(t.Context())
	// Cancel once the model call is under way, not after a fixed time: on a slow machine a timer
	// can fire while the job is still being claimed, which cancels the claim instead.
	go func() {
		for len(f.Requests()) == 0 && ctx.Err() == nil {
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
	}()
	if _, err := s.pass(ctx); err != nil {
		t.Fatal(err)
	}
	got := jobState(t, s, j.ID)
	if got.State != "failed" || got.ErrorCode == nil || *got.ErrorCode != CodeInterrupted ||
		got.ErrorMessage == nil || *got.ErrorMessage != "The job was interrupted (server restart)." || got.LeaseUntil != nil {
		t.Fatalf("%+v", got)
	}
	var calls []struct{ Outcome, ErrorCode string }
	s.DB.Raw(`SELECT outcome, error_code FROM ai_calls WHERE job_id = ?`, j.ID).Scan(&calls)
	if len(calls) != 1 || calls[0].Outcome != "error" || calls[0].ErrorCode != CodeInterrupted {
		t.Fatalf("%+v", calls)
	}
	var failures int
	s.DB.Raw(`SELECT consecutive_failures FROM ai_provider_state`).Scan(&failures)
	if failures != 0 {
		t.Fatalf("breaker counted the interruption: %d", failures)
	}
	// A failed job is no quota use: CountUserJobs over the counted states sees nothing.
	if n, err := CountUserJobs(t.Context(), s.DB, kindFail, user.ID, time.Now().Add(-time.Hour), "queued", "running", "done"); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}

// A running job whose worker's lock no session holds belongs to a process that is gone and fails at
// once, before its lease expires; the jobs of a live worker stay running (Decision 2).
func TestOrphansFailedAtOnce(t *testing.T) {
	t.Parallel()
	registerTestKinds()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, "")
	if err := s.registerWorker(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.releaseWorker)
	mine, gone := enqueue(t, s, kindFail, nil, "a"), enqueue(t, s, kindWait, nil, "b")
	v, _ := s.read(t.Context(), s.DB, false)
	for range 2 {
		if _, _, ok, err := s.claim(t.Context(), v, ""); !ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	if w := jobState(t, s, mine.ID); w.State != "running" {
		t.Fatal(w.State)
	}
	// A previous process's job: a worker number nobody holds a lock on.
	s.DB.Exec(`UPDATE ai_jobs SET worker = 7 WHERE id = ?`, gone.ID)
	if err := s.reap(t.Context()); err != nil {
		t.Fatal(err)
	}
	if g := jobState(t, s, gone.ID); g.State != "failed" || *g.ErrorCode != CodeInterrupted {
		t.Fatalf("%+v", g)
	}
	if m := jobState(t, s, mine.ID); m.State != "running" {
		t.Fatalf("live worker's job: %s", m.State)
	}
	// This process stops without finishing its job; the next one fails it at start.
	s.releaseWorker()
	next := New(s.DB, config.AIEnv{}, serverKey)
	if err := next.failOrphans(t.Context()); err != nil {
		t.Fatal(err)
	}
	if m := jobState(t, s, mine.ID); m.State != "failed" || *m.ErrorCode != CodeInterrupted {
		t.Fatalf("%+v", m)
	}
}
