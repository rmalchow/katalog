## Why

Every platform review (`platform-reviews`) and every kata check (`kata-checks`) ends with the model stating its
**confidence**: `low`, `medium` or `high`, a required field of the answer's JSON Schema. Today that value is only
stored and shown:

- A platform review of `bob`'s `submission/2` that `anthropic/claude-haiku-5.5` answers with `"confidence": "low"`
  is stored as it is. The web card says "the reviewer was not sure" and suggests a human review; the CLI's review
  file says the same; the verdict is not changed ("Derived platform verdict": a low confidence never downgrades).
- A kata check stores its confidence in `kata_checks.details.confidence` and never acts on it. `kata-checks`
  reserved `details.escalation` (always `null`) and the confidence for exactly this change; `ai-usage-limits`
  reserved the call task value `escalation` in its call ledger `ai_calls`.

A cheap, fast model answers most reviews well. When it says itself that it is unsure, the owner wants a second,
stronger model to look once before a learner or an author sees the result — instead of asking a human every time
(owner addition, 2026-11-28).

## What Changes

- **New per-task setting "Escalate on low confidence to: <model>"**: `escalation.review` and
  `escalation.kataCheck` in the AI settings (`GET/PATCH /api/v1/admin/ai`), one model id each, empty = off
  (default). Environment overrides `KATALOG_AI_ESCALATE_REVIEW` and `KATALOG_AI_ESCALATE_CHECK` (a model id, or
  `none` to lock it off), locked fields as for every AI setting, settings history fields `ai.escalation.review`
  and `ai.escalation.kataCheck`. Migration **`00027_review_escalation.sql`** adds the two columns.
- **Escalation, once, in the worker**: when a job of a kind that allows it gets a *valid* answer with confidence
  `low`, the same request is sent once more to the task's escalation model alone (same schema, same validation,
  at most one repair call). Its answer replaces the first one. Never more than once per job over all its tries;
  the escalated answer is never escalated again; no escalation when the escalation model is the model that just
  answered.
- **Costs and limits**: the escalation's requests pass `ai-usage-limits`' model call gate like any call, so they
  count against the daily and monthly budget and against the per-job call limit; they are recorded in `ai_calls`
  with task `escalation` (a repair call of it with task `repair`). The first answer's calls stay in the ledger and
  in the job's usage and cost.
- **Skip, never fail**: when the budget (daily or monthly) is exhausted, the rate window is full (the escalation
  does not wait for a slot), the job reached its call limit, the circuit breaker is open, or the escalation itself
  fails or stays invalid, the first answer is stored exactly as today: low confidence shown, verdict unchanged, no
  failure, no re-queue.
- **Platform reviews**: review jobs escalate with `escalation.review`. An escalated review stores
  `details.escalation = {"fromModel": "anthropic/claude-haiku-5.5", "fromConfidence": "low", "model":
  "anthropic/claude-sonnet-5.5"}`; otherwise `details.escalation` is `null`.
- **Kata checks**: publish checks and dry runs escalate with `escalation.kataCheck`; deferred checks and
  re-checks (the batched triggers) never do. The version's state follows the escalated answer. `details.escalation`
  is filled with the same shape and the check view gains `escalation`.
- **Where it is shown**: the web platform review card, the kata Settings tab's Checks section, the CLI review file
  and terminal output (`katalog review wait|show`), the CLI kata check output (`katalog kata check|checks`), the MCP
  tools `get_attempt`, `wait_for_review` and `get_kata_checks` (data as the api returns it, plus a sentence in the
  descriptions), and the admin AI area: the escalation fields on the Settings tab and the submissions detail of a
  review or check.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ai-provider`: AI settings gain an escalation model per task; Environment overrides name the escalation
  variables; new requirement Low-confidence escalation (the worker's mechanism, its gate and skip rules).
- `platform-reviews`: Derived platform verdict and Stored platform review account for the escalated answer and
  `details.escalation`; new requirement Platform review escalation.
- `kata-checks`: new requirement Kata check escalation (which triggers escalate, view field, shared results).
- `admin-app`: the AI settings page gets the escalation fields and shows escalation in the submissions detail.
- `web-app`: the platform review card and the kata Settings tab's Checks section show escalation.
- `cli`: review output, review files and the kata check output show escalation.
- `mcp`: tool descriptions explain escalation; results carry it.

## Impact

- **Backend**: `backend/internal/ai/` (`settings.go`, `worker.go` — the job's caller, `provider/chain.go` and
  `provider/gate.go` from `ai-usage-limits` — `CallStart.Escalation`, `Result.Requested`, `Result.Escalation`,
  `ledger.go` — task `escalation`, no-wait option, `admin.go` — Test connection includes escalation models,
  `jobs.go` — `Kind.Escalates`), `backend/internal/config/ai.go`, `backend/internal/attempts/aireview_kind.go` and
  `aireview/details.go`, `backend/internal/katas/katacheck_kind.go`, `katacheck/derive.go`,
  `katacheck_views.go`; `backend/internal/cli/` (`cmd_review.go`, `reviewfiles.go`, `cmd_kata_check.go`);
  `backend/internal/mcpserver/tools.go` (descriptions); migration `backend/migrations/00027_review_escalation.sql`.
- **Frontend**: `frontend/projects/shared/src/models.ts`; www `pages/attempt/platform-review.*`, the kata Settings
  tab's Checks section (`pages/kata/checks.*`); admin `pages/ai/` Settings tab and submissions detail.
- **Depends on** `kata-checks` and then `ai-usage-limits` being archived first (call gate and ledger, task value
  `escalation`, `details.escalation` reserve, migrations 00025 and 00026, the admin AI tabs).
- **Outside the repo**: nothing. Operators who set an escalation model should add its prices (the Models section
  lists it) so its calls are not costed as `unknown`.
