All paths are relative to the repository root. Read `design.md` first. Builds: `cd backend && go build ./...
&& go vet ./...`, `ng build www` and `ng build admin` in the `katalog-ui-1` container,
`npx openspec validate ai-cleanups --strict`. Never edit the owner-staged files.

## 1. Interrupted jobs (Decisions 1–3)

- [x] 1.1 `backend/internal/ai/provider/provider.go`, `chain.go`: `KindInterrupted` (code `interrupted`, not retried, not counted); the chain classifies a call cut off by the caller's context as interrupted and ends the run
- [x] 1.2 `backend/internal/ai/interrupt.go`: worker lock (`registerWorker`, `releaseWorker`, `checkWorker`), `failOrphans`, `interrupt`, `failInterrupted`; `Kind.InterruptedMessage` in `jobs.go`; `Service` fields in `service.go`
- [x] 1.3 `backend/internal/ai/worker.go`: register at `Run` start, `worker` on claim, `interrupt` on a cancelled run (keep an answer that arrived), orphans in every reaper pass
- [x] 1.4 `backend/cmd/api/main.go`: wait up to 10 s for the AI worker after the server stopped
- [x] 1.5 `backend/internal/attempts/aireview_kind.go`: `interruptedReview`, `reviewInput` with the 2-minute bound and `git_unavailable` / `submission_unreadable`; `aireview_http.go` messages for `interrupted`, `submission_unreadable`, `git_unavailable`
- [x] 1.6 `backend/internal/katas/katacheck_kind.go`: `checkInterrupted` per trigger; `katacheck_views.go` shows its message
- [x] 1.7 Tests: `provider_test.go` `TestChainInterrupted`; `ai/interrupt_test.go` `TestInterruptedOnShutdown`, `TestOrphansFailedAtOnce`; `attempts/aireview_http_test.go` `TestJobErrorMessageInterruptedAndUnreadable`

## 2. Batching removed (Decision 4)

- [x] 2.1 Delete `backend/internal/ai/batch.go`, `batch_test.go`, `provider/anthropic_batch.go`, `provider/openrouter_batch.go`, `provider/batch_test.go`; batch types, `Check`, `CheckResponse`, `Chain.Repair`, `Call.Batch`
- [x] 2.2 `backend/internal/ai`: jobs, worker, ledger (window, `BeginBatch`, `recordBatchCall`), settings, admin, usage, budget, export (`WillBatch`), service
- [x] 2.3 `backend/internal/config/ai.go` (+ test): no `KATALOG_AI_BATCH_CHECK`, no batch prices
- [x] 2.4 `backend/internal/katas`: `preparedCheck` instead of `ai.Prepared`, no `batch` on queue/views/details/re-check answer
- [x] 2.5 `backend/migrations/00029_ai_cleanups.sql` (also `ai_jobs.worker`)
- [x] 2.6 `development/seed/ai-openrouter.sql` without batch prices; `TestNoBatchSettings`
- [x] 2.7 Frontend: `shared/src/models.ts`, admin AI settings/submission/usage pages and specs, www `kata/checks.html`

## 3. CLI and MCP (Decision 5)

- [x] 3.1 `backend/internal/reviewfail` (new) with tests
- [x] 3.2 `backend/internal/cli/cmd_attempt.go`, `cmd_review.go`, `review_test.go`
- [x] 3.3 `backend/internal/mcpserver/tools.go`, `tools_test.go`

## 4. Buttons and spacing (Decision 7)

- [x] 4.1 `backend/internal/oauth/web/consent.html`, `oauth.css`, `authorize_test.go`
- [x] 4.2 `frontend/projects/www/src/app/pages/device/` with `.kit-form-actions.split`
- [x] 4.3 `--section-gap`, `.kit-stack`, `.kit-cards` stretch, `kt-page`, forms of sections; AI tabs use them

## 5. Verify

- [x] 5.1 `go build ./...`, `go vet ./...`, gofmt, `go test` of the touched packages
- [x] 5.2 `ng build www`, `ng build admin`, Vitest of the touched specs
- [x] 5.3 `npx openspec validate ai-cleanups --strict`
