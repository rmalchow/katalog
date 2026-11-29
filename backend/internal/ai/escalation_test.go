package ai

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// Low-confidence escalation in the job's caller (review-escalation design.md Decisions 4 to 6), every
// row of Decision 5's table. Database tests like worker_test.go. Written for the no-testing run:
// compiled by go vet, not run.

const (
	kindEsc      = "test_escalates"
	kindEscNever = "test_escalates_never"
	escModel     = "big:latest"
)

var confSchema = json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"},
	"confidence":{"type":"string","enum":["low","medium","high"]}},"required":["ok","confidence"],"additionalProperties":false}`)

var registerEscOnce sync.Once

// escResult is the job result of the escalation test kinds: the answer used and the escalation.
type escResult struct {
	Answer     json.RawMessage      `json:"answer"`
	Escalation *provider.Escalation `json:"escalation"`
}

func registerEscKinds() {
	registerEscOnce.Do(func() {
		run := func(ctx context.Context, job Job, call Caller) (Outcome, error) {
			res, err := call(ctx, provider.Request{System: "Judge.", Volatile: "x", Schema: confSchema,
				SchemaName: "katalog_test", MaxOutputTokens: 64}, nil)
			if err != nil {
				return Outcome{}, err
			}
			return Outcome{Result: escResult{Answer: res.Raw, Escalation: res.Escalation}}, nil
		}
		review := func(Job) string { return TaskReview } // ai_calls.task allows only the ledger's tasks
		Register(Kind{Name: kindEsc, Task: provider.TaskReview, Budget: Fail, Run: run, UsageTask: review,
			Escalates: func(Job) bool { return true }})
		Register(Kind{Name: kindEscNever, Task: provider.TaskReview, Budget: Fail, Run: run, UsageTask: review,
			Escalates: func(Job) bool { return false }})
	})
}

func answer(conf string) provider.FakeStep {
	return provider.Answer(`{"ok":true,"confidence":"` + conf + `"}`)
}

// escSetup configures the review escalation model esc (plus extra patch fields) and claims a job.
func escSetup(t *testing.T, kind, esc, extra string, steps ...provider.FakeStep) (*Service, *provider.Fake, Job, Kind, view) {
	t.Helper()
	registerEscKinds()
	s, f := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	escJSON, _ := json.Marshal(esc)
	configure(t, s, admin, `,"escalation":{"review":`+string(escJSON)+`}`+extra)
	f.Push(steps...)
	job, k, v := claimed(t, s, kind)
	return s, f, job, k, v
}

func runEsc(t *testing.T, s *Service, prov provider.Provider, job Job, k Kind, v view) (Job, escResult) {
	t.Helper()
	if err := s.runJob(t.Context(), v, prov, job, k); err != nil {
		t.Fatal(err)
	}
	got := jobState(t, s, job.ID)
	var r escResult
	if got.Result != nil {
		if err := json.Unmarshal(got.Result, &r); err != nil {
			t.Fatal(err)
		}
	}
	return got, r
}

func tasks(t *testing.T, s *Service, job Job) []string {
	var out []string
	for _, c := range jobCalls(t, s, job.ID) {
		out = append(out, c.Task+"/"+c.Outcome)
	}
	return out
}

func equal(a []string, b ...string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// firstKept asserts the job is done with the first (low) answer and no escalation.
func firstKept(t *testing.T, got Job, r escResult) {
	t.Helper()
	if got.State != "done" || r.Escalation != nil || provider.Confidence(r.Answer) != "low" || got.Model != "qwen3:4b" {
		t.Fatalf("%+v %+v", got, r)
	}
}

func TestEscalationLowIsEscalated(t *testing.T) {
	t.Parallel()
	s, f, job, k, v := escSetup(t, kindEsc, escModel,
		`,"prices":{"qwen3:4b":{"input":1,"cachedInput":0,"output":0},"big:latest":{"input":10,"cachedInput":0,"output":0}}`,
		provider.FakeStep{Response: provider.Response{Raw: []byte(`{"ok":true,"confidence":"low"}`), Usage: provider.Usage{Input: 1000}}},
		provider.FakeStep{Response: provider.Response{Raw: []byte(`{"ok":true,"confidence":"high"}`), Usage: provider.Usage{Input: 1000}}})
	got, r := runEsc(t, s, f, job, k, v)
	want := provider.Escalation{FromModel: "qwen3:4b", FromConfidence: "low", Model: escModel}
	if got.State != "done" || r.Escalation == nil || *r.Escalation != want || provider.Confidence(r.Answer) != "high" {
		t.Fatalf("%+v %+v", got, r)
	}
	reqs := f.Requests()
	if len(reqs) != 2 || reqs[1].Model != escModel || reqs[1].Volatile != reqs[0].Volatile || string(reqs[1].Schema) != string(reqs[0].Schema) {
		t.Fatalf("%d requests", len(reqs))
	}
	if ts := tasks(t, s, job); !equal(ts, "review/ok", "escalation/ok") {
		t.Fatal(ts)
	}
	// The job's model is the escalation's; its cost sums both calls: 1000 × 1 / 1e6 + 1000 × 10 / 1e6.
	if got.Model != escModel || got.InputTokens != 2000 || got.CostUSD < 0.0109 || got.CostUSD > 0.0111 {
		t.Fatalf("%+v", got)
	}
}

func TestEscalationNotTriggered(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, kind, esc string
		steps           []provider.FakeStep
	}{
		{"medium", kindEsc, escModel, []provider.FakeStep{answer("medium")}},
		{"high", kindEsc, escModel, []provider.FakeStep{answer("high")}},
		{"setting empty", kindEsc, "", []provider.FakeStep{answer("low")}},
		{"escalation model answered", kindEsc, "qwen3:4b", []provider.FakeStep{answer("low")}},
		{"kind never escalates", kindEscNever, escModel, []provider.FakeStep{answer("low")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, f, job, k, v := escSetup(t, c.kind, c.esc, "", c.steps...)
			got, r := runEsc(t, s, f, job, k, v)
			if got.State != "done" || r.Escalation != nil || len(f.Requests()) != 1 {
				t.Fatalf("%+v %+v, %d requests", got, r, len(f.Requests()))
			}
			if ts := tasks(t, s, job); !equal(ts, "review/ok") {
				t.Fatal(ts)
			}
		})
	}
}

func TestEscalationAlsoUnsure(t *testing.T) {
	t.Parallel()
	s, f, job, k, v := escSetup(t, kindEsc, escModel, "", answer("low"), answer("low"))
	got, r := runEsc(t, s, f, job, k, v)
	if got.State != "done" || r.Escalation == nil || provider.Confidence(r.Answer) != "low" || len(f.Requests()) != 2 {
		t.Fatalf("%+v %+v, %d requests", got, r, len(f.Requests()))
	}
}

func TestEscalationRepaired(t *testing.T) {
	t.Parallel()
	s, f, job, k, v := escSetup(t, kindEsc, escModel, "", answer("low"), provider.Answer(`{}`), answer("medium"))
	got, r := runEsc(t, s, f, job, k, v)
	if got.State != "done" || r.Escalation == nil || provider.Confidence(r.Answer) != "medium" {
		t.Fatalf("%+v %+v", got, r)
	}
	if ts := tasks(t, s, job); !equal(ts, "review/ok", "escalation/invalid", "repair/ok") {
		t.Fatal(ts)
	}
}

func TestEscalationFailuresKeepFirstAnswer(t *testing.T) {
	t.Parallel()
	t.Run("5xx three times", func(t *testing.T) {
		s, f, job, k, v := escSetup(t, kindEsc, escModel, "", answer("low"),
			provider.Fail(provider.KindServer, 503), provider.Fail(provider.KindServer, 503), provider.Fail(provider.KindServer, 503))
		got, r := runEsc(t, s, f, job, k, v)
		firstKept(t, got, r)
		if ts := tasks(t, s, job); !equal(ts, "review/ok", "escalation/error", "escalation/error", "escalation/error") {
			t.Fatal(ts)
		}
	})
	t.Run("invalid twice", func(t *testing.T) {
		s, f, job, k, v := escSetup(t, kindEsc, escModel, "", answer("low"), provider.Answer(`{}`), provider.Answer(`{"ok":1}`))
		got, r := runEsc(t, s, f, job, k, v)
		firstKept(t, got, r)
		if got.ErrorCode != nil {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("refused", func(t *testing.T) {
		s, f, job, k, v := escSetup(t, kindEsc, escModel, "", answer("low"), provider.Fail(provider.KindRefused, 200))
		got, r := runEsc(t, s, f, job, k, v)
		firstKept(t, got, r)
		if ts := tasks(t, s, job); !equal(ts, "review/ok", "escalation/refused") {
			t.Fatal(ts)
		}
	})
}

func TestEscalationBlockedByGate(t *testing.T) {
	t.Parallel()
	expensive := `,"prices":{"qwen3:4b":{"input":1000,"cachedInput":0,"output":0}}`
	usage := provider.FakeStep{Response: provider.Response{Raw: []byte(`{"ok":true,"confidence":"low"}`), Usage: provider.Usage{Input: 100}}}
	for name, extra := range map[string]string{
		"daily budget":   `,"budget":{"dailyUsd":0.05}` + expensive,
		"monthly budget": `,"budget":{"monthlyUsd":0.05}` + expensive,
		"call limit":     `,"limits":{"callsPerJob":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			s, f, job, k, v := escSetup(t, kindEsc, escModel, extra, usage, answer("high"))
			got, r := runEsc(t, s, f, job, k, v)
			firstKept(t, got, r) // done, not failed
			if len(f.Requests()) != 1 || len(jobCalls(t, s, job.ID)) != 1 {
				t.Fatalf("%d requests", len(f.Requests()))
			}
		})
	}
	t.Run("rate window full: no wait", func(t *testing.T) {
		s, f, job, k, v := escSetup(t, kindEsc, escModel, `,"limits":{"callsPerMinute":1}`, answer("low"), answer("high"))
		slept := 0
		s.Sleep = func(context.Context, time.Duration) error { slept++; return nil }
		got, r := runEsc(t, s, f, job, k, v)
		firstKept(t, got, r)
		if slept != 0 || len(f.Requests()) != 1 {
			t.Fatalf("slept %d times, %d requests", slept, len(f.Requests()))
		}
	})
}

// The first chain's success closes the breaker, so an open breaker can only come from another
// process between the two chains: mayEscalate checks it.
func TestEscalationBreakerOpen(t *testing.T) {
	t.Parallel()
	s, _, job, k, v := escSetup(t, kindEsc, escModel, "")
	res := provider.Result{Raw: []byte(`{"ok":true,"confidence":"low"}`), Requested: "qwen3:4b"}
	if !s.mayEscalate(t.Context(), v, job, k, res) {
		t.Fatal("closed breaker: want escalation")
	}
	if err := s.DB.Exec(`UPDATE ai_provider_state SET open_until = now() + interval '1 minute'`).Error; err != nil {
		t.Fatal(err)
	}
	if s.mayEscalate(t.Context(), v, job, k, res) {
		t.Fatal("open breaker: want no escalation")
	}
}

// hookProvider runs after once after the first answer of its provider.
type hookProvider struct {
	provider.Provider
	once  sync.Once
	after func()
}

func (h *hookProvider) Complete(ctx context.Context, r provider.Request) (provider.Response, error) {
	resp, err := h.Provider.Complete(ctx, r)
	h.once.Do(h.after)
	return resp, err
}

func TestEscalationJobLost(t *testing.T) {
	t.Parallel()
	s, f, job, k, v := escSetup(t, kindEsc, escModel, "", answer("low"), answer("high"))
	prov := &hookProvider{Provider: f, after: func() {
		s.DB.Exec(`UPDATE ai_jobs SET tries = tries + 1 WHERE id = ?`, job.ID) // another process took it
	}}
	if err := s.runJob(t.Context(), v, prov, job, k); err != nil {
		t.Fatal(err)
	}
	got := jobState(t, s, job.ID)
	if got.State != "running" || got.Result != nil || len(f.Requests()) != 1 {
		t.Fatalf("%+v, %d requests", got, len(f.Requests()))
	}
}

// A job whose earlier try made an escalation call never escalates again.
func TestEscalationOncePerJob(t *testing.T) {
	t.Parallel()
	s, f, job, k, v := escSetup(t, kindEsc, escModel, "", answer("low"), answer("high"))
	if err := s.DB.Exec(`INSERT INTO ai_calls (id, job_id, job_kind, task, attempt, model, outcome, error_code, cost_source,
		started_at, ended_at) VALUES (gen_random_uuid(), ?, ?, 'escalation', 1, ?, 'error', 'worker_lost', 'unknown', now(), now())`,
		job.ID, kindEsc, escModel).Error; err != nil {
		t.Fatal(err)
	}
	got, r := runEsc(t, s, f, job, k, v)
	firstKept(t, got, r)
	if len(f.Requests()) != 1 {
		t.Fatalf("%d requests", len(f.Requests()))
	}
}
