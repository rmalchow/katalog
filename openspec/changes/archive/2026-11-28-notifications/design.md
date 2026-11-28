## Context

What exists:

- **Outbound email**: package `backend/internal/mail`. `mail.Sender` has one method,
  `Send(ctx, Message{To, Subject, Body})`; `backend/cmd/api/main.go` builds an SMTP sender when
  `KATALOG_SMTP_HOST` is set and a log sender otherwise. Identity sends sign-up verification, password
  reset, invites and approvals with it, synchronously inside the request (`identity/auth.go`), logging
  failures. Locally the compose stack runs Mailpit, which catches every message
  (`docs/development.md`).
- **Live events**: `events.Publish(ctx, tx, events.Event{Type, Users, Data})` (`backend/internal/events`)
  sends a Postgres `pg_notify` inside the caller's transaction, so the event leaves only on commit; every
  api process forwards it to the named users' SSE streams. Events are *invalidations*: they name what
  changed by id, and the browser refetches.
- **Background loops**: the search indexer (`backend/internal/search/indexer.go`) is the pattern for work
  done outside requests: one goroutine started from `main.go` (`go searchSvc.Run(runCtx)`), a work query
  computed from table state ("level-triggered": the rows themselves say what is left to do, so a crash or
  a lost wake-up only delays work), a `Poke()` channel of capacity 1 to wake it early, and a timer.
- **Who may write a kata**: `katas.Writers(ctx, db, kataRepo)` returns the owner, or every active admin for
  a platform kata (owner `katalog`); `attempts/events.go` uses it for event recipients.
- **Account pages**: `frontend/projects/www/src/app/pages/account/account.ts` renders `kt-subnav` tabs
  Profile, Security, Tokens, Applications over child routes.
- **Users**: `users.email` and `users.email_verified_at` are nullable (OIDC accounts may lack an email).

## Goals / Non-Goals

**Goals:**
- One mechanism every later producer uses with one call inside its transaction.
- Preferences per type and channel, defaults per type, no rows needed for defaults.
- Email that cannot be lost by a rollback, is not sent twice by two api replicas, and never slows the
  request that caused it.
- An inbox page that also works as a link target ("open this notification").

**Non-Goals:**
- Digests (one email per notification for now; the proposal says "no digests yet").
- Web push, mobile push, Slack.
- A CLI or MCP surface (Decision 12).
- Notifications in the admin app.

## Decisions

### 1. A new capability `notifications`, its own package

The rules (preferences, channels, email, retention) are independent of any one producer, and four
changes add producers (`notifications` itself, `review-requests`, `attempt-reminders`, and later
Discussion). *Rejected: requirements inside `identity`* (account-level, but identity is about who you
are, not what happened to you) *or inside `live-events`* (events are invalidations for open tabs and
deliberately stateless; notifications are stored). Code: `backend/internal/notifications/`, imported by
producers (`attempts`, `katas`), importing only `events`, `mail`, `identity` (for users) and `katas` (for
resolving a kata id to its current path when rendering).

Import direction check: `katas` will call `notifications.Notify` for `kata_starred`, and `notifications`
would import `katas` to render links. To avoid the cycle, `notifications` resolves kata paths with its
own SQL (`SELECT owner handle, name FROM repositories …`), as `search` reads tables of other packages.

### 2. Tables

```sql
CREATE TABLE notifications (
    id              uuid        PRIMARY KEY,                 -- UUIDv7: orders by creation
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type            text        NOT NULL,                    -- 'attempt_started', …
    actor_id        uuid        REFERENCES users (id) ON DELETE SET NULL,
    kata_id         uuid        REFERENCES katas (id) ON DELETE CASCADE,
    attempt_id      uuid,                                    -- no FK: attempts outlive nothing here
    data            jsonb       NOT NULL DEFAULT '{}',       -- snapshot for the text
    idempotency_key text,
    inbox           boolean     NOT NULL,                    -- delivered to the inbox
    read_at         timestamptz,
    email_state     text        NOT NULL CHECK (email_state IN ('none','pending','sent','failed')),
    email_attempts  integer     NOT NULL DEFAULT 0,
    email_after     timestamptz,                             -- next attempt not before
    created_at      timestamptz NOT NULL
);
CREATE UNIQUE INDEX notifications_user_key ON notifications (user_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;
CREATE INDEX notifications_inbox ON notifications (user_id, id DESC) WHERE inbox;
CREATE INDEX notifications_email_pending ON notifications (email_after) WHERE email_state = 'pending';

CREATE TABLE notification_preferences (
    user_id uuid    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type    text    NOT NULL,
    inbox   boolean NOT NULL,
    email   boolean NOT NULL,
    PRIMARY KEY (user_id, type)
);
```

The **subject reference** (what the notification concerns) is a few typed nullable columns (`kata_id`,
`attempt_id`; a later producer needing another kind of subject adds a column in its own migration)
rather than one
polymorphic `subject_type`/`subject_id` pair. Typed columns get foreign keys where useful and let the
renderer join without parsing. A kata deleted (drafts can be deleted) takes its notifications with it via
`ON DELETE CASCADE`; a draft has no attempts or other users' stars, so nothing of value is lost.

*Rejected: `subject_type` + `subject_id`.* No foreign keys, and every reader switches on a string.

`data` holds a **snapshot** of what the text needs and what may disappear or be private later: the actor's
handle at the time, the kata title, the version. Example row for `attempt_started`:

```
user_id=alice  type=attempt_started  actor_id=bob  kata_id=<go-worker-pool>  attempt_id=0193d1…
data={"actor":"bob","kataTitle":"Worker pool with channels","version":"v1.1.0"}
inbox=true  email_state=none
```

### 3. Types are registered in Go, with defaults; preferences store only deviations

```go
notifications.Register(notifications.Type{
    Name: "attempt_started", Label: "Attempt started at your kata",
    Description: "Someone else starts an attempt at a kata you may write.",
    Inbox: true, Email: false,
    Render: renderAttemptStarted, // (row, resolved paths) → title, text, link, links
})
```

The **effective preference** for (user, type) is the stored row if present, otherwise the type's
defaults. `GET /api/v1/me/notification-preferences` therefore lists every registered type even for a new
user, with no rows written:

```json
{ "types": [
  { "type": "attempt_started", "label": "Attempt started at your kata", "description": "…",
    "inbox": true, "email": false, "defaults": { "inbox": true, "email": false } },
  { "type": "kata_starred", … } ] }
```

`PUT` takes `{"types":[{"type":"attempt_started","inbox":true,"email":true}]}`, upserts each listed type
(both channels required, so a row is always complete) and answers like `GET`. Changing a default later
in code changes it for everyone who never touched that type, which is the intent of a default.

*Rejected: writing default rows at sign-up.* A new type would need a backfill, and a changed default
would not reach anyone.
*Rejected: types in a database table.* Types come with code that produces and renders them; a type
without code is meaningless.

### 4. Producers call `Notify` inside their transaction

```go
err := notifications.Notify(ctx, tx, notifications.N{
    Type: "attempt_started", Users: writers, Actor: learner.ID,
    KataID: &kata.ID, AttemptID: &attempt.ID,
    Data: map[string]any{"actor": learner.Handle, "kataTitle": title, "version": "v1.1.0"},
})
```

`Notify`, per recipient: drops the actor and non-active users; reads the effective preference; skips the
recipient if both channels are off; inserts the row with `inbox` and `email_state` (`pending` when email is
on and the user has a verified address, else `none`) using `ON CONFLICT (user_id, idempotency_key) DO
NOTHING`; and when `inbox` is on, publishes `notification.created` through `events.Publish` on the same
`tx`. Everything rolls back with the producer. After commit the producer's handler calls
`notifications.Poke()` so the email sender wakes at once (a lost poke only delays it to the next timer tick).

*Rejected: producers publishing a domain event that a notification service consumes asynchronously.*
More moving parts (a queue or a second LISTEN consumer), and a crash between the change and the
consumer loses the notification. Inserting in the same transaction is atomic for free.

### 5. Rendering at read time

The api returns notifications ready to show, so the web, a future CLI and the email share one text:

```json
{ "id": "0193e0…", "type": "attempt_started", "createdAt": "2026-11-28T09:00:00Z", "read": false,
  "title": "@bob started an attempt at Worker pool with channels",
  "text": "Version v1.1.0. You can follow the attempt and review its submissions.",
  "link": { "label": "Open the attempt", "href": "/attempts/0193d1…" },
  "links": [] }
```

`href` is a path of the web app; email makes it absolute with `KATALOG_PUBLIC_URL`. Kata paths are
resolved from `kata_id` at read time, so after `alice/go-worker-pool` is renamed to
`alice/go-bounded-workers` an old notification links to the new path (the kata page also follows renames
by itself, web-app "Renamed kata addresses in the web app"). Text uses the snapshot in `data`, so a later
rename of the actor's handle does not rewrite history. The text is plain text, never Markdown or HTML:
user-written content (a review request's message, later) is shown verbatim and escaped.

*Rejected: storing the rendered title and text.* Wording fixes would never reach old rows, and links
would break on rename.

### 6. Reading and marking: endpoints

```
GET   /api/v1/me/notifications?state=unread&limit=50&after=<id>
      → {"items":[…], "unread": 3, "next": "<id>"|null}
GET   /api/v1/me/notifications/{id}            → one item, or 404 not_found (also another user's)
PATCH /api/v1/me/notifications/{id}  {"read":true}            → {"unread": 2}
PATCH /api/v1/me/notifications       {"read":true,"until":"2026-11-28T09:00:00Z"} → {"unread": 0}
```

Paging by `after` (an id) and `limit`, like the catalogue list. The list answer always carries `unread`,
so the top bar asks `GET /api/v1/me/notifications?state=unread&limit=1` and reads the count.

**Why `until` on "mark all read"**: the web renders the list at 09:00; at 09:01 a new request arrives;
at 09:02 `alice` clicks "Mark all read" without having seen it. Without `until` the 09:01 notification
would be marked read unseen. With `until` = creation time of the newest item she was shown, it stays
unread. `PATCH` on the collection with `read: false` is refused (no use case, and easy to misclick in a
script).

Bearer tokens with scope `katalog` may use these endpoints like any other api endpoint (oauth spec
"Bearer scope and session-only endpoints"); preferences are not credentials, so they are not
session-only.

### 7. Email: an outbox in the same table, sent by a background loop

**Outbox** means: the email to send is recorded in the database in the same transaction as the change,
and a separate worker sends recorded emails later. Here the outbox is the `email_state` column.

The sender loop (`notifications.Run(ctx)`, started in `main.go` like the search indexer) repeats:

```sql
-- claim up to 20 due emails; SKIP LOCKED lets a second api replica claim other rows, never the same
SELECT id FROM notifications
 WHERE email_state = 'pending' AND (email_after IS NULL OR email_after <= now())
 ORDER BY id LIMIT 20 FOR UPDATE SKIP LOCKED;
```

For each claimed row, inside the claiming transaction: render, `mail.Send`, then set
`email_state='sent'`, or on error increment `email_attempts`, set `email_after = now() + 1 min` (second
failure: + 10 min) and after the third failure `email_state='failed'`, logging each failure with the
notification id. The row lock is held while sending (an SMTP send takes well under a second; the send has
a 30-second timeout), so a second replica cannot send the same email. It waits on `Poke()` or a 30-second
timer.

Email for `alice` on instance "Katalog" (`attempt_started` with email turned on):

```
To: alice@example.org
Subject: [Katalog] @bob started an attempt at Worker pool with channels

Version v1.1.0. You can follow the attempt and review its submissions.

Open the attempt: https://www.katalog.acmealias.org/attempts/0193d1…

You receive this because email is on for "Attempt started at your kata".
Change it: https://www.katalog.acmealias.org/account/notifications
```

The proposal says "with a link to it and to the settings": "it" is taken to be what the notification
concerns (the attempt), not its inbox entry, because an email-only notification has no inbox entry.

Only verified addresses (`users.email_verified_at IS NOT NULL`) receive email: an unverified address may
have been typed by someone else, and sending it notifications would make Katalog a spam relay.

*Rejected: sending inside the request, as identity does for verification mails.* The reviewer's
`POST …/reviews` would wait for SMTP, and an email sent before a rollback would announce something that
never happened.
*Rejected: a goroutine per email after commit.* Lost on restart, no retry, and no protection against
duplicates beyond luck.
*Rejected: a separate outbox table.* The notification row already has everything; one table, one index.
*Rejected (for now): `List-Unsubscribe` one-click headers.* They need a signed, unauthenticated
endpoint; the settings link covers the need at this size.

### 8. Live events

- `notification.created` with `{"notification":"<id>"}` to the recipient, only when `inbox` is on (an
  email-only notification has nothing to show in a tab).
- `notification.read` with `{"notification":"<id>"}` after a single PATCH, or `{"user":"<id>"}` after
  "mark all", to the user, so the count in their other tabs follows.

Both are ADDED as their own requirement "Notification events" in `live-events` rather than by MODIFYING
"Event types and recipients", which the draft `questionnaires` also modifies; two separate additions do
not collide at archive time.

*Rejected: no `notification.read` event.* The count in a second tab would stay wrong until the next
`hello` (reconnect), i.e. possibly for hours.

### 9. Web: inbox as a split panel

`/account/inbox` and `/account/inbox/:id` are child routes of the account page; the subnav becomes
Profile · Security · Tokens · Applications · Inbox · Notifications. Layout like the Files tab (tree left,
file right): a list column (~22rem) and a detail column. At phone width (below 48rem) only one column
shows: the list at `/account/inbox`, the detail at `/account/inbox/<id>` with a "← Inbox" link.

```
Inbox  [All | Unread]                          [Mark all read]
┌──────────────────────────────┬────────────────────────────────────────────┐
│ ● @bob started an attempt…  2m│ @bob started an attempt at Worker pool…   │
│   @carol starred go-worker…  1h│ 2026-11-28 09:00                         │
│   …                            │ Version v1.1.0. You can follow …         │
│ [Load more]                    │ [Open the attempt]   [Mark unread]       │
└──────────────────────────────┴────────────────────────────────────────────┘
```

Selecting marks read (PATCH), unless it already is. The filter is `?state=unread` in the URL. The list
refetches on `notification.created` and `notification.read` per web-app "Live updates" (coalesced, no
loading state). The kit gets a `kt-split` layout component (two slots, collapse below a breakpoint),
extracted from the Files tab's layout so both share it.

The settings page is a table: one row per type (label, description), two switches (`role="switch"`),
saved on change with a polite live-region "Saved". When `GET /api/v1/me` says the email is not verified
the page shows a notice linking to the security page.

The **unread count** lives in a `NotificationsService` in `www` (root-provided), loaded on sign-in and on
the two events; the shell's user menu button gets a count badge and an accessible name such as
"@alice, 3 unread notifications", and the menu an "Inbox (3)" entry.

### 9a. The Inbox entry in the side nav is the primary unread indicator

The owner decided (2026-11-28) that the unread count lives in the left side navigation as an entry
"Inbox" in its Account group (after Profile, before Account) linking to `/account/inbox`, with a counter bubble at its right edge:
a gray "0" when nothing is unread (so the entry never looks broken or empty) and a red number
otherwise, e.g. `3`. It reads the same `NotificationsService.unread` signal as the user menu, so it
refreshes on sign-in, `notification.created` and `notification.read` with no new plumbing, and it is
only rendered for signed-in users because the whole side nav is. A counter is visual only, so the link
gets an explicit accessible name: "Inbox, 3 unread" or "Inbox, no unread" (the kit's `NavEntry` gains
`badgeMuted` and `ariaLabel` for this).

The user menu keeps its count badge and "Inbox (3)" item. They look like duplicates on a desktop, but
below 48rem the side nav is hidden behind the navigation button, and the user menu is then the only
place that shows unread without opening anything; removing it would regress phones.

*Rejected: a message icon with a bubble in the top bar.* A top-bar icon is compact but has no text, is
easy to miss next to the theme control, and would be a second kind of entry point beside the nav that
already lists every other page of the signed-in app. The owner chose the nav entry.

### 9b. Two cards, not one

First version: one "Inbox" card (a `kt-section`, the kit's bordered surface with a heading) holding both
the list, as a bordered box, and the message. That nested a box in a box and made the message look like
a footnote of the list. Now the page is two sibling cards in the existing `kt-split`: "Inbox" (filter,
"Mark all read", list) at 25% width, i.e. 3 of 12 columns, and "Message" at the rest, 9 of 12. The split
already stretches its slots to equal height and top-aligns them, so the cards need only `flex: 1`; the
list's own `max-height` (40rem) makes a long list scroll inside its card, not stretch the page. Below
48rem the split stacks as before (list, or only the message with its back link, `keepFocus` kept).

*Rejected: a new two-card mode in `kt-split`.* The Files tab shares `kt-split` and wants no cards;
cards are the page's choice of what to put in the slots, so `kt-split` stays unchanged.

### 10. Retention: 180 days, swept by the same loop

Once an hour the sender loop runs `DELETE FROM notifications WHERE created_at < now() - interval '180
days'`. Half a year keeps every notification of a learner's active period and bounds the table.
*Rejected: keeping forever* (unbounded growth for messages nobody rereads); *deleting read ones sooner*
(a user may want to find "who reviewed my kata in spring").

### 11. The two producers

- **`attempt_started`** in `attempts.Service.Start` (`backend/internal/attempts/start.go`), in its
  transaction: recipients `katas.Writers(kataRepo)`; `Notify` drops the learner. Defaults inbox on, email
  off. Platform katas notify every active admin; at this instance's size that is welcome, and admins can
  turn the type off.
- **`kata_starred`** in the star handler of `kata-stars` (`backend/internal/katas/stars.go`), only when the
  `INSERT` added a row: recipients the kata's writers, idempotency key
  `kata_starred:<kata id>:<starring user id>`. So `bob` starring, unstarring and starring again yields one
  notification (as long as the first is retained, 180 days). Unstarring sends and removes nothing
  (owner decision). Defaults inbox on, email off.

### 12. No CLI command yet

`katalog notifications` was listed as optional in the proposal. Deferred: the CLI's users are agents in
workspaces, and what an author acts on (review requests) gets its own command `katalog review requests`
in `review-requests`. Adding a reader later needs no api change (the endpoints accept bearer tokens).

### 13. Relation to "questionnaire notifications"

The draft `questionnaires` shows a toast "Claude Code has 4 questions for you" on `questionnaire.created`
and calls its requirement "Questionnaire notifications". That is an in-tab toast for something happening
right now, not an inbox notification. It stays as drafted; if questionnaires should also land in the
inbox, that change can register a type with `Notify`.

## Risks / Trade-offs

- [A stuck SMTP server holds row locks for up to 30 s per email] → batch of 20, one loop per process;
  the rest of the api is unaffected. Requests never wait for it.
- [Platform-kata notifications to all admins are noisy] → defaults are inbox-only; per-type switch.
- [Email to an address the user no longer reads] → only verified addresses; settings link in every mail.
- [Retention deletes the dedupe row of `kata_starred` after 180 days, so a re-star then notifies again] →
  acceptable.
- [`notifications` reads `repositories`/`users` by SQL] → same pattern as `search`; tests cover renames.

## Migration Plan

`backend/migrations/00014_notifications.sql` (Down drops both tables). The sender loop starts with the
api. With no SMTP configured, emails go to the api log, as identity mails do. No backfill: there are no
notifications before this change.

## Open Questions

None.
