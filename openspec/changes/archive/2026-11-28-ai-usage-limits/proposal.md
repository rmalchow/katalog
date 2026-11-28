## Why

Katalog's AI features (the platform reviewer of `platform-reviews` and the kata checks of `kata-checks`) send
requests to a language model the instance owner pays for. Today the api knows what that costs only **per job**,
and only **after the job has finished**:

- A **job** is one row in `ai_jobs` (`backend/migrations/00023_ai_jobs.sql`): "review submission 2 of bob", "check
  `v1.2.0` of `alice/go-worker-pool`", or one Test connection call. A job can make several **model calls**
  (HTTP requests to the provider): `provider.Chain` (`backend/internal/ai/provider/chain.go`) retries a timeout,
  a 429 or a 5xx up to three times per model, sends one **repair call** when an answer does not match the JSON
  Schema (the model gets its invalid answer back with the list of violations), and then falls back to the next
  model of the task's list. The worker adds up the usage of all those calls in memory and writes one sum onto the
  job row when the job ends (`runJob` in `backend/internal/ai/worker.go`).
- The **monthly budget** (`budget.go`) is the sum of `ai_jobs.cost_usd` of jobs *finished* this UTC month. While
  it is at or above the cap, reviews (budget policy **Fail**) are refused with `409 ai_budget_exhausted` and kata
  checks (policy **Wait**) stay queued. The check happens only when a job is queued and when the worker claims
  one, never between two calls of a running job.

Three things the owner wants (addition of 2026-11-28, after the AI changes were archived) cannot be built on that:

1. **"What did each call cost, and on what?"** The admin AI page shows the month's spend as one number and the
   last 20 jobs. It cannot say that yesterday's $1.40 were 61 reviews on `anthropic/claude-sonnet-5.5`, 9 of them
   repaired, plus three dry runs; nor show a chart of cost per day; nor show reasoning tokens (OpenRouter reports
   them; we drop them today) or the latency of a call.
2. **A daily cap.** The owner's OpenRouter account has a provider-side limit of $10 per day, as protection against
   a runaway loop. When Katalog hits that limit, every call fails with a provider error and the admin page shows
   `provider_rate_limited` or `provider_bad_request` instead of "the daily budget is used up". The instance should
   stop first, with its own message, and warn at 80 % like it does for the month.
3. **Hard bounds no bug can get around.** A job's calls are bounded today only by accident of the code: 5 models
   × 3 tries × (answer + repair) = 30 calls per run, × 3 runs when a process dies and the lease expires = 90 calls
   for one job. Nothing bounds the instance as a whole: two api processes each running a looping job double the
   rate. A spend counted only when a job *finishes* also means a job that loops never shows up in the spend
   until it stops, so the cap cannot stop it.

## What Changes

- **Call ledger `ai_calls`.** One row per model call, written **before** the request is sent and completed when it
  ends: time started and ended, **task** (`review`, `kata_check`, `dry_run`, `test`, `repair`, and `escalation`
  reserved for the later change `review-escalation`), the job and its kind, protocol and provider, requested and
  reported model, batch or not, input / cached input / output / **reasoning** tokens, cost in dollars with its
  source (`provider` when OpenRouter reports `usage.cost`, else `prices` from the configured price table,
  including the batch prices of `kata-checks`, else `unknown`), latency, **outcome** (`ok`, `invalid`, `error`,
  `refused`) and the redacted error. Never a prompt, never an answer.
- **Spend comes from the ledger**, counted when each call ends, whether its job succeeds or not. The month's spend
  keeps its meaning (UTC calendar month) but now includes calls of jobs still running. Existing finished jobs are
  carried over as one summary row each by the migration, so the month's spend does not drop at deploy.
- **Optional daily cap** `budget.dailyUsd` next to `budget.monthlyUsd`, a UTC calendar day, sharing the existing
  warning threshold `budget.warnPercent` (default 80). Either cap reached = the AI budget is exhausted: the same
  Fail/Wait behaviour as today, every message and job error names the cap (`daily` or `monthly`), and admins get
  the existing `ai_budget` notification for the day as well (warning and exhausted).
- **One gate in front of every model request** (single calls, repair calls, Test connection, batch submissions),
  serialised across all api processes with a PostgreSQL advisory lock:
  - **calls per job** (`limits.callsPerJob`, default 12): counted over the job's whole life (all tries, repairs,
    fallbacks, batch results); the next call fails the job with `ai_call_limit`, whatever its budget policy;
  - **budget**: no call starts while a cap is reached (Test connection excepted, as today);
  - **calls per minute** for the instance (`limits.callsPerMinute`, default 20): a sliding 60-second window over
    the ledger; a request waits for a free slot (at most 120 s, then the job is queued again without losing a try);
  - a job whose lease was lost to another process may not call any more (`job_lost`), and passing the gate
    extends the job's lease.
- **Settings and environment**: `budget.dailyUsd` (`KATALOG_AI_BUDGET_DAILY_USD`, decimal or `none`),
  `limits.callsPerMinute` (`KATALOG_AI_CALLS_PER_MINUTE`, 1–600), `limits.callsPerJob`
  (`KATALOG_AI_CALLS_PER_JOB`, 1–100); shown locked when set by environment, recorded in the settings history.
- **Admin API**: `GET /api/v1/admin/ai/usage?range=today|7d|30d|month` (totals for today, last 7 days, this month; caps and
  spend; rate-limit headroom; a series per hour or per day stacked by task; a breakdown by model and task) and
  `GET /api/v1/admin/ai/calls?offset=&limit=&task=&model=&outcome=&job=` (the ledger, newest first, paged).
  `GET /api/v1/admin/ai` gains `status.daySpend`; its problem `budget_exhausted` splits into
  `daily_budget_exhausted` and `monthly_budget_exhausted`; the job list gains `calls`.
- **Admin app**: a new **Usage** tab `/admin/ai/usage` in the AI area's tabs (which `kata-checks` introduces),
  between Overview and Submissions: totals tiles, meters for both caps, charts of cost and of tokens (per day for
  30 days, per hour for today, stacked by task, drawn with the kit's existing `kt-stacked-bars` SVG component and
  its `--chart-N` colours), the model × task breakdown, and the most recent calls with the kit pager. The daily cap
  and the two limits are new fields on the Settings tab.
- **Platform reviews**: the `409 ai_budget_exhausted` answer and the failed-review text name the cap; a review can
  now also fail with `ai_call_limit`.
- Migration **`00026_ai_usage_limits.sql`**.

## Capabilities

### New Capabilities

None. Everything belongs to existing capabilities.

### Modified Capabilities

- `ai-provider`: AI settings gain the daily cap and the two limits; Usage and spend are per call and counted from
  the ledger; Monthly budget is renamed Budget caps and covers both caps; AI status and jobs report the day's
  spend and call counts; Batched jobs submit only through the gate. New requirements: AI call ledger, Model call
  gate, AI usage report.
- `admin-app`: the AI area's settings tab shows the new fields and the day's spend; new requirement AI usage tab.
- `notifications`: AI budget notifications cover the daily cap.
- `platform-reviews`: Requesting a platform review and Failed platform reviews name the cap and the call limit.

## Impact

- **Backend** (`backend/internal/ai/`): new `provider/gate.go` (the gate interface the chain calls), `ledger.go`
  (the database gate and the ledger), `usage.go` (the two endpoints); changes to `provider/chain.go`,
  `provider/provider.go` (`Usage.Reasoning`), `provider/openai.go` (reasoning tokens), `budget.go`, `worker.go`,
  `batch.go` (from `kata-checks`), `admin.go` (Test connection creates its job first), `jobs.go`, `settings.go`,
  `routes.go`; `backend/internal/config/ai.go`; `backend/internal/attempts/aireview_http.go` (messages);
  `backend/internal/katas/` kata check kind (`UsageTask` for dry runs).
- **Frontend**: shared `kt-stacked-bars` gains a value format and fractional scales; the admin AI area gains the
  Usage tab and the new settings fields; shared API types.
- **Depends on** `kata-checks` being archived first (batch prices, `ai_batches`, migration 00025, the admin AI
  tabs). Reserves the task value `escalation` for `review-escalation`.
- **Outside the repo**: nothing. Operators with a provider-side daily limit should set `budget.dailyUsd` a little
  below it so Katalog stops first with its own message.
