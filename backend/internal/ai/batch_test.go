package ai

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/ai/untrusted"
	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// Batched jobs (kata-checks design.md Decision 13), the Failed hook, CheckReadiness, batch prices and
// the new settings. Written for the no-testing run: compiled by go vet, not run.

// fakeBatch is a provider.BatchProvider: single calls go to the embedded Fake, batches are scripted.
type fakeBatch struct {
	*provider.Fake
	mu        sync.Mutex
	submitted [][]provider.BatchRequest
	submitErr error
	status    func(id string, reqs []provider.BatchRequest) provider.BatchStatus
}

func (f *fakeBatch) BatchProtocol() string { return provider.BatchAnthropic }

func (f *fakeBatch) SubmitBatch(_ context.Context, rs []provider.BatchRequest) (provider.Batch, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.submitErr != nil {
		return provider.Batch{}, f.submitErr
	}
	f.submitted = append(f.submitted, rs)
	return provider.Batch{ID: "msgbatch_test", ExpiresAt: time.Now().Add(25 * time.Hour)}, nil
}

func (f *fakeBatch) PollBatch(_ context.Context, id string) (provider.BatchStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.status == nil || len(f.submitted) == 0 {
		return provider.BatchStatus{}, nil
	}
	return f.status(id, f.submitted[len(f.submitted)-1]), nil
}

const kindBatch = "test_batch"

var registerBatchOnce sync.Once

// failedCodes records the codes the test_batch kind's Failed hook saw.
var (
	failedMu    sync.Mutex
	failedCodes []string
)

func registerBatchKind() {
	registerTestKinds()
	registerBatchOnce.Do(func() {
		prepare := func(ctx context.Context, job Job) (Prepared, error) {
			var p testPayload
			_ = json.Unmarshal(job.Payload, &p)
			if p.File == "prepare-fails" {
				return Prepared{}, &JobError{Code: "kata_deleted", Message: "gone"}
			}
			return Prepared{Request: provider.Request{System: "Judge.\n\n" + untrusted.FenceRules,
				Volatile: untrusted.Fence(untrusted.Nonce(), p.Path, p.File), Schema: okSchema, SchemaName: "katalog_test",
				MaxOutputTokens: 64}}, nil
		}
		finish := func(ctx context.Context, job Job, prep Prepared, res provider.Result) (Outcome, error) {
			return Outcome{Result: json.RawMessage(res.Raw)}, nil
		}
		Register(Kind{Name: kindBatch, Task: provider.TaskKataCheck, Budget: Wait, Prepare: prepare, Finish: finish,
			UsageTask: func(Job) string { return TaskKataCheck }, // ai_calls.task allows only the ledger's tasks
			Run: func(ctx context.Context, job Job, call Caller) (Outcome, error) {
				prep, err := prepare(ctx, job)
				if err != nil {
					return Outcome{}, err
				}
				res, err := call(ctx, prep.Request, prep.Validate)
				if err != nil {
					return Outcome{}, err
				}
				return finish(ctx, job, prep, res)
			},
			Failed: func(ctx context.Context, tx *gorm.DB, job Job, code string) error {
				failedMu.Lock()
				defer failedMu.Unlock()
				failedCodes = append(failedCodes, code)
				return nil
			}})
	})
}

// newBatchSvc is newSvc with a fakeBatch for every client.
func newBatchSvc(t *testing.T) (*Service, *fakeBatch, *identity.User) {
	t.Helper()
	registerBatchKind()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	fb := &fakeBatch{Fake: provider.NewFake()}
	s.NewProvider = func(Settings, string) provider.Provider { return fb }
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, "")
	return s, fb, admin
}

func enqueueBatch(t *testing.T, s *Service, file string, batch bool) Job {
	t.Helper()
	var j Job
	if err := s.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		j, err = s.Enqueue(t.Context(), tx, EnqueueInput{Kind: kindBatch, Payload: testPayload{"pool.go", file}, Batch: batch})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return j
}

func endBatch(results func(reqs []provider.BatchRequest) []provider.BatchResult) func(string, []provider.BatchRequest) provider.BatchStatus {
	return func(_ string, reqs []provider.BatchRequest) provider.BatchStatus {
		return provider.BatchStatus{Ended: true, Results: results(reqs)}
	}
}

// expireBatches makes every submitted batch due for a poll.
func dueBatches(t *testing.T, s *Service) {
	t.Helper()
	if err := s.DB.Exec(`UPDATE ai_batches SET polled_at = now() - interval '2 minutes'`).Error; err != nil {
		t.Fatal(err)
	}
}

func TestBatchSubmitPollFinish(t *testing.T) {
	s, fb, _ := newBatchSvc(t)
	a, b := enqueueBatch(t, s, "a", true), enqueueBatch(t, s, "b", true)
	if _, err := s.RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(fb.submitted) != 1 || len(fb.submitted[0]) != 2 || len(fb.Requests()) != 0 {
		t.Fatalf("submitted %v, single calls %d", fb.submitted, len(fb.Requests()))
	}
	for _, r := range fb.submitted[0] {
		if r.Request.Model != "qwen3:4b" || (r.CustomID != a.ID.String() && r.CustomID != b.ID.String()) {
			t.Fatalf("%+v", r)
		}
	}
	if j := jobState(t, s, a.ID); j.State != "running" || j.BatchID == nil {
		t.Fatalf("%+v", j)
	}
	// Not ended: nothing changes. Ended: both done, priced as batched.
	fb.status = endBatch(func(reqs []provider.BatchRequest) []provider.BatchResult {
		out := []provider.BatchResult{}
		for _, r := range reqs {
			out = append(out, provider.BatchResult{CustomID: r.CustomID,
				Response: provider.Response{Raw: json.RawMessage(`{"ok":true}`), Usage: provider.Usage{Input: 100, Output: 10}}})
		}
		return out
	})
	dueBatches(t, s)
	if _, err := s.RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []Job{a, b} {
		if j := jobState(t, s, id.ID); j.State != "done" || j.InputTokens != 100 {
			t.Fatalf("%+v", j)
		}
	}
}

func TestBatchErroredResultRequeuedSingle(t *testing.T) {
	s, fb, _ := newBatchSvc(t)
	a := enqueueBatch(t, s, "a", true)
	s.RunOnce(t.Context())
	fb.status = endBatch(func(reqs []provider.BatchRequest) []provider.BatchResult {
		return []provider.BatchResult{{CustomID: reqs[0].CustomID, Err: &provider.Error{Kind: provider.KindBadRequest, Message: "x"}}}
	})
	// The pass that polls the batch puts the job back as a single request and claims it at once.
	fb.Push(provider.Answer(`{"ok":true}`))
	dueBatches(t, s)
	s.RunOnce(t.Context())
	if j := jobState(t, s, a.ID); j.State != "done" || j.Batch || j.BatchID != nil || len(fb.Requests()) != 1 {
		t.Fatalf("%+v", j)
	}
}

func TestBatchInvalidAnswerOneSingleRepair(t *testing.T) {
	s, fb, _ := newBatchSvc(t)
	a := enqueueBatch(t, s, "a", true)
	s.RunOnce(t.Context())
	fb.status = endBatch(func(reqs []provider.BatchRequest) []provider.BatchResult {
		return []provider.BatchResult{{CustomID: reqs[0].CustomID, Response: provider.Response{Raw: json.RawMessage(`{"nope":1}`)}}}
	})
	fb.Push(provider.Answer(`{"ok":true}`)) // the repair, a single request
	dueBatches(t, s)
	s.RunOnce(t.Context())
	reqs := fb.Requests()
	if len(reqs) != 1 || reqs[0].Repair == nil {
		t.Fatalf("%+v", reqs)
	}
	if j := jobState(t, s, a.ID); j.State != "done" {
		t.Fatalf("%+v", j)
	}
}

func TestBatchExpiredRequeued(t *testing.T) {
	s, fb, _ := newBatchSvc(t)
	a := enqueueBatch(t, s, "a", true)
	s.RunOnce(t.Context())
	if err := s.DB.Exec(`UPDATE ai_batches SET expires_at = now() - interval '1 minute', polled_at = NULL`).Error; err != nil {
		t.Fatal(err)
	}
	// Requeued as a single request and claimed in the same pass.
	fb.Push(provider.Answer(`{"ok":true}`))
	s.RunOnce(t.Context())
	if j := jobState(t, s, a.ID); j.State != "done" || j.Batch {
		t.Fatalf("%+v", j)
	}
	var state string
	s.DB.Raw(`SELECT state FROM ai_batches`).Scan(&state)
	if state != "failed" {
		t.Fatal(state)
	}
}

func TestBatchNotUsed(t *testing.T) {
	t.Run("batch mode off", func(t *testing.T) {
		s, fb, admin := newBatchSvc(t)
		configure(t, s, admin, `,"batch":{"kataCheck":"off"}`)
		enqueueBatch(t, s, "a", true)
		fb.Push(provider.Answer(`{"ok":true}`))
		s.RunOnce(t.Context())
		if len(fb.submitted) != 0 || len(fb.Requests()) != 1 {
			t.Fatal(fb.submitted, fb.Requests())
		}
	})
	t.Run("not batched job", func(t *testing.T) {
		s, fb, _ := newBatchSvc(t)
		enqueueBatch(t, s, "a", false)
		fb.Push(provider.Answer(`{"ok":true}`))
		s.RunOnce(t.Context())
		if len(fb.submitted) != 0 || len(fb.Requests()) != 1 {
			t.Fatal(fb.submitted)
		}
	})
	t.Run("provider without batch interface", func(t *testing.T) {
		s, f := newSvc(t, config.AIEnv{}, serverKey)
		registerBatchKind()
		admin := createUser(t, s.DB, identity.RoleAdmin)
		configure(t, s, admin, "")
		enqueueBatch(t, s, "a", true)
		f.Push(provider.Answer(`{"ok":true}`))
		s.RunOnce(t.Context())
		if len(f.Requests()) != 1 {
			t.Fatal(f.Requests())
		}
	})
	t.Run("budget exhausted", func(t *testing.T) {
		s, fb, admin := newBatchSvc(t)
		configure(t, s, admin, `,"budget":{"monthlyUsd":0.01}`)
		s.DB.Exec(`INSERT INTO ai_calls (id, job_kind, task, attempt, model, cost_usd, cost_source, outcome, started_at, ended_at)
			VALUES (gen_random_uuid(), 'test', 'test', 1, 'm', 1, 'prices', 'ok', now(), now())`) // spend comes from the ledger
		enqueueBatch(t, s, "a", true)
		s.RunOnce(t.Context())
		if len(fb.submitted) != 0 {
			t.Fatal("submitted at an exhausted budget")
		}
	})
}

func TestBatchSubmitErrors(t *testing.T) {
	s, fb, _ := newBatchSvc(t)
	a := enqueueBatch(t, s, "a", true)
	fb.submitErr = &provider.Error{Kind: provider.KindServer, Status: 500, Message: "down"}
	s.RunOnce(t.Context())
	if j := jobState(t, s, a.ID); j.State != "queued" || !j.Batch {
		t.Fatalf("first failure: %+v", j)
	}
	// The second failure turns the job into a single request, claimed in the same pass. Answered, so
	// that the single call's failures (retried) do not open the breaker for the rest of the test.
	fb.Push(provider.Answer(`{"ok":true}`))
	s.RunOnce(t.Context())
	if j := jobState(t, s, a.ID); j.Batch {
		t.Fatalf("second failure keeps batch: %+v", j)
	}
	b := enqueueBatch(t, s, "b", true)
	fb.submitErr = &provider.Error{Kind: provider.KindBadRequest, Status: 400, Message: "no batch variant"}
	fb.Push(provider.Answer(`{"ok":true}`))
	s.RunOnce(t.Context())
	if j := jobState(t, s, b.ID); j.Batch {
		t.Fatalf("400 keeps batch: %+v", j)
	}
}

func TestReaperSkipsBatchJobs(t *testing.T) {
	s, _, _ := newBatchSvc(t)
	a := enqueueBatch(t, s, "a", true)
	s.RunOnce(t.Context())
	s.DB.Exec(`UPDATE ai_jobs SET lease_until = now() - interval '1 minute' WHERE id = ?`, a.ID)
	if err := s.reap(t.Context()); err != nil {
		t.Fatal(err)
	}
	if j := jobState(t, s, a.ID); j.State != "running" {
		t.Fatalf("%+v", j)
	}
}

func TestFailedHook(t *testing.T) {
	s, fb, _ := newBatchSvc(t)
	failedMu.Lock()
	failedCodes = nil
	failedMu.Unlock()
	enqueueBatch(t, s, "prepare-fails", false)
	s.RunOnce(t.Context())
	enqueueBatch(t, s, "x", false)
	fb.Push(provider.Fail(provider.KindAuth, 401))
	s.RunOnce(t.Context())
	failedMu.Lock()
	defer failedMu.Unlock()
	if !slices.Contains(failedCodes, "kata_deleted") || !slices.Contains(failedCodes, "provider_auth") {
		t.Fatal(failedCodes)
	}
}

func TestCheckReadiness(t *testing.T) {
	s, _, admin := newBatchSvc(t)
	if ok, r := s.CheckReadiness(t.Context()); !ok || r != "" {
		t.Fatal(ok, r)
	}
	s.DB.Exec(`UPDATE ai_provider_state SET open_until = now() + interval '1 minute'`)
	if ok, r := s.CheckReadiness(t.Context()); ok || r != ReasonProviderUnavailable {
		t.Fatal(ok, r)
	}
	s.DB.Exec(`UPDATE ai_provider_state SET open_until = NULL`)
	configure(t, s, admin, `,"budget":{"monthlyUsd":0.01}`)
	s.DB.Exec(`INSERT INTO ai_calls (id, job_kind, task, attempt, model, cost_usd, cost_source, outcome, started_at, ended_at)
		VALUES (gen_random_uuid(), 'test', 'test', 1, 'm', 1, 'prices', 'ok', now(), now())`) // spend comes from the ledger
	if ok, r := s.CheckReadiness(t.Context()); ok || r != ReasonBudgetExhausted {
		t.Fatal(ok, r)
	}
	configure(t, s, admin, `,"kataChecks":false`)
	if ok, r := s.CheckReadiness(t.Context()); ok || r != ReasonChecksOff {
		t.Fatal(ok, r)
	}
	if today, err := s.TodaySpend(t.Context(), s.DB); err != nil || today != 1 {
		t.Fatal(today, err)
	}
}

func TestCostBatchPrices(t *testing.T) {
	bi, bo := 0.05, 0.25
	prices := map[string]Price{
		"claude-haiku-5-5": {Input: 0.1, CachedInput: 0.01, Output: 0.5, BatchInput: &bi, BatchOutput: &bo},
		"no-batch-price":   {Input: 0.1, Output: 0.5},
	}
	usd, src := cost([]provider.Call{{Model: "claude-haiku-5-5", Batch: true, Usage: provider.Usage{Input: 20000, Output: 2000}}}, prices)
	if usd != 0.0015 || src != "prices" {
		t.Fatal(usd, src)
	}
	if usd, _ = cost([]provider.Call{{Model: "no-batch-price", Batch: true, Usage: provider.Usage{Input: 20000, Output: 2000}}}, prices); usd != 0.003 {
		t.Fatal("regular price expected", usd)
	}
	if usd, _ = cost([]provider.Call{{Model: "claude-haiku-5-5", Usage: provider.Usage{Input: 20000, Output: 2000}}}, prices); usd != 0.003 {
		t.Fatal("single call priced as batch", usd)
	}
}

func TestBatchSettings(t *testing.T) {
	ok := defaults()
	if ok.Batch.KataCheck != "auto" || ok.UncheckedPublish != "hold" {
		t.Fatalf("%+v", ok)
	}
	bi := 0.05
	for _, tc := range []struct {
		mut  func(*Settings)
		want string
	}{
		{func(s *Settings) { s.Batch.KataCheck = "on" }, "batch.kataCheck"},
		{func(s *Settings) { s.UncheckedPublish = "maybe" }, "uncheckedPublish"},
		{func(s *Settings) { s.Prices = map[string]Price{"m": {Input: 1, Output: 1, BatchInput: &bi}} }, "prices"},
	} {
		s := defaults()
		tc.mut(&s)
		if bad := Validate(s, false); !slices.Contains(bad, tc.want) {
			t.Errorf("want %s, got %v", tc.want, bad)
		}
	}
	allow, off := "allow", "off"
	eff, locked := merge(defaults(), config.AIEnv{UncheckedPublish: &allow, BatchCheck: &off})
	if eff.UncheckedPublish != "allow" || eff.Batch.KataCheck != "off" ||
		!slices.Contains(locked, "uncheckedPublish") || !slices.Contains(locked, "batch.kataCheck") {
		t.Fatalf("%+v %v", eff, locked)
	}
	next := defaults()
	next.Batch.KataCheck, next.UncheckedPublish = "off", "allow"
	var fields []string
	for _, c := range changes(defaults(), next) {
		fields = append(fields, c.Field)
	}
	if !slices.Contains(fields, "ai.batch.kataCheck") || !slices.Contains(fields, "ai.uncheckedPublish") {
		t.Fatal(fields)
	}
}

func TestBatchSettingsPatch(t *testing.T) {
	s, _, admin := newBatchSvc(t)
	configure(t, s, admin, `,"batch":{"kataCheck":"off"},"uncheckedPublish":"allow"`)
	got := decode[adminView](t, serve(s, admin, "GET", "/api/v1/admin/ai", ""))
	if got.Settings.Batch.KataCheck != "off" || got.Settings.UncheckedPublish != "allow" {
		t.Fatalf("%+v", got.Settings)
	}
	w := serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"uncheckedPublish":"sometimes"}`)
	if e := wantCode(t, w, 400, "invalid_settings"); !slices.Contains(e.Error.Fields, "uncheckedPublish") {
		t.Fatal(e)
	}
	if ok, err := s.WillBatch(t.Context(), s.DB, provider.TaskKataCheck); err != nil || ok {
		t.Fatal("batch mode off still batches", ok, err)
	}
}
