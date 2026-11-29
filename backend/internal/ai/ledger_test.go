package ai

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// The call ledger and the model call gate (ai-usage-limits design.md Decisions 2 to 8 and 13).
// Database tests like worker_test.go. Written for the no-testing run: compiled by go vet, not run.

// insertCall writes an ended call of cost usd (job may be nil) that ended at endedAt.
func insertCall(t *testing.T, s *Service, job *uuid.UUID, task string, usd float64, endedAt time.Time) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if err := s.DB.Exec(`INSERT INTO ai_calls (id, job_id, job_kind, task, attempt, model, cost_usd, cost_source, outcome,
		started_at, ended_at) VALUES (?, ?, 'test', ?, 1, 'qwen3:4b', ?, 'prices', 'ok', ?, ?)`,
		id, job, task, usd, endedAt.Add(-time.Second), endedAt).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

// claimed enqueues a job of kind and claims it; it returns the job, its kind and the view.
func claimed(t *testing.T, s *Service, kind string) (Job, Kind, view) {
	t.Helper()
	enqueue(t, s, kind, nil, "x")
	v, err := s.read(t.Context(), s.DB, false)
	if err != nil {
		t.Fatal(err)
	}
	job, k, ok, err := s.claim(t.Context(), v, "")
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	return job, k, v
}

type callRowT struct {
	Task, Outcome, CostSource string
	CostUSD                   float64
	Attempt                   int
	InputTokens               int
	ErrorCode                 *string
}

func jobCalls(t *testing.T, s *Service, job uuid.UUID) []callRowT {
	t.Helper()
	var rows []callRowT
	if err := s.DB.Raw(`SELECT task, outcome, cost_source, cost_usd::float8 AS cost_usd, attempt, input_tokens, error_code
		FROM ai_calls WHERE job_id = ? ORDER BY attempt`, job).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func gateCode(err error) string {
	var ge *provider.GateError
	if errors.As(err, &ge) {
		return ge.Code
	}
	return ""
}

// A repaired review is two rows: review/invalid priced from the price table, then repair/ok with the
// provider's cost; the job sums both with the weaker source.
func TestLedgerRowsPerCallWithRepair(t *testing.T) {
	t.Parallel()
	registerTestKinds()
	s, f := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, `,"prices":{"qwen3:4b":{"input":2,"cachedInput":0.2,"output":10}}`)
	reported := 0.00042
	f.Push(provider.FakeStep{Response: provider.Response{Raw: []byte(`{}`), Usage: provider.Usage{Input: 15000, Output: 3000}}},
		provider.FakeStep{Response: provider.Response{Raw: []byte(`{"ok":true}`), Usage: provider.Usage{Input: 100, Output: 10, Reasoning: 4},
			CostUSD: &reported}})
	j := enqueue(t, s, kindFail, nil, "x")
	if _, err := s.pass(t.Context()); err != nil {
		t.Fatal(err)
	}
	calls := jobCalls(t, s, j.ID)
	if len(calls) != 2 {
		t.Fatalf("%d calls", len(calls))
	}
	if c := calls[0]; c.Task != TaskReview || c.Outcome != "invalid" || c.CostSource != "prices" || c.CostUSD != 0.06 ||
		c.Attempt != 1 || c.ErrorCode == nil || *c.ErrorCode != "invalid_output" {
		t.Fatalf("first call %+v", c)
	}
	if c := calls[1]; c.Task != TaskRepair || c.Outcome != "ok" || c.CostSource != "provider" || c.CostUSD != reported || c.Attempt != 2 {
		t.Fatalf("repair call %+v", c)
	}
	got := jobState(t, s, j.ID)
	if got.State != "done" || got.CostUSD != 0.06042 || got.CostSource != "prices" || got.InputTokens != 15100 {
		t.Fatalf("%+v", got)
	}
	var reasoning int
	s.DB.Raw(`SELECT reasoning_tokens FROM ai_calls WHERE job_id = ? AND task = 'repair'`, j.ID).Scan(&reasoning)
	if reasoning != 4 {
		t.Fatal("reasoning tokens", reasoning)
	}
	jobs := decode[struct{ Jobs []jobView }](t, serve(s, admin, "GET", "/api/v1/admin/ai/jobs", ""))
	if jobs.Jobs[0].Calls != 2 {
		t.Fatalf("calls %d", jobs.Jobs[0].Calls)
	}
}

// The call limit counts every call of the job over all its tries: 2 earlier calls + 1 now = 3.
func TestGateCallLimitAcrossTries(t *testing.T) {
	t.Parallel()
	registerTestKinds()
	s, f := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, `,"limits":{"callsPerJob":3}`)
	j := enqueue(t, s, kindFail, nil, "x")
	insertCall(t, s, &j.ID, TaskReview, 0, time.Now())
	insertCall(t, s, &j.ID, TaskReview, 0, time.Now())
	f.Push(provider.Fail(provider.KindTimeout, 0), provider.Fail(provider.KindTimeout, 0), provider.Fail(provider.KindTimeout, 0))
	if _, err := s.pass(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := jobState(t, s, j.ID)
	if got.State != "failed" || *got.ErrorCode != "ai_call_limit" || len(jobCalls(t, s, j.ID)) != 3 || len(f.Requests()) != 1 {
		t.Fatalf("%+v %d calls %d requests", got, len(jobCalls(t, s, j.ID)), len(f.Requests()))
	}
}

// Both caps reached: the daily one is named; without it the monthly one; Test connection is exempt.
func TestGateBudgetDailyBeforeMonthly(t *testing.T) {
	t.Parallel()
	registerTestKinds()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, `,"budget":{"monthlyUsd":1,"dailyUsd":1}`)
	job, k, v := claimed(t, s, kindFail)
	insertCall(t, s, nil, TaskReview, 2, time.Now())
	_, err := s.gate(v, job, k, gateOpts{MaxWait: time.Second}).Begin(t.Context(), provider.CallStart{Model: "qwen3:4b"})
	var ge *provider.GateError
	if !errors.As(err, &ge) || ge.Code != provider.GateBudgetExhausted || ge.Cap != CapDaily {
		t.Fatal(err)
	}
	serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"budget":{"dailyUsd":null}}`)
	v, _ = s.read(t.Context(), s.DB, false)
	_, err = s.gate(v, job, k, gateOpts{MaxWait: time.Second}).Begin(t.Context(), provider.CallStart{Model: "qwen3:4b"})
	if !errors.As(err, &ge) || ge.Cap != CapMonthly || ge.Message != "the monthly AI budget is exhausted" {
		t.Fatal(err)
	}
	tk, err := s.gate(v, job, k, gateOpts{ExemptBudget: true, MaxWait: time.Second}).Begin(t.Context(), provider.CallStart{Model: "qwen3:4b"})
	if err != nil || tk == nil {
		t.Fatal("an exempt gate was refused", err)
	}
}

// Two gates on one database share the rate window: the second waits until the first call leaves it.
func TestGateRateWindowSharedByTwoGates(t *testing.T) {
	t.Parallel()
	registerTestKinds()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, `,"limits":{"callsPerMinute":1}`)
	a, ka, v := claimed(t, s, kindFail)
	b, kb, _ := claimed(t, s, kindWait)
	if _, err := s.gate(v, a, ka, gateOpts{MaxWait: jobGateWait}).Begin(t.Context(), provider.CallStart{Model: "qwen3:4b"}); err != nil {
		t.Fatal(err)
	}
	// Without waiting time the second is refused.
	if _, err := s.gate(v, b, kb, gateOpts{}).Begin(t.Context(), provider.CallStart{Model: "qwen3:4b"}); gateCode(err) != provider.GateRateLimited {
		t.Fatal(err)
	}
	// With it, it sleeps; "a minute later" (the first call moved out of the window) it passes.
	var sleeps []time.Duration
	s.Sleep = func(_ context.Context, d time.Duration) error {
		sleeps = append(sleeps, d)
		return s.DB.Exec(`UPDATE ai_calls SET started_at = started_at - interval '61 seconds' WHERE job_id = ?`, a.ID).Error
	}
	if _, err := s.gate(v, b, kb, gateOpts{MaxWait: jobGateWait}).Begin(t.Context(), provider.CallStart{Model: "qwen3:4b"}); err != nil {
		t.Fatal(err)
	}
	if len(sleeps) != 1 || sleeps[0] < gateMinRound || sleeps[0] > gateMaxRound {
		t.Fatal(sleeps)
	}
	// The worker claims nothing while the window is full.
	enqueue(t, s, kindFail, nil, "y")
	if worked, err := s.pass(t.Context()); worked || err != nil {
		t.Fatal("claimed with a full rate window", err)
	}
}

// A job claimed again by another process (tries changed) is lost for the first one.
func TestGateJobLost(t *testing.T) {
	t.Parallel()
	registerTestKinds()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, "")
	job, k, v := claimed(t, s, kindFail)
	s.DB.Exec(`UPDATE ai_jobs SET tries = tries + 1 WHERE id = ?`, job.ID)
	if _, err := s.gate(v, job, k, gateOpts{MaxWait: time.Second}).Begin(t.Context(), provider.CallStart{Model: "qwen3:4b"}); gateCode(err) != provider.GateJobLost {
		t.Fatal(err)
	}
	if n := len(jobCalls(t, s, job.ID)); n != 0 {
		t.Fatal("a call row was reserved for a lost job")
	}
}

// Passing the gate extends the lease.
func TestGateExtendsLease(t *testing.T) {
	t.Parallel()
	registerTestKinds()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, "")
	job, k, v := claimed(t, s, kindFail)
	s.DB.Exec(`UPDATE ai_jobs SET lease_until = now() + interval '5 seconds' WHERE id = ?`, job.ID)
	if _, err := s.gate(v, job, k, gateOpts{MaxWait: time.Second}).Begin(t.Context(), provider.CallStart{Model: "qwen3:4b"}); err != nil {
		t.Fatal(err)
	}
	var later bool
	s.DB.Raw(`SELECT lease_until > now() + interval '60 seconds' FROM ai_jobs WHERE id = ?`, job.ID).Scan(&later)
	if !later {
		t.Fatal("lease not extended")
	}
}

// reap ends calls left without an end by a stopped process.
func TestReapEndsAbandonedCalls(t *testing.T) {
	t.Parallel()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	id := uuid.New()
	s.DB.Exec(`INSERT INTO ai_calls (id, job_kind, task, attempt, model, started_at)
		VALUES (?, 'review', 'review', 1, 'm', now() - interval '1 hour')`, id)
	fresh := uuid.New()
	s.DB.Exec(`INSERT INTO ai_calls (id, job_kind, task, attempt, model, started_at) VALUES (?, 'review', 'review', 1, 'm', now())`, fresh)
	if err := s.reap(t.Context()); err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		ID         uuid.UUID
		Outcome    *string
		ErrorCode  *string
		CostSource string
	}
	s.DB.Raw(`SELECT id, outcome, error_code, cost_source FROM ai_calls`).Scan(&rows)
	for _, r := range rows {
		switch r.ID {
		case id:
			if r.Outcome == nil || *r.Outcome != "error" || *r.ErrorCode != "worker_lost" || r.CostSource != "unknown" {
				t.Fatalf("%+v", r)
			}
		case fresh:
			if r.Outcome != nil {
				t.Fatal("a call in flight was ended")
			}
		}
	}
}

// Test connection is never refused for the budget and its calls are recorded.
func TestTestConnectionExemptFromBudget(t *testing.T) {
	t.Parallel()
	s, f := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, `,"budget":{"dailyUsd":0.01}`)
	insertCall(t, s, nil, TaskReview, 1, time.Now())
	f.Push(provider.Answer(`{"ok":true}`))
	w := serve(s, admin, "POST", "/api/v1/admin/ai/test", `{}`)
	res := decode[struct{ Results []testResult }](t, w)
	if w.Code != 200 || len(res.Results) != 1 || !res.Results[0].OK {
		t.Fatal(w.Body.String())
	}
	var n int
	s.DB.Raw(`SELECT count(*) FROM ai_calls c JOIN ai_jobs j ON j.id = c.job_id
		WHERE c.task = 'test' AND c.outcome = 'ok' AND j.kind = 'test' AND j.state = 'done'`).Scan(&n)
	if n != 1 {
		t.Fatal("test call not recorded", n)
	}
}

// Test connection at a full rate window reports ai_rate_limited as the model's result.
func TestTestConnectionRateLimited(t *testing.T) {
	t.Parallel()
	s, f := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, `,"limits":{"callsPerMinute":1}`)
	s.DB.Exec(`INSERT INTO ai_calls (id, job_kind, task, attempt, model, started_at) VALUES (gen_random_uuid(), 'review', 'review', 1, 'm', now())`)
	f.Push(provider.Answer(`{"ok":true}`))
	res := decode[struct{ Results []testResult }](t, serve(s, admin, "POST", "/api/v1/admin/ai/test", `{}`))
	if len(res.Results) != 1 || res.Results[0].OK || res.Results[0].Error.Code != "ai_rate_limited" {
		t.Fatalf("%+v", res.Results)
	}
}
