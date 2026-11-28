All paths are relative to the repository root. Read `design.md` first: Decisions 4, 5, 12, 15, 16 and 18
are the contract between backend and frontend, so the [backend] and [frontend] groups can be built in
parallel from it. This run is a **no-testing run**: tests are written so that `go vet ./...` and the
Angular builds compile them, and are **not run**; mark such tasks "(written, not run)". Builds only:
`cd backend && go build ./... && go vet ./...`, `ng build www`, and
`npx openspec validate platform-reviews --strict`.

## 1. [backend] Migration and models

- [x] 1.1 `backend/migrations/00024_platform_reviews.sql`: Decision 2 (reviewer_id nullable, `server_ai` allowed, `details`, `ai_job_id UNIQUE`, the two CHECKs; `attempts.passed_trust` with backfill and CHECK); Down as written
- [x] 1.2 `backend/internal/attempts/models.go`: `Review.ReviewerID *uuid.UUID`, `Review.Details *aireview.Details` (json serializer), `Review.AIJobID *uuid.UUID`; `Attempt.PassedTrust *string`; `rank()` human 3, server_ai 2, ai 1
- [x] 1.3 Adapt every reader of `ReviewerID` (`review.go` insert, `handlers.go` detail handle lookup: `reviewer` = `repos.PlatformOwner` when nil)

## 2. [backend] Helpers in other packages

- [x] 2.1 `backend/internal/ai/`: exported `Current`, `Settings.ReviewsOn`, `Settings.ProviderDisplayName`, `Settings.Local` (renaming the unexported ones, `public()` unchanged in behaviour), `LatestSubjectJob`, `CountUserJobs`, `CountSubjectJobs`, `(*Service).RunOnce` (Decision 3)
- [x] 2.2 `backend/internal/repos/tree.go`: exported `Entry` and `Entries(ctx, repoID, rev)`, `Blob(ctx, repoID, object)` (Decision 7)
- [x] 2.3 Tests for 2.1 (`ReviewsOn` cases, counts by state and window) and 2.2 against the fake git API (write, do not run (no-testing run)) (written, not run)

## 3. [backend] Pure package `backend/internal/attempts/aireview/`

- [x] 3.1 `details.go`: `Details` and its parts exactly as Decision 12 (JSON names, `version` 1)
- [x] 3.2 `input.go`: `Material` (objectives, instruction texts, entries of both commits with a blob reader, previous review) → `Input` with classification, `untrusted.Accept`, `StripInvisible`, numbered lines, required/optional order and `untrusted.Budget`, the `submission_too_large` error carrying needed and allowed tokens, the files list and digest (sha256 over prompt version, both commits and the sent texts)
- [x] 3.3 `diff.go`: Myers line diff, unified format with 3 lines of context and `v<semver>/` / `submission/<n>/` headers, 4 000-line cap
- [x] 3.4 `prompt.go`: `PromptVersion "review/1"`, the System text of Decision 8 with `untrusted.FenceRules`, Stable and Volatile layouts with one nonce per request
- [x] 3.5 `schema.go`: per-request JSON Schema of Decision 9 (objective ids as enum, nullable optionals, no length keywords)
- [x] 3.6 `validate.go`: consistency rules of Decision 10 returning readable violations
- [x] 3.7 `derive.go`: evidence validity, counted checks, met, injection rule, verdict, server flags, notice, summary prefix, recommendation order, `Outcome.Result` summary
- [x] 3.8 Tests: input order and budget refusal, omitted optional parts and `input_truncated`, skip reasons, numbering, invisible findings, previous-review choice; diff and cap; schema enum; each validation rule; derivation with the worked example of Decision 11 (1 of 3 met, `evidence_rejected` for `results.go`), evidence past the last line and on README rejected, injection fixture → `needs_work` with 0 met and notice, low-confidence pass stays `passed` (write, do not run (no-testing run)) (written, not run)

## 4. [backend] The job kind and storing

- [x] 4.1 `attempts/aireview_kind.go`: `init()` registers `ai.Kind{Name: "review", Task: provider.TaskReview, Budget: ai.Fail, Run, Store, EventData}`; `(*Service).UseAI(aiSvc, hub, publicURL)` sets the package-level dependencies
- [x] 4.2 `attempts/aireview_input.go`: load submission, attempt, version, manifest, the nearest earlier deciding review; read both commits through `repos.Entries`/`Blob` into `aireview.Material`
- [x] 4.3 `runReview`: build input (`&ai.JobError{Code: "submission_too_large"}`), request with `MaxOutputTokens` 6000, `call` with `aireview.Validate`, derive; model label from `Current` and `Result.Model`
- [x] 4.4 `storeReview`: Decision 13 steps 1–6 in the finishing transaction; `submission_deleted` when gone
- [x] 4.5 `derive.go`/`recompute.go`: `derive` returns `passedTrust` (highest-ranked passing deciding review, Decision 14); `recompute` writes `passed_trust`
- [x] 4.6 `ai_review_ready` notification type (label, description, inbox on, email off, Render as Decision 13)
- [x] 4.7 `cmd/api/main.go`: `attemptsSvc.UseAI(aiSvc, hub, cfg.PublicURL)` after `hub` and `aiSvc` exist

## 5. [backend] Endpoints, quotas, on-submit, views

- [x] 5.1 `attempts/aireview_quota.go`: daily (rolling 24 h, queued/running/done) and per-submission (done) counts with the "next possible at" time (Decision 6)
- [x] 5.2 `attempts/aireview_http.go`: `POST /api/v1/submissions/{id}/ai-review` with the ordered checks of Decision 4, attempt row lock and re-check, `Enqueue`, `Poke`, 202/200; error codes and messages
- [x] 5.3 `GET /api/v1/submissions/{id}/ai-review?wait=`: the state of Decision 5 (`canRequest`, `quota`, `disclosure`, error messages of Decision 15), long-poll on the hub with 16 waits per user per process and drain handling
- [x] 5.4 `attempts/submit.go`: on-submit queueing in a savepoint (Decision 17), `Poke` after commit
- [x] 5.5 `attempts/views.go` and `handlers.go`: `ReviewView.details`, `SubmissionView.aiReview`, `Item.passedTrust`; `fail` maps the new errors; `routes.go` mounts both endpoints; `disclosure()` (Decision 16)
- [x] 5.6 Tests with PostgreSQL, `provider.Fake` and `RunOnce`: request → stored review with details, `review.posted`, `ai_review_ready` with email off, `input_digest` set, open human request stays open; injection fixture → `needs_work`; repair success; `invalid_output` → failed, no review, not charged; `ai_off` (nil AI, provider off), `forbidden`, `not_latest_submission`, `submission_too_large`, 200 on active job, `ai_quota_daily` with a failed job not counted, `ai_quota_submission`, `ai_budget_exhausted`; wait answered on an event from another goroutine, deadline, bad `wait`, `too_many_waits`; on-submit queued, skipped at quota, submission recorded when enqueue fails; ranking table and `passedTrust` cases in `derive_test.go`; migration constraints (write, do not run (no-testing run)) (written, not run)
- [x] 5.7 `cd backend && go build ./... && go vet ./...`

## 6. [frontend] Types and Markdown

- [x] 6.1 `frontend/projects/shared/src/models.ts`: `ReviewDetails` and parts, `Review.details`, `AiReviewState`, `Submission.aiReview`, `Attempt.passedTrust`, `AiReviewResponse`, `AiReviewQuota` (Decisions 5 and 12)
- [x] 6.2 `shared/src/markdown.ts`: `renderReviewMarkdown` (Decision 18); export from `shared/src/index.ts` (deviation: imported as `@katalog/shared/markdown` like `renderMarkdown`, not re-exported from index.ts, which keeps marked out of the initial bundle)
- [x] 6.3 `shared/src/markdown.spec.ts`: image → alt text and no `img`, raw HTML literal, link and autolink as text, heading as strong paragraph, inline code and emphasis kept (write, do not run (no-testing run)) (written, not run)

## 7. [frontend] Attempt page

- [x] 7.1 `www/src/app/pages/attempt/platform-review.ts/.html`: the card of Decision 18 (header with model label, badges, notices for injection, low confidence, truncated input; summary; objectives with checks, claimed-but-rejected badge, evidence `path:lines`; recommendations by priority)
- [x] 7.2 `attempt.html/.ts`: card for `server_ai` reviews in the reviews list; `kindLabels.server_ai` "Platform AI review"; request control with states, disclosure line and `/legal/ai` link, off note; error texts per code; `passedTrust` prop; refresh on `ai.job.updated` for its attempt
- [x] 7.3 `platform-review.spec.ts` (card content, rejected evidence, notices, order) and `attempt.spec.ts` additions (off note, button and disclosure, queued/running/failed states, error texts, refresh only for its attempt) (write, do not run (no-testing run)) (written, not run)
- [x] 7.4 `e2e/tests/platform-reviews.spec.ts`: AI off → off note, no button, `POST …/ai-review` 409 `ai_off`; `page.route` attempt detail with a fabricated `server_ai` review → card content, no `img`/`a` from review text, no request to `evil.example` (write, do not run (no-testing run)) (written, not run)
- [x] 7.5 `ng build www` in the ui container

## 8. Validation

- [x] 8.1 `npx openspec validate platform-reviews --strict`
