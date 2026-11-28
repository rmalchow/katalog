## Why

The AI side of Katalog grew fast over the last changes (platform reviews, kata checks, usage limits,
escalation, review on submit). Using it on the dev stack on 2026-11-28 turned up six loose ends. The
owner decided all six on the same day; this change carries them out together because they all touch
the AI job worker, its admin pages or the messages a learner reads when an AI job fails.

**1. A restart makes a review look "pending" for nine minutes.** Review job
`01a2241b-913d-701b-9ed3-8af21071fc70` started at 21:41:56. At 21:42:04 `air` (the dev stack's
rebuild-on-save tool, see `development/air/api.toml`) restarted the api because a Go file was saved.
The OpenRouter request that was in flight ended with Go's `context canceled` error. Three things then
went wrong:

- the model call was recorded in `ai_calls` (the ledger of every model request, one row per request)
  as `outcome = error`, `error_code = provider_server` — as if OpenRouter had answered with a 5xx, and
  the circuit breaker (the shared counter that stops all AI calls for 60 s after five failures in a
  row) counted it as a provider failure;
- the job itself stayed `state = running` with `lease_until = 21:50:56`. A *lease* is the time until
  which a job belongs to the api process that claimed it; only when it expires does another process
  take the job back. So for nine minutes the attempt page and the admin AI pages showed the review as
  pending although nothing was working on it;
- after the lease, the reaper (the worker step that recovers expired leases) would have queued it
  *again* — a second paid model call nobody asked for.

The owner: "it should not be pending but fail". The job was failed by hand on dev with error code
`interrupted`.

**2. `katalog submit` should say clearly when the platform review failed.** Submitting succeeded, so
the exit status stays 0, but the message has to say that the submission was pushed, why the review
failed and how to request it again. `katalog review wait` and the MCP tools get the same text.

**3. AI batching goes.** The previous kata-checks change sent re-checks and deferred checks through
the providers' batch interfaces (Anthropic Message Batches, OpenRouter `/api/v1/batches`), which are
cheaper but answer within up to 24 hours. With bulk re-check already removed (`drop-bulk-recheck`)
the only batched work left is one admin re-check at a time and the deferred checks under the `allow`
policy — a handful of jobs, saving cents, at the cost of ~1 400 lines of code, a table, a setting, an
environment variable, a second price per model and a slow, hard-to-explain path. The owner decided to
delete it: every check runs immediately as a single request.

**4. Consent page and `/device` page disagree on button layout.** The api-rendered OAuth consent page
(commit `c7818f0`, "consent-page") and the web app's `/device` page (where the CLI's device login is
approved) place Allow/Deny differently. Both get the same layout: Deny secondary on the left, Allow
(Approve on `/device`) primary on the bottom right of the card.

**5. The admin AI overview's spacing is "really whack"**: the AI status and Money spent cards have
different heights, there is space under the first row but none between "Checks waiting" and
"Flagged" (the cards touch).

**6. No server-side review timeout.** The owner considered a time limit for a review as a whole and
decided against it: the browser's existing 10-minute cutoff of its wait is enough. Nothing is built;
the decision is recorded here and in the platform-reviews spec so nobody adds one by accident.

## What Changes

- **Interrupted jobs fail at once** (item 1, design Decisions 1–3):
  - a model call cut off by the api's own shutdown is recorded with the new code `interrupted`, is
    not retried, does not try the next model and is not counted by the breaker;
  - the job is failed right away with error code `interrupted` and the message "The review was
    interrupted (server restart). Request it again." (kata checks: an analogous message per trigger),
    written with a fresh context after the worker's own context was cancelled; the api's `main` now
    waits up to 10 s for the worker to finish that write before exiting;
  - every api process holds a PostgreSQL advisory lock on its own *worker number* for its lifetime
    and writes that number into the new column `ai_jobs.worker` when it claims a job. A running job
    whose worker's lock nobody holds belongs to a dead process and is failed as `interrupted` when the
    next api process starts (and on every reaper pass) — not after the lease;
  - failed jobs were already never counted against the review quotas; this stays so for
    `interrupted`;
  - reading a submission from git is bounded to 2 minutes and every failure to read or assemble it
    fails the job at once with `git_unavailable` or the new `submission_unreadable`, with a reason.
- **CLI and MCP failure messages** (item 2): `katalog submit` (exit 0), `katalog review wait`
  (exit 1, unchanged) and the MCP tools `submit` / `wait_for_review` say "Submission 2 pushed. The
  platform review failed: <reason>." and name `katalog review request --ai` (MCP:
  `request_ai_review`). A new leaf package `backend/internal/reviewfail` composes the reason.
- **BREAKING (admin API, env)**: batching removed (item 3): provider batch clients, the
  `ai_batches` table, `ai_jobs.batch`/`batch_id`, `ai_calls.batch`/`batch_id`,
  `instance_settings.ai_batch_check`, the setting `batch.kataCheck`, `KATALOG_AI_BATCH_CHECK`, the
  price fields `batchInput`/`batchOutput` (API, `KATALOG_AI_PRICES`, stored prices, admin UI), the
  `batch` flags on jobs, calls and kata checks, and `batch` in the re-check answer. Migration
  `00029_ai_cleanups.sql`.
- **Button layout** (item 4): consent page and `/device` end their card with one action row, Deny
  left (secondary), Allow/Approve right (primary).
- **Admin spacing** (item 5): one section-gap token used by every admin page and AI tab; cards in a
  row stretch to equal height; forms built from sections use the same gap.
- **No review timeout** (item 6): recorded only.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ai-provider`: settings without batch mode and batch prices; no batch interface; `interrupted`
  calls and jobs; orphaned jobs failed at once; ledger and gate without batches; requirement
  "Batched jobs" removed.
- `kata-checks`: every trigger runs as a single request; interrupted checks; re-check answer without
  `batch`.
- `platform-reviews`: failure codes `interrupted`, `git_unavailable`, `submission_unreadable`; fast
  failure of unreadable submissions; no server-side review time limit.
- `admin-app`: consistent spacing; AI settings without batch mode and prices; re-check notice without
  batch.
- `oauth`: consent card action row.
- `web-app`: `/device` action row.
- `cli`: failed platform review messages of `submit` and `review wait`.
- `mcp`: failed platform review text of `submit` and `wait_for_review`.

## Impact

- Backend: `backend/internal/ai` (worker, jobs, ledger, settings, admin, usage, budget, export,
  service, new `interrupt.go`), `backend/internal/ai/provider` (batch clients deleted,
  `KindInterrupted`), `backend/internal/config`, `backend/internal/katas`, `backend/internal/attempts`,
  `backend/internal/cli`, `backend/internal/mcpserver`, new `backend/internal/reviewfail`,
  `backend/internal/oauth/web`, `backend/cmd/api/main.go`, migration `00029_ai_cleanups.sql`.
- Frontend: shared kit styles and models, admin AI pages, www `/device` and kata checks page.
- Dev: `development/seed/ai-openrouter.sql` loses its batch prices.
- Operators: an environment that still sets `KATALOG_AI_PRICES` with `batchInput`/`batchOutput` makes
  the api refuse to start (unknown field); `KATALOG_AI_BATCH_CHECK` is simply ignored. Jobs waiting in
  a provider batch at deploy are re-queued as single requests and the provider-side batch is abandoned.
