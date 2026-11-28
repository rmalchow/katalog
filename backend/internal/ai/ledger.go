package ai

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
)

// The AI call ledger and the model call gate (ai-usage-limits design.md Decisions 2 to 7). Every
// request to a model passes dbGate.Begin, which runs one short transaction under a PostgreSQL
// advisory lock shared by every api process: lease check and extension, call limit, budget, rate
// window, and the reservation of the call's ai_calls row. Ticket.End completes the row.

// gateLockKey is the advisory lock key of the gate: hashtext of it serialises every gate decision.
const gateLockKey = "katalog.ai_call_gate"

// Waiting for a slot of the rate window.
const (
	gateMinRound = 250 * time.Millisecond
	gateMaxRound = 5 * time.Second
	// jobGateWait and testGateWait are how long a request may wait for a free slot (Decision 5).
	jobGateWait  = 120 * time.Second
	testGateWait = 10 * time.Second
)

// Call tasks of the ledger (Decision 3).
const (
	TaskReview     = "review"
	TaskKataCheck  = "kata_check"
	TaskDryRun     = "dry_run"
	TaskTest       = "test"
	TaskRepair     = "repair"
	TaskEscalation = "escalation" // the calls of an escalation chain (review-escalation Decision 5)
)

// usageTasks is the fixed order of tasks in the usage report.
var usageTasks = []string{TaskReview, TaskKataCheck, TaskDryRun, TaskTest, TaskRepair, TaskEscalation}

// gateOpts: ExemptBudget for Test connection; MaxWait bounds the wait for a rate-window slot; NoWait
// refuses with ai_rate_limited at once when the window is full (an escalation, review-escalation
// Decision 5).
type gateOpts struct {
	ExemptBudget bool
	MaxWait      time.Duration
	NoWait       bool
}

// dbGate is the provider.Gate of one job run.
type dbGate struct {
	s        *Service
	job      uuid.UUID
	tries    int    // the job's tries at claim: a different value means another process holds it
	jobKind  string // copied onto the row
	task     string // the kind's usage task; repair calls are marked as repair
	protocol string
	provider string
	version  int64
	eff      Settings // limits, prices and timeout of the run
	budget   Settings // budget caps checked (the saved effective settings; differs only for Test)
	opts     gateOpts
}

// gate builds the gate of a job run with the settings it was claimed with.
func (s *Service) gate(v view, job Job, k Kind, opts gateOpts) *dbGate {
	return &dbGate{s: s, job: job.ID, tries: job.Tries, jobKind: job.Kind, task: k.usageTask(job),
		protocol: v.eff.Provider, provider: v.eff.ProviderDisplayName(), version: v.st.Version, eff: v.eff,
		budget: v.eff, opts: opts}
}

// gateSleep pauses between rounds of waiting; the service's Sleep when set (tests).
func (s *Service) gateSleep(ctx context.Context, d time.Duration) error {
	if s.Sleep != nil {
		return s.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Messages of the gate's refusals.
func callLimitMessage(n int) string {
	return fmt.Sprintf("the job reached the limit of %d model calls", n)
}

func rateLimitMessage(n int) string {
	return fmt.Sprintf("the instance's limit of %d model calls per minute is reached; try again in a minute", n)
}

// window counts the calls started in the last 60 seconds and how long until the oldest of them
// leaves the window.
func window(ctx context.Context, db *gorm.DB) (int, time.Duration, error) {
	var row struct {
		N    int
		Wait *float64
	}
	err := db.WithContext(ctx).Raw(`SELECT count(*) AS n,
		EXTRACT(EPOCH FROM min(started_at) + interval '60 seconds' - now())::float8 AS wait
		FROM ai_calls WHERE started_at > now() - interval '60 seconds'`).
		Scan(&row).Error
	if err != nil {
		return 0, 0, err
	}
	wait := gateMaxRound
	if row.Wait != nil {
		wait = time.Duration(*row.Wait * float64(time.Second))
	}
	return row.N, min(max(wait, gateMinRound), gateMaxRound), nil
}

// lockGate takes the gate's advisory lock for the rest of tx.
func lockGate(ctx context.Context, tx *gorm.DB) error {
	return tx.WithContext(ctx).Exec(`SELECT pg_advisory_xact_lock(hashtext(?))`, gateLockKey).Error
}

// gateBudget is step 4: the exhausted cap under the lock, daily first.
func (s *Service) gateBudget(ctx context.Context, tx *gorm.DB, eff Settings) (*provider.GateError, error) {
	bs, err := s.budgetState(ctx, tx, eff)
	if err != nil || bs.Exhausted == "" {
		return nil, err
	}
	return &provider.GateError{Code: provider.GateBudgetExhausted, Cap: bs.Exhausted, Message: budgetMessage(bs.Exhausted)}, nil
}

// errWindowFull makes a gate transaction commit nothing and wait a round.
var errWindowFull = errors.New("ai: rate window full")

// Begin runs the gate's steps 1 to 6 (Decision 5) and reserves the call's row; it waits in rounds
// while the rate window is full, up to MaxWait.
func (g *dbGate) Begin(ctx context.Context, c provider.CallStart) (provider.Ticket, error) {
	var waited time.Duration
	task := g.task
	if c.Escalation {
		task = TaskEscalation
	}
	if c.Repair {
		task = TaskRepair
	}
	for {
		var (
			refusal *provider.GateError
			round   time.Duration
			id      uuid.UUID
		)
		err := g.s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := lockGate(ctx, tx); err != nil { // 1. serialise all processes
				return err
			}
			// 2. Still ours? Extend the lease to cover this call.
			res := tx.Exec(`UPDATE ai_jobs SET lease_until = GREATEST(lease_until, now() + make_interval(secs => ?))
				WHERE id = ? AND state = 'running' AND tries = ?`, g.eff.TimeoutSeconds+60, g.job, g.tries)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				refusal = &provider.GateError{Code: provider.GateJobLost, Message: "the job is no longer held by this process"}
				return nil
			}
			// 3. Call limit over the job's whole life.
			var n int
			if err := tx.Raw(`SELECT count(*) FROM ai_calls WHERE job_id = ?`, g.job).Scan(&n).Error; err != nil {
				return err
			}
			limit := g.eff.normalized().Limits.CallsPerJob
			if n >= limit {
				refusal = &provider.GateError{Code: provider.GateCallLimit, Message: callLimitMessage(limit)}
				return nil
			}
			// 4. Budget, unless exempt (Test connection).
			if !g.opts.ExemptBudget {
				r, err := g.s.gateBudget(ctx, tx, g.budget)
				if err != nil {
					return err
				}
				if r != nil {
					refusal = r
					return nil
				}
			}
			// 5. Rate window.
			used, wait, err := window(ctx, tx)
			if err != nil {
				return err
			}
			if used >= g.eff.normalized().Limits.CallsPerMinute {
				round = wait
				return errWindowFull
			}
			// 6. Reserve the row; only then is the request sent.
			if id, err = uuid.NewV7(); err != nil {
				return err
			}
			return tx.Exec(`INSERT INTO ai_calls (id, job_id, job_kind, task, attempt, protocol, provider, model,
				settings_version, started_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, now())`,
				id, g.job, g.jobKind, task, n+1, g.protocol, g.provider, c.Model, g.version).Error
		})
		switch {
		case errors.Is(err, errWindowFull):
			if g.opts.NoWait || waited >= g.opts.MaxWait {
				limit := g.eff.normalized().Limits.CallsPerMinute
				return nil, &provider.GateError{Code: provider.GateRateLimited, Message: rateLimitMessage(limit)}
			}
			if err := g.s.gateSleep(ctx, round); err != nil {
				return nil, err
			}
			waited += round
			continue
		case err != nil:
			return nil, err
		case refusal != nil:
			return nil, refusal
		}
		return &ticket{g: g, id: id, model: c.Model}, nil
	}
}

// ticket is a reserved call row.
type ticket struct {
	g     *dbGate
	id    uuid.UUID
	model string
}

// truncate300 shortens an error message to the ledger's 300 characters.
func truncate300(s string) string {
	if utf8.RuneCountInString(s) <= 300 {
		return s
	}
	return string([]rune(s)[:300])
}

// End completes the call's row and checks the budget, since spend changes per call. It never fails
// the call: a database error is logged.
func (t *ticket) End(ctx context.Context, e provider.CallEnd) {
	call := provider.Call{Model: t.model, Usage: e.Response.Usage, CostUSD: e.Response.CostUSD}
	usd, rank := callCost(call, t.g.eff.Prices)
	var code, msg *string
	switch {
	case e.Err != nil:
		c, m := e.Err.Code(), truncate300(e.Err.Message)
		code, msg = &c, &m
	case e.Outcome == provider.OutcomeInvalid:
		c, m := "invalid_output", truncate300(e.Invalid)
		if e.Degenerate {
			c = "degenerate_output"
		}
		code, msg = &c, &m
	}
	outcome := e.Outcome
	if outcome == "" {
		outcome = provider.OutcomeError
	}
	u := e.Response.Usage
	var finish *string
	if f := e.Response.FinishReason; f != "" {
		f = truncate300(f)
		finish = &f
	}
	if err := t.g.s.DB.WithContext(ctx).Exec(`UPDATE ai_calls SET ended_at = now(), latency_ms = ?, provider_model = ?,
		input_tokens = ?, cached_input_tokens = ?, output_tokens = ?, reasoning_tokens = ?, cost_usd = ?, cost_source = ?,
		outcome = ?, error_code = ?, error_message = ?, finish_reason = ? WHERE id = ? AND outcome IS NULL`,
		e.Latency.Milliseconds(), e.Response.Model, u.Input, u.CachedInput, u.Output, u.Reasoning,
		math.Round(usd*1e6)/1e6, costSources[rank], string(outcome), code, msg, finish, t.id).Error; err != nil {
		t.g.s.log.Warn("ai ledger: ending a call", "call", t.id, "err", err)
		return
	}
	if err := t.g.s.checkBudget(ctx, t.g.budget); err != nil {
		t.g.s.log.Warn("ai budget check", "err", err)
	}
}

// jobTotals sets the job's usage and cost from its calls over all its tries (Decision 3).
const jobTotalsSQL = `input_tokens = t.input, cached_input_tokens = t.cached, output_tokens = t.output, cost_usd = t.usd,
	cost_source = t.source`

const jobTotalsFrom = `(SELECT COALESCE(SUM(input_tokens), 0) AS input, COALESCE(SUM(cached_input_tokens), 0) AS cached,
	COALESCE(SUM(output_tokens), 0) AS output, COALESCE(SUM(cost_usd), 0) AS usd,
	CASE WHEN bool_or(cost_source = 'unknown') THEN 'unknown' WHEN bool_or(cost_source = 'prices') THEN 'prices'
	     WHEN bool_or(cost_source = 'provider') THEN 'provider' ELSE 'none' END AS source
	FROM ai_calls WHERE job_id = ?) t`

// endAbandonedCalls ends calls left without an end by a stopped api process (Decision 6): their real
// cost is unknown.
func endAbandonedCalls(ctx context.Context, db *gorm.DB, timeoutSeconds int) error {
	return db.WithContext(ctx).Exec(`UPDATE ai_calls SET outcome = 'error', error_code = 'worker_lost',
		error_message = 'the api process making this call stopped', cost_source = 'unknown', ended_at = now()
		WHERE outcome IS NULL AND started_at < now() - make_interval(secs => ?)`, timeoutSeconds+120).Error
}
