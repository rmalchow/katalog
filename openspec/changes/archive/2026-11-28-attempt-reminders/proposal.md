## Why

Attempts get forgotten. `bob` starts `go-worker-pool-1`, gets a `needs_work` AI review, closes his laptop,
and three weeks later the attempt still sits under "open attempts" on his dashboard, which he does not
visit because he forgot about it. Nothing outside the site reminds him.

On 2026-11-28 the owner added to the shaping proposal `docs/proposals/kata-sections/` (Settled) a weekly
**open-attempts reminder**: "a regular summary (weekly) of your unfinished attempts", sent only when you
have open attempts and at least one of them has had no activity for 7 days, one notification per user per
week at a fixed weekday and hour in UTC, listing those attempts with links; inbox and email on by default,
each switchable in the notification settings.

It is its own change (S5 of `docs/proposals/kata-sections/changes.html`) because its mechanism differs
from every other notification: it is **scheduled** (the api creates it because a time has come) rather
than **event-driven** (created in the transaction of a user's action, as `attempt_started` or
`review_requested` are). A scheduled job brings its own questions (what if the api is down at the hour,
what if three api replicas all wake at 08:00), which deserve a review of their own.

## What Changes

- **Notification type `attempt_reminder`**, registered with `notifications` (S3). Defaults: inbox on, email
  on. The user turns either channel off on `/account/notifications`, like any other type.
- **The rule**: every Monday from 08:00 UTC, each active user with at least one **open** attempt (status
  not `passed`) whose **last activity** (the "last activity" `GET /api/v1/attempts` already shows: the later
  of the attempt's last update and the last push to its repository) is at least 7 days old receives one
  reminder listing those idle attempts, most recently active first, at most 10, plus "and 3 more", and a
  link to `/attempts?state=open`.
- **Once per user and ISO week**: the notification carries the idempotency key
  `attempt_reminder:2026-W49` (ISO week: weeks start on Monday, numbered per ISO 8601, so Monday
  2026-11-30 is in week 49 of 2026). `notifications` already guarantees at most one notification per user
  and key, so several api replicas running the job at the same time still create one, and its email is
  sent once by the existing sender.
- **A background loop in the api**, following the search indexer's pattern
  (`backend/internal/search/indexer.go`): a goroutine started from `backend/cmd/api/main.go`, waking every
  15 minutes; from Monday 08:00 UTC until the end of the ISO week it creates the reminders still missing
  for the current week. An api that was down at 08:00 catches up when it starts; a week that has ended is
  never sent late.

No migration (the idempotency key column exists since `notifications`), no new endpoint, no web or CLI
change: the inbox shows the reminder's links, and the settings page lists the new type automatically.

## Top-bar inbox icon (rides along)

On 2026-11-28 the owner decided that the unread indicator belongs in the **top bar** (the strip across
the top of every signed-in `www` page, holding the brand, the theme button and the account menu), as a
message icon next to the account menu, and no longer in the left **side navigation** (the vertical list
of Learn / Build / Account links). The archived `notifications` change had put an "Inbox" entry with a
counter bubble into the side nav's Account group; this supersedes that entry.

Rendered, a signed-in user with 3 unread sees, at the right end of the top bar:

```
[ Katalog ]                      [ inbox icon (3) ]  [ @alice v ]  [ theme ]
```

The bubble is a gray `0` when nothing is unread and a red number otherwise; the link's accessible name is
"Inbox, 3 unread" or "Inbox, no unread" (a screen reader would otherwise read "Inbox 3"); it links to
`/account/inbox`. Signed-out visitors see none. The side nav loses its Inbox entry, so the Account entry
returns to its former non-`exact` matching (it had been made exact only so that `/account/inbox` did not
also highlight "Account"), and the two kit additions made for that entry (`badgeMuted`, `ariaLabel` on
`NavEntry`) are removed because nothing else uses them. The user menu keeps its "Inbox" item (a second way
in, and the only one inside the menu) but loses the count on its button and on the item, which would now
duplicate the icon right beside it.

Rejected: keeping the entry in the side nav. A later redesign removes the side nav, so the indicator would
have to move again; the top bar stays. Rejected: also leaving the count on the user menu button; two
bubbles side by side saying the same number is noise.

Why it is here: `notifications` is archived, and a change cannot be reopened, so the follow-up rides along
in this change, which is the next one to touch the same user-facing notification surface. It is unrelated to
the reminder job and is carried as task group 3.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `notifications`: ADDED "Open-attempts reminder".
- `web-app`: MODIFIED "Application layout" (the unread indicator moves to a top-bar message icon).

## Impact

- Backend: new `backend/internal/attempts/reminders.go` (the loop, the query, the renderer), registered
  type in `attempts`; `backend/cmd/api/main.go` starts the loop. Uses `notifications.Notify` and the
  existing email sender.
- No migration, no environment variable. Frontend only for the top-bar inbox icon (section above):
  `frontend/projects/www/src/app/app.ts`, `shell/nav.ts`, the kit's `NavEntry`/`side-nav.ts` additions
  removed again; e2e `inbox-nav.spec.ts`, `notifications-email.spec.ts`.
- Specs: `notifications` (created by the `notifications` change, which must be archived first).
