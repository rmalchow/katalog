Prerequisite: `kata-checks` and then `ai-usage-limits` are implemented and archived (call gate, `ai_calls` with
task `escalation`, `details.escalation` reserve, migrations 00025 and 00026, the admin AI tabs). Before starting,
check that each MODIFIED block of this change's deltas still starts from the archived text (design.md, "Where the
MODIFIED texts come from").

No-testing run: test tasks are **written, not run**; they must compile under `go vet ./...` and the Angular build.
Mark them done as "(written, not run)".

## 1. [backend] Settings, environment, migration

- [x] 1.1 `backend/migrations/00027_review_escalation.sql`: `ai_escalate_review`, `ai_escalate_check` (text, default `''`, length ≤ 200), Down drops them (Decision 2)
- [x] 1.2 `ai/settings.go`: `Settings.Escalation{Review, KataCheck string}` (`json:"escalation"`), `escalation(task)`, normalisation (`null` → `""`), `fields` entries `escalation.review` / `escalation.kataCheck` (history `ai.escalation.*`), row columns, PATCH merge per key, validation as one model-list entry or empty (path names)
- [x] 1.3 `config/ai.go`: `KATALOG_AI_ESCALATE_REVIEW`, `KATALOG_AI_ESCALATE_CHECK` (model id or `none` = locked off; a model id requires `KATALOG_AI_PROVIDER`); `merge` locks the fields; deployment env example lists both next to the other `KATALOG_AI_*`
- [x] 1.4 Tests: `ai/settings_test.go`, `config/ai_test.go` — fields, merge, `null`/`""`, validation, history, env lock, `none`, provider requirement (written, not run)

## 2. [backend] Escalation in the worker

- [x] 2.1 `ai/provider/chain.go`: `Result.Requested` (configured model of the used answer), `Result.Escalation *Escalation{FromModel, FromConfidence, Model}`, `Confidence(raw) string`; the chain passes `CallStart.Escalation` for an escalation chain (Decision 4)
- [x] 2.2 `ai/provider/gate.go` + `ai/ledger.go`: `CallStart.Escalation` → task `escalation` (repair stays `repair`); gate option `NoWait` refuses `ai_rate_limited` at once when the window is full (Decision 5)
- [x] 2.3 `ai/jobs.go`: `Kind.Escalates func(Job) bool` (doc: the answer must have a top-level `confidence`)
- [x] 2.4 `ai/worker.go` `runJob` caller: after a valid answer, escalate once when `Escalates`, setting set, confidence `low`, escalation model ≠ `Result.Requested`, no earlier `escalation` call of the job (`escalatedBefore`), breaker closed; on any escalation error except `job_lost` return the first result and log `ai: escalation skipped` with the code; set `Result.Escalation` on success (Decisions 4–6)
- [x] 2.5 `ai/admin.go`: Test connection also sends to each distinct escalation model (Decision 9)
- [x] 2.6 Tests: `ai/provider/chain_test.go` (`Requested`, `Escalation` flag, `Confidence`), `ai/worker_test.go` (every row of Decision 5's table, re-run guard, `Escalates` false, ledger tasks and job totals), `ai/admin_test.go` (written, not run)

## 3. [backend] Kinds and views

- [x] 3.1 `attempts/aireview/details.go`: `Details.Escalation *Escalation` (`fromModel`, `fromConfidence`, `model`); `attempts/aireview_kind.go`: `Escalates` always true; `runReview` copies `res.Escalation` into the details (Decision 7)
- [x] 3.2 `katas/katacheck/derive.go`: `Details.Escalation *Escalation` (was `any`); `katas/katacheck_kind.go`: `Escalates` true for triggers `publish` and `dry_run` only; `Finish` copies `res.Escalation`; `katas/katacheck_views.go`: CheckView `escalation` (Decisions 3, 7)
- [x] 3.3 Tests: `attempts/aireview_test.go` (escalated and skipped details), kata check tests (publish escalated → state rule on the escalated outcome; dry run escalates; `deferred`/`recheck` never, also as single-request fallback; view field; shared result copies escalation) (written, not run)
- [x] 3.4 Build: `cd backend && go build ./... && go vet ./...`

## 4. [frontend] Shared types, www, admin

- [x] 4.1 `shared/src/models.ts`: `AiEscalation`, `escalation` on the platform review details and on `KataCheck`, `AdminAiSettings.escalation {review, kataCheck}`
- [x] 4.2 www `pages/attempt/platform-review.*`: escalated notice (`data-testid="escalated"`, text of Decision 9); low-confidence notice only for a stored `low`
- [x] 4.3 www `pages/kata/checks.*`: "Escalated from … (confidence low) to …" line per escalated check (`data-testid="check-escalated"`)
- [x] 4.4 admin `pages/ai/` Settings tab: the two escalation inputs under the model lists with hints and locks; price rows include escalation models; only changed fields sent
- [x] 4.5 admin submissions detail: "Escalation" row for kata checks and reviews ("Not escalated" otherwise)
- [x] 4.6 Vitest: card notice and hidden low-confidence notice; checks line; settings fields and price rows; detail row (written, not run)
- [x] 4.7 Build: `ng build www` and `ng build admin` in the ui container

## 5. [cli+mcp] Output and descriptions

- [x] 5.1 `cli/cmd_review.go`: `reviewDetails.Escalation`; `printPlatformReview` meta line "escalated from <fromModel> (confidence <fromConfidence>)"
- [x] 5.2 `cli/reviewfiles.go`: "- Escalated: from … (confidence …) to …" after the Confidence line
- [x] 5.3 `cli/cmd_kata_check.go`: outcome line of `kata check` and `kata checks` names the escalation
- [x] 5.4 `mcpserver/tools.go`: the escalation sentence in the descriptions of `get_attempt`, `wait_for_review`, `get_kata_checks` (before `safety`)
- [x] 5.5 Tests: CLI review output and file with/without escalation, kata check line; MCP descriptions contain the sentence (write, do not run (no-testing run)) — (written, not run)
- [x] 5.6 Build: `cd backend && go build ./... && go vet ./...`

## 6. Spec

- [x] 6.1 `npx openspec validate review-escalation --strict`
