## Why

Katalog can tell a user something only while they look at a page: the live event stream
(`GET /api/v1/events`, capability `live-events`) refreshes open tabs, and nothing reaches a user who is not
on the site. The next change, `review-requests`, needs exactly that: when `bob` asks for a human review of
his submission, `alice`, the kata's author, must learn about it even if she has not opened Katalog for a
week, and must have one place listing what waits for her. The owner settled (proposal
`docs/proposals/kata-sections/`, Settled, 2026-11-28): "Author's inbox: a notifications inbox under
Account (list left, detail right) with a second tab for notification settings (inbox/email per type).
Email is needed now, through the existing mail setup."

This change builds that mechanism, the **notifications**, on its own, so it can be reviewed without the
review-request rules: stored per-user messages, per-type preferences, email, the inbox page, the settings
page and an unread count in the top bar. It brings its first two producers, both decided by the owner on
the same day: `attempt_started` ("someone started an attempt at your kata") and `kata_starred`
("someone starred your kata"). It is S3 of `docs/proposals/kata-sections/changes.html`, after
`kata-stars` (which `kata_starred` needs) and before `review-requests` and `attempt-reminders`, which add
more types.

## What Changes

- **A notification** is a stored row for one user: a **type** (`attempt_started`, `kata_starred`, later
  `review_requested`, …), the resources it concerns (an attempt, a kata), a little data for its text (who
  did it), when it was created and whether it was read. Example, as `alice` sees it:
  `@bob started an attempt at "Worker pool with channels" (v1.1.0)` → link `/attempts/0193d1…`.
- **Channels**: each notification can go to the **inbox** (the list on `/account/inbox`) and by
  **email**. A **preference** per user, type and channel says which; a type's **defaults** apply until the
  user changes it. `attempt_started` and `kata_starred`: inbox on, email off.
- **Tables** `notifications` and `notification_preferences`, migration
  `backend/migrations/00014_notifications.sql`. A notification may carry an **idempotency key** (a string a
  producer chooses, e.g. `kata_starred:<kata id>:<user id>`; a second notification for the same user and
  key is silently not created), which `kata_starred` and the weekly reminder (`attempt-reminders`) use.
- **Endpoints**: `GET /api/v1/me/notifications` (all/unread, paged, with the unread count),
  `GET`/`PATCH /api/v1/me/notifications/{id}` (read/unread), `PATCH /api/v1/me/notifications`
  (mark all read up to a time), `GET`/`PUT /api/v1/me/notification-preferences`.
- **Email** through the existing outbound mail (identity spec "Outbound email": SMTP, or the log when no
  SMTP host is configured; locally Mailpit catches it), only to a verified address, one email per
  notification, sent after the creating transaction commits by a background sender in the api that is
  safe with several api replicas.
- **Live events** `notification.created` and `notification.read`, to the user only.
- **Web**: two new account tabs, `/account/inbox` (split panel: list left, selected notification right;
  `/account/inbox/<id>` links one) and `/account/notifications` (a switch per type and channel); an unread
  count on the user menu in the top bar, and an "Inbox" entry in that menu.
- **Retention**: notifications are deleted 180 days after creation.

Not in this change: a CLI command `katalog notifications` (deferred; see design), digests, push
notifications, the review-request types (`review-requests`) and the weekly reminder (`attempt-reminders`).

## Capabilities

### New Capabilities

- `notifications`: stored notifications, types and their defaults, preferences, reading and marking,
  email delivery, retention, and the producers `attempt_started` and `kata_starred`.

### Modified Capabilities

- `live-events`: ADDED "Notification events" (`notification.created`, `notification.read`).
- `web-app`: ADDED "Account inbox" and "Notification settings page"; MODIFIED "Application layout"
  (inbox entry and unread count on the user menu).

## Impact

- Backend: new package `backend/internal/notifications/` (types registry, `Notify` for producers, handlers,
  email sender loop, retention sweep); `backend/migrations/00014_notifications.sql`; producers in
  `backend/internal/attempts/start.go` and `backend/internal/katas/stars.go` (from `kata-stars`);
  wiring in `backend/cmd/api/main.go` (the `mail.Sender` already built there for identity; the loop
  started like `searchSvc.Run`). No new environment variable.
- Frontend: `pages/account/account.ts` (two tabs), new `pages/account/inbox/` and
  `pages/account/notifications/`, a `NotificationsService` in `www` holding the unread count, the shell's
  user menu (`shared/src/kit/shell/user-menu.ts`: a count badge), a split-panel layout.
- Specs: new `notifications`; `live-events`, `web-app`. The draft `questionnaires` uses the word
  "notification" for a toast (`questionnaire.created` → "Claude Code has 4 questions for you"); that stays
  a toast and is not an inbox notification (see design, Decision 13).
