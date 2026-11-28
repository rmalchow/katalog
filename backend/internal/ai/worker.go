package ai

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
)

const (
	workerInterval = 10 * time.Second
	sweepInterval  = time.Hour
	maxJobTries    = 3
)

// Run is the worker of this api process (ai-provider design.md Decision 13): back to back while it
// finds work, else it waits for Poke or 10 s. Each pass reaps expired leases, reads the settings
// version and claims at most one job with a lease instead of a held row lock.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTimer(workerInterval)
	defer t.Stop()
	// Take the worker lock, then fail the jobs of processes that are gone (ai-cleanups Decision 2).
	if err := s.registerWorker(ctx); err != nil && ctx.Err() == nil {
		s.log.Warn("ai worker registration: interrupted jobs wait for their lease to expire", "err", err)
	}
	defer s.releaseWorker()
	var swept time.Time
	for {
		if time.Since(swept) >= sweepInterval {
			if err := s.sweep(ctx); err != nil && ctx.Err() == nil {
				s.log.Warn("ai retention sweep", "err", err)
			} else {
				swept = time.Now()
			}
		}
		if err := s.reap(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("ai reaper", "err", err)
		}
		worked, err := s.pass(ctx)
		if err != nil && ctx.Err() == nil {
			s.log.Warn("ai worker pass", "err", err)
		}
		if ctx.Err() != nil {
			return
		}
		if err == nil && worked {
			continue
		}
		t.Reset(workerInterval)
		select {
		case <-ctx.Done():
			return
		case <-s.poke:
		case <-t.C:
		}
	}
}

// pass claims and runs at most one job; it reports whether it claimed one.
func (s *Service) pass(ctx context.Context) (bool, error) {
	v, err := s.read(ctx, s.DB, false)
	if err != nil {
		return false, err
	}
	if v.eff.Provider == "off" || v.keyBlocked() {
		return false, nil // jobs wait; the admin page names the problem
	}
	prov := s.client(v)
	_, open, err := readProviderState(ctx, s.DB)
	if err != nil || open {
		return false, err
	}
	bs, err := s.budgetState(ctx, s.DB, v.eff)
	if err != nil {
		return false, err
	}
	// A full rate window: claim nothing this pass (one cheap count, no lock; ai-usage-limits Decision 6).
	if used, _, err := window(ctx, s.DB); err != nil || used >= v.eff.normalized().Limits.CallsPerMinute {
		return false, err
	}
	job, k, ok, err := s.claim(ctx, v, bs.Exhausted)
	if err != nil || !ok {
		return ok, err
	}
	if k.Run == nil { // finished at claim (budget, unknown kind)
		return true, nil
	}
	return true, s.runJob(ctx, v, prov, job, k)
}

// claim takes the oldest due job in a short transaction with FOR UPDATE SKIP LOCKED and sets its
// lease. At an exhausted budget (exh names the cap) Wait kinds are skipped and a Fail kind is
// finished failed instead.
func (s *Service) claim(ctx context.Context, v view, exh string) (Job, Kind, bool, error) {
	var (
		job   Job
		kind  Kind
		found bool
	)
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := `SELECT id FROM ai_jobs WHERE state = 'queued' AND run_after <= now()`
		args := []any{}
		if wk := waitKinds(); exh != "" && len(wk) > 0 {
			q += ` AND kind NOT IN ?`
			args = append(args, wk)
		}
		q += ` ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED`
		var ids []uuid.UUID
		if err := tx.Raw(q, args...).Scan(&ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		found = true
		k, ok := lookupKind(mustJobKind(ctx, tx, ids[0]))
		switch {
		case !ok:
			return finishAtClaim(ctx, tx, ids[0], "unknown_kind", "no handler is registered for this job kind")
		case exh != "" && k.Budget == Fail:
			return finishAtClaim(ctx, tx, ids[0], "ai_budget_exhausted", budgetMessage(exh))
		}
		models := len(v.eff.models(k.Task))
		lease := time.Duration((max(models, 1)*provider.DefaultTries+1)*v.eff.TimeoutSeconds)*time.Second + time.Minute
		if err := tx.Exec(`UPDATE ai_jobs SET state = 'running', tries = tries + 1, started_at = now(),
			lease_until = now() + make_interval(secs => ?), settings_version = ?, worker = ? WHERE id = ?`,
			lease.Seconds(), v.st.Version, s.workerNumber(), ids[0]).Error; err != nil {
			return err
		}
		j, err := getJob(ctx, tx, ids[0])
		if err != nil {
			return err
		}
		job, kind = j, k
		return publishJob(ctx, tx, j)
	})
	return job, kind, found, err
}

func mustJobKind(ctx context.Context, tx *gorm.DB, id uuid.UUID) string {
	var k string
	tx.WithContext(ctx).Raw(`SELECT kind FROM ai_jobs WHERE id = ?`, id).Scan(&k)
	return k
}

func finishAtClaim(ctx context.Context, tx *gorm.DB, id uuid.UUID, code, msg string) error {
	if err := tx.WithContext(ctx).Exec(`UPDATE ai_jobs SET state = 'failed', error_code = ?, error_message = ?,
		finished_at = now() WHERE id = ?`, code, msg, id).Error; err != nil {
		return err
	}
	j, err := getJob(ctx, tx, id)
	if err != nil {
		return err
	}
	if k, ok := lookupKind(j.Kind); ok && k.Failed != nil {
		if err := k.Failed(ctx, tx, j, code); err != nil {
			return err
		}
	}
	return publishJob(ctx, tx, j)
}

// runJob calls the kind outside any transaction and finishes the job in one. Every request passes
// the gate (ai-usage-limits design.md Decision 6); a refusal of the gate decides the job's fate
// whatever the kind's Run made of the error.
func (s *Service) runJob(ctx context.Context, v view, prov provider.Provider, job Job, k Kind) error {
	var (
		failedRaw string
		model     string
		gateErr   *provider.GateError
		last      string
	)
	g := s.gate(v, job, k, gateOpts{MaxWait: jobGateWait})
	record := func(res provider.Result, err error) {
		if len(res.Calls) > 0 {
			last = res.Calls[len(res.Calls)-1].Model
		}
		if res.FailedRaw != "" {
			failedRaw = res.FailedRaw
		}
		if err == nil {
			model = res.Model
		}
	}
	chain := func(models []string, gate provider.Gate, escalation bool) provider.Chain {
		return provider.Chain{Provider: prov, Models: models, Timeout: time.Duration(v.eff.TimeoutSeconds) * time.Second,
			Breaker: dbBreaker{s}, Sleep: s.Sleep, Gate: gate, Escalation: escalation}
	}
	escalated := false // at most once per run (review-escalation Decision 6)
	call := func(ctx context.Context, req provider.Request, validate func([]byte) []string) (provider.Result, error) {
		req.Task = k.Task
		res, err := chain(v.eff.models(k.Task), g, false).Run(ctx, req, validate)
		var ge *provider.GateError
		if errors.As(err, &ge) {
			gateErr = ge
		}
		if err != nil {
			record(res, err)
			return res, err
		}
		if escalated || !s.mayEscalate(ctx, v, job, k, res) {
			record(res, nil)
			return res, nil
		}
		escalated = true
		esc, conf := v.eff.escalation(k.Task), provider.Confidence(res.Raw)
		eg := s.gate(v, job, k, gateOpts{NoWait: true})
		r2, err2 := chain([]string{esc}, eg, true).Run(ctx, req, validate)
		if err2 != nil {
			if r2.FailedRaw != "" {
				failedRaw = r2.FailedRaw
			}
			if errors.As(err2, &ge) && ge.Code == provider.GateJobLost {
				gateErr = ge // the job is no longer ours: stop as for any call
				return r2, err2
			}
			code, _ := errorCode(err2)
			s.log.Info("ai: escalation skipped", "job", job.ID, "kind", job.Kind, "reason", code)
			record(res, nil)
			return res, nil // keep the first answer
		}
		r2.Calls = append(append([]provider.Call{}, res.Calls...), r2.Calls...)
		r2.Escalation = &provider.Escalation{FromModel: res.Requested, FromConfidence: conf, Model: esc}
		record(r2, nil)
		return r2, nil
	}
	out, runErr := k.Run(ctx, job, call)
	if ctx.Err() != nil {
		// Shutting down: fail the job now rather than leave it running until its lease expires
		// (ai-cleanups Decision 1), unless another process took it meanwhile.
		if gateErr != nil && gateErr.Code == provider.GateJobLost {
			return nil
		}
		if runErr != nil || gateErr != nil {
			return s.interrupt(ctx, job)
		}
		// The answer came in before the shutdown: store it with a context of its own.
		wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalWriteTimeout)
		defer cancel()
		ctx = wctx
	}
	if model == "" {
		model = last
	}
	if gateErr != nil {
		return s.gateRefused(ctx, v, job, k, gateErr, model, failedRaw)
	}
	return s.finishJob(ctx, v, job, k, out, runErr, model, failedRaw)
}

// mayEscalate reports whether the valid answer res should be made once more by the task's escalation
// model (review-escalation design.md Decisions 4 and 6): the kind allows it for job, the setting is set,
// the answer's confidence is low, the escalation model is not the one that answered, the job never made
// an escalation call before (over all its tries) and the breaker is closed.
func (s *Service) mayEscalate(ctx context.Context, v view, job Job, k Kind, res provider.Result) bool {
	if k.Escalates == nil || !k.Escalates(job) {
		return false
	}
	esc := v.eff.escalation(k.Task)
	if esc == "" || provider.Confidence(res.Raw) != "low" || esc == res.Requested {
		return false
	}
	before, err := s.escalatedBefore(ctx, job)
	if err != nil {
		s.log.Warn("ai: escalation skipped", "job", job.ID, "reason", "internal", "err", err)
		return false
	}
	if before {
		return false
	}
	_, open, err := readProviderState(ctx, s.DB)
	if err != nil || open {
		s.log.Info("ai: escalation skipped", "job", job.ID, "kind", job.Kind, "reason", "breaker_open")
		return false
	}
	return true
}

// escalatedBefore tells whether job already made an escalation call, in this or an earlier try.
func (s *Service) escalatedBefore(ctx context.Context, job Job) (bool, error) {
	var ok bool
	err := s.DB.WithContext(ctx).Raw(`SELECT EXISTS (SELECT 1 FROM ai_calls WHERE job_id = ? AND task = ?)`,
		job.ID, TaskEscalation).Scan(&ok).Error
	return ok, err
}

// gateRefused applies the table of Decision 6: the call limit fails the job, the rate limit and a
// Wait kind's budget re-queue it without using up a try, a Fail kind's budget fails it naming the
// cap, and a lost job is left to the process that holds it.
func (s *Service) gateRefused(ctx context.Context, v view, job Job, k Kind, ge *provider.GateError, model, failedRaw string) error {
	switch {
	case ge.Code == provider.GateJobLost:
		return nil
	case ge.Code == provider.GateRateLimited:
		return s.requeueJob(ctx, job, s.now().Add(time.Minute))
	case ge.Code == provider.GateBudgetExhausted && k.Budget == Wait:
		bs := BudgetState{Day: dayStart(s.now()), Month: monthStart(s.now())}
		return s.requeueJob(ctx, job, bs.resetsAt(ge.Cap))
	}
	return s.finishJob(ctx, v, job, k, Outcome{}, ge, model, failedRaw)
}

// requeueJob puts a running job of ours back in the queue at runAfter with the try it used given
// back (nothing went wrong with the job); its calls stay in the ledger and keep counting.
func (s *Service) requeueJob(ctx context.Context, job Job, runAfter time.Time) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Exec(`UPDATE ai_jobs SET state = 'queued', tries = GREATEST(tries - 1, 0), run_after = ?, lease_until = NULL
			WHERE id = ? AND state = 'running' AND tries = ?`, runAfter, job.ID, job.Tries)
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		j, err := getJob(ctx, tx, job.ID)
		if err != nil {
			return err
		}
		return publishJob(ctx, tx, j)
	})
}

// finishJob stores the outcome (Store in the finishing transaction) and the final state of job, with
// its usage and cost summed from its calls in the ledger over all its tries (ai-usage-limits
// Decision 3). The budget is checked per call by the gate.
func (s *Service) finishJob(ctx context.Context, v view, job Job, k Kind, out Outcome, runErr error,
	model, failedRaw string) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		state, result := "done", []byte(nil)
		var code, msg, raw *string
		if runErr == nil && k.Store != nil {
			if err := tx.Transaction(func(stx *gorm.DB) error { return k.Store(ctx, stx, job, out) }); err != nil {
				var je *JobError
				if errors.As(err, &je) { // the kind's own failure ("submission_deleted"): kept as is
					runErr = je
				} else {
					s.log.Error("ai: storing job outcome", "job", job.ID, "kind", job.Kind, "err", err)
					runErr = &JobError{Code: "internal", Message: "the result could not be stored"}
				}
			}
		}
		if runErr != nil {
			state = "failed"
			c, m := errorCode(runErr)
			code, msg = &c, &m
			if failedRaw != "" {
				raw = &failedRaw
			}
			if c == "internal" {
				s.log.Error("ai job failed", "job", job.ID, "kind", job.Kind, "err", runErr)
			}
		} else if out.Result != nil {
			b, err := json.Marshal(out.Result)
			if err != nil {
				return err
			}
			result = b
		}
		var resultArg any
		if result != nil {
			resultArg = string(result)
		}
		if err := tx.Exec(`UPDATE ai_jobs SET state = ?, finished_at = now(), lease_until = NULL,
			model = CASE WHEN ? = '' THEN ai_jobs.model ELSE ? END, `+jobTotalsSQL+`,
			error_code = ?, error_message = ?, raw_answer = ?, result = ?::jsonb
			FROM `+jobTotalsFrom+` WHERE ai_jobs.id = ? AND ai_jobs.state = 'running'`,
			state, model, model, code, msg, raw, resultArg, job.ID, job.ID).Error; err != nil {
			return err
		}
		j, err := getJob(ctx, tx, job.ID)
		if err != nil {
			return err
		}
		if j.State == "failed" && k.Failed != nil && code != nil {
			if err := k.Failed(ctx, tx, j, *code); err != nil {
				return err
			}
		}
		return publishJob(ctx, tx, j)
	})
}

// errorCode maps a failure to the job's error code and a redacted message.
func errorCode(err error) (string, string) {
	var pe *provider.Error
	var je *JobError
	var ge *provider.GateError
	switch {
	case errors.As(err, &ge):
		return ge.Code, provider.Redact(ge.Message, "")
	case errors.As(err, &pe):
		return pe.Code(), provider.Redact(pe.Message, "")
	case errors.As(err, &je):
		return je.Code, provider.Redact(je.Message, "")
	}
	return "internal", "internal error"
}

// reap re-queues running jobs whose lease expired (the process died mid-call) while they have tries
// left, else fails them with worker_lost.
func (s *Service) reap(ctx context.Context) error {
	v, err := s.read(ctx, s.DB, false)
	if err != nil {
		return err
	}
	// Jobs of processes that are gone fail at once (ai-cleanups Decision 2).
	s.checkWorker(ctx)
	if err := s.failOrphans(ctx); err != nil {
		return err
	}
	// Calls left without an end by a stopped process (ai-usage-limits Decision 6).
	if err := endAbandonedCalls(ctx, s.DB, v.eff.TimeoutSeconds); err != nil {
		return err
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var ids []uuid.UUID
		if err := tx.Raw(`UPDATE ai_jobs SET state = 'queued', run_after = now() + interval '1 minute', lease_until = NULL
			WHERE id IN (SELECT id FROM ai_jobs WHERE state = 'running' AND lease_until < now() AND tries < ?
			FOR UPDATE SKIP LOCKED) RETURNING id`, maxJobTries).Scan(&ids).Error; err != nil {
			return err
		}
		var lost []uuid.UUID
		if err := tx.Raw(`UPDATE ai_jobs SET state = 'failed', error_code = 'worker_lost',
			error_message = 'the api process running this job stopped', finished_at = now(), lease_until = NULL
			WHERE id IN (SELECT id FROM ai_jobs WHERE state = 'running' AND lease_until < now() AND tries >= ?
			FOR UPDATE SKIP LOCKED) RETURNING id`, maxJobTries).Scan(&lost).Error; err != nil {
			return err
		}
		for i, id := range append(ids, lost...) {
			j, err := getJob(ctx, tx, id)
			if err != nil {
				return err
			}
			if k, ok := lookupKind(j.Kind); ok && k.Failed != nil && i >= len(ids) {
				if err := k.Failed(ctx, tx, j, "worker_lost"); err != nil {
					return err
				}
			}
			if err := publishJob(ctx, tx, j); err != nil {
				return err
			}
		}
		return nil
	})
}

// sweep clears failed raw answers after 7 days and deletes test rows after 90 days (Decision 17).
func (s *Service) sweep(ctx context.Context) error {
	db := s.DB.WithContext(ctx)
	if err := db.Exec(`UPDATE ai_jobs SET raw_answer = NULL WHERE raw_answer IS NOT NULL
		AND finished_at < now() - interval '7 days'`).Error; err != nil {
		return err
	}
	return db.Exec(`DELETE FROM ai_jobs WHERE kind = ? AND created_at < now() - interval '90 days'`, KindTest).Error
}
