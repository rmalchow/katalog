package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// Job is one ai_jobs row (ai-provider design.md Decision 13). Payload holds kind-specific
// references, never prompts.
type Job struct {
	ID                uuid.UUID
	Kind              string
	SubjectType       *string
	SubjectID         *uuid.UUID
	UserID            *uuid.UUID
	State             string          // queued | running | done | failed | cancelled
	Payload           json.RawMessage `gorm:"-"` // scanned through jobRow
	Result            json.RawMessage `gorm:"-"`
	InputDigest       *string
	Tries             int
	RunAfter          time.Time
	LeaseUntil        *time.Time
	SettingsVersion   *int64
	Model             string
	InputTokens       int
	CachedInputTokens int
	OutputTokens      int
	CostUSD           float64
	CostSource        string
	ErrorCode         *string
	ErrorMessage      *string
	CreatedAt         time.Time
	StartedAt         *time.Time
	FinishedAt        *time.Time
	Batch             bool       // the kind asked for a batch (kata-checks design.md Decision 13)
	BatchID           *uuid.UUID // the ai_batches row while the job is in a submitted batch
}

// selectJob reads Job columns (jsonb as text, numeric as float8) from ai_jobs j.
const selectJob = `SELECT j.id, j.kind, j.subject_type, j.subject_id, j.user_id, j.state, j.payload::text AS payload,
	j.result::text AS result, j.input_digest, j.tries, j.run_after, j.lease_until, j.settings_version, j.model,
	j.input_tokens, j.cached_input_tokens, j.output_tokens, j.cost_usd::float8 AS cost_usd, j.cost_source,
	j.error_code, j.error_message, j.created_at, j.started_at, j.finished_at, j.batch, j.batch_id FROM ai_jobs j`

type jobRow struct {
	Job     `gorm:"embedded"`
	Payload *string
	Result  *string
}

func (r jobRow) job() Job {
	j := r.Job
	if r.Payload != nil {
		j.Payload = json.RawMessage(*r.Payload)
	}
	if r.Result != nil {
		j.Result = json.RawMessage(*r.Result)
	}
	return j
}

// BudgetPolicy says what a kind does once the daily or monthly budget is exhausted (Decision 14).
type BudgetPolicy int

const (
	// Fail refuses Enqueue with ErrBudgetExhausted and fails queued jobs when claimed (reviews).
	Fail BudgetPolicy = iota
	// Wait leaves jobs queued until the next month or a raised cap (kata checks).
	Wait
)

// Caller runs one request through the chain of the job's task with the settings the job was
// claimed with; usage and cost of every call are recorded on the job.
type Caller func(ctx context.Context, req provider.Request, validate func(raw []byte) []string) (provider.Result, error)

// Outcome is what a kind's Run produced; Result is stored as the job's result (small, never a prompt).
type Outcome struct {
	Result any
	Data   any // anything Run hands to Store besides the result
}

// JobError is a kind's own failure with a job error code ("submission_too_large").
type JobError struct{ Code, Message string }

func (e *JobError) Error() string { return e.Code + ": " + e.Message }

// Prepared is a kind's request built without calling a model (kata-checks design.md Decision 13).
type Prepared struct {
	Request  provider.Request
	Validate func(raw []byte) []string
	State    any // kind-specific, e.g. the input derivation needs
}

// Kind is one type of job, registered at init by the change that adds it.
type Kind struct {
	Name   string        // "review"
	Task   provider.Task // which model list
	Budget BudgetPolicy
	// Run builds the request from the job (reading git as bytes etc.), calls call and returns the
	// outcome. It never executes anything it reads.
	Run func(ctx context.Context, job Job, call Caller) (Outcome, error)
	// Store writes the outcome in tx, the transaction that finishes the job; may be nil. A *JobError
	// it returns fails the job with that code (everything it wrote rolls back); any other error fails
	// the job with internal.
	Store func(ctx context.Context, tx *gorm.DB, job Job, out Outcome) error
	// EventData adds the subject to ai.job.updated ({"submission": id}, {"kata": "owner/name"}); nil
	// uses {subject_type: subject_id}.
	EventData func(job Job) map[string]any
	// Prepare and Finish, both or neither, let jobs of the kind be batched: Prepare builds the request
	// and its validation without calling a model (it may read git), Finish turns a validated answer
	// into the outcome Store receives. A kind that sets them runs Prepare + call + Finish in Run.
	// Failed, when set, runs in every transaction that marks a job of the kind failed (claim-time,
	// run and store failures, and the reaper's worker_lost), with the job's error code
	// (kata-checks design.md Decision 11). An error rolls the failing transaction back.
	Failed  func(ctx context.Context, tx *gorm.DB, job Job, code string) error
	Prepare func(ctx context.Context, job Job) (Prepared, error)
	Finish  func(ctx context.Context, job Job, prep Prepared, res provider.Result) (Outcome, error)
	// UsageTask names the task of the job's calls in the ledger (ai-usage-limits design.md Decision 3):
	// review, kata_check, dry_run, test or escalation. Nil means the kind's name.
	UsageTask func(job Job) string
	// Escalates tells whether a valid answer of confidence low to job may be made once more by the
	// task's escalation model (review-escalation design.md Decisions 3–6); nil means never. The kind's
	// answer schema must have a top-level "confidence" string ("low" | "medium" | "high").
	Escalates func(job Job) bool
}

// usageTask is the ledger task of job's calls (repair calls are marked by the gate).
func (k Kind) usageTask(job Job) string {
	if k.UsageTask != nil {
		return k.UsageTask(job)
	}
	return k.Name
}

var (
	kindsMu sync.RWMutex
	kinds   = map[string]Kind{}
)

// KindTest is the kind of Test connection rows; it never goes through Enqueue.
const KindTest = "test"

// Register adds k; call it from the kind's init. A duplicate or incomplete kind panics.
func Register(k Kind) {
	kindsMu.Lock()
	defer kindsMu.Unlock()
	if k.Name == "" || k.Name == KindTest || k.Run == nil {
		panic("ai: Register needs a Name other than test and Run")
	}
	if (k.Prepare == nil) != (k.Finish == nil) {
		panic("ai: kind " + k.Name + " needs both Prepare and Finish, or neither")
	}
	if _, dup := kinds[k.Name]; dup {
		panic("ai: kind " + k.Name + " registered twice")
	}
	kinds[k.Name] = k
}

func lookupKind(name string) (Kind, bool) {
	kindsMu.RLock()
	defer kindsMu.RUnlock()
	k, ok := kinds[name]
	return k, ok
}

// batchKinds lists the kinds of task that can be batched (they have Prepare).
func batchKinds(task provider.Task) []string {
	kindsMu.RLock()
	defer kindsMu.RUnlock()
	var out []string
	for n, k := range kinds {
		if k.Task == task && k.Prepare != nil {
			out = append(out, n)
		}
	}
	return out
}

// waitKinds lists the kinds that stay queued at an exhausted budget.
func waitKinds() []string {
	kindsMu.RLock()
	defer kindsMu.RUnlock()
	var out []string
	for n, k := range kinds {
		if k.Budget == Wait {
			out = append(out, n)
		}
	}
	return out
}

// Errors of Enqueue.
var (
	ErrAIOff           = errors.New("ai: no provider configured")       // answer 409 ai_off
	ErrBudgetExhausted = errors.New("ai: budget exhausted")             // answer 409 ai_budget_exhausted; a *BudgetError names the cap
	ErrDuplicate       = errors.New("ai: a job with this input exists") // the existing job is returned
	ErrUnknownKind     = errors.New("ai: job kind not registered")
)

// EnqueueInput describes a new job.
type EnqueueInput struct {
	Kind        string
	SubjectType string // "" for none
	SubjectID   *uuid.UUID
	UserID      *uuid.UUID // who caused it
	Payload     any        // kind-specific references, marshalled to JSON; nil = {}
	InputDigest string     // sha256 hex of the canonical input; "" disables deduplication
	Batch       bool       // send through a batch interface when one is available (Decision 13)
}

// Enqueue queues a job in tx, the caller's transaction, and publishes ai.job.updated. Call Poke after
// commit. A job of the same kind and digest that is queued, running or done is returned with
// ErrDuplicate.
func (s *Service) Enqueue(ctx context.Context, tx *gorm.DB, in EnqueueInput) (Job, error) {
	k, ok := lookupKind(in.Kind)
	if !ok {
		return Job{}, fmt.Errorf("%w: %s", ErrUnknownKind, in.Kind)
	}
	v, err := s.read(ctx, tx, false)
	if err != nil {
		return Job{}, err
	}
	if v.eff.Provider == "off" {
		return Job{}, ErrAIOff
	}
	if k.Budget == Fail {
		bs, err := s.budgetState(ctx, tx, v.eff)
		if err != nil {
			return Job{}, err
		}
		if bs.Exhausted != "" {
			return Job{}, &BudgetError{Cap: bs.Exhausted} // errors.Is(err, ErrBudgetExhausted)
		}
	}
	if in.InputDigest != "" {
		var rows []jobRow
		if err := tx.WithContext(ctx).Raw(selectJob+` WHERE j.kind = ? AND j.input_digest = ?
			AND j.state IN ('queued', 'running', 'done') ORDER BY j.created_at DESC LIMIT 1`, in.Kind, in.InputDigest).
			Scan(&rows).Error; err != nil {
			return Job{}, err
		}
		if len(rows) > 0 {
			return rows[0].job(), ErrDuplicate
		}
	}
	payload := []byte("{}")
	if in.Payload != nil {
		if payload, err = json.Marshal(in.Payload); err != nil {
			return Job{}, err
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Job{}, err
	}
	var subjectType, digest *string
	if in.SubjectType != "" {
		subjectType = &in.SubjectType
	}
	if in.InputDigest != "" {
		digest = &in.InputDigest
	}
	batch := in.Batch && k.Prepare != nil
	if err := tx.WithContext(ctx).Exec(`INSERT INTO ai_jobs (id, kind, subject_type, subject_id, user_id, state, payload,
			input_digest, run_after, created_at, batch)
		VALUES (?, ?, ?, ?, ?, 'queued', ?::jsonb, ?, now(), now(), ?)`,
		id, in.Kind, subjectType, in.SubjectID, in.UserID, string(payload), digest, batch).Error; err != nil {
		return Job{}, fmt.Errorf("ai: enqueue: %w", err)
	}
	j, err := getJob(ctx, tx, id)
	if err != nil {
		return Job{}, err
	}
	return j, publishJob(ctx, tx, j)
}

func getJob(ctx context.Context, db *gorm.DB, id uuid.UUID) (Job, error) {
	var rows []jobRow
	if err := db.WithContext(ctx).Raw(selectJob+` WHERE j.id = ?`, id).Scan(&rows).Error; err != nil {
		return Job{}, err
	}
	if len(rows) == 0 {
		return Job{}, gorm.ErrRecordNotFound
	}
	return rows[0].job(), nil
}

// publishJob sends ai.job.updated {job, kind, <subject>} to the job's user and every active admin
// (Decision 19). The event names the job, never its state.
func publishJob(ctx context.Context, tx *gorm.DB, j Job) error {
	users, err := identity.ActiveAdminIDs(ctx, tx)
	if err != nil {
		return err
	}
	if j.UserID != nil {
		users = append(users, *j.UserID)
	}
	data := map[string]any{"job": j.ID, "kind": j.Kind}
	if k, ok := lookupKind(j.Kind); ok && k.EventData != nil {
		for key, val := range k.EventData(j) {
			data[key] = val
		}
	} else if j.SubjectType != nil && j.SubjectID != nil {
		data[*j.SubjectType] = *j.SubjectID
	}
	return events.Publish(ctx, tx, events.Event{Type: "ai.job.updated", Users: users, Data: data})
}
