Read `design.md` first. One migration (`00030_attempt_abandon.sql`), no new dependency, binary or
environment variable.

## 1. Backend

- [x] 1.1 Migration `backend/migrations/00030_attempt_abandon.sql`: `attempts.abandoned_at timestamptz` (design.md Decision 2)
- [x] 1.2 `attempts.Attempt.AbandonedAt`, `Item.abandonedAt`, listing row and select (`handlers.go`, `views.go`, `models.go`)
- [x] 1.3 `attemptFilter`: `abandoned=exclude|include|only`, default exclude, 400 otherwise; shared by list and facets (Decision 3)
- [x] 1.4 `attempts/abandon.go`: `Service.Delete` through `repos.Service.Delete` with the learner and submission checks, notification deletion and `attempt.deleted`; `Service.SetAbandoned` without touching `updated_at`, publishing `attempt.updated`; routes `DELETE /api/v1/attempts/{id}`, `PUT|DELETE /api/v1/attempts/{id}/abandoned` (Decisions 1, 2, 4, 8)
- [x] 1.5 `notifications.DeleteAttempt`: delete by `attempt_id`, `notification.read {"user"}` to users with an unread one
- [x] 1.6 Weekly reminder (`attempts/reminders.go`): leave abandoned attempts out of due users and the list
- [x] 1.7 Tests (`attempts/abandon_test.go`): delete without submissions (404 after, notifications and repository gone, questionnaire unlinked, kata count), 409 with a submission, 403 for others, abandon/restore idempotent and without moving `updated_at`, listing parameter, reminder skips abandoned

## 2. CLI

- [x] 2.1 `katalog attempt abandon <attempt> [--yes]` and `katalog attempt restore <attempt>` (`cli/cmd_attempt_abandon.go`; Decision 6)
- [x] 2.2 `katalog attempts --abandoned`; attempt lookups include abandoned attempts (`cmd_attempt.go`)
- [x] 2.3 Fake api endpoints and tests (`cli/attempt_abandon_test.go`)

## 3. Web

- [x] 3.1 `Attempt.abandonedAt` in `shared/src/models.ts`
- [x] 3.2 Attempt page: danger zone "Abandon and delete" without submissions, "Abandon" section with submissions, "Abandoned" badge and restore notice, deleted state on `attempt.deleted` (Decisions 4, 5)
- [x] 3.3 My attempts: "Show abandoned" toggle (`abandoned=true` → `abandoned=include`), row badge and Restore (`lists/attempt-row.ts`)
- [x] 3.4 Refresh on `attempt.deleted` where lists refresh on `attempt.updated` (dashboard, catalogue, My katas, profile Katas, My attempts)
- [x] 3.5 Unit specs (attempt page, attempts list) and the e2e spec `e2e/tests/attempt-abandon.spec.ts`

## 4. Close

- [x] 4.1 `go build ./...`, `go vet`, gofmt, `ng build www` and `admin`, `npx openspec validate --strict --all`
