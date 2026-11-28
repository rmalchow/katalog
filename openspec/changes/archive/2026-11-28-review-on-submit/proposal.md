## Why

Since `platform-reviews` (archived as `openspec/changes/archive/2026-11-28-platform-reviews/`) the server can
review a submission itself. A **platform review** is a review the Katalog instance makes with its own
configured language model: it reads the submitted files of e.g. `submission/2` from git (never running them),
judges every **check** of every **objective** of the kata's `katalog.yaml` (e.g. `clean-cancellation#0`:
"After ctx is cancelled, no new job is started …") and stores a review of reviewer kind `server_ai`, trust
`trusted`. When it runs is an instance setting, the **review mode** (`ai_review_mode` in the
`instance_settings` table, `reviewMode` in `GET /api/v1/admin/ai`, `ai.reviews` in `GET /api/v1/instance`):

| mode | what happens when `bob` runs `katalog submit` |
|---|---|
| `off` | nothing; platform reviews do not exist on the instance |
| `on_request` (the default until now) | nothing; `bob` or his agent must run `katalog review request --ai` |
| `on_submit` | the api queues a review job inside the same transaction that records the submission |

The owner decided on 2026-11-28 that **the review should simply happen**: a learner who submits wants to know
whether the objectives are met, and asking for it is a step nobody should have to remember. Three things stand
in the way today:

1. **The default is `on_request`.** A fresh instance, and the dev stack's OpenRouter preset
   (`development/seed/ai-openrouter.sql`), never review on submit.
2. **The clients do not wait.** On an `on_submit` instance `katalog submit` prints "A platform review was
   queued. Wait for it: katalog review wait" and exits; the MCP tool `submit` returns the bare submission and
   says nothing at all. When *no* review is coming, the learner is not told why: "No platform review was
   queued." could mean AI is off, the instance only reviews on request, the 5 reviews of the last 24 hours are
   used, or the instance's AI budget (a USD cap per day or month) is exhausted. The api does not say which.
3. **The web attempt page is easy to misread.** `/attempts/<id>` shows a queued review as a small static icon
   and "Platform review running…" at the *bottom* of the submission card. The owner looked at it and could
   not tell anything was happening. The "Request a platform review" button stays enabled after the
   submission has had its review, so the first thing a learner sees after clicking is the error "Submission 1
   already has its platform review; submit again for a new one." And the learner's own agent's review is
   labelled "AI review by @bob", which sits right above the platform review and is easily taken for it.

## What Changes

Worked example. `bob` finishes his second try at `alice/go-worker-pool` on an instance that now reviews on
submit:

```text
$ katalog submit
Pushing main to origin...
Submitted 3f9ab27 as submission/2 of go-worker-pool-1 (alice/go-worker-pool v1.2.0).
Submissions are reviewed by an AI provider (anthropic/claude-haiku-5.5 via OpenRouter). Details: https://www.katalog.acmealias.org/legal/ai
A platform review of submission/2 is queued. Waiting for it (up to 1m40s; --no-wait skips this)...
Review queued… (0 s)                       ← stderr
Review running… (4 s)                      ← stderr
submission/2 of go-worker-pool-1 (3f9ab27, 2026-11-28 15:40)
Platform review (server_ai, trusted): needs_work, 2 of 3 objectives met, deciding
  [x] bounded-concurrency
  …
Written: .katalog/reviews/2.server_ai.md (and .json)
```

The same submit after `bob` used his 5 reviews of the day:

```text
Submitted 3f9ab27 as submission/2 of go-worker-pool-1 (alice/go-worker-pool v1.2.0).
No platform review is coming: You have used your 5 platform reviews of the last 24 hours; the next one is possible after 15:42 UTC.
Next: review it yourself (katalog review post).
```

- **Default review mode `on_submit`.** Migration `backend/migrations/00028_review_on_submit.sql` changes the
  column default and moves an existing instance from `on_request` to `on_submit` only when no admin ever set
  the mode (no `ai.reviewMode` entry in `instance_settings_history`). The dev seed presets `on_submit`. Quotas
  are unchanged: 1 platform review per submission, 5 per user per day. Off, quota used or budget exhausted:
  nothing is queued, the submission is recorded as usual (already so since `platform-reviews`).
- **One "why" for all clients.** The platform review state (`GET /api/v1/submissions/{id}/ai-review`) gains
  `reason: {code, message}`, and the attempt detail (`GET /api/v1/attempts/{id}`) gains per submission
  `aiReviewAvailability: {canRequest, reason}`. The codes are the refusal codes a request would get
  (`ai_off`, `not_latest_submission`, `ai_quota_submission`, `ai_quota_daily`, `ai_budget_exhausted`) plus
  `on_request` and `not_queued` for "nothing was queued, but you may ask". The job summary in the attempt
  detail also carries `createdAt` and `startedAt` for the elapsed time.
- **CLI.** `katalog submit` waits for a review queued on submit (new flags `--no-wait`, `--timeout`), shows
  progress on stderr, then the review, writing `.katalog/reviews/<n>.server_ai.md` like `katalog review wait`;
  otherwise it prints the reason. `katalog review wait` shows the same progress and gives the reason when
  there is no review. The workspace skill `katalog-submit` is updated to match.
- **MCP.** The `submit` tool takes `wait` (0 to 110 s, default 50), waits like `wait_for_review` and returns
  the state as `aiReview`, its text saying done / not finished / failed / why none. `wait_for_review` gives
  the reason for state `none`.
- **Web attempt page.** A waiting strip at the top of the Objectives section replaces the old line in the
  submission card: "Your submission is being reviewed", Queued/Running with elapsed seconds, "The result
  appears here by itself", a rotating ring and a sliding bar (a static striped bar when reduced motion is
  requested). It turns into the result live, or ends as "Review failed — request again" (also after 10
  minutes without an end), and announces each state change politely. The request button is disabled with
  its reason next to it ("Reviewed by the platform · submit again for a new review"). The agent's review is
  relabelled "Your agent's review (self-reported)" / "@bob's agent review (self-reported)".
- **Objectives progress.** A shared kit component `kt-objectives-progress` shows the bar with a label ("0 of 3
  objectives met", tabular digits, stable width) on the attempt page header and in attempt rows (lists,
  dashboard); with nothing met and nothing reviewed yet a hint ("submit to get a review", "not reviewed yet")
  replaces the empty bar. The kit bar's track gets a stronger outline.
- **e2e safety.** `e2e/global-setup.ts` switches `on_submit` to `on_request` for the run (restored at
  teardown), so the suite's submissions never reach the dev stack's real model.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ai-provider`: "AI settings": review mode default `on_submit`; a mode no admin set follows the default.
- `platform-reviews`: "Platform review state": `canRequest` and `reason`.
- `attempts`: "Attempt detail": job times and `aiReviewAvailability` per submission.
- `cli`: "Submitting" waits for a review queued on submit; "Waiting for and showing platform reviews" shows
  progress and the reason.
- `mcp`: "Tools": `submit` waits and returns `aiReview`; `wait_for_review` gives the reason.
- `web-app`: "Platform reviews on the attempt page": waiting strip, disabled request control with reason,
  relabelled agent review; new "Objectives progress".

## Impact

- Backend: `backend/internal/attempts/{aireview_http.go,views.go,handlers.go}`, migration `00028`,
  `backend/internal/cli/{cmd_attempt.go,cmd_review.go,cmd_kata_lifecycle.go}`,
  `backend/internal/mcpserver/tools.go`, the `katalog-submit` skill template (marks workspaces outdated).
- Frontend: `frontend/projects/shared/src/models.ts`, `frontend/projects/www/src/app/pages/attempt/`
  (new `review-waiting.ts`), `frontend/projects/shared/src/kit/core/{objectives-progress.ts,progress.ts}`,
  `frontend/projects/www/src/app/lists/attempt-row.ts`, the kit page.
- Dev: `development/seed/ai-openrouter.sql`, `e2e/global-setup.ts`.
- Cost: on an instance with a provider configured, every submission now costs one model call chain (bounded
  by the unchanged quotas and the budget caps).
