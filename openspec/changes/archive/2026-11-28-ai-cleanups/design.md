## Context

The AI worker lives in `backend/internal/ai/worker.go`. Each api process runs one worker goroutine
(`aiSvc.Run` in `backend/cmd/api/main.go`). A pass of the worker:

1. *reaps*: recovers jobs whose lease expired (`reap`),
2. *claims* the oldest queued job inside a short transaction (`claim`), setting `state = 'running'`,
   `tries = tries + 1` and `lease_until` — a deadline until which the job belongs to this process,
3. *runs* the job's kind (`runJob` → `Kind.Run`, e.g. `runReview` in
   `backend/internal/attempts/aireview_kind.go`) outside any transaction, every model request going
   through the *gate* (`dbGate.Begin` in `ledger.go`, which reserves a row in `ai_calls` and extends
   the lease) and the *chain* (`provider.Chain.Run`, which retries, falls back to the next model and
   repairs invalid answers),
4. *finishes* the job in one transaction (`finishJob`).

The `mcp` and `git` binaries never run a worker; only `api` does. The specs already assume several
api processes may share one database ("Two api processes" in the ai-provider spec), so nothing here
may rely on there being exactly one.

## Goals / Non-Goals

**Goals:** an interrupted job fails at once with a message the learner can act on; a dead process's
jobs fail as soon as anyone can tell; batching is gone without leaving dead columns or settings; the
CLI/MCP say clearly what happened to a failed review; consistent buttons and spacing.

**Non-Goals:** retrying interrupted jobs automatically (the owner wants "fail", and a retry would be
a second paid call nobody asked for); a server-side time limit for a review (Decision 6); changing the
lease mechanism for live processes.

## Decisions

### Decision 1: A job cut off by its own process's shutdown fails as `interrupted`, at once

**Before**, walking through the incident with review job `01a2241b-913d-701b-9ed3-8af21071fc70`:

```
21:41:56  claim: state=running, tries=1, lease_until=21:50:56
21:41:56  gate: INSERT ai_calls (outcome NULL) ; POST https://openrouter.ai/api/v1/chat/completions
21:42:04  air sends SIGINT → runCtx cancelled → HTTP client returns "context canceled"
          chain.try: asError(err) → Kind server  → ai_calls: outcome=error, error_code=provider_server
          breaker.Record(provider_server)          → consecutive_failures + 1
          runJob: `if ctx.Err() != nil { return nil }`  → job left running
21:50:56  lease expires → reaper: state=queued (tries 1 < 3) → would run again (second paid call)
```

**After**:

```
21:42:04  runCtx cancelled → "context canceled"
          chain.try: ctx.Err() != nil → Kind interrupted → ai_calls: error_code=interrupted
          breaker: interrupted is not Counted()          → unchanged
          chain.Run: interrupted ends the run (no retry, no next model)
          runJob: ctx.Err() != nil and the run failed → s.interrupt(job)
             fresh context (context.WithoutCancel + 5 s timeout):
             UPDATE ai_jobs SET state='failed', error_code='interrupted',
               error_message='The review was interrupted (server restart). Request it again.'
             Kind.Failed hook, ai.job.updated published
          main: waits ≤ 10 s for the worker goroutine before exiting
```

The attempt page reads the job through `jobErrorMessage` (`aireview_http.go`), which now maps
`interrupted` to that sentence plus the usual "This request was not counted against your quota." —
so the learner sees "Review failed — request again" immediately, through the existing
`ai.job.updated` live event.

Details:

- **Where the code is decided.** The chain, not the provider clients, decides: whatever an HTTP
  client makes of a cancelled context (`openai.go`'s `transportError` turns it into `KindServer`, the
  Anthropic SDK into a transport error), if the *caller's* context ended, the call is
  `KindInterrupted`. The per-call timeout is a child context, so a timeout still reads as
  `provider_timeout`. `Error.Code()` returns plain `interrupted` (not `provider_interrupted`): it is
  not the provider's fault.
- **An answer that arrived before the shutdown is kept.** If `Kind.Run` returned without error while
  the context was being cancelled, the job is finished normally with a fresh context instead of being
  thrown away.
- **Per-kind wording.** `ai.Kind` gains `InterruptedMessage func(Job) string`. Reviews: "The review
  was interrupted (server restart). Request it again." Kata checks, by trigger: publish — "The kata
  check was interrupted (server restart). It runs again automatically." (the check sweep re-queues a
  pending version after 15 minutes; under `allow` the version is published unchecked and the
  deferred check follows); dry run — "The dry run was interrupted (server restart). Request it
  again."; re-check and deferred — "… Request a re-check." `checkErrorFor`
  (`katacheck_views.go`) shows that message for code `interrupted`.
- **Quota.** The review quotas count jobs in states `queued`, `running`, `done` for the daily quota
  and `done` for the per-submission quota (`aireview_quota.go`, "failed jobs are never charged"). An
  interrupted job is `failed`, so it is not charged — verified by `TestInterruptedOnShutdown`. The
  cost of the interrupted call, if the provider billed one, still counts towards the instance budget:
  that money was really spent.

Rejected:

- *Re-queue the job instead of failing it.* That is what the reaper did after the lease. It hides the
  restart from the learner and makes a second paid call; the owner explicitly wants a failure.
- *Classify cancellation in each provider client.* Three clients, each with its own error shapes;
  the chain sees the caller's context directly and decides once.

### Decision 2: A dead process's jobs are found through a session advisory lock per worker

Decision 1 covers a clean shutdown (SIGINT/SIGTERM; `air` sends SIGINT and kills after 6 s,
`kill_delay` in `development/air/api.toml`). A process that is killed (`kill -9`, OOM, a crashed
container) writes nothing. Before this change its jobs waited for the lease — up to
`(models × 3 tries + 1) × timeout + 1 min`, nine minutes in the incident.

To fail them "immediately on api start" the next process must tell a job of a *dead* process from a
job of a *live* one. Jobs carried no process identity. Options:

| Option | Detects a dead process | Works with several api processes | Cost |
|---|---|---|---|
| A. Fail every running job at startup | yes | **no**: a second live process's jobs would be failed | trivial |
| B. Per-process UUID + heartbeat table | after the heartbeat goes stale (~30 s) | yes | a table, a heartbeat write every pass, a staleness threshold to tune |
| C. Per-process number + session advisory lock | **at once** (PostgreSQL drops the lock with the session) | yes | one held connection per process, no table |

**Chosen: C.** At the start of `Run`, `registerWorker` takes one connection from the pool for the
process's lifetime and runs `SELECT pg_try_advisory_lock(1263815751, n)` with a random positive
`n` ("worker number"; the first key `0x4b544c47` is "KTLG"; a taken number is retried). `claim` writes
`n` into the new column `ai_jobs.worker`. A job is *orphaned* when

```sql
state = 'running' AND worker IS NOT NULL AND worker NOT IN (
  SELECT objid::int8 FROM pg_locks WHERE locktype = 'advisory' AND granted AND objsubid = 2
  AND classid = 1263815751 AND database = <current database>)
```

`failOrphans` fails those jobs as `interrupted` (same message and hook as Decision 1) and ends their
open `ai_calls` rows with code `interrupted`. It runs in every reaper pass, and the first pass runs
right after registration — so the process started after a crash fails its predecessor's job within
milliseconds of starting. Example with two processes A (worker 850825550) and B (worker 12):

```
A claims job J1 → ai_jobs.worker = 850825550 ; pg_locks has (1263815751, 850825550) and (…, 12)
B's reaper:  J1.worker is locked → J1 stays running (A is alive)
A is killed → its session ends → PostgreSQL releases (…, 850825550)
B's next pass (≤ 10 s), or A's successor at start: J1 is orphaned → failed, interrupted
```

Edge cases:

- **Lost connection.** If the held connection breaks (database restart), the lock is gone and peers
  may fail this process's running jobs. `checkWorker` notices in the next reaper pass (it asks
  `pg_locks` for its own pid's lock), discards the connection and registers a new number. The cut-off
  run then ends with `job_lost` at the gate or a no-op finish (`finishJob` only updates
  `state = 'running'` rows), so nothing is written twice.
- **`worker IS NULL`.** A job claimed by a process without a worker lock (registration failed, or an
  older release during a rolling deploy) is never treated as orphaned; the lease reaper still covers
  it. This keeps a rolling deploy from failing an old process's live jobs.
- **Clean shutdown.** `releaseWorker` unlocks explicitly before returning the connection to the pool
  (a pooled connection would otherwise keep the session lock).
- **Lease reaper kept.** A live process whose call hangs beyond its lease is still recovered by the
  lease (re-queued up to three tries, then `worker_lost`): that case is not a restart.

Rejected: A (breaks the multi-process guarantee the specs make), B (heavier and still delayed).

### Decision 3: An unreadable submission fails fast, bounded to 2 minutes

`runReview` read the submission through `reviewMaterial` and `buildInput` with the worker's context
and no bound. A git service that hangs held the job until its lease expired and then retried it; any
error other than `repos.ErrGitUnavailable` came out as `internal`, "The platform reviewer is
unavailable right now".

Now `Service.reviewInput` (in `aireview_kind.go`) wraps both in a 2-minute timeout and maps every
failure to a job error, so the job fails at once and is never retried:

| Failure | Code | Learner reads |
|---|---|---|
| submission or attempt deleted | `submission_deleted` | (unchanged) |
| `repos.ErrGitUnavailable` | `git_unavailable` | "Git hosting did not answer, so the submission could not be read. Request the review again later." |
| the 2-minute bound passed | `git_unavailable` | same |
| `repos.ErrNotFound`, `repos.ErrNotCommit` | `submission_unreadable` | "The submission's files could not be read from its repository. Push it again, or request the review again." |
| anything else (logged) | `submission_unreadable` | same |
| the worker's context ended | — | Decision 1 (`interrupted`) |

Kata checks already mapped their read failures to `git_unavailable` (`inputJobError`); they keep that.

### Decision 4: Batching is deleted, not switched off

Deleted: `backend/internal/ai/batch.go` (+ test), `provider/anthropic_batch.go`,
`provider/openrouter_batch.go`, `provider/batch_test.go`, the `BatchProvider` interface and types,
`provider.Check`/`CheckResponse`/`Chain.Repair` (used only by the batch path; the synchronous path
keeps `Salvage` and its own repair inside `Chain.Run`), `Kind.Prepare`/`Finish`/`Prepared`
(kata checks keep `prepareCheck`/`finishCheck` as private helpers of `runCheck`),
`Service.WillBatch`, `EnqueueInput.Batch`, `Job.Batch`/`BatchID`, `Call.Batch`, batch pricing in
`callCost`, `Settings.Batch`, `config.AIEnv.BatchCheck` (`KATALOG_AI_BATCH_CHECK`),
`AIPrice.BatchInput`/`BatchOutput`, and every `batch` JSON field.

Migration `backend/migrations/00029_ai_cleanups.sql`:

```sql
UPDATE ai_jobs SET state='queued', run_after=now(), lease_until=NULL, tries=GREATEST(tries-1,0)
WHERE state='running' AND batch_id IS NOT NULL;      -- jobs waiting in a provider batch
DROP INDEX IF EXISTS ai_jobs_batch;
ALTER TABLE ai_jobs  DROP COLUMN batch_id, DROP COLUMN batch;
ALTER TABLE ai_calls DROP COLUMN batch_id, DROP COLUMN batch;   -- also drops ai_calls_window …
CREATE INDEX ai_calls_window ON ai_calls (started_at);          -- … recreated without "WHERE NOT batch"
DROP TABLE ai_batches;
ALTER TABLE instance_settings DROP COLUMN ai_batch_check;
UPDATE instance_settings SET ai_prices = <each price minus batchInput/batchOutput>;
ALTER TABLE ai_jobs ADD COLUMN worker integer;                   -- Decision 2
```

Example of the stored price table before and after (from `development/seed/ai-openrouter.sql`):

```json
before {"anthropic/claude-haiku-5.5": {"input": 0.1, "cachedInput": 0.01, "output": 0.5, "batchInput": 0.05, "batchOutput": 0.25}}
after  {"anthropic/claude-haiku-5.5": {"input": 0.1, "cachedInput": 0.01, "output": 0.5}}
```

Consequences:

- `PATCH /api/v1/admin/ai` with `{"batch":{"kataCheck":"off"}}` or a price with `batchInput` is now
  status 400 (the body decoder refuses unknown fields), see `TestNoBatchSettings`.
- `KATALOG_AI_PRICES` with `batchInput` makes the api refuse to start (same strict decoder);
  `KATALOG_AI_BATCH_CHECK` is no longer read. No compose or `*.example` file set either.
- Historic `ai_calls` rows lose their `batch` flag; their cost was recorded when they ended and does
  not change. Stored kata check details may still contain `"batch": …`; it is ignored when read.
- The rate window counts only `ai_calls` now (it used to add batch submissions from `ai_batches`).
- Re-check answers `{"queued": true}`; the admin notice reads "Re-check queued." or "The latest
  version already has a check queued or running."

Rejected: *keep the code behind batch mode `off` by default* — the owner wants the code gone, and an
unused path with its own table and prices is exactly what made the admin page and the spec harder to
read.

### Decision 5: CLI and MCP say "pushed" first, then the reason, then the next step

The platform review state (`GET /api/v1/submissions/{id}/ai-review`) carries `error.code` and
`error.message`. Since messages like the interrupted one already end in "Request it again.", and
every caller names its own next step, the new package `backend/internal/reviewfail` drops sentences
starting with "Request it again" or "Try again" from the message; when nothing is left it says "The
platform review failed (<code>)." Output for an interrupted review of submission 4:

```
$ katalog submit                                   # exit 0: the submission succeeded
Submission 4 pushed. The platform review failed: The review was interrupted (server restart).
Request it again with katalog review request --ai.

$ katalog review wait                              # exit 1, code interrupted: its job is the review
katalog: The platform review of submission/2 failed: The review was interrupted (server restart). This request was not counted against your quota.
hint: Request it again with katalog review request --ai.
```

MCP `submit`: "Submission 1 pushed. The platform review failed: The review was interrupted (server
restart). Request it again with request_ai_review." — `wait_for_review`: "The platform review failed:
… Request it again with request_ai_review." Neither is a tool error. When the user may not request
again, the state's reason and "Review it yourself" replace the hint.

`katalog review wait` keeps exit 1: the exit codes requirement and `kata check` both treat "the thing
you waited for failed" as failure; `submit`'s job is the submission, which succeeded. Rejected: exit 0
for `review wait` (scripts waiting for a review could not tell success from failure).

### Decision 6: No server-side time limit for a review

A review job is already bounded per call (the configured timeout), per job (the call limit, default
12) and by its lease. The owner decided against an extra limit for the review as a whole; the browser
stops waiting after 10 minutes and the CLI after `--timeout`. The platform-reviews spec now says so,
so it is not added by accident.

### Decision 7: Buttons and spacing

- Consent page (`backend/internal/oauth/web/consent.html`, `oauth.css`): Deny comes first in the
  markup, `.actions` uses `justify-content: space-between`. No JavaScript involved; the form posts
  `decision=allow|deny` as before. `/device` (`frontend/projects/www/src/app/pages/device/`) uses the
  new kit modifier `.kit-form-actions.split` and keeps its label "Approve" (the web-app spec's word;
  the consent page's is "Allow").
- Admin spacing root cause: the routed AI tab components had no host style, so their cards sat
  directly under each other (the parent column's gap only separated the router outlet from the
  component — hence "Checks waiting" touching "Flagged"); the overview's own grid used
  `align-items: start` (unequal heights) and a smaller gap. Fix: token `--section-gap`
  (`_tokens.scss`), utility `.kit-stack` used as host class by every AI tab, `.kit-cards` stretches
  with `--section-gap`, `kt-page` uses the token, and `.kit-form:has(> kt-section)` uses it for forms
  made of sections (admin Settings, AI Settings). The Usage tab's charts move into an "Over time"
  section so they are spaced like everything else.

## Risks / Trade-offs

- [One pooled connection per api process is held for the worker lock] → negligible against the pool
  size; released on shutdown.
- [A database restart makes peers fail this process's in-flight jobs as interrupted] → acceptable:
  the run could not have been finished reliably anyway; the learner is told to request again.
- [Operators with `batchInput` in `KATALOG_AI_PRICES` get a startup failure] → the error message
  names the variable; documented in the proposal's Impact.
- [Provider-side batches open at deploy are abandoned and may still be billed] → only re-check and
  deferred checks used batches; their jobs are re-queued as single requests.

## Migration Plan

Deploy runs `00029_ai_cleanups.sql` before the api serves. Rollback: the Down migration recreates the
batch table and columns empty and drops `ai_jobs.worker`; batched code would have to be restored from
git.

## Open Questions

None.
