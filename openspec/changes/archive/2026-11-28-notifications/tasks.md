All paths are relative to the repository root. Read `design.md` first. Implement after `kata-stars`
(the `kata_starred` producer lives in its star handler). Each group ends green with
`development/dev check` and, for backend groups, `development/dev test`. No new environment variable,
no new dependency.

## 1. Migration and package core

- [x] 1.1 `backend/migrations/00014_notifications.sql`: tables `notifications` and `notification_preferences` with the indexes of Decision 2; Down drops them
- [x] 1.2 `backend/internal/notifications/types.go`: `Type{Name, Label, Description, Inbox, Email, Render}`, `Register`, lookup; effective preference (row or defaults)
- [x] 1.3 `notify.go`: `Notify(ctx, tx, N)` per Decision 4 (drop actor and inactive users, preferences, verified address → `email_state`, idempotency key `ON CONFLICT DO NOTHING`, `notification.created` via `events.Publish` when inbox); `Poke()`
- [x] 1.4 `render.go`: view `{id, type, createdAt, read, title, text, link, links}`; kata paths resolved by SQL from `kata_id`
- [x] 1.5 Tests: actor dropped, both channels off → no row, inbox off → no event, idempotency key, rollback leaves nothing, renamed kata link

## 2. Endpoints

- [x] 2.1 `handlers.go`, `routes.go`: `GET /api/v1/me/notifications` (state, after, limit, `unread`), `GET`/`PATCH …/{id}`, `PATCH …` with `until`; `notification.read` events
- [x] 2.2 `GET`/`PUT /api/v1/me/notification-preferences` (all-or-nothing validation)
- [x] 2.3 Tests: paging and filter, another user's id → 404, email-only not listed, mark one/all with `until`, `read:false` on all → 400, unknown type → 400 and nothing stored, anonymous → 401

## 3. Email sender and retention

- [x] 3.1 `sender.go`: loop per Decision 7 (claim with `FOR UPDATE SKIP LOCKED`, render, `mail.Send` with 30 s timeout, `sent` / retry after 1 and 10 min / `failed` after 3), poke and 30 s timer; hourly retention delete
- [x] 3.2 `backend/cmd/api/main.go`: build the service with the existing `mail.Sender`, `KATALOG_PUBLIC_URL` and instance name; `go notificationsSvc.Run(runCtx)`
- [x] 3.3 Tests with `mail/mailtest`: one email, subject prefix, absolute links, unverified → none, failure then success, two concurrent senders send once, 181-day-old row deleted

## 4. Producers

- [x] 4.1 `attempt_started`: register; `Notify` in `attempts` start transaction with `katas.Writers`; poke after commit
- [x] 4.2 `kata_starred`: register; `Notify` in the star handler only when a row was inserted, key `kata_starred:<kata>:<user>`
- [x] 4.3 Tests: learner starts → author notified, own attempt → nothing, platform kata → admins, star/unstar/star → one notification, unstar → nothing

## 5. Web

- [x] 5.1 Kit: `kt-split` (two slots, one column below 48rem), used by the Files tab too; user-menu count badge and accessible name
- [x] 5.2 `www`: `NotificationsService` (unread count; refresh on sign-in, `notification.created`, `notification.read`)
- [x] 5.3 `pages/account/account.ts`: tabs Inbox and Notifications; routes `inbox`, `inbox/:id`, `notifications`
- [x] 5.4 `pages/account/inbox/`: list (filter in URL, load more, unread marks), detail (links, mark unread), mark all read with `until`, empty state, phone layout, live refresh
- [x] 5.5 `pages/account/notifications/`: switches per type and channel, save on change, error restores, unverified-email notice
- [x] 5.7 Inbox entry in the side nav's Account group (gray 0 / red count, accessible name, kit `badgeMuted`/`ariaLabel`), unit spec and Playwright `inbox-nav.spec.ts`
- [x] 5.8 Inbox page as two cards (Inbox 3/12 with filter, mark all, scrolling list; message 9/12), equal height, stacked under 48rem; unit and e2e (desktop and phone)
- [x] 5.6 Specs for the pages and the menu count; on the stack: start an attempt as `bob` at `alice`'s kata, see the count and inbox entry as `alice`, turn email on, see the mail in Mailpit
