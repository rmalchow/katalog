All paths are relative to the repository root. Read `design.md` first: Decisions 2, 3, 7, 9–12, 16, 18, 20 and 22
are the contract the three groups share, so [backend], [cli+mcp+skills] and [frontend] can be built in parallel
from it. This is a **no-testing run**: tests are written so that `go vet ./...` (and the Angular build) compiles
them and are **not run**; such tasks say "write, do not run (no-testing run)" and are marked done with "(written,
not run)". Builds only: `cd backend && go build ./... && go vet ./...`, `docker exec katalog-ui-1 sh -c 'cd /app &&
npx ng build www'` and `… ng build admin`, `npx openspec validate kata-checks --strict`. Never edit
`backend/internal/workspaces/core/files/AGENTS.md.tmpl` or `backend/internal/cli/{cmd_auth.go,oauth.go,
oauth_test.go,fakeas_test.go}` (owner-staged).

## 0. Contract changes since the first draft (read first if you started earlier)

- Checked publishing (Decision 11): `kata_versions.state` `pending_check|published|held`, `unchecked`,
  `published_at`, `released_at/by`, `release_note`; latest = highest **published**; first-version visibility
  flip, `kata.version.published` and the search callbacks move to the publish transition; pending/held versions
  visible only to writers and admins (versions list per role, `GET …/versions/{v}` 404 for others).
- Policy `uncheckedPublish` `hold` (default) | `allow` (column `ai_unchecked_publish`, env
  `KATALOG_AI_UNCHECKED_PUBLISH`); not-configured checks publish unchecked; `waitReason` values `checking`,
  `budget_exhausted`, `provider_unavailable`, `check_failed`, `checks_off`; sweep `RunCheckSweep` every 2 min;
  new A1 hook `Kind.Failed`; new helper `CheckReadiness`.
- Renames: outcome `warnings` → `advice`, severity `warning` → `advice`, `counts.warning` → `counts.advice`.
- Findings gain `recommendation` (required for `advice`/`flag`); model schema gains `confidence`; CheckView gains
  `confidence` and `versionState`, loses `cleared`. `kata_checks` loses `cleared_*`; trigger gains `deferred`;
  index `kata_checks_flagged` dropped.
- Batching: publish checks are **never** batched; only `recheck` and `deferred`.
- Removed: `GET /api/v1/admin/kata-checks`, `POST /api/v1/admin/kata-checks/{id}/clear`, the www Quality check
  tab and route `/quality`, error `not_flagged`. Added: `POST /api/v1/admin/katas/{owner}/{name}/versions/
  {version}/release` (409 `not_held`), `GET /api/v1/admin/ai/overview`, `GET /api/v1/admin/ai/submissions`,
  `GET /api/v1/admin/ai/submissions/{kind}/{id}`. Kept: dry-run and reading endpoints, `POST /api/v1/admin/
  kata-checks/recheck`.
- Notifications: `kata_version_checked` (writers, inbox on, email off, events `published`, `held`, `released`,
  `published_unchecked`, link Settings tab) and `kata_check_flagged` (admins who are not writers, inbox and email,
  link `/admin/ai/submissions/kata_check/<id>`).
- Live event `kata.version.updated` `{kata, kataId, version}` to writers and admins; `kata.version.published` now
  fires when a version becomes published.
- CLI: `kata checks` gains `--wait` (with `--version`, exit 1 `version_held`) and lists version states; `--json`
  is `{versions, checks}`.
- Web: findings on the Settings tab (section Checks) and a header notice; admin AI area with tabs Overview,
  Submissions, Settings (History at the bottom of Settings), `/admin/ai/usage` reserved.

## 1. [backend] Migration and AI settings

- [x] 1.1 `backend/migrations/00025_kata_checks.sql` exactly as Decision 2
- [x] 1.2 `backend/internal/config/ai.go`: `AIPrice.BatchInput`, `BatchOutput *float64`; `KATALOG_AI_BATCH_CHECK` and `KATALOG_AI_UNCHECKED_PUBLISH` in `AIEnv` (Decision 12)
- [x] 1.3 `backend/internal/ai/settings.go`: `Settings.Batch{KataCheck}`, `Settings.UncheckedPublish`, stored columns, env merge and `locked`, validation, history fields; `export.go`: `KataChecksOn()`, `CheckReadiness`, `BudgetExhausted`, `TodaySpend` (Decisions 3, 12, 22)
- [x] 1.4 `backend/internal/ai/budget.go` `cost`: `provider.Call.Batch`; provider cost, else batch prices, else regular prices
- [x] 1.5 `backend/internal/ai/jobs.go`/`worker.go`: optional `Kind.Failed(ctx, tx, job, code)` called in every transaction that fails a job (Decision 11)

## 2. [backend] Batched jobs and provider batch clients

- [x] 2.1 `backend/internal/ai/jobs.go`: `EnqueueInput.Batch`, `Kind.Prepare`, `Kind.Finish`, `Prepared`; `Job.Batch`, `Job.BatchID` (Decision 13)
- [x] 2.2 `backend/internal/ai/batch.go`: poll and submit as Decision 13; reaper skips batch jobs; called from `pass` before the single claim
- [x] 2.3 `backend/internal/ai/provider/anthropic_batch.go` (Decision 14)
- [x] 2.4 `backend/internal/ai/provider/openrouter_batch.go` (Decision 15; host `openrouter.ai`, data policy `none` only)
- [x] 2.5 `ai.Service` client builder returns the batch-capable client; admin jobs list shows `batch`
- [x] 2.6 Tests in `backend/internal/ai/batch_test.go`, `settings_test.go`, `worker_test.go` (`Failed` hook), `provider/provider_test.go` (write, do not run (no-testing run)) (written, not run)

## 3. [backend] Kata check kind, pure part

- [x] 3.1 `backend/internal/katas/katacheck/precheck.go`: rules of Decision 4 with severities `flag`/`advice` and a recommendation per rule; masking; hidden-text extracts
- [x] 3.2 `input.go`, `prompt.go` (System text of Decision 5), `schema.go` (with `recommendation`, `confidence`), `validate.go`, `derive.go` (outcome `ok|advice|flagged`) (Decisions 5, 6)
- [x] 3.3 Tests in `backend/internal/katas/katacheck/*_test.go` (write, do not run (no-testing run)) (written, not run)

## 4. [backend] Version states, kind, endpoints

- [x] 4.1 `backend/internal/katas/models.go`/`views.go`: `KataVersion.State`, `Unchecked`, `PublishedAt`, release fields; `VersionItem`/`VersionView` gain `state`, `unchecked`, `check` (writers and admins); `publishedAt` from `published_at`; all public queries filter `state = 'published'`; `Detail.Checked` (Decisions 7, 11)
- [x] 4.2 `katacheck_states.go`: `setVersionState` (latest recomputation, first-version flip, events `kata.version.updated`/`kata.version.published`, `versionsAdded` callbacks), state rule, `waitReason`, release, `RunCheckSweep` (advisory lock, 2 min); `sync.go` indexes and calls `queueVersionChecks` (Decision 11)
- [x] 4.3 `katacheck_kind.go`: `init()` registers kind `kata_check` (Prepare/Finish/Run, Store applies the state rule per row, `Failed` applies the policy) and the types `kata_version_checked`, `kata_check_flagged`; `UseAI`; `cmd/api/main.go` calls `katasSvc.UseAI(aiSvc, hub, cfg.PublicURL)`, `katasSvc.UseReviewItems(attemptsSvc)` and `go katasSvc.RunCheckSweep(runCtx)`
- [x] 4.4 `katacheck_queue.go`: digest, shared results applying the state rule at once (Decision 8)
- [x] 4.5 `katacheck_input.go`: read the commit via `repos.Entries`/`Blob`
- [x] 4.6 `katacheck_http.go`: dry run, list, one check with long-poll (Decisions 9, 10); `katacheck_views.go`: CheckView with `versionState`, check state, disclosure (Decision 7)
- [x] 4.7 `katacheck_admin.go`: overview, submissions list and detail, release, re-check (Decisions 11, 16, 22); `attempts`: implement `katas.ReviewItems` over `ai_jobs` of kind `review` and their reviews
- [x] 4.8 Handlers of other packages that read versions keep working with `state` (start attempt 404 for non-published already holds; search indexing reads `latest_version_id`): verify `attempts/start.go` and `search` queries select published versions only
- [x] 4.9 Tests in `backend/internal/katas/katacheck_test.go`, `sync_test.go`, `attempts` review-items test (write, do not run (no-testing run)) (written, not run)

## 5. [cli+mcp+skills] CLI

- [x] 5.1 `backend/internal/cli/cmd_kata_check.go`: `kata check` as Decision 18 (outcome `advice`, recommendations printed under each finding); `kata checks` with version states, `--version`, `--wait`, `--timeout`, `--limit`, `--json` `{versions, checks}`, exit codes
- [x] 5.2 `backend/internal/cli/fakeapi_test.go`: checks and versions endpoints with scriptable sequences (do not touch `fakeas_test.go`); tests in `backend/internal/cli/kata_check_test.go` (write, do not run (no-testing run)) (written, not run)

## 6. [cli+mcp+skills] MCP

- [x] 6.1 `backend/internal/mcpserver/tools.go`: `get_kata_checks` (reader) with the description of Decision 18 ending in `safety`
- [x] 6.2 `fakeapi_test.go` + `tools_test.go`: nineteen tools, `get_kata_checks` read-only, path and query, `forbidden` tool error (write, do not run (no-testing run)) (written, not run)

## 7. [cli+mcp+skills] Skills

- [x] 7.1 `backend/internal/workspaces/core/skills/katalog-create-kata/SKILL.md.tmpl`: section "Check" before "Publish" and the publish handling (`--wait`, published / held / waiting) of Decision 19
- [x] 7.2 `backend/internal/workspaces/core/skills/katalog-contribute/SKILL.md.tmpl`: check before tagging, wait after tagging, read recommendations and propose fixes for the next version
- [x] 7.3 Append the suggested `AGENTS.md.tmpl` lines of Decision 19 under `## Addition (2026-11-28, change kata-checks): kata checks` to `/tmp/claude-1000/-home-rm-Git-gitlab-rand0m-me-share-katalog/ada9443a-bfc7-4779-9182-839d2f0930c7/scratchpad/questionnaires-agents-md.md` with `cat >> … <<'EOF'` (read it first; never overwrite; do not edit `AGENTS.md.tmpl`)
- [x] 7.4 `backend/internal/workspaces/render_test.go`: assertions of "Kata check guidance" (write, do not run (no-testing run)) (written, not run)

## 8. [frontend] www

- [x] 8.1 `frontend/projects/shared/src/models.ts`: the types of Decision 20
- [x] 8.2 `frontend/projects/www/src/app/pages/kata/kata.ts`/`.html`: version control with state suffixes for writers and admins, header notice per `waitReason`/held, refresh on `kata.version.updated`
- [x] 8.3 `settings.ts`: section Checks (Decision 20) incl. "Check main", disclosure, quota, refusal texts, per-version states, findings with recommendations, dry runs; draft guidance line
- [x] 8.4 `sidebar.ts`: the checked mark
- [x] 8.5 Vitest `kata.spec.ts`, `settings` spec, `sidebar.spec.ts` additions (write, do not run (no-testing run)) (written, not run)

## 9. [frontend] admin AI area

- [x] 9.1 Restructure `frontend/projects/admin/src/app/pages/ai/` (built by ai-provider) into an AI area with `kt-subnav` tabs: routes `ai` (Overview, default), `ai/submissions`, `ai/submissions/:kind/:id`, `ai/settings`; no `ai/usage` route yet (reserved); move A1's form to the Settings tab with the History section at the bottom
- [x] 9.2 Overview tab over `GET /api/v1/admin/ai/overview`: checks waiting with release, money spent (today, month, cap, warning), flagged items, AI status
- [x] 9.3 Submissions tab: kit filter bar (kind, status, flagged only, search, date range) in the query string, numbered pager, re-check latest versions; detail page with findings and recommendations or review results, Release dialog (optional note, confirm), Re-check
- [x] 9.4 Settings tab additions: batch mode, unchecked-publish policy, batch prices per model
- [x] 9.5 Vitest for the tabs, overview, submissions filters and detail, settings additions (write, do not run (no-testing run)) (written, not run)

## 10. [frontend] e2e

- [x] 10.1 `e2e/tests/kata-checks.spec.ts` as Decision 21 (write, do not run (no-testing run)) (written, not run)
- [x] 10.2 `e2e/global-setup.ts` (wired in `playwright.config.ts`): reads the admin AI settings, PATCHes `kataChecks: false` (or `uncheckedPublish: allow` when `kataChecks` is env-locked; locked fields skipped) for the run and saves the previous values; `global-teardown.ts` restores them; `tests/ai-provider.spec.ts` moved to `/admin/ai/settings` (written, not run)

## 11. Verify and gate

- [x] 11.1 `cd backend && go build ./... && go vet ./...`
- [x] 11.2 `ng build www` and `ng build admin` in `katalog-ui-1`
- [x] 11.3 `npx openspec validate kata-checks --strict` exits 0
- [x] 11.4 Handed to the owner (archived in the no-testing run; main thread agreed to the default): confirm the default of Decision 11 item 1 (no kata check configuration → publish unchecked); apply the suggested `AGENTS.md.tmpl` lines from 7.3, then run the test suite
