## Why

Every pass in Katalog today is **self-reported**. When `bob` finishes his attempt `go-worker-pool-1` at the
kata `alice/go-worker-pool`, his own coding agent (Claude Code, Cursor, whatever he runs, with whatever model
he picked) reads his code, decides whether the three objectives are met, and posts a review of
`reviewerKind` `ai` through `POST /api/v1/submissions/{id}/reviews`. The reviews spec ("Derived trust") shows
such a review as `self_reported`, and the deciding-review rule ("Deciding review") lets it pass the attempt.
Nothing on the platform ever looked at the code. The only other kind of review is a `human` review by
someone who may write the kata (the author, or an admin for platform katas owned by `katalog`), which is
rare and slow.

The reviews spec already **reserves** a third kind, `server_ai`, with trust `trusted`, and rejects it through
the API ("Reviewer kinds", scenario "Reserved kind"). Nothing produces it yet. This change makes the platform
produce it: a **platform review** is a review the Katalog server itself makes, by sending the submitted files
and the kata's objectives to the instance's own language model, judging each check from the answer, and
storing the result as a `server_ai` review. It is C1 `platform-reviews` of
`docs/proposals/ai-backend/changes.html`, wave 2. It builds directly on A1 `ai-provider` (archived as
`openspec/changes/archive/2026-11-28-ai-provider/`), which shipped the provider clients, the `ai_jobs` queue
with its worker, the untrusted-input primitives, the AI settings (including `reviewMode` and the review
quotas) and the monthly budget, but no feature a learner can use.

Why it matters, in one example: `bob`'s agent runs a small local model that happily answers "all objectives
met" for a worker pool whose feeder goroutine leaks on cancellation. Today that becomes a `passed` attempt.
With this change `bob` (or his agent) asks for a platform review; the instance's configured model (say
`anthropic/claude-sonnet-5.5` through OpenRouter) reads `pool.go`, finds that check `clean-cancellation#0`
("After ctx is cancelled, no new job is started and Run returns ctx.Err() or the first job error") is not
satisfied, points at `pool.go` lines 41-52, and the server stores a `server_ai` review with verdict
`needs_work`. `bob`'s own later "passed" self-report on the same submission no longer overrides it, because
the platform review now ranks above it.

The agent-facing half (CLI `katalog review request --ai --wait`, MCP `request_ai_review` and
`wait_for_review`, review files in the attempt clone, skill changes) is the next change, C2
`review-delivery`. This change is the server side and the web page; its HTTP contract is pinned so that C2
can be built from it without touching the api.

## What Changes

- **Two endpoints on a submission** (a submission is one numbered hand-in of a commit, tagged
  `submission/<n>` in the attempt repository):
  - `POST /api/v1/submissions/{id}/ai-review` queues a platform review and answers **202** with the review
    state. Only the learner may request it, only for the attempt's latest submission. A repeated request
    while one is queued or running answers **200** with that job instead of queueing a second one (an agent
    that retries after a timeout does no harm).
  - `GET /api/v1/submissions/{id}/ai-review?wait=0..110` answers with the state (`none`, `queued`,
    `running`, `done`, `failed`), the job, the stored review with its details, the error, the instance's
    review mode, a one-line disclosure and, for the learner, the quota. With `wait` it is a **long-poll**: the
    request stays open until the job finishes or `wait` seconds pass, exactly as
    `GET /api/v1/questionnaires/{id}/result?wait=` does today (`backend/internal/questionnaires/wait.go`).
  - Refusals, each before anything is queued: `409 ai_off` (no provider, or review mode `off`),
    `409 ai_budget_exhausted` (A1's monthly cap reached), `429 ai_quota_daily` (5 per user per 24 h by
    default), `409 ai_quota_submission` (1 per submission by default), `409 not_latest_submission`,
    `422 submission_too_large` (the changed files do not fit the configured input-token limit; refused, never
    truncated), `403 forbidden`, `404 not_found`. **No consent step** (decided 3 in the shaping proposal).
- **Review mode takes effect** (decided 2): A1 stores `reviewMode` `off | on_request | on_submit` (default
  `on_request`); this change gives it meaning. `on_submit` queues a platform review for every submission
  inside `katalog submit`'s transaction; a submission is never refused because the review could not be
  queued.
- **Input read from git, never executed**: the job reads the attempt repository at the submission's commit
  and at the attempted version's commit through the existing internal git endpoints, as bytes. It sends the
  objectives with their checks, the changed files in full with numbered lines, then (while the budget allows)
  the diff, README, TEACHER, the previous submission's deciding review and unchanged starter files. All of it
  goes into nonce fences (`<untrusted path="pool.go" nonce="…">`, A1's `untrusted.Fence`).
- **Output schema, validated, verdict derived by the server**: the model returns per check `satisfied`,
  `reasoning` and `evidence` (path and lines), a summary, recommendations written as hints, a confidence and
  flags. Structural problems go to A1's one repair call. The server then derives everything that matters:
  a satisfied check without valid evidence counts as not satisfied; an objective is met when all its checks
  are; the verdict is `passed` only when every objective is met; a `possible_prompt_injection` flag forces
  `needs_work` with a notice. Low confidence is stored and shown, never used to downgrade (decided 8).
- **Stored as a `server_ai` review** with no reviewing user (shown as reviewer `katalog`, the platform owner),
  a new `details` JSON column holding the per-check results, recommendations, confidence, flags, model label
  and input description. It publishes `review.posted`, notifies the learner with the new type
  `ai_review_ready` (inbox on, email off: the agent is usually waiting already), and does not answer an open
  human review request.
- **Ranking**: the deciding review becomes `human` > `server_ai` > `ai` (decided 1). A platform pass passes
  the attempt; a learner's later self-report cannot override a platform `needs_work` on the same submission;
  a human review overrides both. Self-reported `ai` reviews stay, ranked lowest (decided 9).
- **`passedTrust`** on every attempt: `self_reported`, `trusted` or `reviewer` for a passed attempt, `null`
  otherwise, so clients (and later the deferred scoring proposal) can tell how a pass was earned.
- **Attempt detail** carries each review's `details` and, per submission, `aiReview`: the state of its most
  recent platform review job. C2's `katalog status` and MCP `get_attempt` read exactly this.
- **Web**: on `/attempts/<id>` a platform review card (per-check reasoning and evidence, recommendations,
  confidence, flag notices) rendered as **Markdown without images, raw HTML or followable links**; a
  "Request a platform review" control on the latest submission with the one-line disclosure under it
  (decided 3); "Platform AI reviews are not enabled on this instance" when the mode is `off`; live states
  through `ai.job.updated`.
- **Migration `00024_platform_reviews.sql`**: `reviews.reviewer_id` nullable, `server_ai` allowed,
  `reviews.details` and `reviews.ai_job_id`, `attempts.passed_trust` with a backfill.

## Capabilities

### New Capabilities

- `platform-reviews`: requesting a platform review, quotas, the on-submit mode, the state endpoint with
  long-poll, the input read from git, the output schema with repair, the derived verdict with evidence and
  injection rules, the stored review, failed jobs.

### Modified Capabilities

- `reviews`: "Reviewer kinds" (the server creates `server_ai` reviews without a user, reviewer `katalog`),
  "Objective results" (`details`), "Deciding review" (`human` > `server_ai` > `ai`).
- `attempts`: "Submissions" (on-submit queueing), "Attempt status and progress" (`passedTrust`), "Attempt
  detail" (review `details`, per-submission `aiReview`).
- `web-app`: "Markdown rendering" (platform review text as restricted Markdown) and a new requirement
  "Platform reviews on the attempt page".
- `notifications`: new requirement "Platform review notifications" (`ai_review_ready`).

`review-requests` is unchanged: its "Answering a review request" already says only a `human` review answers a
request. `live-events` is unchanged: A1's `ai.job.updated` and the existing `review.posted` cover every event
this change publishes. `ai-provider` is unchanged in behaviour; the `ai` package gains a few exported read
helpers (design Decision 3).

## Impact

- **Backend**: `backend/internal/attempts/` (new files for the review kind, prompt, validation, endpoints;
  changes to `models.go`, `derive.go`, `recompute.go`, `review.go`, `submit.go`, `views.go`,
  `handlers.go`, `routes.go`); a new pure package `backend/internal/attempts/aireview/` (prompt building,
  schema, diff, consistency rules, derivation: no database); `backend/internal/ai/` (exported helpers
  `Current`, `ReviewsOn`, `ProviderDisplayName`, `Local`, `LatestSubjectJob`, `CountUserJobs`,
  `CountSubjectJobs`, `RunOnce`);
  `backend/internal/repos/tree.go` (exported `Entries` with blob ids and `Blob`, for the diff); `backend/cmd/api/main.go`
  (wiring); migration `backend/migrations/00024_platform_reviews.sql`.
- **Frontend**: `frontend/projects/shared/src/models.ts` (types), `shared/src/markdown.ts`
  (`renderReviewMarkdown`), `www/src/app/pages/attempt/` (card component, request control, live refresh).
- **Not touched**: CLI, MCP and workspace skills (C2), admin app (flagged reviews are visible on the
  attempt page and through the job's stored result; Decision 13), git server, deployment.
- **Outside the repo**: nothing new; A1's provider account and spend limit apply. Operators who leave AI off
  see no change except the disabled note on the attempt page.
- **Cost**: one model call (plus at most one repair) per review; the default quotas cap a user at 5 a day.
- **Rejected alternatives** (design "Rejected alternatives"): running tests in a sandbox, the learner's agent
  as the only reviewer, a tool-using reviewer agent, per-user consent.
