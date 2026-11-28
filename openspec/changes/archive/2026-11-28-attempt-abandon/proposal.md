# Abandoning attempts

## Why

The owner asked (2026-11-28): "I have to be able to abort katas I no longer want to take
(otherwise they'll be around forever). They should disappear completely. Once I submit one, it can
no longer be deleted entirely, only hidden (option in 'My attempts')."

Today an **attempt** is a learner's private copy of a kata at one version: a git repository of kind
`attempt` (a row in `repositories`, e.g. `bob/go-worker-pool-3`, plus the bare repository on the
git service) and a row in `attempts` with the same id that records the kata, the version, the
status (`in_progress`, `submitted`, `needs_corrections`, `passed`) and the progress. A
**submission** is a commit the learner hands in (`katalog submit`): the server tags it
`submission/1`, `submission/2`, … and records a row in `submissions`; reviews (by the learner's
agent, the kata's author or the platform's AI) judge one submission each.

Nothing ever goes away. If Bob runs `katalog start alice/go-worker-pool` by mistake, or starts a
kata and loses interest after five minutes, `go-worker-pool-3` stays:

- in **My attempts** (`/katas/attempts`, also the Attempts tab of his profile at `/bob/attempts`)
  and in `katalog attempts`, forever marked open;
- in the dashboard's **Continue** strip, which shows the three most recently active open attempts;
- in the **weekly reminder** (`attempt_reminder`, Mondays 08:00 UTC, by email and inbox), which
  lists every open attempt idle for 7 days or more, so Bob is nagged every week about a kata he has
  given up on;
- in the kata's counts ("12 attempts") that Alice and every other visitor of the kata page see.

## What changes

The user-facing word is **abandon**; an attempt that was abandoned but not deleted is
**abandoned** (badge "Abandoned"). What abandoning does depends on whether anything was submitted:

- **No submission yet → deleted completely.** Nothing anybody else could care about exists yet:
  no submission, so no review, no review request, no platform review job. The attempt disappears
  as if it was never started.
  - Api: `DELETE /api/v1/attempts/{id}` (new), learner only, 204. It removes the repository row and
    the bare repository through `repos.Service.Delete` (the same path that deletes workspaces and
    draft katas), which cascades to the `attempts` row; questionnaires linked to the attempt are
    unlinked (the schema already sets `questionnaires.attempt_id` to NULL); every notification about
    the attempt (`notifications.attempt_id`, e.g. Alice's "@bob started an attempt at Worker pool")
    is deleted. Afterwards `/attempts/<id>`, `katalog open`/`show_in_browser` targets and the kata's
    "attempts started" count no longer know it, and its day in the activity heatmap loses the
    `started` count.
  - An attempt **with** a submission answers 409 `attempt_submitted`.
- **Submitted → abandoned (hidden), reversible.** The submissions and reviews are history that the
  kata's author, other reviewers and the learner's statistics refer to, so the attempt stays and is
  only marked: a new column `attempts.abandoned_at` (migration `00030_attempt_abandon.sql`).
  - Api: `PUT /api/v1/attempts/{id}/abandoned` abandons, `DELETE /api/v1/attempts/{id}/abandoned`
    restores (both idempotent, both answer the attempt's detail). Any attempt may be abandoned,
    also one without submissions; the web and CLI simply offer deletion for those instead.
  - Every attempt response carries `abandonedAt` (`null` when not abandoned).
  - Abandoned attempts disappear from `GET /api/v1/attempts` (so from My attempts, the profile's
    Attempts tab, the dashboard's Continue strip, the "your attempts" of a kata page,
    `katalog attempts` and the MCP tool `list_my_attempts`) unless the new parameter
    `abandoned=include` or `abandoned=only` asks for them; the weekly reminder leaves them out.
  - Kept as they were: submissions, reviews, review requests, status, progress, last activity, the
    kata's counts, the learner's activity heatmap and totals. The attempt page stays readable for
    everyone and the learner can still push and submit.
- **Web.**
  - Attempt page, at the end, for the learner only: without submissions a **danger zone** (the
    locked last section used for deleting workspaces and drafts; typing the attempt's name unlocks
    it) with "Abandon and delete" and the line "Nothing was submitted, so abandoning deletes this
    attempt and its repository for good."; with submissions a section "Abandon attempt" whose one
    line explains that it has submissions and so cannot be deleted, only hidden, and an "Abandon"
    button confirmed in place. An abandoned attempt shows the badge "Abandoned" and, to the learner,
    a notice with "Restore".
  - My attempts: a toggle "Show abandoned", off by default, kept in the address as
    `?abandoned=true`; when on, abandoned attempts are listed too, each with the badge "Abandoned"
    and a "Restore" button.
- **CLI.** `katalog attempt abandon <name> [--yes]` deletes an attempt without submissions after
  the learner typed its name (or with `--yes`), and abandons one with submissions without asking
  (it can be undone). `katalog attempt restore <name>` restores. `katalog attempts --abandoned`
  lists the abandoned ones. Commands that take an attempt (`resume`, `status`, `submit`, …) also
  find abandoned attempts.
- **MCP.** No new tool: deleting is destructive and abandoning is the learner's decision, not the
  agent's (design.md Decision 7).
- **Live.** A new event `attempt.deleted` (to the learner and the kata's writers), and
  `attempt.updated` when an attempt is abandoned or restored, so open lists, the dashboard and an
  open attempt page update; deleted unread notifications send `notification.read` so inbox
  counters refresh.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `attempts`: deleting attempts without submissions; abandoning and restoring attempts; the
  `abandoned` listing parameter and the `abandonedAt` field.
- `web-app`: abandon/delete/restore on the attempt page, "Show abandoned" in My attempts,
  abandoned attempts out of the dashboard's open attempts, refresh on `attempt.deleted`.
- `cli`: `katalog attempt abandon`, `katalog attempt restore`, `katalog attempts --abandoned`.
- `notifications`: the open-attempts reminder leaves abandoned attempts out.
- `activity`: abandoned attempts keep counting, deleted ones do not.
- `live-events`: `attempt.deleted`; `attempt.updated` on abandon/restore; `notification.read` when
  unread notifications are deleted with their attempt.

## Impact

- Backend: migration `backend/migrations/00030_attempt_abandon.sql`;
  `backend/internal/attempts/` (new `abandon.go`, listing filter, reminders, views);
  `backend/internal/notifications/notify.go` (`DeleteAttempt`); CLI
  `backend/internal/cli/cmd_attempt.go` and new `cmd_attempt_abandon.go`.
- Frontend: `shared/src/models.ts` (`abandonedAt`), the attempt page, the attempts list, the
  attempt row, live refresh lists on `attempt.deleted` (dashboard, catalogue, own katas, profile
  katas).
- No new binary, service, environment variable or dependency.
- Not changed here: the workspace guide `backend/internal/workspaces/core/files/AGENTS.md.tmpl`
  (its command table could name `katalog attempt abandon`; left to a later change).
