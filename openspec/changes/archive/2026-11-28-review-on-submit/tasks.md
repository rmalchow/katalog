All paths are relative to the repository root. Read `design.md` first. Builds: `cd backend && go build ./...
&& go vet ./...`, `ng build www` and `ng build admin` in the `katalog-ui-1` container,
`npx openspec validate review-on-submit --strict`. Tests that need `KATALOG_TEST_DATABASE_URL` are written and
run at the batch end. Never edit the owner-staged files.

## 1. Default review mode

- [x] 1.1 `backend/migrations/00028_review_on_submit.sql`: column default `on_submit`; move `on_request` without an `ai.reviewMode` history entry; Down restores the default only (Decision 1)
- [x] 1.2 `development/seed/ai-openrouter.sql`: `ai_review_mode = 'on_submit'`
- [x] 1.3 `backend/internal/ai/admin_test.go`: fresh instance reads `reviewMode` `on_submit`

## 2. API: reason and availability

- [x] 2.1 `backend/internal/attempts/aireview_http.go`: `AIReviewReason`, `reason` on `AIReviewResponse`; `reviewGate` with lazy budget and `availability` in `RequestAIReview`'s order (Decision 3); `aiReviewState` uses it
- [x] 2.2 `backend/internal/attempts/views.go`, `handlers.go`: `aiReview.createdAt`/`startedAt`, `aiReviewAvailability` per submission in the attempt detail
- [x] 2.3 `backend/internal/attempts/aireview_test.go`: reasons `ai_quota_daily`, `ai_budget_exhausted`, `on_request`, null while queued (written; DB tests run at batch end)

## 3. CLI

- [x] 3.1 `backend/internal/cli/cmd_review.go`: `aiReviewState.Reason`; `waitAIReview` split into `pollAIReview` (10 s rounds while queued, `reviewProgress` on stderr) and `reportAIReview` (reason for `none`); `doneAIReview` shared (Decision 4)
- [x] 3.2 `backend/internal/cli/cmd_attempt.go`: `submit --no-wait --timeout`, waits for a queued/running review, outcomes exit 0, `--json` `aiReview`/`reviewFiles`; `submitNext` by state and reason
- [x] 3.3 `backend/internal/cli/cmd_kata_lifecycle.go`: `isTerminal` accepts writers
- [x] 3.4 `backend/internal/cli/review_test.go`: `TestSubmitNext` per state/reason; submit waits queued → running → done with rounds `wait=0`, `wait=10`, `wait=50` and progress on stderr; `--no-wait`

## 4. MCP

- [x] 4.1 `backend/internal/mcpserver/tools.go`: `submit` with `wait`, `aiReview`, `submitNote`; `wait_for_review` note gives the reason (Decision 5)
- [x] 4.2 `backend/internal/mcpserver/tools_test.go`: `TestSubmitWaitsForReview` (done, still running, quota used); submit removed from the one-request table

## 5. Skill

- [x] 5.1 `backend/internal/workspaces/core/skills/katalog-submit/SKILL.md.tmpl`: step 5 for the waiting submit (Decision 6)

## 6. Web attempt page

- [x] 6.1 `frontend/projects/shared/src/models.ts`: `AiReviewReason`, `AiReviewAvailability`, job times, `reason`
- [x] 6.2 `frontend/projects/www/src/app/pages/attempt/review-waiting.ts`: the strip, reduced-motion variant, polite announcements (Decision 7)
- [x] 6.3 `attempt.ts`/`attempt.html`/`attempt.scss`: strip over the Objectives section, ticking/polling while pending, 10-minute cutoff, old lines removed; request button with `disabledReason` and visible reason; agent review label (Decision 8)
- [x] 6.4 `attempt.spec.ts`: strip states and placement, timeout, live done, disabled button with reasons, labels

- [x] 6.5 `frontend/projects/shared/src/kit/core/objectives-progress.ts` (+ export), stronger `kt-progress` track; used in the attempt header and `lists/attempt-row.ts`; kit page example; tests in `rows.spec.ts`, `attempts.spec.ts`, `attempt.spec.ts` (Decision 10)

## 7. Dev and e2e

- [x] 7.1 `e2e/global-setup.ts`: `on_submit` → `on_request` for the run, restored at teardown (Decision 9)

## 8. Verify and archive

- [x] 8.1 `go build ./... && go vet ./...`; `go test` of `internal/cli`, `internal/mcpserver`; `ng build www`, `ng build admin`; attempt page unit tests
- [x] 8.2 `npx openspec validate review-on-submit --strict`, archive, validate `--strict` again
