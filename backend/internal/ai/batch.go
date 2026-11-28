package ai

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
)

// Batched jobs (kata-checks design.md Decision 13). A kind with Prepare and Finish may queue jobs
// with batch = true. While the job's task has batch mode auto and the effective provider is a
// provider.BatchProvider, each worker pass first polls one due batch, then submits up to
// maxBatchJobs due batched jobs as one batch with the task's first model. A job whose result is
// missing, errored or still invalid after one single repair call, and every job of a batch that
// failed or expired, goes back to the queue as a single request (batch = false).

const (
	batchPollInterval = 60 * time.Second
	maxBatchJobs      = 100
	batchClaimLease   = 10 * time.Minute // while the claimed jobs are prepared and submitted
)

// batchMode reports whether task's batch mode is auto; only kata checks batch.
func batchMode(eff Settings, task provider.Task) bool {
	return task == provider.TaskKataCheck && eff.normalized().Batch.KataCheck == "auto"
}

// batchTasks are the tasks that can have batched jobs.
var batchTasks = []provider.Task{provider.TaskKataCheck}

type batchRow struct {
	ID              uuid.UUID
	ProviderBatchID string
	Protocol        string
	Model           string
	ExpiresAt       time.Time
}

// pollBatches takes one submitted batch that is due for a poll (polled_at NULL or older than 60 s),
// marks it polled in a short transaction with FOR UPDATE SKIP LOCKED, so one process polls it, then
// polls it outside any transaction. It reports whether it did anything.
func (s *Service) pollBatches(ctx context.Context, v view, prov provider.Provider) (bool, error) {
	var b batchRow
	found := false
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []batchRow
		if err := tx.Raw(`SELECT id, provider_batch_id, protocol, model, expires_at FROM ai_batches
			WHERE state = 'submitted' AND (polled_at IS NULL OR polled_at < now() - make_interval(secs => ?))
			ORDER BY polled_at NULLS FIRST LIMIT 1 FOR UPDATE SKIP LOCKED`, batchPollInterval.Seconds()).
			Scan(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		b, found = rows[0], true
		return tx.Exec(`UPDATE ai_batches SET polled_at = now() WHERE id = ?`, b.ID).Error
	})
	if err != nil || !found {
		return false, err
	}
	bp, ok := prov.(provider.BatchProvider)
	switch {
	case s.now().After(b.ExpiresAt):
		return true, s.failBatch(ctx, b.ID, "the batch did not end within its completion window")
	case !ok || bp.BatchProtocol() != b.Protocol:
		// The provider changed since the batch was submitted: its results cannot be fetched.
		return true, s.failBatch(ctx, b.ID, "the AI provider changed while the batch ran")
	}
	st, err := bp.PollBatch(ctx, b.ProviderBatchID)
	if err != nil {
		if ctx.Err() != nil {
			return true, nil
		}
		c, m := errorCode(err)
		s.log.Warn("ai batch poll failed", "batch", b.ID, "code", c, "err", m)
		return true, nil // polled_at is set: the next try comes in a minute
	}
	if !st.Ended {
		return true, nil
	}
	if st.Failed && len(st.Results) == 0 {
		return true, s.failBatch(ctx, b.ID, st.Message)
	}
	return true, s.finishBatch(ctx, v, prov, b, st)
}

// batchJobs returns the running jobs of batch id.
func batchJobs(ctx context.Context, db *gorm.DB, id uuid.UUID) ([]Job, error) {
	var rows []jobRow
	if err := db.WithContext(ctx).Raw(selectJob+` WHERE j.batch_id = ? AND j.state = 'running' ORDER BY j.created_at`, id).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]Job, len(rows))
	for i, r := range rows {
		out[i] = r.job()
	}
	return out, nil
}

// failBatch marks batch id failed and queues every running job of it again as a single request.
func (s *Service) failBatch(ctx context.Context, id uuid.UUID, msg string) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE ai_batches SET state = 'failed', ended_at = now(), error_message = left(?, 300)
			WHERE id = ?`, provider.Redact(msg, ""), id).Error; err != nil {
			return err
		}
		jobs, err := batchJobs(ctx, tx, id)
		if err != nil {
			return err
		}
		for _, j := range jobs {
			if err := requeueSingle(ctx, tx, j.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// requeueSingle puts a running job back in the queue as a single request (batch = false, no batch).
// Calls already made for it (the batch result, a failed repair) stay in the ledger and are summed
// onto the job when it finishes (ai-usage-limits design.md Decision 3).
func requeueSingle(ctx context.Context, tx *gorm.DB, id uuid.UUID) error {
	if err := tx.WithContext(ctx).Exec(`UPDATE ai_jobs SET state = 'queued', batch = false, batch_id = NULL,
		lease_until = NULL, run_after = now() WHERE id = ? AND state = 'running'`, id).Error; err != nil {
		return err
	}
	j, err := getJob(ctx, tx, id)
	if err != nil {
		return err
	}
	return publishJob(ctx, tx, j)
}

// finishBatch stores the results of an ended batch job by job: Prepare again (the same commit and
// settings give the same request), validate, at most one repair as a single request, Finish and
// finish the job as the single path does; anything else goes back to the queue as a single request.
func (s *Service) finishBatch(ctx context.Context, v view, prov provider.Provider, b batchRow, st provider.BatchStatus) error {
	jobs, err := batchJobs(ctx, s.DB, b.ID)
	if err != nil {
		return err
	}
	results := make(map[string]provider.BatchResult, len(st.Results))
	for _, r := range st.Results {
		results[r.CustomID] = r
	}
	for _, job := range jobs {
		if ctx.Err() != nil {
			return nil // the batch stays submitted; its unfinished jobs are taken on the next poll
		}
		if err := s.finishBatchJob(ctx, v, prov, b, job, results); err != nil {
			return err
		}
	}
	state, msg := "ended", (*string)(nil)
	if st.Failed {
		state, msg = "failed", &st.Message
	}
	// Jobs of a failed batch without a result went back to the queue above.
	return s.DB.WithContext(ctx).Exec(`UPDATE ai_batches SET state = ?, ended_at = now(), error_message = left(?, 300)
		WHERE id = ?`, state, msg, b.ID).Error
}

func (s *Service) finishBatchJob(ctx context.Context, v view, prov provider.Provider, b batchRow, job Job,
	results map[string]provider.BatchResult) error {
	k, ok := lookupKind(job.Kind)
	r, found := results[job.ID.String()]
	task := TaskKataCheck
	if ok {
		task = k.usageTask(job)
	}
	if found && (!ok || k.Prepare == nil || r.Err != nil) {
		// Each result is one call of its job, errored or not (ai-usage-limits Decision 7).
		outcome := provider.OutcomeError
		var pe *provider.Error
		if errors.As(r.Err, &pe) && pe.Kind == provider.KindRefused {
			outcome = provider.OutcomeRefused
		} else if r.Err == nil {
			outcome = provider.OutcomeOK
		}
		if err := s.recordBatchCall(ctx, v, b, job, task, r, outcome, ""); err != nil {
			return err
		}
	}
	if !ok || k.Prepare == nil || !found || r.Err != nil {
		return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			return requeueSingle(ctx, tx, job.ID)
		})
	}
	prep, err := k.Prepare(ctx, job)
	if err != nil {
		if rerr := s.recordBatchCall(ctx, v, b, job, task, r, provider.OutcomeOK, ""); rerr != nil {
			return rerr
		}
		return s.finishJob(ctx, v, job, k, Outcome{}, err, b.Model, "")
	}
	req := prep.Request
	req.Task, req.Model = k.Task, b.Model
	model := r.Response.Model
	raw, viol, err := provider.CheckResponse(req, r.Response, prep.Validate)
	if err != nil {
		if rerr := s.recordBatchCall(ctx, v, b, job, task, r, provider.OutcomeOK, ""); rerr != nil {
			return rerr
		}
		return s.finishJob(ctx, v, job, k, Outcome{}, err, b.Model, "")
	}
	outcome, first := provider.OutcomeOK, ""
	if len(viol) > 0 {
		outcome, first = provider.OutcomeInvalid, viol[0]
	}
	if err := s.recordBatchCall(ctx, v, b, job, task, r, outcome, first); err != nil {
		return err
	}
	if len(viol) > 0 {
		// The repair goes through the normal gate as a single request.
		ch := provider.Chain{Provider: prov, Models: []string{b.Model}, Timeout: time.Duration(v.eff.TimeoutSeconds) * time.Second,
			Breaker: dbBreaker{s}, Sleep: s.Sleep, Gate: s.gate(v, job, k, gateOpts{MaxWait: jobGateWait})}
		res, err := ch.Repair(ctx, req, string(r.Response.Raw), viol, prep.Validate)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var ge *provider.GateError
			if errors.As(err, &ge) {
				return s.gateRefused(ctx, v, job, k, ge, b.Model, "")
			}
			// Still invalid or the repair failed: once more as a single request with fallbacks.
			return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				return requeueSingle(ctx, tx, job.ID)
			})
		}
		raw, model = res.Raw, res.Model
	}
	if model == "" {
		model = b.Model
	}
	calls := []provider.Call{{Model: b.Model, Usage: r.Response.Usage, CostUSD: r.Response.CostUSD, Batch: true}}
	out, runErr := k.Finish(ctx, job, prep, provider.Result{Raw: raw, Model: model, Calls: calls})
	return s.finishJob(ctx, v, job, k, out, runErr, model, "")
}

// submitBatches submits due batched jobs when the effective provider has a batch interface, the
// task's batch mode is auto, the breaker is closed (checked by the caller) and the budget is not
// exhausted. held lists the kinds whose batched jobs the single claim must leave alone this pass.
func (s *Service) submitBatches(ctx context.Context, v view, prov provider.Provider, exh bool) (bool, []string, error) {
	bp, ok := prov.(provider.BatchProvider)
	if !ok || exh {
		return false, nil, nil
	}
	submitted := false
	var held []string
	for _, task := range batchTasks {
		models := v.eff.models(task)
		kinds := batchKinds(task)
		if !batchMode(v.eff, task) || len(models) == 0 || len(kinds) == 0 {
			continue
		}
		held = append(held, kinds...)
		did, err := s.submitTask(ctx, v, bp, task, models[0], kinds)
		if err != nil {
			return submitted, held, err
		}
		submitted = submitted || did
	}
	return submitted, held, nil
}

// submitTask claims up to maxBatchJobs due batched jobs of kinds (FOR UPDATE SKIP LOCKED, a short
// lease), prepares them outside the transaction and submits them as one batch with model.
func (s *Service) submitTask(ctx context.Context, v view, bp provider.BatchProvider, task provider.Task, model string, kinds []string) (bool, error) {
	var jobs []Job
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var ids []uuid.UUID
		if err := tx.Raw(`SELECT id FROM ai_jobs WHERE state = 'queued' AND run_after <= now() AND batch
			AND batch_id IS NULL AND kind IN ? ORDER BY created_at LIMIT ? FOR UPDATE SKIP LOCKED`, kinds, maxBatchJobs).
			Scan(&ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		if err := tx.Exec(`UPDATE ai_jobs SET state = 'running', tries = tries + 1, started_at = now(),
			lease_until = now() + make_interval(secs => ?), settings_version = ? WHERE id IN ?`,
			batchClaimLease.Seconds(), v.st.Version, ids).Error; err != nil {
			return err
		}
		for _, id := range ids {
			j, err := getJob(ctx, tx, id)
			if err != nil {
				return err
			}
			jobs = append(jobs, j)
			if err := publishJob(ctx, tx, j); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || len(jobs) == 0 {
		return false, err
	}
	// The gate of the submission (ai-usage-limits Decision 7): jobs at their call limit fail, a
	// refusal of the whole submission puts the jobs back without using up a try.
	over, refusal, err := s.BeginBatch(ctx, v.eff, jobs)
	if err != nil {
		return true, err
	}
	if refusal != nil {
		runAfter := s.now()
		if refusal.Code == provider.GateBudgetExhausted {
			bs := BudgetState{Day: dayStart(s.now()), Month: monthStart(s.now())}
			runAfter = bs.resetsAt(refusal.Cap)
		}
		for _, j := range jobs {
			if err := s.requeueJob(ctx, j, runAfter); err != nil {
				return true, err
			}
		}
		return true, nil
	}
	skip := map[uuid.UUID]bool{}
	for _, j := range over {
		skip[j.ID] = true
		k, _ := lookupKind(j.Kind)
		ge := &provider.GateError{Code: provider.GateCallLimit, Message: callLimitMessage(v.eff.normalized().Limits.CallsPerJob)}
		if err := s.finishJob(ctx, v, j, k, Outcome{}, ge, "", ""); err != nil {
			return true, err
		}
	}
	var reqs []provider.BatchRequest
	var sent []Job
	for _, j := range jobs {
		if skip[j.ID] {
			continue
		}
		k, _ := lookupKind(j.Kind)
		prep, err := k.Prepare(ctx, j)
		if err != nil {
			if ctx.Err() != nil {
				return true, nil // the lease expires and the reaper re-queues them
			}
			if ferr := s.finishJob(ctx, v, j, k, Outcome{}, err, "", ""); ferr != nil {
				return true, ferr
			}
			continue
		}
		r := prep.Request
		r.Task, r.Model = task, model
		reqs = append(reqs, provider.BatchRequest{CustomID: j.ID.String(), Request: r})
		sent = append(sent, j)
	}
	if len(reqs) == 0 {
		return true, nil
	}
	b, err := bp.SubmitBatch(ctx, reqs)
	if err != nil {
		if ctx.Err() != nil {
			return true, nil
		}
		var pe *provider.Error
		if !errors.As(err, &pe) {
			pe = &provider.Error{Kind: provider.KindServer, Message: provider.Redact(err.Error(), "")}
		}
		dbBreaker{s}.Record(ctx, pe)
		s.log.Warn("ai batch submit failed", "code", pe.Code(), "err", pe.Message, "jobs", len(sent))
		// 400 (no batch variant) and 404 (no eligible provider) will not change: single requests at
		// once. Otherwise a second failed submit for the same jobs does the same (Decision 13).
		never := pe.Status == 400 || pe.Status == 404
		return true, s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			for _, j := range sent {
				if err := tx.Exec(`UPDATE ai_jobs SET state = 'queued', lease_until = NULL, run_after = now(),
					batch = (batch AND NOT ?) WHERE id = ? AND state = 'running'`, never || j.Tries >= 2, j.ID).Error; err != nil {
					return err
				}
				nj, err := getJob(ctx, tx, j.ID)
				if err != nil {
					return err
				}
				if err := publishJob(ctx, tx, nj); err != nil {
					return err
				}
			}
			return nil
		})
	}
	dbBreaker{s}.Record(ctx, nil)
	id, err := uuid.NewV7()
	if err != nil {
		return true, err
	}
	return true, s.DB.WithContext(context.WithoutCancel(ctx)).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO ai_batches (id, provider_batch_id, protocol, model, settings_version, created_at, expires_at)
			VALUES (?, ?, ?, ?, ?, now(), ?)`, id, b.ID, bp.BatchProtocol(), model, v.st.Version, b.ExpiresAt).Error; err != nil {
			return err
		}
		for _, j := range sent {
			if err := tx.Exec(`UPDATE ai_jobs SET batch_id = ?, lease_until = ? WHERE id = ? AND state = 'running'`,
				id, b.ExpiresAt, j.ID).Error; err != nil {
				return err
			}
			nj, err := getJob(ctx, tx, j.ID)
			if err != nil {
				return err
			}
			if err := publishJob(ctx, tx, nj); err != nil {
				return err
			}
		}
		return nil
	})
}
