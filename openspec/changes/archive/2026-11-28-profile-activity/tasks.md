## 0. Preconditions

- [x] 0.1 Confirm `profile-hub` is archived (its "Profile settings" text is the base of this change's MODIFIED block) and check whether `top-bar` is archived; if this change will be archived before `top-bar`, drop the "Browse katas" sentence and scenario from this change's "Dashboard" delta (design.md Context)

## 1. Setting `showActivity` (backend)

- [x] 1.1 Migration `backend/migrations/000NN_user_show_activity.sql` with the next free number: `ALTER TABLE users ADD COLUMN show_activity boolean NOT NULL DEFAULT true` (Down drops it); register it in `migrations.go` if needed
- [x] 1.2 `identity.User.ShowActivity`; `meBody.showActivity`; `PatchMe` accepts `showActivity` as a JSON boolean only (absent = unchanged; `null`, strings, numbers → 400 `bad_request`, nothing changed)
- [x] 1.3 Tests in `backend/internal/identity/me_test.go`: new user reads `showActivity` true; patch to false and back; `null` and `"no"` rejected with the setting unchanged

## 2. Shared activity route (backend)

- [x] 2.1 `profiles`: export the lookup-and-visibility half of `Handler` (e.g. `Visible(ctx, gdb, viewer, handle)`), and make `Handler` use it; existing profile tests stay green
- [x] 2.2 `attempts/activity.go`: factor the `UNION ALL` into `events(ctx, userID)`; `Activity` uses it unchanged; add `SharedActivity` returning its own type `{timeZone, from, to, days, streaks}` from `events` + `bucket`, without the manifest/coverage query
- [x] 2.3 Factor `tz` parsing out of `ActivityHandler`; add the handler for `GET /api/v1/users/{handle}/activity`: tz first (400), then `profiles.Visible` (404 via `httpx.NotFound`), then `show_activity` false and requester not the user (same 404), then 200
- [x] 2.4 Mount the route in `attempts.Mount` without `RequireUser`
- [x] 2.5 Api tests, visibility: the matrix of design.md Decision 3 (anonymous, signed-in, owner, admin × public, signed_in, private, pending), each 404 body equal to the body for a handle nobody has; handle matched case-insensitively
- [x] 2.6 Api tests, opt-out: sharing off → 404 for another user and for an admin, 200 for the user; turning it back on restores 200
- [x] 2.7 Api tests, no kata data leaked: top-level keys exactly `timeZone, from, to, days, streaks`; each day's keys exactly `date, started, submitted, passed, published, reviewed`; raw body contains no kata slug, kata short id, kata/version/attempt/submission/review UUID of the fixture; an event at a private kata is counted on its day
- [x] 2.8 Api tests, content: days and streaks equal those of `GET /api/v1/me/activity` for the same user, `tz` and clock; `?tz=Mars/Olympus` → 400 for an existing, a hidden and a missing handle alike
- [x] 2.9 `development/dev test` and `development/dev check` pass

## 3. Web app

- [x] 3.1 `shared/src/models.ts`: `SharedActivity` (`timeZone`, `from`, `to`, `days: ActivityDay[]`, `streaks`), `Me.showActivity`
- [x] 3.2 `pages/profile/overview.ts`: section "Activity" between the stats and "Newest katas": `kt-heatmap` with the dashboard's kind labels (share the `KINDS` constant rather than copying it), current and longest streak as `kt-stat`s; requested with the browser's time zone; 404 → no section; other errors → error with retry in the section only
- [x] 3.3 Own profile with `showActivity` false: section shown with the muted note "Only you can see this" linking to `/<handle>/settings#profile`
- [x] 3.4 `pages/settings/profile-section.ts`: switch "Show my activity on my profile" with its explanation, initialised from `/me`, sent as `showActivity` on Save
- [x] 3.5 Unit tests (ui-check) for the Overview: tooltip of a busy day shows the date and counts per kind; streaks shown; request URL carries `tz` from the browser; 404 → no section and the rest shown; 500 → section error with retry; own profile with sharing off shows the note and link; own profile with sharing on shows no note
- [x] 3.6 Unit tests (ui-check) for the settings Profile section: switch reflects `showActivity`; turning it off and saving sends `showActivity: false`
- [x] 3.7 Dashboard unit test unchanged in behaviour (private sections still only on `/dashboard`); `development/dev ui-check` passes

## 4. End-to-end

- [x] 4.1 `e2e/tests/profile-activity.spec.ts`: an author submits an attempt; an anonymous visitor opens the author's public profile and sees the "Activity" heatmap with today's cell naming "1 submitted" and no kata name in the section
- [x] 4.2 Same spec: the author turns off "Show my activity on my profile" in `/<handle>/settings#profile`; the anonymous visitor (and another signed-in user) no longer sees the section while the rest of the Overview shows; the author's own profile shows it with "Only you can see this"; turning it back on restores the section
- [x] 4.3 Same spec: the profile does not show katas passed, open attempts, practice time or languages
- [x] 4.4 `development/dev e2e` passes

## 5. Wrap-up

- [x] 5.1 `npx openspec validate profile-activity --strict` passes
- [ ] 5.2 Stage the work for the owner's review (no commit without review)
