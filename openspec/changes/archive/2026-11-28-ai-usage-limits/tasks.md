All paths are relative to the repository root. Read `design.md` first: Decisions 2–6, 9 and 11 are the contract
the groups share, so [backend] and [frontend] can be built in parallel from it. **Prerequisite**: `kata-checks` is
implemented and archived (migration 00025, `ai_batches`, batch prices, `batch.go`, the admin AI tabs). This is a
**no-testing run**: tests are written so that `go vet ./...` and the Angular build compile them and are **not
run**; such tasks say "write, do not run (no-testing run)" and are marked done with "(written, not run)". Builds
only: `cd backend && go build ./... && go vet ./...`, `docker exec katalog-ui-1 sh -c 'cd /app && npx ng build
admin'` (and `… ng build www` for the shared kit change), `npx openspec validate ai-usage-limits --strict`.

## 1. [backend] Migration, settings, environment

- [x] 1.1 `backend/migrations/00026_ai_usage_limits.sql` exactly as Decision 2 (three `instance_settings` columns, `ai_calls` with indexes, carried-over rows, Down)
- [x] 1.2 `backend/internal/config/ai.go`: `KATALOG_AI_BUDGET_DAILY_USD` (decimal 0.01–1000000 or `none`), `KATALOG_AI_CALLS_PER_MINUTE` (1–600), `KATALOG_AI_CALLS_PER_JOB` (1–100) in `AIEnv`; not requiring `KATALOG_AI_PROVIDER` (Decision 11)
- [x] 1.3 `backend/internal/ai/settings.go`: `Budget.DailyUSD`, `Limits.CallsPerMinute`, `Limits.CallsPerJob`; stored columns in `storedRow`/`selectStored`/`writeSettings`; `fields` history paths; `merge` locks; `Validate` ranges (Decisions 9, 11)
- [x] 1.4 `backend/internal/ai/admin.go` `patchBody`: `budget.dailyUsd` (`optFloat`, null removes), `limits.callsPerMinute`, `limits.callsPerJob`
- [x] 1.5 Tests in `backend/internal/config/ai_test.go` and `backend/internal/ai/settings_test.go` for the three fields, validation and locks (write, do not run (no-testing run)) (written, not run)

## 2. [backend] Provider: usage and the gate interface

- [x] 2.1 `backend/internal/ai/provider/provider.go`: `Usage.Reasoning`, `Usage.Add`; `provider/openai.go` reads `usage.completion_tokens_details.reasoning_tokens` (Decision 3)
- [x] 2.2 `backend/internal/ai/provider/gate.go`: `Outcome`, `CallStart`, `CallEnd`, `Gate`, `Ticket`, `GateError` (Decision 4)
- [x] 2.3 `backend/internal/ai/provider/chain.go`: `Chain.Gate`; `Begin` before each `Complete`; errors ended at once (`error`/`refused`), answers ended after `check` (`ok`/`invalid` with the first violation); a `*GateError` returns at once, no retry, no next model, no breaker; tickets ended with `context.WithoutCancel` on shutdown (Decision 4)
- [x] 2.4 Tests in `provider/chain_test.go` (fake gate: repaired answer → invalid then repair ok; gate refusal stops the chain; breaker untouched) and `provider/provider_test.go` (reasoning tokens) (write, do not run (no-testing run)) (written, not run)

## 3. [backend] Ledger, gate, budget

- [x] 3.1 `backend/internal/ai/ledger.go`: `dbGate` with `Begin` steps 1–6 of Decision 5 (advisory lock `hashtext('katalog.ai_call_gate')`, lease check and extension, call limit, budget unless exempt, rate window over `ai_calls` and `ai_batches` with wait rounds ≤ 5 s up to `MaxWait`, reservation row); `End` (tokens, reported model, per-call cost via `cost()` incl. batch prices, latency, outcome, redacted error) followed by `checkBudget`; `BeginBatch` for submissions (Decision 7)
- [x] 3.2 `backend/internal/ai/budget.go`: `budgetState` (day and month spend from `ai_calls.ended_at`, caps, states, exhausted cap daily-first), `BudgetError{Cap}` matching `ErrBudgetExhausted`; `checkBudget` per cap with the data, keys, link `/admin/ai/usage` and texts of Decision 10; `renderBudget` for `period: day`; remove `monthSpend` from `ai_jobs`
- [x] 3.3 `backend/internal/ai/jobs.go`: `Kind.UsageTask`; `Enqueue` returns `*BudgetError`; job view `calls`
- [x] 3.4 `backend/internal/ai/worker.go`: `runJob` builds the chain with `s.gate(job, kind, opts{false, 120 s})`; job totals from `SUM` over the job's calls; refusals per the table of Decision 6 (fail `ai_call_limit`; re-queue with `tries - 1` and `run_after` for `ai_rate_limited` and Wait-kind budget; fail Fail-kind budget with the cap's message; stop silently on `job_lost`); `pass` skips claiming on a full rate window and uses `budgetState`; claim messages name the cap; `reap` ends abandoned calls (Decision 6)
- [x] 3.5 `backend/internal/ai/batch.go`: submit through `BeginBatch` (jobs at their limit fail with `ai_call_limit`); each result inserted as one call (`batch`, `batch_id`, `started_at` = batch `created_at`, no latency, batch prices); repair calls through the normal gate (Decision 7)
- [x] 3.6 `backend/internal/ai/admin.go` `Test`: insert the running `test` job per model before calling, gate `opts{true, 10 s}`, finish from the ledger; `ai_rate_limited` as a result error (Decision 8). `adminView`: `status.daySpend`, problems `daily_budget_exhausted` / `monthly_budget_exhausted` (Decision 9); `GET /api/v1/admin/ai/overview` `spend`: `dailyCapUsd`, `dailyPercent`, `dailyWarning`, `dailyExhausted`, today/month from `budgetState` (Decision 9)
- [x] 3.7 `backend/internal/katas/katacheck_kind.go`: `UsageTask` returns `dry_run` for trigger `dry_run`
- [x] 3.8 `backend/internal/attempts/aireview_http.go`: `errAIBudget(cap)` texts, failed-review texts for the daily cap and `ai_call_limit` (Decision 10)
- [x] 3.9 Tests in `backend/internal/ai/ledger_test.go`, `budget_test.go`, `worker_test.go` and `backend/internal/attempts/aireview_http_test.go` as Decision 13 lists (write, do not run (no-testing run)) (written, not run)

## 4. [backend] Usage endpoints

- [x] 4.1 `backend/internal/ai/usage.go`: `GET /api/v1/admin/ai/usage` (ranges, buckets, filters, totals, budget, limits, series, breakdown, rounding) and `GET /api/v1/admin/ai/calls` (filters, paging, order, in-flight rows) exactly as Decision 9; `bad_request` for invalid parameters; routes in `routes.go`
- [x] 4.2 Document the three variables next to the other `KATALOG_AI_*` in the api's environment example under `deployment/` (not `docs/development.md`, owner-staged)
- [x] 4.3 Tests in `backend/internal/ai/usage_test.go` (bucket counts per range, filters, 400s, `nextOffset`) (write, do not run (no-testing run)) (written, not run)

## 5. [frontend] Kit and types

- [x] 5.1 `frontend/projects/shared/src/kit/data/stacked-bars.ts`: `format` input for ticks and tooltips; `niceMax` with 1-2-5 steps below 1; the dashboard renders unchanged (Decision 12)
- [x] 5.2 Shared admin API types: settings `budget.dailyUsd`, `limits.callsPerMinute`, `limits.callsPerJob`; `status.daySpend`, the two problems; job `calls`; overview `spend` daily fields; usage and calls responses of Decision 9
- [x] 5.3 `stacked-bars.spec.ts` for fractional scales and `format` (write, do not run (no-testing run)) (written, not run)

## 6. [frontend] Admin AI area

- [x] 6.1 Usage tab `frontend/projects/admin/src/app/pages/ai/usage/` at `/ai/usage` in kata-checks' `kt-subnav` between Overview and Submissions: totals, caps, filter bar in the URL, two stacked-bar charts with the task colours, breakdown table, calls with the numbered pager, refresh on `ai.job.updated` throttled to 5 s (Decision 12)
- [x] 6.2 Overview "money spent" card (from the overview `spend` fields of Decision 9): today against the daily cap with warning and exhausted states, link to Usage
- [x] 6.3 Settings tab Limits: Daily budget (USD), Calls per minute, Calls per job with hints, locks and `invalid_settings` marks; problem texts for `daily_budget_exhausted` and `monthly_budget_exhausted`
- [x] 6.4 Vitest `usage.spec.ts` (filters → query, range → buckets, cap states, pager offset) and specs for the new settings fields (write, do not run (no-testing run)) (written, not run)

## 7. Verify

- [x] 7.1 `cd backend && go build ./... && go vet ./...`; `ng build admin` and `ng build www`; `npx openspec validate ai-usage-limits --strict`
