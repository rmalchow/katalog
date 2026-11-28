## Why

Katalog has two kinds of reviews a person can see on an attempt page today (reviews spec "Reviewer
kinds"): an **AI review** (`reviewerKind` `ai`), posted by the learner's own agent after it checked the
work against the kata's objectives, shown as "self-reported"; and a **human review** (`human`), posted by
someone who may write the kata (its owner, or an admin for a platform kata), which outranks AI reviews and
so **decides** the submission (reviews spec "Deciding review": the decisive review sets the attempt's
status and progress).

Authors can already post human reviews: the attempt page `/attempts/<id>` shows them a review form per
submission. But **nobody can ask for one**. `bob`, who finished `alice/go-worker-pool` and wants to know
whether his cancellation handling is idiomatic, has no way to tell `alice`; and `alice` has no list of
attempts that want her attention. She would have to open every attempt at her katas and guess.

This change adds **review requests**: the learner asks the kata's writers for a human review of their
latest submission, from the web, the CLI or their agent (MCP). The writers learn about it through the
inbox and email that `notifications` (S3) built, find every waiting request on the kata's new **Reviews**
tab and in `katalog review requests`, and answer by posting a human review as today. It is S4 of
`docs/proposals/kata-sections/changes.html`. Settled by the owner: requests are answered by the kata's
writers only, for now; one row of tabs (Reviews joins it); the split order puts this change after
`notifications` because it uses its inbox and email.

## What Changes

- **Table `review_requests`** (migration `backend/migrations/00015_review_requests.sql`): the submission,
  attempt and kata it concerns, the requesting learner, an optional plain-text message (≤ 2000
  characters), a **state** (`open` → `answered` or `withdrawn`), creation and closing time, and the
  answering review.
- **Rules**: only the attempt's learner requests; only the attempt's **latest** submission; one open request
  per submission (asking again returns the existing one); a request on a later submission withdraws the
  open one on an earlier submission; a submission that already has a human review cannot be requested
  (`already_reviewed`); a request nobody else could answer is refused (`no_reviewer`). A human review on
  the submission **answers** the request.
- **Endpoints**: `POST /api/v1/submissions/{id}/review-requests`, `DELETE /api/v1/review-requests/{id}`
  (withdraw), `GET /api/v1/katas/{owner}/{name}/review-requests?state=open|answered|withdrawn|all`
  (readable by anyone signed in who may read the kata, like attempts), `GET /api/v1/review-requests?for=me`
  (open requests at every kata the user may write). The attempt detail carries each submission's
  `reviewRequest`; the kata's `stats` gains `openReviewRequests`.
- **Notifications** (types registered with `notifications`): `review_requested` to the writers (inbox and
  email on by default), `review_posted` to the learner when any human review is posted on their submission
  (inbox and email on), `request_withdrawn` to the writers when the learner withdraws (inbox on, email off).
- **Live events** `review.requested` and `review.request.withdrawn`; answering rides on the existing
  `review.posted`.
- **Web**: the kata page's **Reviews** tab (`/katas/<owner>/<name>/reviews`, "Reviews (3)"), the first tab
  that is not versioned, so the version picker is disabled there (`kata-page-layout`); the open-requests
  count in the Stats card; on the attempt page a "Request a human review" control with an optional message,
  the request's state per submission and "Withdraw".
- **Kata page, two owner additions (2026-11-28)** that ride along because they touch the same page frame:
  - **Summary section.** The kata's one-line summary (the manifest's `summary` field, e.g. "Process a batch of
    jobs with a fixed number of goroutines, …" for `go-worker-pool`) becomes its own "Summary" section on the
    Overview tab, with a heading like "Instructions" and "Objectives", instead of the plain paragraph
    `kata-page-layout` put there. The test id `summary` stays.
  - **Drafts get the full layout.** A **draft** is a kata with no published version yet (no `v*` tag
    pushed), visible only to the users who may write it. Today its page shows no tab row; from now on it
    shows the same tab row (Overview | Files | Reviews) and sidebar (Stats, About) as a published kata.
    Overview, which has no version to show for a draft, holds the "Publish this draft" guidance (clone,
    then `git tag v1.0.0 && git push origin v1.0.0`); the page still opens on Files. The Reviews tab is
    always offered to writers, even when there are no requests, with an empty state. This supersedes
    `kata-page-layout`'s choice to hide the tab row on drafts (design Decision 12).
- **CLI**: `katalog review request [<attempt>] [--message …]`, `katalog review requests [--kata
  <owner>/<name>]`.
- **MCP**: tool `request_human_review` (learner side). There is still no MCP tool to post human reviews
  (mcp spec "AI reviews only").
- **Workspace guides**: `AGENTS.md` and the `katalog-review` skill tell the agent it may offer a human
  review after its own AI review or when the learner wants a second opinion, and must ask the learner
  first, because a human review costs the author's time.

## Capabilities

### New Capabilities

- `review-requests`: requesting, withdrawing and answering, the kata queue and the author's list, the
  request on attempt submissions, the open count on kata stats, and the three notification types.

### Modified Capabilities

- `live-events`: ADDED "Review request events".
- `web-app`: ADDED "Kata reviews tab" and "Review requests on the attempt page"; MODIFIED "Kata page"
  (Summary section; draft Overview holds the publish guidance, draft has tabs and sidebar) and "Kata page
  layout" (for drafts and published katas alike).
- `cli`: ADDED "Review requests"; MODIFIED "Command-line client" (two commands).
- `mcp`: MODIFIED "Tools" (`request_human_review`, ten tools).
- `workspaces`: ADDED "Human review guidance".

## Impact

- Backend: `backend/migrations/00015_review_requests.sql`; `backend/internal/attempts/` (new
  `requests.go` with the service and handlers, `routes.go`, `review.go` answers the request in the review
  transaction and notifies `review_posted`, `views.go` `SubmissionView.ReviewRequest`); `backend/internal/katas/`
  (`stats.openReviewRequests`, by SQL); `backend/internal/cli/cmd_review.go`;
  `backend/internal/mcpserver/tools.go`; `backend/internal/workspaces/core/files/AGENTS.md.tmpl` and
  `core/skills/katalog-review/SKILL.md.tmpl` (a template change marks existing workspaces outdated).
- Frontend: `pages/kata/reviews.ts` (new tab, empty state), `kata.ts` (tab list), `sidebar.ts` (count),
  `pages/attempt/attempt.html|ts` (control, state, withdraw); `pages/kata/overview.html` (Summary section,
  draft publish guidance), `kata.html` (tab row on drafts, guidance leaves the shared content column).
- E2E: the Playwright suite in `e2e/tests/` (Summary section; draft page with tabs, sidebar, empty
  Reviews tab and publish guidance).
- Specs: new `review-requests`; `live-events`, `web-app`, `cli`, `mcp`, `workspaces`. Overlaps with drafts:
  `mcp` "Tools" is also MODIFIED by `questionnaires`; `cli` "Command-line client" also by `kata-stars`,
  `cli-self-update` and `kata-export`; the attempt page is also changed by `questionnaires` (which MODIFIES
  "Attempt page"; this change ADDS a separate requirement).
