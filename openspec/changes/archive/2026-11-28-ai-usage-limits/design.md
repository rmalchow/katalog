## Context

This change is an owner addition of 2026-11-28 on top of the archived AI changes A1 `ai-provider`
(`openspec/changes/archive/2026-11-28-ai-provider/`), C1 `platform-reviews` and C2 `review-delivery`, and of the
in-flight B1 `kata-checks` (`openspec/changes/kata-checks/`), which is being implemented now and **will be
archived before this change**. Everything below uses the names as they exist in the code (`backend/internal/ai/`)
or as `kata-checks` pins them.

Vocabulary, each term with the value it takes in this repo:

- **Job.** A row in `ai_jobs` (`backend/migrations/00023_ai_jobs.sql`). Kinds registered today: `review`
  (`backend/internal/attempts/aireview_kind.go`, budget policy `ai.Fail`), `test` (Test connection rows, written
  by `admin.go`'s `recordTest`), and with `kata-checks` `kata_check` (policy `ai.Wait`; its payload `trigger` is
  `publish`, `dry_run` or `recheck`). A job is claimed by the worker of one api process (`worker.go` `claim`,
  `FOR UPDATE SKIP LOCKED`) and holds a **lease** (`lease_until`, computed at claim as
  `(models × 3 + 1) × timeout + 1 min`) instead of a held row lock. When a process dies the lease expires and
  `reap` queues the job again; `tries` counts claims, at most 3 (`maxJobTries`), then `worker_lost`.
- **Model call.** One HTTP request to the provider. `provider.Chain.Run` (`provider/chain.go`) makes them: per
  model up to 3 tries (`DefaultTries`) on timeout, 429 and 5xx with backoff; after a schema-invalid answer exactly
  one **repair call** (the invalid answer goes back as an assistant message plus the violations, see
  `repairText`); then the next model of the task's list (at most 5 models per task). Every call is appended to
  `Result.Calls []provider.Call{Model, Usage, CostUSD, Err}`; nothing is written to the database per call today.
- **Usage.** `provider.Usage{Input, CachedInput, Output}`. The OpenAI-compatible client (`provider/openai.go`)
  reads `usage.prompt_tokens`, `usage.completion_tokens`, `usage.prompt_tokens_details.cached_tokens` and, from
  OpenRouter (which we ask with `"usage":{"include":true}`), `usage.cost`. It ignores
  `usage.completion_tokens_details.reasoning_tokens`. The Anthropic client reads `input_tokens` +
  `cache_creation_input_tokens` as input, `cache_read_input_tokens` as cached, `output_tokens`.
- **Cost.** `budget.go` `cost(calls, prices)`: per call the provider-reported cost, else tokens × the model's
  configured price per million (`config.AIPrice{Input, CachedInput, Output}`; `kata-checks` adds
  `BatchInput, BatchOutput` and `Call.Batch`), else 0 with source `unknown`. The job stores the sum and the
  weakest source.
- **Spend and cap.** `monthSpend` = `SUM(ai_jobs.cost_usd)` of jobs whose `finished_at` lies in the current UTC
  month. `exhausted(eff, spend)` compares with `budget.monthlyUsd`. Checked in `Enqueue` (Fail kinds are refused
  with `ErrBudgetExhausted` → `409 ai_budget_exhausted`) and in `pass`/`claim` (Fail kinds failed at claim, Wait
  kinds skipped). `checkBudget` sends the `ai_budget` notification (levels `warning` at `warnPercent`, default 80,
  and `exhausted`) after every finished job.
- **Breaker.** `ai_provider_state` (one row): five consecutive counted failures open it for 60 s for every
  process. Not changed here.
- **Batches** (`kata-checks` Decisions 13–15): batched `kata_check` jobs are sent together through the Anthropic
  Message Batches API or OpenRouter's Batch API; table `ai_batches` (one row per submitted batch), columns
  `ai_jobs.batch`, `ai_jobs.batch_id`. A batch result is validated, repaired at most once as a single request,
  and stored; failures go back to single requests.
- **Admin AI area.** With `kata-checks` the admin app's AI page becomes tabs with their own URLs (owner,
  2026-11-28): **Overview** (`/admin/ai`, default), **Usage** (`/admin/ai/usage`), **Submissions**
  (`/admin/ai/submissions`), **Settings** (`/admin/ai/settings`, with the settings history at the bottom).
  `kata-checks` builds Overview, Submissions and Settings, including a "money spent" card on Overview that shows
  this month against the monthly cap with the 80 % warning state. **This change builds the Usage tab**, adds
  today against the daily cap to that card, and adds three fields to Settings.
- **Migrations.** The highest file is `backend/migrations/00024_platform_reviews.sql`; `kata-checks` reserves
  `00025_kata_checks.sql`. This change reserves **`00026_ai_usage_limits.sql`**.

### Where the MODIFIED texts come from

`kata-checks` archives first, so for every requirement it modifies or adds, this change's delta was copied from
**kata-checks' delta**, not from `openspec/specs/` (which still holds the pre-kata-checks text), and then edited.
The copy is done by a script (exact text, then exact replacements that fail when the source moved):

| Capability | Requirement | Copied from |
|---|---|---|
| ai-provider | AI settings | `openspec/changes/kata-checks/specs/ai-provider/spec.md` |
| ai-provider | Usage and spend | `openspec/changes/kata-checks/specs/ai-provider/spec.md` |
| ai-provider | Batched jobs (ADDED by kata-checks) | `openspec/changes/kata-checks/specs/ai-provider/spec.md` |
| ai-provider | AI status and jobs | `openspec/specs/ai-provider/spec.md` |
| ai-provider | Monthly budget → RENAMED Budget caps | rewritten in full; base `openspec/specs/ai-provider/spec.md` |
| admin-app | AI settings page (the AI area with Overview, Usage, Submissions, Settings tabs) | `openspec/changes/kata-checks/specs/admin-app/spec.md` |
| notifications | AI budget notifications | `openspec/specs/notifications/spec.md` |
| platform-reviews | Requesting a platform review, Failed platform reviews | `openspec/specs/platform-reviews/spec.md` |

If `kata-checks`' deltas change again before it is archived, the script is re-run; whoever archives this change
must check that the MODIFIED blocks still start from the archived text.

**Constraints of this run**: no testing. Test tasks are written so that `go vet ./...` and the Angular build
compile them, and are not run.

## Goals / Non-Goals

**Goals**

- One ledger row per model call, written before the request, with tokens (incl. reasoning), cost, latency and
  outcome; spend counted from it as calls end.
- An optional daily cap with the same semantics as the monthly one, a shared warning threshold, notifications.
- Two hard bounds that no kind, retry path or bug can bypass: calls per job and calls per minute for the instance,
  both enforced in one function every model request passes.
- An admin Usage tab that answers "what did we spend, when, on what" without SQL.

**Non-Goals**

- Per-user or per-kata cost attribution in the UI (the ledger links to the job, which has `user_id` and the
  subject; a later change can group by them).
- Cost estimation before a call, or a spend forecast.
- Changing the circuit breaker, the retry policy or the provider protocols.
- Export of the ledger (CSV etc.).
- Producing `escalation` calls: the value is reserved for `review-escalation` (which may escalate reviews and,
  per the owner, publish checks).

## Decisions

### 1. Where the code lives

```
backend/internal/ai/
  provider/gate.go      NEW: Gate, Ticket, CallStart, CallEnd, Outcome, GateError (pure, no database)
  provider/chain.go     Chain.Gate; Begin before each Complete, End after validation (Decision 4)
  provider/provider.go  Usage.Reasoning; Response gains nothing else
  provider/openai.go    reads completion_tokens_details.reasoning_tokens
  ledger.go             NEW: the database gate (dbGate), call rows, abandoned-call sweep (Decisions 3–6)
  usage.go              NEW: GET /api/v1/admin/ai/usage and /calls (Decision 9)
  budget.go             spend per period from ai_calls, daily cap, BudgetError, notifications for both caps
  worker.go             runJob/pass use the gate; job totals from the ledger; gate refusals (Decision 6)
  batch.go              (from kata-checks) submit through the gate; results recorded as calls (Decision 7)
  admin.go              Test connection creates its test job before calling; status.daySpend; problems
  jobs.go               Kind.UsageTask; Enqueue returns *BudgetError; job view gains calls
  settings.go           budget.dailyUsd, limits.callsPerMinute, limits.callsPerJob
  routes.go             two routes
backend/internal/config/ai.go       three KATALOG_AI_* variables
backend/internal/attempts/aireview_http.go   messages naming the cap; ai_call_limit text
backend/internal/katas/katacheck_kind.go     (from kata-checks) UsageTask: dry_run for trigger dry_run
backend/migrations/00026_ai_usage_limits.sql
frontend/projects/shared/src/kit/data/stacked-bars.ts   format input, fractional scale
frontend/projects/admin/src/app/pages/ai/usage/          NEW: the Usage tab
frontend/projects/admin/src/app/pages/ai/…               Overview card, Settings fields (files of kata-checks)
```

The gate's *decision logic* is in the pure `provider` package as an interface so that `Chain` stays free of the
database (A1 Decision 1: "a pure core and a database shell"); its *implementation* is `ai.dbGate`.

### 2. Migration `00026_ai_usage_limits.sql`

```sql
-- +goose Up
-- The AI call ledger and the safety limits (ai-usage-limits design.md Decisions 2, 5, 6).
ALTER TABLE instance_settings
  ADD COLUMN ai_budget_daily_usd numeric(12,2) CHECK (ai_budget_daily_usd > 0),
  ADD COLUMN ai_calls_per_minute integer NOT NULL DEFAULT 20 CHECK (ai_calls_per_minute BETWEEN 1 AND 600),
  ADD COLUMN ai_calls_per_job    integer NOT NULL DEFAULT 12 CHECK (ai_calls_per_job BETWEEN 1 AND 100);

CREATE TABLE ai_calls (
    id                  uuid          PRIMARY KEY,
    job_id              uuid          REFERENCES ai_jobs (id) ON DELETE SET NULL,
    batch_id            uuid          REFERENCES ai_batches (id) ON DELETE SET NULL,
    job_kind            text          NOT NULL,                 -- review | kata_check | test | …
    task                text          NOT NULL
                        CHECK (task IN ('review', 'kata_check', 'dry_run', 'test', 'repair', 'escalation')),
    attempt             integer       NOT NULL,                 -- 1-based ordinal of the call within its job
    protocol            text          NOT NULL DEFAULT '',      -- openai | anthropic ('' for carried-over rows)
    provider            text          NOT NULL DEFAULT '',      -- display name at call time: "OpenRouter"
    model               text          NOT NULL,                 -- requested: "anthropic/claude-sonnet-5.5"
    provider_model      text          NOT NULL DEFAULT '',      -- reported by the provider
    batch               boolean       NOT NULL DEFAULT false,
    settings_version    bigint,
    input_tokens        integer       NOT NULL DEFAULT 0,
    cached_input_tokens integer       NOT NULL DEFAULT 0,
    output_tokens       integer       NOT NULL DEFAULT 0,       -- includes reasoning tokens
    reasoning_tokens    integer       NOT NULL DEFAULT 0,
    cost_usd            numeric(12,6) NOT NULL DEFAULT 0,
    cost_source         text          NOT NULL DEFAULT 'none'
                        CHECK (cost_source IN ('none', 'provider', 'prices', 'unknown')),
    latency_ms          integer,                                -- NULL for batch results and carried-over rows
    outcome             text          CHECK (outcome IN ('ok', 'invalid', 'error', 'refused')),  -- NULL: in flight
    error_code          text,
    error_message       text,                                   -- redacted, ≤ 300 characters
    started_at          timestamptz   NOT NULL,
    ended_at            timestamptz,
    CONSTRAINT ai_calls_ended CHECK ((outcome IS NULL) = (ended_at IS NULL))
);
CREATE INDEX ai_calls_window  ON ai_calls (started_at) WHERE NOT batch;          -- rate limit (Decision 6)
CREATE INDEX ai_calls_ended   ON ai_calls (ended_at) WHERE ended_at IS NOT NULL;  -- spend, series
CREATE INDEX ai_calls_job     ON ai_calls (job_id) WHERE job_id IS NOT NULL;      -- call limit, job totals
CREATE INDEX ai_calls_list    ON ai_calls (started_at DESC, id DESC);             -- recent calls
CREATE INDEX ai_calls_open    ON ai_calls (started_at) WHERE outcome IS NULL;     -- abandoned sweep

-- Carry over finished jobs as one summary row each, so the month's spend does not drop at deploy.
INSERT INTO ai_calls (id, job_id, batch_id, job_kind, task, attempt, model, provider_model, batch,
                      settings_version, input_tokens, cached_input_tokens, output_tokens, cost_usd, cost_source,
                      outcome, error_code, error_message, started_at, ended_at)
SELECT gen_random_uuid(), j.id, j.batch_id, j.kind,
       CASE WHEN j.kind = 'kata_check' AND j.payload->>'trigger' = 'dry_run' THEN 'dry_run' ELSE j.kind END,
       1, j.model, j.model, j.batch, j.settings_version, j.input_tokens, j.cached_input_tokens, j.output_tokens,
       j.cost_usd, j.cost_source,
       CASE WHEN j.state = 'done' THEN 'ok' ELSE 'error' END,
       CASE WHEN j.state = 'done' THEN NULL ELSE j.error_code END,
       CASE WHEN j.state = 'done' THEN NULL ELSE j.error_message END,
       COALESCE(j.started_at, j.finished_at), j.finished_at
FROM ai_jobs j
WHERE j.finished_at IS NOT NULL AND j.kind IN ('review', 'kata_check', 'test')
  AND (j.input_tokens + j.cached_input_tokens + j.output_tokens > 0 OR j.cost_usd > 0);

-- +goose Down
DROP TABLE ai_calls;
ALTER TABLE instance_settings
  DROP COLUMN ai_calls_per_job,
  DROP COLUMN ai_calls_per_minute,
  DROP COLUMN ai_budget_daily_usd;
```

- **`job_id ON DELETE SET NULL`**, not `CASCADE`: the sweep deletes `test` jobs after 90 days (A1 Decision 17);
  their calls must stay, or last quarter's spend would change after the fact. `job_kind` is copied onto the row
  for the same reason.
- **`task` has a CHECK, `job_kind` has none**: kinds are registered in code by later changes (A1 kept
  `ai_jobs.kind` unchecked for that reason); tasks are a closed list this change owns. `escalation` is in the
  CHECK now so `review-escalation` needs no migration for it.
- **Carried-over rows** have `protocol` `''`, `provider` `''`, `latency_ms` NULL and `attempt` 1: honest about
  what we do not know. They are visible in the calls list with the job's model. `gen_random_uuid()` is built into
  PostgreSQL since 13; ids are UUIDs as everywhere (AGENTS.md).
- **No `reasoning_tokens` column on `ai_jobs`**: the job's summary columns stay as they are; the per-call detail
  lives in the ledger.
- Calls are **kept indefinitely**: a row is ~300 bytes; at 1 000 calls a day that is ~110 MB a year, small next to
  git storage. A retention sweep can come later if it ever matters.

Rejected: **a JSON array of calls on `ai_jobs`** (no index for "calls in the last 60 s" or "spend of today", and a
running job would have to rewrite its row per call); **ledger rows only at the end of a call** (simpler, but the
rate limit must see calls in flight, and a call lost with its process would leave no trace at all); **recomputing
the ledger from job rows** (the information per call is gone once summed).

### 3. What a call row holds: tasks, outcomes, tokens, cost

**Task** is *why* the request was sent, from the caller's point of view:

| Task | When | Example |
|---|---|---|
| `review` | the first request of a review job for a model | bob's `submission/2`, `anthropic/claude-sonnet-5.5` |
| `kata_check` | a check with trigger `publish` or `recheck` | `alice/go-worker-pool` `v1.2.0` |
| `dry_run` | a check with trigger `dry_run` | `katalog kata check` on `main` |
| `test` | Test connection | one per configured model |
| `repair` | the one repair call after an invalid answer, of any kind | `job_kind` tells which |
| `escalation` | reserved for `review-escalation` | — |

Retries of the same request (timeout, 429, 5xx) keep the task of the request they repeat: a review that timed
out twice and answered on the third try is three `review` rows with `attempt` 1, 2, 3. The task comes from the
kind: `ai.Kind` gains `UsageTask func(job Job) string`, nil meaning the kind's name; `kata_check` returns
`dry_run` when the payload's `trigger` is `dry_run`. `repair` is set by the chain (`CallStart.Repair`).

**Outcome**, decided *after* the chain has validated the answer:

| Outcome | Meaning | Example |
|---|---|---|
| `ok` | an answer arrived and passed the JSON Schema and the kind's rules | the review that was stored |
| `invalid` | an answer arrived but failed validation; a repair or the next model follows | missing `objectives` |
| `refused` | the model declined (`provider.KindRefused`: `content_filter`, Anthropic `refusal`) | ends the job |
| `error` | no usable answer: timeout, 429, 5xx, auth, other 4xx, cancelled, `worker_lost` | `provider_timeout` |

`error_code` uses the codes jobs already use (`provider_timeout`, `provider_rate_limited`, `provider_server`,
`provider_auth`, `provider_bad_request`, `model_refused`, `invalid_output`) plus `worker_lost`. For an `invalid`
row, `error_message` holds the first violation (already redacted by the chain: `Redact(...)`).

**Tokens.** `provider.Usage` gains `Reasoning int`. The OpenAI-compatible client reads
`usage.completion_tokens_details.reasoning_tokens` (OpenAI and OpenRouter both report it; it is a *part of*
`completion_tokens`, so `output_tokens` stays the full completion count). The Anthropic client leaves it 0: the
api never enables extended thinking, and the Messages API reports thinking inside `output_tokens` without a
separate count. `Usage.Add` sums the new field. Worked example from an OpenRouter answer:

```json
"usage": {"prompt_tokens": 18240, "completion_tokens": 1630, "total_tokens": 19870,
          "prompt_tokens_details": {"cached_tokens": 12288},
          "completion_tokens_details": {"reasoning_tokens": 512},
          "cost": 0.0291}
```

becomes `input_tokens 5952` (18 240 − 12 288, as today), `cached_input_tokens 12288`, `output_tokens 1630`,
`reasoning_tokens 512`, `cost_usd 0.0291`, `cost_source provider`.

**Cost per call** is `cost()` applied to one call (A1 Decision 13 and `kata-checks` Decision 12 unchanged):
provider cost when reported; else `(input × price.input + cached × price.cachedInput + output × price.output) / 1e6`,
with `batchInput`/`batchOutput` instead for a batch result when both are configured; else 0 and `unknown`; a call
with no tokens and no reported cost is 0 and `none`. Reasoning tokens are already inside `output`, so they are
priced once. Example without a reported cost: `claude-sonnet-5-5` priced 2 / 0.2 / 10 dollars per million,
5 952 input, 12 288 cached, 1 630 output → (11 904 + 2 457.6 + 16 300) / 1e6 = **0.030662** dollars, source
`prices`.

**Job totals.** At the end of `runJob` the job's `input_tokens`, `cached_input_tokens`, `output_tokens`,
`cost_usd` and `cost_source` (weakest of its calls, as today) are computed with one `SUM` over `ai_calls WHERE
job_id = ?` instead of from the in-memory list, so they include calls of earlier tries of the same job. The job
view (`GET /api/v1/admin/ai/jobs`) gains `"calls": 3`.

### 4. The gate interface in the chain

```go
// provider/gate.go
type Outcome string // "ok" | "invalid" | "error" | "refused"

type CallStart struct {
    Model  string
    Repair bool // the one repair call
}
type CallEnd struct {
    Response Response      // usage, cost, reported model (zero on error)
    Err      *Error        // nil unless Outcome is error or refused
    Outcome  Outcome
    Invalid  string        // first violation for an invalid answer
    Latency  time.Duration
}
// Gate decides whether a request may be sent and records it. Begin blocks while the rate limit holds the
// request back; a refusal is a *GateError.
type Gate interface {
    Begin(ctx context.Context, c CallStart) (Ticket, error)
}
type Ticket interface {
    End(ctx context.Context, e CallEnd) // never fails the call; logs a database error
}
type GateError struct {
    Code    string // job_lost | ai_call_limit | ai_budget_exhausted | ai_rate_limited
    Cap     string // daily | monthly, for ai_budget_exhausted
    Message string
}
```

`Chain` gains `Gate Gate` (nil in pure tests means "no gate"). In `try`, before each `Provider.Complete`:
`t, err := c.Gate.Begin(ctx, CallStart{Model: r.Model, Repair: r.Repair != nil})`; a `*GateError` returns from
`Run` at once: **not retried, no next model, not reported to the breaker** (it is our decision, not the
provider's health). After `Complete`, an error is ended right away (`Outcome error` or `refused`); a successful
response is ended by `Run` after `check(...)`, with `ok` or `invalid` — that is why `try` returns the ticket
instead of ending it. A context cancelled at shutdown still ends the ticket (with `context.WithoutCancel`) as
`error`.

`*GateError` maps to the job's error code by `errorCode` like a `*provider.Error`.

### 5. The database gate, step by step

`ai.dbGate` is built per job run: `s.gate(job, kind, opts)` with `opts{ExemptBudget bool; MaxWait
time.Duration}` (`false, 120 s` for jobs; `true, 10 s` for Test connection). `Begin` runs one short transaction:

```sql
SELECT pg_advisory_xact_lock(hashtext('katalog.ai_call_gate'));           -- 1. serialise all processes
UPDATE ai_jobs SET lease_until = GREATEST(lease_until, now() + make_interval(secs => :timeout + 60))
 WHERE id = :job AND state = 'running' AND tries = :tries;                -- 2. still ours? extend lease
SELECT count(*) FROM ai_calls WHERE job_id = :job;                        -- 3. call limit
SELECT COALESCE(SUM(cost_usd),0) FROM ai_calls WHERE ended_at >= :day0   AND ended_at < :day1;    -- 4a
SELECT COALESCE(SUM(cost_usd),0) FROM ai_calls WHERE ended_at >= :month0 AND ended_at < :month1;  -- 4b
SELECT (SELECT count(*) FROM ai_calls   WHERE NOT batch AND started_at > now() - interval '60 seconds')
     + (SELECT count(*) FROM ai_batches WHERE created_at > now() - interval '60 seconds'),        -- 5. window
       (SELECT min(started_at) FROM ai_calls WHERE NOT batch AND started_at > now() - interval '60 seconds');
INSERT INTO ai_calls (id, job_id, job_kind, task, attempt, protocol, provider, model, settings_version,
                      started_at) VALUES (…, :count + 1, …, now());        -- 6. reserve
```

1. **Advisory lock.** A transaction-scoped PostgreSQL advisory lock on one fixed key: every gate decision of
   every api process runs one at a time. It is held for a few milliseconds (no network call inside), so it is
   no bottleneck at a limit of tens of calls per minute. Released at commit.
2. **Lease.** Zero rows updated means the job is no longer ours (its lease expired, `reap` re-queued it and
   another process claimed it, which bumped `tries`): refuse **`job_lost`**. Otherwise the lease is extended to
   cover this call, so a job that waits for rate-limit slots or makes many calls does not lose its lease while
   working. Test connection jobs pass through the same check (Decision 8).
3. **Call limit.** `count ≥ limits.callsPerJob` → refuse **`ai_call_limit`** ("the job reached the limit of 12
   model calls"). The count covers every row of the job ever: earlier tries, repairs, fallbacks, batch results.
4. **Budget** (skipped for Test connection). Day's spend ≥ `budget.dailyUsd` → **`ai_budget_exhausted`** with
   `Cap daily`; month's spend ≥ `budget.monthlyUsd` → the same with `Cap monthly` (daily is checked first; when
   both are reached the daily one is named, because it resets sooner).
5. **Rate window.** Requests started in the last 60 s (single calls, and batch submissions as one each) ≥
   `limits.callsPerMinute` → no refusal yet: commit (releasing the lock), sleep until the oldest of them is 60 s
   old (at least 250 ms, at most 5 s per round), and run `Begin` again from step 1. After `MaxWait` in total →
   refuse **`ai_rate_limited`**.
6. **Reserve.** Insert the call row (outcome NULL) and commit. Only then is the request sent.

`End` updates the row: `ended_at = now()`, `latency_ms`, tokens, `provider_model`, cost and source, outcome,
error. It runs outside any job transaction, so a job that later fails or rolls back its `Store` still has its
calls — the money was spent. Right after `End`, the gate calls `checkBudget` (Decision 10), because spend now
changes per call, not per job.

**Worked example, rate limit shared by two processes**, `callsPerMinute` 2: process A starts a review call at
12:00:00.0 (window count 0 → reserve), process B starts a kata check call at 12:00:00.4 (count 1 → reserve). At
12:00:20 A's answer is invalid and the chain wants a repair call: count 2 ≥ 2, the oldest started at 12:00:00.0,
so A sleeps 5 s rounds until 12:00:00.0 + 60 s = 12:01:00.0, then reserves. The lease of A's job was extended at
12:00:20 and again at each round. Had the wait passed 120 s, A's job would be re-queued (Decision 6).

**Worked example, runaway job**, `callsPerJob` 12, review list of five models, every answer invalid: model 1
answer (1, `invalid`) + repair (2, `invalid`); model 2: 3, 4; … model 5: 9, 10. The job fails with
`invalid_output` after 10 calls — the limit is not even reached. Now suppose every call times out instead:
model 1 tries 1–3 (`error`), model 2 tries 4–6, model 3 tries 7–9, model 4 tries 10–12; call 13 is refused with
`ai_call_limit` and the job fails with that code. Without the limit that job would make 15 calls, and up to 45 if
its process died twice; with three process deaths in a crash loop the limit still holds at 12, because step 3
counts across tries.

**Overshoot.** A cap is compared with the spend of calls that have *ended*. Calls in flight cost nothing yet, so
an instance can pass a cap by the cost of the calls in flight when it is reached: at most one per api process
(each worker runs one job at a time), plus a Test connection, plus at most one batch. Example: daily cap $9.00,
spend $8.97, two processes each pass the gate for a review call of ~$0.03: the day ends at ~$9.03, and every later
call is refused. That is why the proposal tells operators with a provider-side limit to set the cap a little
below it.

Rejected for the gate:

- **Rate limit in memory per process** (a `golang.org/x/time/rate` limiter): with N api processes the instance
  limit becomes N × the setting, and the owner asked for one limit shared via the database.
- **A token-bucket row in `ai_provider_state`** updated per call: equivalent, but adds state that can drift from
  what was sent; counting ledger rows in a sliding window is exact and uses data we write anyway.
- **`SELECT … FOR UPDATE` on the settings row** instead of an advisory lock: would block admins saving settings
  while calls start, and vice versa.
- **Estimating a call's cost before sending** to never pass a cap: output length is unknown before the answer,
  prices may be unconfigured (`unknown`), and the overshoot is bounded and small (above).
- **Re-queuing a Wait job (a kata check) on `ai_call_limit` instead of failing it**: the count is per job, not
  per try, so a re-queued job would be refused at its first call again, forever — a loop without calls, but a
  loop. Failing is the honest end; the author or an admin can trigger a new check.
- **Counting the limit per try** (resetting when the lease expires): a crash loop would then multiply the bound
  by the number of tries, which is exactly the case the limit is for.

### 6. What the worker does with refusals

| Refusal | Fail kind (`review`) | Wait kind (`kata_check`) | Test connection |
|---|---|---|---|
| `ai_call_limit` | job failed `ai_call_limit` | job failed `ai_call_limit` | result error (cannot happen at 3 tries) |
| `ai_budget_exhausted` | job failed `ai_budget_exhausted`, message names the cap | job re-queued, waits | never (exempt) |
| `ai_rate_limited` | job re-queued | job re-queued | result error `ai_rate_limited` |
| `job_lost` | nothing written; this run stops | same | cannot happen |

**Re-queued** means: `state = 'queued'`, `tries = tries - 1` (the claim did not use up a try: nothing went wrong
with the job), `run_after = now() + 1 minute` (for the budget: `run_after` = the start of the next UTC day or
month when the daily or monthly cap was named, so the job does not spin), `lease_until = NULL`, and
`ai.job.updated` published. Calls already made stay in the ledger and keep counting towards the job's limit.

**Before claiming**, `pass` now also skips claiming when the rate window is full (one cheap `count`, no lock) and
uses `budgetState` (Decision 10) instead of `exhausted(v.eff, monthSpend)`. Jobs failed at claim get the message
`the daily AI budget is exhausted` or `the monthly AI budget is exhausted`. `kata-checks`' exported
`(*Service).BudgetExhausted(ctx, db)` now means "either cap".

**`reap`** additionally ends abandoned calls: `UPDATE ai_calls SET outcome = 'error', error_code =
'worker_lost', error_message = 'the api process making this call stopped', cost_source = 'unknown', ended_at =
now() WHERE outcome IS NULL AND started_at < now() - make_interval(secs => :timeout + 120)`. Their real cost is
unknown (the provider may have billed them); they appear in the calls list so an admin can see them.

### 7. Batches through the gate

`kata-checks`' submit step calls the gate once per batch submission with a batch-specific `Begin`
(`dbGate.BeginBatch(ctx, jobs)`): the same transaction steps 1, 4 and 5, plus step 3 per job — a job whose call
count already reached the limit is failed with `ai_call_limit` and left out of the batch — and no reservation
row: the batch's `ai_batches` row (inserted after the provider accepted the batch) is what step 5 counts. Unlike
a single call it does not wait for a slot: a full window (or an exhausted budget) refuses the whole submission,
and the claimed jobs go back to the queue without using up a try, to be submitted by a later pass (the worker
claims nothing while the window is full anyway). When
the batch ends, each job's result is inserted as one call (`batch` true, `batch_id`, `started_at` = the batch's
`created_at`, `ended_at` = now, `latency_ms` NULL, task from `UsageTask`, cost with the batch prices); a repair
call after it goes through the normal gate as a single request.

Why a batch is "one request" for the rate limit: it is one HTTP request, and the rate limit protects against
loops and provider throttling, not against spend; the spend of a batch is bounded by the budget check before it
is submitted, and its overshoot is at most one batch (≤ 100 kata checks, at batch prices a few cents to a dollar).

### 8. Test connection creates its job first

Today `Test` runs the chain and then inserts a finished `test` job (`recordTest`). A call row needs a job to
belong to and a lease to check, so `Test` now inserts the `test` job **before** calling, per model, with
`state 'running'`, `tries 1`, `started_at now()`, `lease_until now() + timeout + 1 min`, then runs the chain with
`s.gate(job, …, opts{ExemptBudget: true, MaxWait: 10 s})`, then finishes the job (`done` or `failed`) with the
totals from the ledger. The response of `POST /api/v1/admin/ai/test` is unchanged; a rate-limited model shows
`ok: false` with error `{"code": "ai_rate_limited", "message": "the instance's limit of 20 model calls per minute
is reached; try again in a minute"}`.

### 9. Admin API contract

All endpoints are admin-only (`identity.RequireAdmin`), registered in `routes.go`.

**`GET /api/v1/admin/ai`** (A1 Decision 9) changes:

```json
"settings": { …,
  "limits": {"reviewsPerUserPerDay": 5, "reviewsPerSubmission": 1, "checksPerAuthorPerDay": 10,
             "callsPerMinute": 20, "callsPerJob": 12},
  "budget": {"monthlyUsd": 50, "dailyUsd": 9, "warnPercent": 80} },
"status": { …,
  "problems": ["daily_budget_exhausted"],
  "spend":    {"month": "2026-11", "usd": 31.20, "capUsd": 50, "percent": 62.4},
  "daySpend": {"day": "2026-11-28", "usd": 9.01, "capUsd": 9, "percent": 100.1} }
```

`budget_exhausted` is replaced by `daily_budget_exhausted` and/or `monthly_budget_exhausted` (both when both are
reached). `spend` keeps its shape. `GET /api/v1/admin/ai/jobs` items gain `"calls": 3`.

**`GET /api/v1/admin/ai/overview`** (kata-checks Decision on the Overview tab): its `spend` object reserved
`dailyCapUsd` for this change. It is filled, and three fields are added; `todayUsd` and `monthUsd` now come from
`budgetState` (the ledger, by `ended_at`); `capUsd`, `percent`, `warning` and `exhausted` keep meaning the
monthly cap:

```json
"spend": {"todayUsd": 7.40, "monthUsd": 41.00, "month": "2026-11", "capUsd": 50.00, "percent": 82.0,
          "warnPercent": 80, "warning": true, "exhausted": false,
          "dailyCapUsd": 9.00, "dailyPercent": 82.2, "dailyWarning": true, "dailyExhausted": false}
```

Without a daily cap: `"dailyCapUsd": null, "dailyPercent": null, "dailyWarning": false, "dailyExhausted": false`.
kata-checks' `waitReason` value `budget_exhausted` (why a version waits for its check) stays generic: it means
either cap, and the Overview's spend card says which.

**`PATCH /api/v1/admin/ai`**: `budget` merges per key (`{"budget":{"dailyUsd":9}}`; `null` removes the cap, as
`monthlyUsd` does today via `optFloat`), `limits` per key. Validation (400 `invalid_settings`, field paths):
`budget.dailyUsd` null or 0.01–1 000 000; `limits.callsPerMinute` 1–600; `limits.callsPerJob` 1–100. No rule
between the two caps: a daily cap above the monthly one is pointless but harmless, and refusing it would make an
admin lowering the monthly cap fail on an unrelated field. History fields: `ai.budget.dailyUsd`,
`ai.limits.callsPerMinute`, `ai.limits.callsPerJob`.

**`GET /api/v1/admin/ai/usage?range=30d&task=&model=&outcome=`**

- `range`: `today` | `7d` | `30d` (default) | `month`. Buckets: `today` → 24 hours 00:00–23:00 UTC of today
  (later hours empty); `7d`/`30d` → 7 / 30 UTC days ending today; `month` → day 1 of the UTC month to today.
- `task`: one of the six tasks; `model`: a requested model id (any string ≤ 200 characters, matched exactly);
  `outcome`: `ok` | `invalid` | `error` | `refused`. Filters apply to `series` and `breakdown`, not to `totals`
  or `budget`. Any other value → 400 `bad_request` ("range must be today, 7d, 30d or month").
- Counted: calls with `ended_at` in the bucket (in-flight calls are not counted anywhere here).

```json
{
  "range": "30d",
  "bucket": "day",
  "totals": {
    "today":     {"calls": 41, "failedCalls": 2, "inputTokens": 402113, "cachedInputTokens": 288001,
                  "outputTokens": 51230, "reasoningTokens": 6400, "costUsd": 1.4021, "unknownCostCalls": 0},
    "last7Days": {"calls": 260, "failedCalls": 9, "…": "…", "costUsd": 7.9012, "unknownCostCalls": 0},
    "month":     {"calls": 1012, "failedCalls": 31, "…": "…", "costUsd": 31.2003, "unknownCostCalls": 3}
  },
  "budget": {
    "warnPercent": 80,
    "daily":   {"day": "2026-11-28", "usd": 1.40, "capUsd": 9,  "percent": 15.6,
                "state": "ok", "resetsAt": "2026-11-29T00:00:00Z"},
    "monthly": {"month": "2026-11", "usd": 31.20, "capUsd": 50, "percent": 62.4,
                "state": "ok", "resetsAt": "2026-12-01T00:00:00Z"},
    "exhausted": null
  },
  "limits": {"callsPerMinute": 20, "callsLastMinute": 3, "callsPerJob": 12},
  "tasks": ["review", "kata_check", "dry_run", "test", "repair", "escalation"],
  "series": [
    {"start": "2026-10-30T00:00:00Z",
     "byTask": {"review": {"calls": 30, "tokens": 512000, "costUsd": 0.9120},
                "repair": {"calls": 2,  "tokens": 31000,  "costUsd": 0.0410}}},
    "… 29 more, oldest first; a bucket without calls has \"byTask\": {}"
  ],
  "breakdown": [
    {"model": "anthropic/claude-sonnet-5.5", "task": "review", "calls": 812, "failedCalls": 20,
     "inputTokens": 7120333, "cachedInputTokens": 5010220, "outputTokens": 980112, "reasoningTokens": 0,
     "costUsd": 27.1203, "unknownCostCalls": 0, "avgLatencyMs": 14210}
  ]
}
```

- `state` per cap: `ok`, `warning` (≥ `warnPercent`), `exhausted` (≥ cap); a cap that is not set is
  `{"day": …, "usd": …, "capUsd": null, "percent": null, "state": "ok", "resetsAt": …}`.
- `exhausted`: `null`, `"daily"` or `"monthly"` (daily first, as in the gate).
- `tokens` in the series = input + cached input + output (reasoning is part of output).
- `failedCalls` = outcome `error` or `refused`; `invalid` answers are not failures of the call (they are repaired)
  and are visible in the breakdown filter `outcome=invalid`.
- `breakdown` is sorted by `costUsd` descending, then model, then task; `model` is the requested model (the one
  the price table knows).
- Amounts are rounded to 4 decimals in responses, 6 in the database.
- `avgLatencyMs` is rounded to whole milliseconds and is `null` for a row none of whose calls has a latency
  (batch results, carried-over rows).

**`GET /api/v1/admin/ai/calls?range=&task=&model=&outcome=&job=&offset=0&limit=20`**

- Same `range`, `task`, `model`, `outcome` as above (range compares `started_at`, so in-flight calls are listed);
  `range` omitted → no time filter; `job` a UUID; `offset` ≥ 0; `limit` 1–100, default 20 (A1's job list rules).
- Order `started_at DESC, id DESC`. Invalid values → 400 `bad_request`.

```json
{
  "calls": [
    {"id": "0193…", "jobId": "0193…", "jobKind": "review", "task": "repair", "attempt": 2,
     "provider": "OpenRouter", "protocol": "openai", "model": "anthropic/claude-sonnet-5.5",
     "providerModel": "anthropic/claude-sonnet-5.5", "batch": false,
     "startedAt": "2026-11-28T14:02:11Z", "endedAt": "2026-11-28T14:02:24Z", "latencyMs": 12890,
     "inputTokens": 5952, "cachedInputTokens": 12288, "outputTokens": 1630, "reasoningTokens": 512,
     "costUsd": 0.0291, "costSource": "provider", "outcome": "ok", "error": null}
  ],
  "total": 1012,
  "nextOffset": 20
}
```

`outcome` is `null` and `endedAt` `null` for a call in flight; `error` is `{"code", "message"}` or null.

**Error codes of this change**: `ai_call_limit` (job error), `ai_rate_limited` (job re-queued; Test connection
result error), `job_lost` (internal, never shown), `ai_budget_exhausted` (unchanged code, message now names the
cap), `bad_request` (usage and calls parameters), `invalid_settings` / `set_by_environment` (settings, as today).

### 10. Budget: two caps, one threshold, notifications

`budget.go` gets `budgetState(ctx, db, eff) (BudgetState, error)` returning both periods' spend, caps, states
and the exhausted cap — the one function `Enqueue`, `pass`, the gate (with its own queries under the lock),
`adminView` and `/usage` use. `ErrBudgetExhausted` stays the sentinel; `Enqueue` returns `&BudgetError{Cap:
"daily"}` which `errors.Is(err, ErrBudgetExhausted)`, so existing callers keep working and C1 can name the cap.

- **Day** = UTC calendar day `[00:00, 24:00)`, **month** = UTC calendar month, both by `ended_at`. UTC because
  the month already is, and because a server-local day would move with the deployment. Whether OpenRouter's own
  daily limit resets at 00:00 UTC is not documented to us; the cap set a little below it covers the difference.
- **One threshold** `budget.warnPercent` for both caps (owner: "warning at 80 % (configurable threshold) for
  both"). Rejected: a second threshold per cap — no one asked for different values, and it doubles a field the
  admin has to understand.
- **Notifications** (`checkBudget`, now after every ended call): per set cap, levels `warning` and `exhausted`,
  data `{"period": "day"|"month", "day": "2026-11-28" | "month": "2026-11", "level", "spendUsd", "capUsd",
  "warnPercent"}`, keys `ai_budget:day:2026-11-28:9.00:warning` and, unchanged for the month,
  `ai_budget:2026-11:50.00:warning` (so a deploy mid-month does not re-send the monthly warning). Link
  `/admin/ai/usage`. Texts:
  - day warning — title "AI budget warning", "AI spend reached 80 % of the daily budget ($7.21 of $9.00, 28
    November 2026)";
  - day exhausted — title "Daily AI budget exhausted", "AI spend reached the daily budget ($9.01 of $9.00): new
    platform reviews are refused and kata checks wait until 00:00 UTC or a raised cap";
  - month texts unchanged except the link.
  The daily notifications can come every day; that is what a daily cap is for. An admin who finds them noisy
  can switch email off for `ai_budget` in their notification preferences.
- **Platform reviews** (`attempts/aireview_http.go`): `errAIBudget(cap)` — daily: "The instance's AI budget for
  today is used up; platform reviews are paused until 00:00 UTC.", monthly: unchanged. Failed-review texts:
  daily "The instance's AI budget for today ran out before your review started." (matched on the job's
  `error_message` `the daily AI budget is exhausted`), and for `ai_call_limit` "The platform reviewer needed more
  model calls than this instance allows for one review." The CLI and MCP print the server's message and need no
  change.

### 11. Settings and environment

| JSON path | Column | Default | Range | Environment |
|---|---|---|---|---|
| `budget.dailyUsd` | `ai_budget_daily_usd` | null (no cap) | 0.01–1 000 000 or null | `KATALOG_AI_BUDGET_DAILY_USD` (decimal or `none`) |
| `limits.callsPerMinute` | `ai_calls_per_minute` | 20 | 1–600 | `KATALOG_AI_CALLS_PER_MINUTE` |
| `limits.callsPerJob` | `ai_calls_per_job` | 12 | 1–100 | `KATALOG_AI_CALLS_PER_JOB` |

`config.AIEnv` gains `BudgetDaily *AIBudget`, `CallsPerMinute *int`, `CallsPerJob *int`; parsing errors refuse the
start like the other `KATALOG_AI_*` variables. Like `KATALOG_AI_BUDGET_USD` they do not require
`KATALOG_AI_PROVIDER` (a limit without a provider is harmless). A set variable locks the field (`locked`
contains the path, PATCH → 409 `set_by_environment`), as A1 Decision 3. `deployment/` env examples and
`docs/development.md`-style documentation of the variables: the variables are listed where the other
`KATALOG_AI_*` are documented (the api's env example in `deployment/`; `docs/development.md` is owner-staged and
not edited).

Why these defaults:

- **20 calls per minute.** One review is one call in the normal case (~15–60 s each), so even a busy instance
  with three api processes makes a few calls a minute; batches count one per submission. A retry storm (1 s, 2 s,
  4 s backoff over five models) can make ~30 calls a minute per process: 20 is below that, so a loop is slowed
  at once, and well above normal use. At ~$0.03 per review call, 20 a minute is ~$36 an hour — the daily cap, not
  the rate limit, is the money guard; the rate limit is the speed guard that gives the cap and the admin time.
- **12 calls per job.** The longest legitimate path today is the first model's three tries plus its repair's
  three tries (6), then a second model's (6). A job that needs more than two models' worth of attempts is broken
  or the provider is down; either way more calls only cost money.

### 12. Admin app

Tabs are `kata-checks`' (`kt-subnav`): Overview `/admin/ai`, **Usage `/admin/ai/usage`**, Submissions,
Settings.

**Usage tab** (`frontend/projects/admin/src/app/pages/ai/usage/usage.ts|html|css`), top to bottom:

1. **Totals**: three `kt-stat` groups, Today / Last 7 days / This month, each cost (`$1.40`), calls (`41 calls,
   2 failed`), tokens (`741 k tokens`); a footnote when `unknownCostCalls > 0` ("3 calls without a price: their
   cost is counted as $0. Add prices on the Settings tab.").
2. **Caps**: per set cap a `kt-progress` of spend against cap with the warning threshold named ("Warning at
   80 %"), tone warn at `warning`, bad at `exhausted` with "Exhausted: new calls start again at 00:00 UTC" (or
   "on 1 December"); "No daily cap" / "No monthly cap" with a link to Settings when unset; the rate limit as text
   ("3 of 20 calls in the last minute; at most 12 calls per job").
3. **Filter bar**: the kit filter bar pattern of the catalogue (chosen values shown as chips, kept in the URL
   query): Task (Reviews, Kata checks, Dry runs, Test connection, Repairs, Escalations), Model (the models seen in
   the breakdown of the unfiltered range plus the configured ones), Outcome (OK, Invalid, Error, Refused), Range
   (Today, Last 7 days, Last 30 days, This month; default Last 30 days). URL: `/admin/ai/usage?range=today&task=
   repair&page=2`.
4. **Charts**: two `kt-stacked-bars`, "Cost (USD)" and "Tokens", one bar per bucket, segments per task in the
   fixed order of `tasks`, colours `--chart-1` review, `--chart-2` kata check, `--chart-3` dry run, `--chart-4`
   test, `--chart-5` repair, `--color-text-muted` escalation (the kit has five validated chart colours and the
   component never cycles them; `review-escalation` may add a sixth). Group labels "28 Nov" per day, "14:00" per
   hour, with a caption "UTC". The component's own visually hidden table is the text alternative.
5. **By model and task**: a table (`table-scroll`, focusable, as the AI page's tables) with Model, Task, Calls,
   Failed, Input, Cached, Output, Reasoning, Cost, Avg latency; a total row.
6. **Calls**: `kt-list` with the numbered `kt-pager`, 20 per page: Time (`kt-time`), Task, Kind, Model (with the
   reported model when it differs), Tokens (in / cached / out / reasoning), Cost (with "unknown" for source
   `unknown`, "batch" mark), Latency, Outcome badge (`ok` ok, `invalid` warn, `error`/`refused` bad, in flight
   neutral "running"), error code and message.

Refresh: on `ai.job.updated` from the existing event stream, throttled to one reload of usage + the current
calls page every 5 s; the filter and page stay.

**`kt-stacked-bars` change** (`frontend/projects/shared/src/kit/data/stacked-bars.ts`): today `niceMax(m)`
returns 1 for any `m ≤ 1` and ticks are printed raw, so a cost chart of $0.03 a day would be flat with ticks `0`
and `1`. It gains `format = input<(v: number) => string>(String)` used for ticks and the tooltip, and `niceMax`
handles `m < 1` with the same 1-2-5 steps (`0.05`, `0.1`, `0.2`, …; 0 stays 1). The dashboard's existing use
(integers) renders exactly as before.

**Overview card** (built by `kata-checks`): the "money spent" card adds a line "Today: $1.40 of $9.00" with the
same warning/exhausted states, or "Today: $1.40, no daily cap"; it links to the Usage tab.

**Settings tab** (built by `kata-checks`), Limits section: "Daily budget (USD)" (hint "Empty: no cap. Resets at
00:00 UTC."), "Calls per minute (instance)" (hint "All api processes together. Requests wait for a free slot."),
"Calls per job" (hint "Retries, repairs and fallback models included. A job that needs more fails."), next to
the existing monthly budget and warning threshold (whose hint becomes "Applies to both caps."). Locked fields and
`invalid_settings` work as for the other fields.

Rejected: **a chart library** (Chart.js, ECharts): a new dependency for two bar charts the kit already draws;
**one combined chart with two axes** (cost and tokens have different scales; two small charts read faster);
**a separate "usage" page outside the AI area** (the tabs are where admins look for AI).

### 13. Tests (written, not run in this run)

- `provider/chain_test.go`: a fake gate records Begin/End; outcomes `invalid` then `ok` for a repaired answer;
  a `*GateError` from Begin stops the chain, no next model, breaker not told.
- `provider/provider_test.go`: OpenAI parsing of `reasoning_tokens`.
- `ai/ledger_test.go` (database tests as the existing `worker_test.go`): call limit across a re-queued job; budget
  refusal names daily before monthly; rate window with two gates on one database (the second waits; injected
  `Sleep`); `job_lost` after `tries` changed; abandoned call ended by `reap`; Test connection exempt from the
  budget.
- `ai/budget_test.go`: day and month spend by `ended_at`; daily notification keys; monthly key unchanged.
- `ai/usage_test.go`: series bucket counts for each range, filters, 400s, calls paging and `nextOffset`.
- `ai/settings_test.go`, `config/ai_test.go`: the three fields, validation, environment locks.
- `attempts/aireview_http_test.go`: the daily message.
- Admin Vitest: `usage.spec.ts` (filters → query, range → buckets, caps states, pager offset), Settings fields;
  `stacked-bars.spec.ts` for fractional `niceMax` and `format`.

## Risks / Trade-offs

- **Every call takes a global lock for a few milliseconds.** At the default 20 calls a minute that is nothing;
  at 600 a minute it is still ~10 lock acquisitions a second. If it ever matters, the lock can be split (rate
  window vs. job checks); not now.
- **Overshoot of a cap by the calls in flight** (Decision 5). Accepted and documented.
- **Rows in flight after a crash** are ended after timeout + 2 min with unknown cost; the provider may have
  billed them. Visible in the calls list.
- **Carried-over rows** have no protocol, provider or latency, and one row per old job rather than per call.
- **Spend moves from "jobs finished" to "calls ended"**: a long job that ran across midnight UTC now splits its
  cost over two days (more accurate), and the month's spend can be a little higher at deploy time than before
  only by calls of still-running jobs.
- **Daily notifications** may arrive every day for an instance that runs close to its cap; that is the signal.

## Migration Plan

- `00026_ai_usage_limits.sql` runs after `00025_kata_checks.sql` (it references `ai_batches` and `ai_jobs.batch`).
  It adds three columns with defaults (no cap, 20, 12), the `ai_calls` table and the carried-over rows. Instances
  with AI off have no jobs and get an empty ledger.
- Rollback: the Down migration drops the table and the columns; spend falls back to the job rows (code of the
  previous release).
- The admin app needs the Usage tab and the tab structure of `kata-checks`; deploy api and admin together, as
  usual.

## Open Questions

- None blocking. Whether OpenRouter's account limit resets at 00:00 UTC is unknown; documented as "set the cap
  a little below the provider's".
