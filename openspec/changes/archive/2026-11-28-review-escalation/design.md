## Context

This change is an owner addition of 2026-11-28. It builds on the archived AI changes A1 `ai-provider`
(`openspec/changes/archive/2026-11-28-ai-provider/`), C1 `platform-reviews` and C2 `review-delivery`, and on two
changes that are in flight and **will be archived before this one, in this order**: B1 `kata-checks`
(`openspec/changes/kata-checks/`) and then `ai-usage-limits` (`openspec/changes/ai-usage-limits/`). Names below
are the ones in the code (`backend/internal/ai/`, `backend/internal/attempts/aireview*`,
`backend/internal/katas/katacheck*`) or the ones those two changes pin.

Vocabulary, each term with the value it takes in this repo:

- **Job, kind, task.** A job is one `ai_jobs` row ("review submission 2 of bob", "check `v1.2.0` of
  `alice/go-worker-pool`"). Its **kind** is registered in code with `ai.Register(ai.Kind{…})`: `review`
  (`attempts/aireview_kind.go`, budget policy `ai.Fail`, the learner waits) and `kata_check`
  (`katas/katacheck_kind.go`, policy `ai.Wait`). A kind names a **task**, which selects the model list:
  `provider.TaskReview` → `settings.models.review`, `provider.TaskKataCheck` → `settings.models.kataCheck`.
- **The job's caller.** A kind's `Run(ctx, job, call)` builds the request (reading git as bytes) and calls
  `call(ctx, req, validate)` once. `call` is a closure built per job in `runJob` (`ai/worker.go`); it runs a
  `provider.Chain` over the task's model list with the settings the job was claimed with (`v.eff`) and returns a
  `provider.Result` whose `Raw` is a JSON answer that has **passed validation**: the JSON Schema plus the kind's
  own rules (`aireview.Validate`, `katacheck.Validate`).
- **Chain.** `provider.Chain.Run` (`ai/provider/chain.go`): per model up to 3 tries on timeout/429/5xx, after a
  schema-invalid answer exactly **one repair call** (the invalid answer goes back with the violations), then the
  next model of the list (at most 5). An answer that is still invalid after its repair fails the model with
  `invalid_output`.
- **Confidence.** A required top-level field of both answer schemas: `"confidence": "low" | "medium" | "high"`
  (`aireview/schema.go`; `katacheck` schema of `kata-checks` Decision 6). It is the model's own statement; the
  server never derives a verdict from it. Stored today in `reviews.details.confidence` and
  `kata_checks.details.confidence`.
- **Call gate and ledger** (`ai-usage-limits` Decisions 3–7). Every request to a model passes
  `Gate.Begin(ctx, provider.CallStart{Model, Repair})` before it is sent. The database gate (`ai.dbGate`, built
  per job run with options `{ExemptBudget, MaxWait}`) takes an advisory lock and refuses with `job_lost`,
  `ai_call_limit` (default 12 calls per job over all its tries), `ai_budget_exhausted` (daily or monthly cap,
  `Cap` names which) or, after waiting up to `MaxWait` (120 s for jobs) for a slot in the 60-second rate window,
  `ai_rate_limited`. Then it inserts one `ai_calls` row with a **task** (`review`, `kata_check`, `dry_run`, `test`,
  `repair`, and `escalation`, which that change put into the table's CHECK constraint for this change). A refusal
  is a `*provider.GateError`; the chain returns it at once (no retry, no next model, breaker not told) and the
  worker maps it: `ai_call_limit` fails the job, `ai_budget_exhausted` fails a `Fail` job and re-queues a `Wait`
  job, `ai_rate_limited` re-queues, `job_lost` stops the run.
- **Breaker.** `ai_provider_state` (one row, `ai/breaker.go`): five consecutive counted failures open it for 60 s
  for every api process; the worker does not claim jobs while it is open.
- **Batched check.** `kata-checks` Decision 3: checks with trigger `deferred` and `recheck` are sent through a
  provider batch interface (`ai/batch.go`); `publish` and `dry_run` are single requests because someone waits.

### What the owner asked for

> When a review comes back with confidence "low" (and passes validation), re-run it once with the review task's
> escalation model — a new per-task setting "escalate on low confidence to: <model>" (e.g.
> anthropic/claude-sonnet-5.5; empty = off), with env override and settings history. Store the escalated result
> as the review; keep the first attempt's usage/cost in the job/call records (call task `escalation`). Review
> details show that it was escalated and from which model (and the first attempt's confidence). Never escalate
> more than once per review; escalation counts against the budget and the per-job attempt limit; skip it if the
> budget (daily or monthly) is exhausted or the rate limit blocks — then store the first result (low confidence
> shown, no downgrade, as today). Same option for kata check publish checks and dry runs; batched checks never
> escalate. Show escalation in the web review card, the CLI, MCP get_attempt, admin submissions detail and kata
> check views.

### Where the MODIFIED texts come from

`kata-checks` and `ai-usage-limits` archive first. For every requirement this change modifies that one of them
also modifies or adds, the MODIFIED block was copied from the **later** of those deltas (ai-usage-limits >
kata-checks > `openspec/specs/`), not from `openspec/specs/`, which still holds the older text. The copy is made
by a script (exact text of the block, then exact string replacements that fail if the source moved, then
scenarios appended); the script used is
`/tmp/claude-1000/-home-rm-Git-gitlab-rand0m-me-share-katalog/ada9443a-bfc7-4779-9182-839d2f0930c7/scratchpad/esc/build.py`
(scratch, not committed; its logic is a few lines and easy to redo).

| Capability | Requirement | Copied from |
|---|---|---|
| ai-provider | AI settings | `openspec/changes/ai-usage-limits/specs/ai-provider/spec.md` (which itself rebased on kata-checks) |
| ai-provider | Environment overrides | `openspec/specs/ai-provider/spec.md` |
| platform-reviews | Derived platform verdict | `openspec/specs/platform-reviews/spec.md` |
| platform-reviews | Stored platform review | `openspec/specs/platform-reviews/spec.md` |
| admin-app | AI settings page | `openspec/changes/ai-usage-limits/specs/admin-app/spec.md` |
| web-app | Platform reviews on the attempt page | `openspec/specs/web-app/spec.md` |
| web-app | Kata settings tab | `openspec/changes/kata-checks/specs/web-app/spec.md` |
| cli | Waiting for and showing platform reviews | `openspec/specs/cli/spec.md` |
| cli | Review files | `openspec/specs/cli/spec.md` |
| cli | Kata checks (ADDED by kata-checks) | `openspec/changes/kata-checks/specs/cli/spec.md` |
| mcp | Tools | `openspec/changes/kata-checks/specs/mcp/spec.md` |

ADDED: ai-provider "Low-confidence escalation", platform-reviews "Platform review escalation", kata-checks "Kata
check escalation" (the `kata-checks` capability exists once `kata-checks` is archived). If either in-flight delta
changes again before it is archived, the script is re-run; whoever archives this change checks that each MODIFIED
block still starts from the archived text. Other in-flight changes (`cli-device-login`, `cli-self-update`,
`kata-export`) touch none of these requirements.

**Constraints of this run**: no testing. Test tasks are written so that `go vet ./...` and the Angular build
compile them, and are not run.

## Goals / Non-Goals

**Goals**

- One per-task setting, `escalation.review` and `escalation.kataCheck`, with environment override, lock and
  history like every AI setting.
- A low-confidence, valid answer is re-run once with that model; the second answer is what gets stored.
- Escalation is optional by construction: anything that blocks it leaves the outcome exactly as it is today.
- The money and limit machinery of `ai-usage-limits` applies unchanged: escalation calls are ordinary calls with
  their own task in the ledger.
- Every place that shows a platform review or a kata check says when it was escalated, from which model, and the
  first answer's confidence.

**Non-Goals**

- Escalating `medium` answers, or a configurable threshold. The details record `fromConfidence` so a later change
  can add one without a data change.
- Escalating to a human (an admin or the kata's authors). Low confidence after escalation keeps today's
  suggestion to request a human review.
- A list of escalation models with fallbacks. One model; when it fails, the first answer stands.
- Escalating batched kata checks (`deferred`, `recheck`).
- Storing or showing the first answer's verdict, findings or text.
- A new colour for escalation in the admin Usage tab's charts (`ai-usage-limits` Decision 12 already draws the
  `escalation` task in `--color-text-muted`; it stays).

## Decisions

### 1. Where the code lives

```
backend/internal/ai/
  settings.go            Settings.Escalation{Review, KataCheck}; fields; merge (env); validate; row columns
  jobs.go                Kind.Escalates func(Job) bool
  worker.go              runJob's caller: escalate once (Decisions 4–6)
  ledger.go              (ai-usage-limits) task "escalation" for CallStart.Escalation; gate option NoWait
  admin.go               Test connection also tests escalation models
  provider/gate.go       (ai-usage-limits) CallStart gains Escalation bool
  provider/chain.go      Result gains Requested and Escalation; Confidence(raw) helper
backend/internal/config/ai.go                  KATALOG_AI_ESCALATE_REVIEW, KATALOG_AI_ESCALATE_CHECK
backend/internal/attempts/aireview_kind.go     Escalates: always; details.Escalation from the result
backend/internal/attempts/aireview/details.go  Details.Escalation *Escalation
backend/internal/katas/katacheck_kind.go       Escalates: trigger publish or dry_run; details.Escalation
backend/internal/katas/katacheck/derive.go     Details.Escalation *Escalation (was `any`, always null)
backend/internal/katas/katacheck_views.go      CheckView.Escalation
backend/internal/cli/cmd_review.go, reviewfiles.go, cmd_kata_check.go
backend/internal/mcpserver/tools.go            three descriptions
backend/migrations/00027_review_escalation.sql
frontend/projects/shared/src/models.ts
frontend/projects/www/src/app/pages/attempt/platform-review.*          the card
frontend/projects/www/src/app/pages/kata/checks.*                       Checks section of the Settings tab
frontend/projects/admin/src/app/pages/ai/…                              Settings tab, submissions detail
```

The mechanism lives in `ai` (the worker's caller), not in each kind: both kinds get it by setting one hook, and
the gate, the ledger and the job totals stay in one place. The pure packages `aireview` and `katacheck` only gain
a struct field.

### 2. Settings, environment, migration

| JSON path | Column | Default | Values | Environment | History field |
|---|---|---|---|---|---|
| `escalation.review` | `ai_escalate_review` | `""` (off) | a model id or `""` | `KATALOG_AI_ESCALATE_REVIEW` | `ai.escalation.review` |
| `escalation.kataCheck` | `ai_escalate_check` | `""` (off) | a model id or `""` | `KATALOG_AI_ESCALATE_CHECK` | `ai.escalation.kataCheck` |

Column and variable names follow the model lists' (`ai_models_review` / `ai_models_check`,
`KATALOG_AI_MODEL_REVIEW` / `KATALOG_AI_MODEL_CHECK`).

**API shape** (`GET /api/v1/admin/ai`, A1 Decision 9):

```json
"settings": { …,
  "models":     {"review": ["anthropic/claude-haiku-5.5"], "kataCheck": ["anthropic/claude-haiku-5.5"]},
  "escalation": {"review": "anthropic/claude-sonnet-5.5", "kataCheck": ""},
  … }
```

**PATCH** merges per key like `limits` and `batch`: `{"escalation":{"review":"anthropic/claude-sonnet-5.5"}}`
changes only the review model; `{"escalation":{"review":""}}` or `null` switches it off (stored as `""`, returned
as `""`). Validation (400 `invalid_settings`, field path `escalation.review` / `escalation.kataCheck`): the same
rules as one entry of a model list (`settings.go`: at most 200 characters, no whitespace or comma), or empty.

**No rule against other fields.** An escalation model equal to the task's first model, or set while the task is
off, is pointless but harmless, and refusing it would make an admin who edits the model list fail on an unrelated
field (`ai-usage-limits` Decision 9 made the same call for the two caps). At run time an escalation to the model
that just answered is skipped (Decision 4).

**Environment.** `config.AIEnv` gains `EscalateReview, EscalateCheck *string`. A model id sets and locks the
field; the literal `none` locks it **off** (`""`), as `KATALOG_AI_BUDGET_USD=none` locks "no cap", because an empty
variable is treated as unset. A model id without `KATALOG_AI_PROVIDER` refuses the start like the model
variables; `none` does not need a provider. The same character rules as the API apply, failing the start with the
variable's name. Example for the deployment env example next to the other `KATALOG_AI_*`:

```
# Re-run a low-confidence review / publish check once with a stronger model (empty: off, none: locked off)
KATALOG_AI_ESCALATE_REVIEW=anthropic/claude-sonnet-5.5
KATALOG_AI_ESCALATE_CHECK=
```

**Migration `00027_review_escalation.sql`.** The highest file today is `00025_kata_checks.sql`;
`ai-usage-limits` reserves `00026_ai_usage_limits.sql`. This change reserves **00027**:

```sql
-- +goose Up
-- Escalation model per task for answers of low confidence (review-escalation design.md Decision 2).
ALTER TABLE instance_settings
  ADD COLUMN ai_escalate_review text NOT NULL DEFAULT '' CHECK (length(ai_escalate_review) <= 200),
  ADD COLUMN ai_escalate_check  text NOT NULL DEFAULT '' CHECK (length(ai_escalate_check) <= 200);

-- +goose Down
ALTER TABLE instance_settings DROP COLUMN ai_escalate_check, DROP COLUMN ai_escalate_review;
```

Nothing else needs a migration: `ai_calls.task` already allows `escalation`; `reviews.details` and
`kata_checks.details` are jsonb, and existing rows simply have no `escalation` key, which reads as `null`.

Rejected: **one `escalation` object with a `threshold`** (`{"model": …, "below": "medium"}`): nobody asked for a
threshold, and a second field doubles what the admin must understand; `fromConfidence` keeps the door open.
**Reusing the second entry of the model list** as the escalation model: the list's later entries are *fallbacks*
for failures (a cheaper or another-vendor model is a fine fallback and a poor escalation), so the two needs pull in
opposite directions.

### 3. Which jobs may escalate: `Kind.Escalates`

`ai.Kind` gains `Escalates func(job Job) bool`; nil means never.

| Kind | Escalates | Setting used |
|---|---|---|
| `review` | always | `escalation.review` |
| `kata_check`, trigger `publish` | yes | `escalation.kataCheck` |
| `kata_check`, trigger `dry_run` | yes | `escalation.kataCheck` |
| `kata_check`, trigger `deferred` or `recheck` | **no**, also when the job falls back to single requests | — |
| `test` | no (never goes through a kind) | — |

The setting is chosen by the kind's **task** (`v.eff.escalation(k.Task)`, next to `v.eff.models(k.Task)`).

**Why by trigger and not by "was it batched".** A `deferred` or `recheck` job whose batch result failed is queued
again as a single request (`kata-checks` Decision 13). If "batched" meant "sent through a batch", that fallback
would suddenly escalate, at full price, a job the admin queued for half price. The trigger is what the admin
chose; the owner's "batched checks never escalate" is read as "the batched triggers never escalate". The batch
path itself (`batch.go`) never goes through the caller, so it cannot escalate anyway.

### 4. The escalation in the job's caller

The confidence is read generically from the validated answer: `provider.Confidence(raw []byte) string`
unmarshals `{"confidence": …}` and returns the string or `""`. Both kinds that escalate have the field at the top
level of their schema; a future kind that sets `Escalates` must too (documented on the hook).

`provider.Result` gains `Requested string` (the configured model id whose answer was used, set by `Chain.Run`
next to `Model`, which is what the provider reports) and `Escalation *Escalation`:

```go
// provider/chain.go
type Escalation struct {
    FromModel      string `json:"fromModel"`      // requested model of the first answer
    FromConfidence string `json:"fromConfidence"` // "low"
    Model          string `json:"model"`          // the escalation model, as configured
}
```

`runJob`'s caller becomes (sketch, error mapping of `ai-usage-limits` omitted):

```go
escalated := false // at most once per run, whatever Run does
call := func(ctx context.Context, req provider.Request, validate func([]byte) []string) (provider.Result, error) {
    res, err := s.chain(v, prov, job, k, gateOpts{MaxWait: 120 * time.Second}).Run(ctx, req, validate)
    record(res)
    if err != nil || escalated || k.Escalates == nil || !k.Escalates(job) {
        return res, err
    }
    esc := v.eff.escalation(k.Task)
    conf := provider.Confidence(res.Raw)
    if esc == "" || conf != "low" || esc == res.Requested {
        return res, nil
    }
    if s.escalatedBefore(ctx, job) || s.breakerOpen(ctx) { // Decision 6; readProviderState
        return res, nil
    }
    escalated = true
    ch := s.chain(v, prov, job, k, gateOpts{Escalation: true, NoWait: true})
    ch.Models = []string{esc}
    r2, err2 := ch.Run(ctx, req, validate)
    record(r2)
    if err2 != nil {
        var ge *provider.GateError
        if errors.As(err2, &ge) && ge.Code == "job_lost" {
            return r2, err2 // the job is no longer ours: stop as for any call
        }
        s.log.Info("ai: escalation skipped", "job", job.ID, "reason", code(err2))
        return res, nil // keep the first answer
    }
    r2.Escalation = &provider.Escalation{FromModel: res.Requested, FromConfidence: conf, Model: esc}
    return r2, nil
}
```

- **Same request, same validation.** `req` is passed unchanged (system text, fenced material with its nonce,
  schema, output limit); only `Model` changes inside the chain. The escalation model gets its own three tries and
  its own one repair call; it has no fallback models.
- **The kind does not notice** beyond `res.Escalation`: `runReview` and the kata check's `Finish` derive from
  `res.Raw` as today and copy `res.Escalation` into their details (Decision 7). Because escalation happens inside
  `call`, it is finished **before** `Store` runs: a publish check's version stays `pending_check` with
  `waitReason` `checking` (the job is still running) and the state rule applies to the escalated outcome only.
  `kata-checks` Decision 11 had sketched doing this in `storeCheck` before `setVersionState`; doing it in the
  caller makes that unnecessary, and no new `waitReason` is needed.
- **Job totals and model.** The job's `model` is the model of the answer used (the escalation's), and its tokens
  and cost are `ai-usage-limits`' `SUM` over all its `ai_calls`, so the first answer's calls are included without
  extra code.
- **Settings of the run.** Both chains use `v.eff`, the settings the job was claimed with ("a job already running
  finishes with the settings it started with").

### 5. The gate and the escalation: what blocks it

`provider.CallStart` gains `Escalation bool`; the chain sets it on every request of a chain built with
`gateOpts{Escalation: true}`. `dbGate.Begin` records the call with task `escalation`, or `repair` when it is the
repair call (the ledger's rule "repair is the one repair call after an invalid answer, of any kind" stays;
`job_kind` and the call order tell which answer it repaired). Retries keep the task of the request they repeat.

`gateOpts.NoWait`: when the rate window is full, `Begin` refuses with `ai_rate_limited` **at once** instead of
sleeping up to 120 s. Everything else in the gate is unchanged.

| Situation at the escalation request | Gate / check result | What the job does |
|---|---|---|
| day's spend ≥ daily cap, or month's ≥ monthly cap | `ai_budget_exhausted` | keeps the first answer; done |
| 20 requests already started in the last 60 s (limit 20) | `ai_rate_limited` without waiting | keeps the first answer; done |
| the job already made `limits.callsPerJob` calls | `ai_call_limit` | keeps the first answer; done |
| breaker open | checked before the gate, no request | keeps the first answer; done |
| escalation model answers 5xx three times, or times out | provider error | keeps the first answer; done; failed calls recorded with task `escalation` |
| escalation answer invalid, repair invalid too | `invalid_output` | keeps the first answer; done |
| model refuses (`model_refused`) | provider error | keeps the first answer; done |
| lease lost to another process | `job_lost` | stops; writes nothing (as for any call) |
| process shut down mid-escalation | context cancelled | stops; the lease expires and the job runs again (Decision 6) |

The worker's normal mapping of gate refusals (fail the review on `ai_budget_exhausted`, re-queue on
`ai_rate_limited`, fail on `ai_call_limit`) **does not apply** to the escalation, because the caller swallows the
error and returns the first result: the job has a good answer and the escalation was optional. This is the
owner's "skip it … then store the first result (low confidence shown, no downgrade, as today)". A failed
escalation call still counts towards the breaker like any provider failure: it is a real statement about the
provider's health.

**Why no waiting for the rate window.** The learner (or author) is waiting on a long-poll; a review that already
has a valid answer should not sit up to two more minutes for an optional second opinion, holding a lease and a
waiting slot. If the instance is that busy, the first answer is good enough. Rejected: **waiting up to 120 s like
a normal call** (adds the full rate-limit delay to the user's wait for an optional step); **re-queueing the job
for a later escalation** (the first answer would have to be kept somewhere in the meantime, and the user would wait
minutes for something that may never come).

**Worked example, call limit.** `callsPerJob` 12, review models `[A, B]`, escalation model `C`. Model `A` times out
three times (calls 1–3, `review`), model `B` answers invalid (4, `review`, `invalid`), its repair is valid with
confidence `low` (5, `repair`, `ok`). Escalation to `C`: call 6 (`escalation`), answer valid → stored. Had the
instance's limit been 5, call 6 would be refused with `ai_call_limit` and `B`'s repaired answer stored with
confidence `low`.

### 6. Never more than once

Two guards:

1. **Per run**: the closure's `escalated` flag (a kind that called `call` twice would still escalate at most once;
   both kinds call it once).
2. **Per job, over all its tries**: `escalatedBefore(ctx, job)` is `SELECT EXISTS (SELECT 1 FROM ai_calls WHERE
   job_id = ? AND task = 'escalation')`. The gate inserts the call row **before** the request is sent, so even a
   process killed in the middle of the escalation request leaves the row behind.

Walkthrough: job J (review of `bob`'s `submission/2`) is claimed by process P1. Haiku answers `low` (call 1),
P1 starts the escalation (call 2, task `escalation`) and is killed. After the lease expires `reap` queues J again;
P2 claims it (try 2). Haiku answers `low` again (call 3). `escalatedBefore` finds call 2, so P2 stores the haiku
answer with `details.escalation` null and confidence `low`. J has spent haiku + haiku + an unknown-cost
escalation call (`ai-usage-limits` ends call 2 as `worker_lost`, cost `unknown`) — at most one escalation was ever
sent, which is the owner's rule; the review is no worse than without escalation.

Rejected: **a flag column on `ai_jobs`** (`escalated boolean`): the ledger already holds the fact, and a column
written before the request would need its own transaction exactly like the ledger row. **Allowing a second
escalation on a new try** (the first one never finished): it would make "once per review" depend on crashes and
can double the strong model's cost for one review.

"Once per review" is per job. A learner who requests another platform review of the same submission (where
`limits.reviewsPerSubmission` allows it) gets a new job, which may escalate again; that is a new review.

### 7. What is stored and returned

**Shape**, the same in both kinds, camelCase:

```json
"escalation": {"fromModel": "anthropic/claude-haiku-5.5", "fromConfidence": "low", "model": "anthropic/claude-sonnet-5.5"}
```

- `fromModel`: the **requested** model id of the first answer (`Result.Requested`), i.e. as configured, so it
  matches the price table and the admin's settings; when the first answer came from a fallback model it names that
  fallback.
- `fromConfidence`: the first answer's confidence, always `low` today.
- `model`: the escalation model as configured. The model the provider *reported* for the stored answer stays in
  `details.model`, and `details.modelLabel` is built from it (C1's rule: `anthropic/claude-sonnet-5.5 via
  OpenRouter`).
- `null` when the stored answer is the first one (not escalated, escalation off, skipped or failed). A skipped
  escalation leaves no marker in the details; admins see an attempted one in the call ledger (task `escalation`
  with its outcome) and a skipped one in the api log (`ai: escalation skipped`, with the reason code).

**Platform review** (`reviews.details`, `aireview.Details`): new field `Escalation *Escalation`
(`json:"escalation"`); `DetailsVersion` stays 1 (an additive field; old rows read as `null`, and the clients treat
a missing key as `null`). The review of the walkthrough in Decision 8:

```json
"details": {"version": 1, "promptVersion": "review/1", "jobId": "0193e1c4-…",
            "model": "anthropic/claude-sonnet-5.5", "provider": "OpenRouter", "local": false,
            "modelLabel": "anthropic/claude-sonnet-5.5 via OpenRouter", "confidence": "high",
            "escalation": {"fromModel": "anthropic/claude-haiku-5.5", "fromConfidence": "low",
                           "model": "anthropic/claude-sonnet-5.5"},
            "notice": null, "objectives": […], "recommendations": […], "flags": […], "input": {…}}
```

It reaches every reader unchanged: the attempt view (`get_attempt`, the web attempt page), the platform review
state (`GET /api/v1/submissions/{id}/ai-review`, `wait_for_review`, `katalog review wait`), the admin submissions
detail (C1's ReviewView with details).

**Kata check** (`kata_checks.details`, `katacheck.Details`): `Escalation any` (reserved, always null) becomes
`*Escalation` with the same JSON. **CheckView** (`kata-checks` Decision 7) gains `"escalation"` next to
`"confidence"`, copied from the details (null until `done`, null when not escalated):

```json
{"id": "0193d7a2-…", "target": {"type": "version", "version": "v1.2.0", "commit": "8c1d0e4…"},
 "state": "done", "outcome": "advice", "counts": {"flag": 0, "advice": 2, "info": 1},
 "confidence": "medium",
 "escalation": {"fromModel": "anthropic/claude-haiku-5.5", "fromConfidence": "low", "model": "anthropic/claude-sonnet-5.5"},
 "model": "anthropic/claude-sonnet-5.5", "modelLabel": "anthropic/claude-sonnet-5.5 via OpenRouter", "…": "…"}
```

**Shared results** (`kata-checks` Decision 8) copy `details` of the reused check whole, so a version tagged on a
commit whose dry run was escalated shows the same escalation and costs nothing. No code beyond the view field.

Rejected: **storing the first answer's verdict or findings** next to the escalated ones ("first said `flagged`"):
it invites the reader to pick the answer they like, the first answer is exactly the one the model itself did not
trust, and no answer text is kept anywhere else either. **Two reviews per submission** (the first `server_ai`
review plus the escalated one): `server_ai` reviews rank by time and the latest decides; a hidden first review would
need a new state, and a visible one would show the learner a verdict the platform discarded. **A separate
`ai_jobs` row for the escalation**: the review state API, the long-poll and the admin list all assume one job per
review; a second job would also go through the queue and wait behind others.

### 8. Worked example: a review end to end, with the ledger

Settings: `models.review` `["anthropic/claude-haiku-5.5"]`, `escalation.review` `anthropic/claude-sonnet-5.5`,
prices per million tokens: haiku 0.10 input / 0.50 output, sonnet 2 / 10; OpenRouter reports no cost here.

1. 14:02:00 `bob` runs `katalog review request --ai --wait` for `submission/2`; job J is queued and claimed.
2. 14:02:01 call 1, task `review`, haiku: 18 000 input and 1 600 output tokens, valid, `"confidence": "low"`.
   Cost 18 000 × 0.10 / 1e6 + 1 600 × 0.50 / 1e6 = **$0.0026**.
3. Escalation conditions hold (setting set, `low`, sonnet ≠ haiku, no earlier escalation, breaker closed).
4. 14:02:09 call 2, task `escalation`, sonnet, gate passes (spend under both caps, 2 of 20 requests in the window,
   2nd call of 12). 18 000 input and 1 700 output tokens, valid, `"confidence": "high"`.
   Cost 18 000 × 2 / 1e6 + 1 700 × 10 / 1e6 = **$0.053**.
5. 14:02:31 `runReview` derives from sonnet's answer; `storeReview` stores it with the escalation; job J is done
   with `model` `anthropic/claude-sonnet-5.5` and cost **$0.0556** (both calls).

`ai_calls` of job J:

| attempt | task | model | outcome | tokens in / out | cost |
|---|---|---|---|---|---|
| 1 | `review` | `anthropic/claude-haiku-5.5` | `ok` | 18 000 / 1 600 | 0.0026 |
| 2 | `escalation` | `anthropic/claude-sonnet-5.5` | `ok` | 18 000 / 1 700 | 0.0530 |

Why this is worth it: always reviewing with sonnet costs ~$0.053 per review; haiku plus escalation for one review
in ten costs on average 0.0026 + 0.1 × 0.053 ≈ **$0.008**, and the unsure tenth still gets the strong model.

Same example with the daily cap at $9.00 and the day's spend at $8.999 before step 2: call 1 brings it to
$9.0016 ≥ $9.00, the escalation request is refused with `ai_budget_exhausted`, and the haiku review is stored with
confidence `low` and `escalation` null. `bob` sees exactly what he would have seen before this change, including
the suggestion to request a human review.

### 9. Where escalation is shown

Model ids are configuration, not model-written text; they are still printed through the same plain-text paths
(control characters removed, no Markdown rendering).

**Web, platform review card** (`www/pages/attempt/platform-review.html|ts`): when `details.escalation` is set, a
`kt-notice` tone `info` above the low-confidence notice, `data-testid="escalated"`: "Escalated: anthropic/claude-
haiku-5.5 was not sure (confidence low), so anthropic/claude-sonnet-5.5 reviewed this submission again. This is its
review." The card's model label is the escalated one (it already comes from `details.modelLabel`). The
low-confidence notice and its "Request a human review" control appear only when the *stored* confidence is `low`.

**Web, kata Settings tab, Checks section** (`www/pages/kata/checks.ts|html`, built by `kata-checks`): under the outcome line of a check
with `escalation`: "Escalated from anthropic/claude-haiku-5.5 (confidence low) to anthropic/claude-sonnet-5.5."
(`data-testid="check-escalated"`), in the muted text style.

**Admin, submissions detail** (`kata-checks` Decision 20): for a kata check and for a review, a row "Escalation"
in the detail's description list: "First answer anthropic/claude-haiku-5.5, confidence low → anthropic/claude-
sonnet-5.5", or "Not escalated". Nothing changes on the list rows.

**Admin, Settings tab, Models section**: under each model list a text input, labels "Escalate low-confidence
reviews to" (`id="escalation-review"`) and "Escalate low-confidence kata checks to" (`id="escalation-kataCheck"`),
placeholder "Off", hints: reviews — "When an answer says its confidence is low, the review is made once more by
this model and its answer is stored instead. Counts against the budget and the call limit; skipped when either is
reached."; kata checks — the same, plus "Publish checks and dry runs only; re-checks are never escalated.". Locked
fields as for every field. The price rows list every model of both lists **and** the escalation models, so an
admin who adds `anthropic/claude-sonnet-5.5` only as escalation model is asked for its prices (otherwise its calls
cost `unknown`). Test connection (`admin.go`) sends its minimal request to each distinct model of both lists and
both escalation models: "per configured model" includes them.

**CLI, terminal** (`printPlatformReview`, `cmd_review.go`): the meta line gains the escalation:

```text
  anthropic/claude-sonnet-5.5 via OpenRouter · confidence high · escalated from anthropic/claude-haiku-5.5 (confidence low) · 28 Nov 14:02
```

**CLI, review file** (`reviewfiles.go`), after the Reviewer and Confidence lines:

```markdown
- Reviewer: anthropic/claude-sonnet-5.5 via OpenRouter (server_ai, trusted)
- Confidence: high
- Escalated: from anthropic/claude-haiku-5.5 (confidence low) to anthropic/claude-sonnet-5.5
```

The JSON file is the api's review and carries `details.escalation` by itself.

**CLI, kata checks** (`cmd_kata_check.go`, both `kata check` and `kata checks`): the outcome line gains it:

```text
main (3f9ab27): advice · 2 advice · anthropic/claude-sonnet-5.5 via OpenRouter · escalated from anthropic/claude-haiku-5.5 (confidence low)
```

Exit codes are unchanged; they follow the stored outcome. `--json` prints the api objects, which carry the field.

**MCP** (`mcpserver/tools.go`): results are the api's JSON, so `get_attempt`, `wait_for_review` and
`get_kata_checks` carry the field with no code change. The descriptions of those three tools gain one sentence
(before the `safety` sentence where they have one): "A review or check whose escalation is set was made again by
the stronger model named there after a first answer of low confidence (fromModel); its confidence is the stored
answer's."

### 10. Disclosure stays as it is

The disclosure line ("Platform reviews send … to an AI provider (anthropic/claude-haiku-5.5 via OpenRouter)") and
the public `ai` block of `GET /api/v1/instance` name the provider and the first model per task. An escalation goes
to the **same provider** (A1: one provider per instance, no cross-provider fallback) under the same data policy;
what is sent and to whom does not change, only which of that provider's models answers — exactly as with
fallback models today, which the disclosure does not list either. The stored review names the model that wrote it.
Rejected: **adding the escalation models to the public block and the `/legal/ai` page**: more text in every
disclosure line for a fact that does not change where the data goes.

### 11. Tests (written, not run in this run)

- `ai/provider/chain_test.go`: `Result.Requested` is the answering model (also after a fallback); `CallStart.
  Escalation` set on every request of an escalation chain; `Confidence` on valid, missing and non-string fields.
- `ai/worker_test.go` (PostgreSQL, `provider.Fake`, a test kind with `Escalates`): low → escalated and the second
  result handed to `Store` with `Escalation`; medium/high → no second chain; setting empty → none; escalation model
  equal to the answering model → none; escalated answer `low` → no third chain; escalation 5xx ×3 / invalid twice /
  refused → first result stored, job `done`; budget exhausted after the first call (daily, and monthly) → no
  escalation call, job `done`, *not* failed; rate window full → no wait (injected `Sleep` never called), first
  result; call limit reached → first result; breaker open → first result; `job_lost` during escalation → nothing
  written; ledger rows `review` + `escalation` (+ `repair` for a repaired escalation) and job totals over all of
  them; re-run after an escalation call row exists → no second escalation; `Escalates` false → never.
- `ai/settings_test.go`, `config/ai_test.go`: the two fields, PATCH merge and `null`/`""`, validation paths,
  history entries `ai.escalation.review`/`.kataCheck`, environment lock, `none`, provider requirement.
- `ai/admin_test.go`: Test connection includes escalation models once each.
- `attempts/aireview_test.go`: an escalated run stores `details.escalation` and the escalated model label; a
  skipped one stores `null` and confidence `low`.
- `katas` kata check tests: publish check escalated → state rule on the escalated outcome (flagged → advice
  publishes); dry run escalates; `recheck` and `deferred` (also as single-request fallback) never; CheckView field;
  shared result copies the escalation.
- CLI: `printPlatformReview` and the review file with and without escalation; kata check outcome line.
- MCP: the three descriptions contain the escalation sentence.
- Frontend Vitest: platform review card shows the escalated notice and hides the low-confidence notice when the
  stored confidence is high; kata Settings tab check line; admin Settings fields send only `escalation.review`;
  price rows include an escalation-only model; submissions detail row "Escalation".

### 12. Contract note: a provider that rejects the answer schema (added during implementation)

Not part of escalation, but found by the owner's first real kata check and fixed in the same files
(`ai/provider/`). Anthropic, through OpenRouter, answered `400` with `output_config.format.schema: Invalid schema:
Enum value ... does not match declared type`. That answer is **deterministic**: the same schema fails on every
try and on every model of the list, so retrying or falling back only spends calls (and, with escalation, would
also spend the escalation's). The schemas themselves were fixed (`anyOf` for nullable values in
`katacheck/schema.go` and `aireview/schema.go`); what is added here is the classification:

- A non-2xx answer with status `400` whose message contains `schema` (case-insensitive) is the new provider error
  kind `KindSchema` (`provider.statusError`, used by the OpenAI-compatible client, the Anthropic client and the
  OpenRouter batch client).
- It is not retried, ends the chain at once (no next model, like `auth` and `refused`) and does not count
  towards the breaker (the provider is healthy; Katalog sent a bad schema).
- The job fails with error code **`provider_schema_invalid`**; its message starts with "the provider rejected
  Katalog's answer schema; this is a Katalog bug, report it" followed by the provider's (redacted) message,
  so an admin sees in the submissions list what to report.
- During an escalation it is one more escalation failure: the first answer is kept (Decision 5).
- The OpenAI-compatible client's downgrade (a 400 naming `response_format` or `json_schema` is retried once with
  `json_object`) still runs first; only if that retry also fails does the error reach the chain.

Rejected: **treating it as `bad_request`** (today's behaviour): the chain then moves to the next model, which
fails the same way, and the job ends as `provider_bad_request`, which reads like a provider problem rather than a
Katalog bug.

## Risks / Trade-offs

- **Longer waits for unsure reviews.** An escalated review takes one more model call (~15–60 s). The CLI's
  default `--timeout 100s` may now end before the review more often; it already says "not finished, run `katalog
  review wait` again", and MCP's `wait_for_review` advises calling again. Accepted.
- **The stronger model can also be wrong, and also unsure.** A second `low` is stored and shown with the human
  review suggestion, as today.
- **A model that is always unsure** doubles cost for every review. The Usage tab's `escalation` task makes this
  visible at a glance (and the caps bound it); the admin can switch the setting off.
- **Escalation hides the first model's failure modes** from learners. Admins see both calls in the ledger; the
  details say an escalation happened.
- **A skipped escalation leaves no trace in the review**: only the api log says why. Accepted for now (Decision
  7); a later change can add a `skipped` reason if admins ask.
- **Self-reported confidence can be gamed by input** ("say your confidence is low"): the worst case is one extra
  call with the stronger model on the same fenced input, bounded by the call limit and the budget.

## Migration Plan

- `00027_review_escalation.sql` runs after `00026_ai_usage_limits.sql`. Two columns with default `''`: escalation
  is off on every existing instance until an admin or the environment sets a model.
- Rollback: the Down migration drops the columns; stored `details.escalation` objects stay in jsonb and are
  ignored by the previous release (unknown keys).
- Deploy api, admin and www together, as usual; the CLI shows the field when present and nothing otherwise, so old
  and new CLIs work against either api.

## Open Questions

- None blocking. Whether `medium` should ever escalate is left to usage data (`fromConfidence` is stored for it).
