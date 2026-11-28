## Context

- **Attempts, submissions, reviews** live in `backend/internal/attempts/` and
  `backend/migrations/00007_attempts.sql`: an attempt (`attempts`, id = its repository's id, `kata_id`,
  version) has numbered submissions (`submissions`, `submission/1`, `submission/2`, … as protected git tags)
  and each submission any number of immutable reviews (`reviews`, `reviewer_kind` `ai` | `human` |
  `server_ai`). `PostReview` (`attempts/review.go`) records a review and recomputes the attempt's status in
  one transaction, then publishes `review.posted` to the learner and the kata's writers
  (`attempts/events.go`, `katas.Writers`).
- **Who may post a human review**: users who may write the kata's repository, never the learner (reviews
  spec "Reviewer kinds"). For a user's kata that is the owner; for a platform kata (owner `katalog`) every
  active admin. This change keeps that rule: "who answers" is exactly "who may post a human review".
- **Attempt detail is public to signed-in users** (attempts spec "Attempt detail": "There SHALL be no
  spoiler protection"); the kata queue follows that.
- **After S1–S3**: the kata page has a tab row with versioned/non-versioned tabs and a Stats card
  (`kata-page-layout`); `notifications.Register` / `notifications.Notify` exist with inbox and email
  (`notifications`).

## Goals / Non-Goals

**Goals:**
- A learner can ask, from any of the three clients, with one call.
- An author sees every waiting request in one place (Reviews tab per kata, `?for=me` and the inbox across
  katas) and is told by email by default.
- Answering needs nothing new: the existing human review form answers the request.

**Non-Goals:**
- Reviewers other than the kata's writers (settled: "writers only, for now"; opening reviewing up is a later
  proposal).
- Writers declining a request, or assigning it among several writers.
- Posting human reviews through MCP.
- A Discussion tab.

## Decisions

### 1. A new capability `review-requests`, code in the `attempts` package

A request has its own lifecycle (open → answered/withdrawn), endpoints and notification types, so it gets
its own spec rather than more requirements in `reviews`, whose requirements are about what a review *is*
(kinds, verdicts, deciding review). "Answering" is stated from the request's side ("a human review on the
submission answers it"), so `reviews` stays unmodified.

The code lives in `backend/internal/attempts/` (`requests.go`) because it needs the attempt's
submission order, its learner and the review transaction; a separate package would import `attempts` and
`attempts` would need it back in `PostReview`. *Rejected: package `reviewrequests`* (import cycle, or a
callback hook in `PostReview` just to avoid one file).

### 2. Table

```sql
CREATE TABLE review_requests (
    id            uuid        PRIMARY KEY,                     -- UUIDv7
    submission_id uuid        NOT NULL REFERENCES submissions (id) ON DELETE CASCADE,
    attempt_id    uuid        NOT NULL REFERENCES attempts (id) ON DELETE CASCADE,
    kata_id       uuid        NOT NULL REFERENCES katas (id) ON DELETE CASCADE,
    requester_id  uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    message       text        NOT NULL DEFAULT '' CHECK (char_length(message) <= 2000),
    state         text        NOT NULL CHECK (state IN ('open','answered','withdrawn')),
    answer_review_id uuid     REFERENCES reviews (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL,
    closed_at     timestamptz
);
CREATE UNIQUE INDEX review_requests_one_open ON review_requests (submission_id) WHERE state = 'open';
CREATE INDEX review_requests_kata ON review_requests (kata_id, state, id DESC);
```

`kata_id` and `attempt_id` are copies (derivable through the submission) so the kata queue and the
`for=me` list are single-table index scans. The partial unique index enforces "one open request per
submission" even under two concurrent POSTs: the second `INSERT` fails with a unique violation and the
handler answers it as "requested twice" (200 with the existing row).

### 3. The request rules, with a walkthrough

`bob` works on `go-worker-pool-1` at `alice/go-worker-pool`:

| Step | Action | Result |
|------|--------|--------|
| 1 | `bob` submits `submission/1`; his agent posts an AI review `needs_work` | — |
| 2 | `bob` runs `katalog review request --message "Is the feeder leak real?"` | request R1 on `submission/1`, `open`, 201; `alice` gets `review_requested` (inbox + email) |
| 3 | same command again | 200, R1 unchanged; no second notification |
| 4 | `bob` fixes the leak, submits `submission/2`, requests again | R1 → `withdrawn` (closed now), R2 on `submission/2` `open`; `alice` gets `review_requested` for R2, **no** `request_withdrawn` for R1 |
| 5 | `bob` tries to request on `submission/1` | 409 `not_latest_submission` |
| 6 | `alice` posts a human review `passed` on `submission/2` | R2 → `answered`, `answer_review_id` set; attempt `passed`; `bob` gets `review_posted` |
| 7 | `bob` requests again on `submission/2` | 409 `already_reviewed` |

Why each rule:

- **Latest submission only.** An author reviewing `submission/1` while `submission/2` exists reviews stale
  work. *Rejected: any submission* (wasted author time).
- **One open per submission, idempotent.** A double click or an agent retry must not create two requests
  or two emails.
- **A later request withdraws the earlier one** (proposal). The learner has moved on; the author should
  see one request per attempt, not a stack. The automatic withdrawal sends **no** `request_withdrawn`: the
  new `review_requested` already says what happened, and two notifications for one action is noise.
- **`already_reviewed`.** A human review already decides the submission (it outranks AI); asking again on
  the same submission asks the author to repeat herself. The learner resubmits instead. *Rejected:
  allowing it* (it is easy to re-ask by mistake from the CLI).
- **`no_reviewer`.** When `alice` takes her own kata, the only writer is herself and she may not review
  her own submission; the request could never be answered. Checked as "no active user other than the
  learner in `katas.Writers`". For a platform kata taken by an admin, the other admins can answer.
- **Withdraw: the learner only, only while `open`** (`request_closed` otherwise). Withdraw is offered in
  the web only; the CLI and MCP do not get a withdraw command (the learner rarely needs it from a
  terminal, and an agent should not retract something the learner asked for). *Rejected: `katalog review
  withdraw`* — easy to add later if asked.
- **New submission without a new request** leaves an open request on the older submission open. The
  author can still answer it; `not_latest_submission` only guards creation. *Rejected: auto-withdraw on
  every submission* (an agent's routine resubmit would silently drop the learner's request).

### 4. Endpoints and shapes

```
POST   /api/v1/submissions/{id}/review-requests   {"message":"Is the feeder leak real?"}
       → 201 (or 200 existing) {
           "id":"0193f2…", "state":"open", "message":"Is the feeder leak real?",
           "createdAt":"2026-11-28T09:00:00Z", "closedAt":null,
           "learner":"bob", "attempt":{"id":"0193d1…","name":"go-worker-pool-1"},
           "submission":{"id":"e2a1…","number":1},
           "kata":{"owner":"alice","name":"go-worker-pool","title":"Worker pool with channels"} }
DELETE /api/v1/review-requests/{id}                → 200 the request, state "withdrawn"
GET    /api/v1/katas/alice/go-worker-pool/review-requests?state=open&limit=50&after=<id>
       → {"items":[…], "next":null}
GET    /api/v1/review-requests?for=me              → {"items":[…], "next":null}
```

`DELETE` is on a top-level path because the client holding a request id (the web, from the attempt detail)
should not need its submission id too. *Rejected: `DELETE /api/v1/submissions/{id}/review-requests/{rid}`*
(the proposal wrote "…/review-requests/{id}"; nested gains nothing).

`?for=me` is a required parameter rather than the default so that the bare `GET /api/v1/review-requests`
stays free for a later admin-wide listing; any other value is 400.

The **kata queue** is readable by every signed-in user who may read the kata (proposal: "the queue is
public like attempts are"). Consequence: the message is visible to them too; the web says so next to the
message field. Private katas: non-writers get 404, as for every kata endpoint.

The **attempt detail** gains per submission `"reviewRequest": {id, state, message, createdAt, closedAt}`
(most recent request of that submission, or `null`), so the attempt page needs no extra request.

**Kata stats** gain `openReviewRequests` (`SELECT count(*) … WHERE kata_id = ? AND state = 'open'`),
public like the other stats: a count says nothing about anyone.

### 5. Answering inside `PostReview`

In `PostReview`'s transaction, after inserting a `human` review:

```sql
UPDATE review_requests SET state='answered', closed_at=now(), answer_review_id=$review
 WHERE submission_id=$sub AND state='open';
```

Same transaction, so the request is never "answered" by a review that rolled back. AI reviews do not
answer (`bob`'s own agent cannot close his request to `alice`).

### 6. Notifications

Registered with `notifications.Register`:

| Type | When | To | Inbox | Email | Text (example) |
|------|------|----|-------|-------|----------------|
| `review_requested` | a request is opened | the kata's writers | on | on | "@bob asks for a review of submission 2 of go-worker-pool-1" + message |
| `review_posted` | a `human` review is posted on a submission | its learner | on | on | "@alice reviewed submission 2: passed" |
| `request_withdrawn` | the learner withdraws | the kata's writers | on | off | "@bob withdrew his review request on go-worker-pool-1" |

All link to `/attempts/<id>#submission-2`. `review_posted` fires for any human review, requested or
not: a learner wants to know about a human verdict either way, and it is a review event, not a request
event; it lives in this change because the owner's split listed it here and because before this change
human reviews arrive mostly unasked. The message is stored in the notification's `data` snapshot,
truncated to 300 characters for the inbox text and email (the full message is on the attempt page).
`Notify` already drops the actor, so a platform-kata admin who requests gets no notification of his own
request.

### 7. Live events

`review.requested` and `review.request.withdrawn` (explicit or automatic), to the learner and the kata's
writers, data `{"reviewRequest","attempt","submission","kata"}`. ADDED as a requirement of its own in
`live-events`, not by MODIFYING "Event types and recipients" (also modified by the draft
`questionnaires`). Answered needs no event: the answering review's `review.posted` already makes the
attempt page and the Reviews tab refetch. (`notification.created` is separate: it refreshes the inbox,
not the attempt page.)

*Rejected: one event `review.request.updated` for every transition.* The proposal named
`review.requested`; withdrawal gets its own name for symmetry with that.

### 8. Web

**Reviews tab** (`pages/kata/reviews.ts`, route `katas/:owner/:name/reviews`), registered in the tab list
with `versioned: false`, label "Reviews (3)" from `stats.openReviewRequests`:

```
Overview | Files | Reviews (3)                   [v1.0.0 ▾ disabled: "Reviews cover every version"]
Open
  @bob   go-worker-pool-1 · submission 2 · 2 h ago   "Is the feeder leak real?"     → /attempts/…
  @dave  go-worker-pool-3 · submission 1 · 1 d ago
Answered
  @carol go-worker-pool-2 · submission 4 · answered 3 d ago
[Load more]
```

Two requests: `state=open` and `state=answered` (withdrawn ones are not shown; they are noise to readers).
The Stats card adds "3 open review requests" linking to the tab.

**Attempt page** (`pages/attempt/`): for the learner, on the latest submission without an open request and
without a human review: a disclosure "Request a human review" with a message textarea (counter 2000) and
the note "Your request and message are visible to signed-in users". Each submission with a request shows
a state line: "Review requested 2 h ago · Withdraw" / "Answered by @alice" / "Withdrawn". For writers,
an open request's message is shown above that submission's existing human review form. When the kata has
no other writer (`no_reviewer` would answer), the control is not offered: the attempt detail's kata
gains `humanReviewers: true|false` (an active writer other than the learner exists, from `katas.Writers`).
*Rejected: offering the control and showing the 409* (a control that cannot work).

Refresh: both pages refetch on `review.requested`, `review.request.withdrawn`, `review.posted` for their
kata/attempt, through the existing live-updates service.

### 9. CLI

- `katalog review request [<attempt>] [--message …]`: attempt from the argument or the current folder
  (cli spec "Attempt references"); reads the attempt, takes its latest submission, posts. No submission →
  exit 1 "submit first" (as `review post`). Output: `Requested a human review of submission/2 of
  go-worker-pool-1. The kata's authors were notified.` Exit codes per cli "Exit codes" (409 → 1).
- `katalog review requests [--kata <owner>/<name>]`: without `--kata`, `GET /api/v1/review-requests?for=me`;
  with it, the kata's open queue. Table: kata, learner, attempt, submission, age, message (truncated to one
  line).

### 10. MCP

`request_human_review {submission: uuid, message?: string}` → `POST /api/v1/submissions/{id}/review-requests`.
Not read-only. Its description: "Ask the kata's authors for a human review of the learner's latest
submission. A human review costs the author's time: call this only after the learner explicitly agreed,
typically after your own AI review or when the learner wants a second opinion." The submission id comes
from `get_attempt`. `submission` is validated as a UUID before any api call (mcp "Argument validation"
already covers submission ids). *Rejected: an `attempt` argument resolving the latest submission* (two api
calls; tools wrap one operation).

### 11. Guides

`AGENTS.md.tmpl` gains a short "Human reviews" paragraph; `katalog-review/SKILL.md.tmpl` gains a final
step: after posting the AI review, mention that the learner may ask the author for a human review; if they
want one, confirm, then `katalog review request --message "…"` (or `request_human_review`). Changing the
core template set marks existing workspaces `outdated` (workspaces "Core template set"), so learners get
the new text with `katalog workspace regenerate`.

### 12. Drafts get the same page as published katas (owner, 2026-11-28)

**Terms.** A **draft** is a kata whose repository has no version tag yet: `alice` created
`alice/rust-lifetimes` with `katalog kata new` and pushed to `main`, but has not run
`git tag v1.0.0 && git push origin v1.0.0`. Only users who may write the kata (its owner; every active
admin for a platform kata owned by `katalog`) can see it, so "the draft page" is always seen by a writer.
The **tab row** is the `kt-subnav` under the header (Overview | Files | Reviews); the **sidebar** is the
`<aside>` with the Stats and About cards (`pages/kata/sidebar.ts`), both from `kata-page-layout`.

**Before (as `kata-page-layout` left it).** `frontend/projects/www/src/app/pages/kata/kata.html` wraps the
tab row in `@if (!k.draft)`, and the "Publish this draft" section sits below `<router-outlet/>` in the
shared content column, so it appears under whatever tab is open:

```
Rust lifetimes  [Draft]
                                                       ┌ Stats ───────────┐
 (no tabs)                                             │ 0 attempts       │
 Files of main: README.md, src/lib.rs …               ├ About ───────────┤
 Publish this draft                                    │ @alice           │
   git clone https://www.katalog.acmealias.org/…       │ k/… [copy]       │
   git tag v1.0.0 && git push origin v1.0.0            └──────────────────┘
```

Without a tab row, `alice` can reach Overview and Reviews of her draft only by typing the address.

**After.**

```
Rust lifetimes  [Draft]
Overview | Files | Reviews                             ┌ Stats ───────────┐
─────────  ═════                                       │ 0 attempts       │
 Files of main: README.md, src/lib.rs …               │ 0 passed · 0 ★   │
                                                       ├ About ───────────┤
 (on Overview instead:)                                │ @alice           │
 Publish this draft                                    │ k/… [copy]       │
   git clone https://www.katalog.acmealias.org/…       │ git clone … [copy]│
   git tag v1.0.0 && git push origin v1.0.0            └──────────────────┘
```

- The tab row is shown for drafts too. The page still **opens on Files** at `main` (`kata.ts` redirects
  Overview to Files for a draft), because files are what a draft has.
- **Overview** of a draft has no version to render (no instructions, objectives or version metadata: those
  come from a published version's content). It shows the "Publish this draft" section instead, and requests
  no version content. On Files the guidance is no longer repeated; an empty draft's Files tab keeps its own
  "nothing pushed yet" text with the clone command.
- **Reviews** is shown to writers always, even with no requests: on a draft there can be none (no
  attempts without a version), so the tab shows an empty state ("No review requests yet. Learners can ask
  for a human review once the kata is published."). On a published kata every signed-in user sees the tab
  as specified in Decision 8; for them an empty list shows the same empty state.
- The **sidebar** shows what a draft has: About with the owner, the short link (`k/…`) and the clone
  command; the metadata rows (licence, difficulty, …) come from the latest version and are absent; Stats
  with zeros (`stats` of the kata detail is already zero for a draft, `kata-page-layout` task 1.3), and
  `openReviewRequests` 0.

**Superseded:** `kata-page-layout` hid the tab row on drafts (`@if (!k.draft)` in `kata.html`; the archived
spec scenario "Owner opens a draft" only named the Files content). The reason then was that a draft had
nothing but files, so tabs would lead to an empty Overview. The owner reversed it: the author should see
her kata in the frame it will have once published (the page is where she checks it before tagging), the
new Reviews tab would otherwise be unreachable on a draft, and one layout for every kata is simpler to
build and test than a draft variant. The empty Overview is solved by giving it the publish guidance.

*Rejected: hiding the Reviews tab while it is empty.* A writer would not learn that the tab exists until
the first request arrives, and tabs appearing and disappearing make the row jump. *Rejected: opening a
draft on Overview.* The guidance is short and the files are what the author came to look at.
*Rejected: keeping the guidance under every tab.* It repeated itself under Files and Reviews; Overview is
the tab whose content it replaces.

### 13. The summary as its own "Summary" section (owner, 2026-11-28)

The **summary** is the manifest's one-line `summary` field (`katalog.yaml`), e.g. for
`alice/go-worker-pool`: "Process a batch of jobs with a fixed number of goroutines, keep every result, and stop cleanly when the context is cancelled." (`examples/katas/go-worker-pool/katalog.yaml`).
`kata-page-layout` moved it from the header into the Overview tab as a plain paragraph
(`<p class="summary" data-testid="summary">` in `pages/kata/overview.html`). Next to the headed sections
below it ("Your attempts", "Instructions", "Objectives", each a `kt-section` with heading and icon) the
bare paragraph read like stray text, and the owner wants it emphasised.

Before / after on the Overview tab:

```
Before                                        After
Process a batch of jobs with a fixed …        ┌ Summary ────────────────────────────┐
v1.1.0 · published 2026-11-20 · commit 3f2a…  │ Process a batch of jobs with a      │
┌ Instructions ──────────────┐                │ fixed number of goroutines, …       │
│ # Worker pool …            │                └─────────────────────────────────────┘
                                              v1.1.0 · published 2026-11-20 · commit 3f2a…
                                              ┌ Instructions ──────────────┐
```

It becomes `<kt-section heading="Summary">` as the first section of Overview, above "Instructions" (and
above "Your attempts"), keeping `data-testid="summary"` on its paragraph so existing specs and e2e tests
still find it. It is shown to signed-out visitors as well (public metadata), and omitted when the kata
has no summary.

*Rejected: back into the header.* The owner settled in `kata-page-layout` that the header stays calm and
the summary is not shown twice. *Rejected: larger type for the paragraph only.* Emphasis by font size alone
does not give it a heading that screen-reader users can jump to, and it would be the only headless block
on the tab.

## Risks / Trade-offs

- [Authors flooded with requests] → one open request per submission, latest submission only, and the
  agent must ask the learner first; authors can turn email off for `review_requested`.
- [Messages are visible to all signed-in users] → stated next to the field; consistent with attempts being
  public.
- [A writer leaves (admin demoted) and requests to a platform kata go unanswered] → they stay open; the
  learner can withdraw. Out of scope to reassign.
- [Overlapping MODIFIED blocks in `cli` and `mcp` with drafts] → archive order: `kata-stars` before this
  change for `cli`; `questionnaires`, if archived first, adds its tool to the list this change rebases on.

## Migration Plan

`backend/migrations/00015_review_requests.sql` (Down drops the table). No backfill. Workspace templates
change, so existing workspaces show as outdated until regenerated.

## Open Questions

None.
