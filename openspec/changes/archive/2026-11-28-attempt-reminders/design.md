## Context

- **Open attempt**: an attempt whose status is not `passed` (`attempts.status` in
  `backend/migrations/00007_attempts.sql`; `GET /api/v1/attempts?state=open` lists exactly these).
- **Last activity**: `GREATEST(a.updated_at, ar.pushed_at)` in `attempts/handlers.go`, the time shown as
  "last activity" on `/attempts` and in `katalog attempts`. `updated_at` moves on start, submission and
  review; `pushed_at` (on the attempt's repository row) on every push.
- **Notifications** (change `notifications`): `notifications.Register(Type{…})` declares a type with
  defaults; `notifications.Notify(ctx, tx, N{…, IdempotencyKey})` creates a notification unless the user
  turned both channels off, and creates at most one per (user, key) through the partial unique index
  `notifications_user_key`; the email sender loop sends pending emails once, even with several replicas.
- **Background loop pattern**: the search indexer (`backend/internal/search/indexer.go`) runs one
  goroutine per api process, computes its work from table state on every pass ("level-triggered": the
  database says what is left, so a crash or a missed tick only delays work), and sleeps on a timer.
- The api may run as several replicas sharing one database (live-events "Delivery across processes").

## Goals / Non-Goals

**Goals:**
- One reminder per user per week, never two, also with several replicas and restarts.
- Only for users who actually let something slide (an attempt idle 7 days).
- No new infrastructure: no cron container, no scheduler library, no leader election.

**Non-Goals:**
- Per-user weekday, hour or time zone.
- Reminders about other things (drafts never published, unanswered review requests).
- A digest of other notifications.

## Decisions

### 1. Fixed time: Monday 08:00 UTC

A fixed weekday and hour in UTC, as the owner settled. Monday 08:00 UTC is 09:00 in Berlin (winter),
morning in Europe and late night in the Americas; the week starts with "here is what you left open".
*Rejected: a configurable schedule (`KATALOG_REMINDER_SCHEDULE`)* — one more environment variable for a
choice nobody has asked to change; it is a constant in `reminders.go` and tests inject the clock.
*Rejected: per-user time zone* — needs a stored time zone the account does not have.

### 2. Level-triggered, idempotent per ISO week

The loop does not try to fire "at 08:00". Every 15 minutes it asks: *is it the current ISO week's
Monday 08:00 UTC or later? Then which users are due and have no reminder for this week yet?* and creates
those. Example timeline for ISO week 2026-W49 (Monday 2026-11-30):

| Time (UTC) | Replica A | Replica B | Result |
|------------|-----------|-----------|--------|
| Mon 07:50 | pass: before 08:00, nothing | — | — |
| Mon 08:05 | pass: creates `bob`'s reminder, key `attempt_reminder:2026-W49` | pass at 08:06: `bob` already has the key, skipped by the query; a race at the same instant hits `ON CONFLICT DO NOTHING` | one reminder |
| Mon 08:20 | pass: nobody due | | |
| Wed 10:00 | `carol`'s attempt crosses 7 days idle | | **not** reminded this week (Decision 4) |
| Sun 23:59 → Mon 00:00 | the week ends; W49 is never sent late | | |

The **idempotency key** is `attempt_reminder:<ISO year>-W<ISO week>`, e.g. `attempt_reminder:2026-W49`.
Note the ISO *week-numbering year*: Monday 2027-01-04 is in `2027-W01`, but Monday 2026-12-28 is in
`2026-W53` — Go's `time.Time.ISOWeek()` returns both numbers.

The query (one batch of 500 users per pass, repeated while full):

```sql
SELECT ar.owner_id AS user_id
  FROM attempts a JOIN repositories ar ON ar.id = a.id JOIN users u ON u.id = ar.owner_id
 WHERE a.status <> 'passed' AND u.status = 'active'
   AND GREATEST(a.updated_at, ar.pushed_at) <= $week_start_08 - interval '7 days'
   AND NOT EXISTS (SELECT 1 FROM notifications n
                    WHERE n.user_id = ar.owner_id AND n.idempotency_key = $key)
 GROUP BY ar.owner_id LIMIT 500;
```

Then per user, in a short transaction: load that user's idle open attempts, call `Notify` with the key.
Users who turned both channels off get no row from `Notify`, so the `NOT EXISTS` would pick them again on
every pass; to avoid re-checking them every 15 minutes the query also excludes users whose stored
preference for `attempt_reminder` has both channels off (a join on `notification_preferences`).

*Rejected: leader election or an advisory lock so only one replica runs the job.* The unique key already
makes concurrent runs harmless; a lock would add a failure mode (a crashed leader) for no gain.
*Rejected: a `reminder_runs` table recording "week W done".* A half-finished run (crash after 300 of 900
users) would then need its own resume logic; per-user keys resume by construction.
*Rejected: an external cron container calling an endpoint.* A new deployment and an authenticated
internal endpoint for something a goroutine does.

### 3. "Idle" is measured at Monday 08:00, not at the pass time

`$week_start_08 - 7 days`, i.e. activity before Monday 2026-11-23 08:00 for week W49. So the set of due
users is the same whichever replica or pass computes it, and a pass on Wednesday (after an outage) does
not include attempts that only became idle on Tuesday. The reminder text says "no activity for 7 days or
more" truthfully as of Monday.

### 4. Late passes within the week, never across weeks

If every replica was down from Monday 07:00 to 10:00, the first pass at 10:00 creates the week's reminders
(the key is still missing). If the api was down the whole week, W49 is skipped: on Monday of W50 the key
is `…-W50`, and a reminder about last week arriving now would be stale. The scenario "Api down at the
hour" in the spec covers both.

### 5. Content

Rendered by the type's renderer from a `data` snapshot (`notifications` Decision 5), taken at creation:

```
Title:  You have 2 attempts waiting
Text:   No activity for 7 days or more:
Links:  go-worker-pool-1 · Worker pool with channels · needs corrections · 2 of 3 · last active 2026-11-20
        rust-threads-2 · Threads and channels · in progress · 0 of 4 · last active 2026-11-12
        Your open attempts → /attempts?state=open
```

At most 10 attempts, most recent activity first (the one he is likeliest to pick up again), then "and 3
more" when there are more; the last link always goes to `/attempts?state=open`. Each attempt link is
`/attempts/<id>`. The snapshot holds names and states as of Monday; the attempt pages show the current
state. The email (default on) carries the same list as absolute links, plus the settings link that every
notification email has.

*Rejected: listing all open attempts, idle or not.* The point is the forgotten ones; the dashboard already
lists the active ones.
*Rejected: one notification per idle attempt.* The owner asked for one summary per week.

### 6. Code placement

`backend/internal/attempts/reminders.go`: the type registration, the renderer, `RunReminders(ctx)`.
In `attempts` because the query is about attempts and their activity; `notifications` stays
producer-agnostic. Started from `backend/cmd/api/main.go` with `go attemptsSvc.RunReminders(runCtx)`,
next to `go searchSvc.Run(runCtx)`. The clock is a field (`now func() time.Time`) so tests run Monday
08:05 without waiting.

### 7. Top-bar inbox icon replaces the side-nav Inbox entry

Context: the archived `notifications` change (Decision 9 there) added an "Inbox" entry with a live counter
bubble to the side nav's Account group, and a count on the user menu. The owner has since decided the
indicator is a message icon in the **top bar** next to the account menu, because a later redesign removes
the side nav (the vertical Learn / Build / Account list) altogether. Notifications is archived, so this
rides along here.

Chosen: `App` (`frontend/projects/www/src/app/app.ts`) renders, in the shell's `[topbar]` slot (an
`ng-content` projection point in the kit's `kt-shell` for app-specific top-bar content, which comes right
before the user menu), a link `/account/inbox` containing the inbox icon and a bubble, only while
`session.me()` is set. The number is `NotificationsService.unread`, the signal that already refreshes on
`notification.created` and `notification.read` and is set directly by the inbox page, so nothing new is
fetched. Example: `alice` with 0 unread has `<a aria-label="Inbox, no unread">` with a gray `0`; `bob` starts
an attempt at her kata, the event arrives, and without a reload it is named "Inbox, 1 unread" with a red `1`.
Bubble styling lives in `App` because it is the only user; the kit stays unchanged.

Removed with it: the side-nav entry; the kit's `NavEntry.badgeMuted` / `ariaLabel` and their use in
`side-nav.ts` (no other user); `exact: true` on the Account entry (set only so Inbox did not light up
Account on `/account/inbox`, which is now no longer a concern).

User menu: the "Inbox" item stays (it is a navigation shortcut and costs nothing), but its "(n)" suffix and
the count on the menu button are dropped, since the icon beside it shows the same number. `kt-user-menu`'s
`count` input and `kt-shell`'s `unread` input stay in the kit unused by `www` (removing them is churn in a
kit about to be redesigned; they default to 0).

Rejected: keeping the entry in the side nav (it goes away); an icon inside the user menu button (hides the
indicator behind a click, defeating a live indicator); a kit-level `[inbox]` input on `kt-shell` (one app
uses it, the `[topbar]` slot already exists).

## Risks / Trade-offs

- [Every replica runs the query every 15 minutes] → it is index-friendly and returns nothing on six days
  of seven after Monday's first pass; cost is negligible at this size.
- [Users in the Americas get it at night] → it waits in the inbox; email clients do not wake anyone.
- [A user who started an attempt only to look at it gets a weekly reminder until they finish it] → they
  can turn the type off, and an abandoned attempt being mentioned is the feature.

## Migration Plan

No migration. The loop starts with the api; the first reminders go out on the first Monday 08:00 UTC
after deployment (or on deployment day, if that is a Monday after 08:00).

## Open Questions

None.
