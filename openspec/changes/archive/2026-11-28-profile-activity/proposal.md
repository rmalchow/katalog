## Why

Today a user's **activity** (what they did on which day: attempts started, submissions, passed attempts,
published kata versions, human reviews) is visible only to themselves, on `/dashboard`, read from
`GET /api/v1/me/activity`. The dashboard spec (web-app "Dashboard") even promises: "Nothing of the
dashboard SHALL appear on the public profile". That was the deliberate choice of `dashboard-insights`
(its design.md Decision 1 kept the endpoint under `/me` and noted "a public variant can be added later
beside it").

The owner reversed that on 2026-11-28 (settled): the profile shows the user's activity to everyone who can
see the profile, **like GitHub's contribution graph**, and each user can switch it off in Settings
(a per-user **opt-out**: on unless the user turns it off, as opposed to an opt-in that is off until turned
on). The motivation is the same as on GitHub: a profile that shows that someone practises regularly says
more about them than a list of katas, and most Katalog users are learners who author no katas at all, so
their profile Overview (built by `profile-hub`) is otherwise nearly empty.

What is shared is **how much and when, not what**. `alice` visiting `/bob` should see that `bob` submitted
twice and passed an attempt on 2026-11-25 and has practised four days in a row; she should not learn
which kata it was, how many attempts `bob` has abandoned, or which languages he has (not) covered.

## What Changes

- **New api route `GET /api/v1/users/{handle}/activity?tz=Europe/Berlin`.** It answers with the same
  window (the 53 week columns of the heatmap, Monday 52 weeks before this week up to today) and the same
  per-day counts per kind as `GET /api/v1/me/activity`, plus the **streaks** (the current run of
  consecutive active days and the longest run ever). It leaves out everything else the dashboard has:
  the totals (katas passed, open attempts, submissions, versions published, reviews posted, practice
  minutes), the coverage (languages, tools, topics, difficulties of passed katas), and of course any kata
  name or id. Example for `bob`, requested by `alice` on Saturday 2026-11-28:

  ```json
  { "timeZone": "Europe/Berlin", "from": "2025-11-24", "to": "2026-11-28",
    "days": [ { "date": "2026-11-25", "started": 0, "submitted": 2, "passed": 1, "published": 0, "reviewed": 0 } ],
    "streaks": { "current": 4, "longest": 9 } }
  ```

- **Who gets an answer.** Exactly those who may see the profile (profiles "Profile visibility": `public`
  profiles to everyone, `signed_in` profiles to signed-in users, `private` ones to their owner and
  admins). Anyone else gets `404 not_found`, byte for byte what a handle nobody has gets, so the route
  cannot be used to probe whether a hidden user exists. A user who switched sharing off is answered the
  same 404 to everyone (admins included) except themselves.
- **New account setting `showActivity`**, a boolean, `true` by default, on the user row (new column
  `users.show_activity`, migration with the next free number at implementation time, `00017` today). It is
  read and written like the tagline: part of `GET /api/v1/me` and `PATCH /api/v1/me`.
- **Settings page:** the Profile section of `/<handle>/settings` (the single settings page `profile-hub`
  is building right now) gets a switch "Show my activity on my profile".
- **Profile Overview:** `/<handle>` gets a section "Activity" with the same heatmap component the
  dashboard uses (`kt-heatmap`: one small square per day, darker the busier the day, with a tooltip on
  hover and keyboard focus that lists the day's counts per kind) and the two streaks. The page asks for
  the activity in the **viewer's** time zone. On your own profile the section is there even with sharing
  off, with the muted note "Only you can see this".
- **The dashboard's privacy sentence is narrowed.** "Nothing of the dashboard SHALL appear on the public
  profile" becomes: of the dashboard only the heatmap and the streaks appear on the profile; the other
  headline numbers, the 12-week graph, the coverage and the Continue strip (the three most recent open
  attempts) stay private.

Not in this change: a CLI command or MCP tool for someone else's activity; an instance-wide default for
`showActivity`; live refresh of the profile's activity; a per-kind or per-kata breakdown for others.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `activity`: adds "Shared activity" (the new route, what it contains, who gets it).
- `identity`: "Account self-service" gains the `showActivity` setting.
- `web-app`: adds "Profile activity" (the Overview section); modifies "Profile settings" (the switch,
  written against `profile-hub`'s text) and "Dashboard" (the narrowed privacy sentence, written against
  `top-bar`'s text).

## Impact

- **Backend:**
  - `backend/internal/attempts/activity.go`: the event query is factored out of `Service.Activity` so a
    new `Service.SharedActivity` can bucket the same events without the coverage query; the `tz`
    parsing is shared by both handlers; the new handler lives beside `ActivityHandler`.
  - `backend/internal/attempts/routes.go`: the route is mounted without `RequireUser`.
  - `backend/internal/profiles/profiles.go`: the "find by handle and check visibility" half of `Handler`
    becomes an exported function both the profile route and the activity route call.
  - `backend/internal/identity/`: `ShowActivity` on `User`, in `meBody` and `PatchMe`.
  - `backend/migrations/000NN_user_show_activity.sql`.
- **Frontend (www):** `pages/profile/overview.ts` (Activity section), `pages/settings/profile-section.ts`
  (the switch), `shared/src/models.ts` (`SharedActivity`, `Me.showActivity`).
- **CLI / MCP:** none.
- **Tests:** Go handler tests (visibility matrix, opt-out, exact response keys so no kata data leaks),
  ui-check unit tests, a Playwright spec in `e2e/tests/`.
- **Depends on:** `profile-hub` (the Overview tab and the settings page it modifies) and `top-bar`
  (whose text of "Dashboard" this change modifies). Both are in flight; see design.md "Context".
- **Behaviour change for existing users:** because the default is `true`, every existing user's activity
  becomes visible on their profile when this lands, without them doing anything. That is the owner's
  decision; design.md "Risks" discusses it.
