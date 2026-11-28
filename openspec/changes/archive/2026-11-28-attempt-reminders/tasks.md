All paths are relative to the repository root. Read `design.md` first. Implement after `notifications`
(`Register`, `Notify`, idempotency key, email sender); archive after it (this change ADDS to its
`notifications` spec). Independent of `review-requests`. Each group ends green with `development/dev check`
and `development/dev test`. No migration, no environment variable. Groups 1 and 2 are backend only; group 3 is the frontend-only
top-bar inbox icon (design.md Decision 7).

## 1. Reminder type and job

- [x] 1.1 `backend/internal/attempts/reminders.go`: register `attempt_reminder` (inbox on, email on) with its renderer (title, up to 10 attempt links most recent first, "and n more", link to `/attempts?state=open`)
- [x] 1.2 Week arithmetic: Monday 08:00 UTC of the current ISO week, key `attempt_reminder:<ISO year>-W<ww>`, idle cutoff = that time − 7 days; injected clock
- [x] 1.3 `RunReminders(ctx)`: 15-minute timer; before Monday 08:00 do nothing; else batches of 500 due users (Decision 2 query, excluding both-channels-off preferences), per user a transaction with `Notify` and the key; poke the email sender
- [x] 1.4 `backend/cmd/api/main.go`: `go attemptsSvc.RunReminders(runCtx)`

## 2. Tests

- [x] 2.1 Due and not due: idle attempt listed and recent one not; all recent → none; only passed → none; inactive user → none; both channels off → none and not re-queried
- [x] 2.2 Idempotency: two concurrent runs (two goroutines) on Monday 08:05 → one row per user, one email
- [x] 2.3 Time: Sunday 23:59 and Monday 07:59 → nothing; Wednesday first pass after an outage → created with Monday's cutoff; next week's Monday → new key; week 2026-W53 and 2027-W01 keys
- [x] 2.4 Content: 13 idle attempts → 10 listed and "3 more"; email body has absolute links and the settings link
- [ ] 2.5 On the stack: set the clock in a test build or wait for Monday; check the inbox entry and Mailpit (owner)

## 3. Top-bar inbox icon

- [x] 3.1 Implementation and specs: `www` top bar shows the message icon with the live counter (gray 0 / red n, "Inbox, n unread" / "Inbox, no unread", links to `/account/inbox`, signed in only); side-nav Inbox entry, kit `badgeMuted`/`ariaLabel` and the Account entry's `exact` removed; user menu keeps "Inbox" without count; `nav.spec.ts` updated; spec delta `specs/web-app/spec.md`
- [x] 3.2 e2e: `e2e/tests/inbox-nav.spec.ts` (desktop and phone width) and `notifications-email.spec.ts` use the top-bar icon
