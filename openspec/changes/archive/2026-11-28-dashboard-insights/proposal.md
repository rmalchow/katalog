## Why

`/dashboard` today is four lists (open attempts, completed attempts, my katas, workspaces), and every one
of them also has its own page: `/attempts`, `/katas/mine`, `/workspaces`. The dashboard repeats the
navigation instead of telling the learner anything they could not see elsewhere: how regularly they
practise, how far they have come, and which languages and tools their passed katas have covered.

The owner asked (2026-11-28) for a personal dashboard in the spirit of GitHub's contribution graph:
a "heatmap" of activity, headline numbers, a graph, and "languages covered".

## What Changes

- **New api endpoint `GET /api/v1/me/activity`**: one aggregate of the signed-in user's own activity,
  answered for the time zone the browser names (`?tz=Europe/Berlin`), so that "Tuesday" means the
  learner's Tuesday and not UTC's. It returns:
  - **days**: for each day of the last 53 weeks on which something happened, a count per kind of
    activity. The five kinds are *started* (an attempt was started), *submitted* (a submission was
    recorded), *passed* (an attempt reached `passed`), *published* (a version of a kata the user owns was
    published) and *reviewed* (the user posted a `human` review of someone else's submission);
  - **totals**: katas passed, open attempts, submissions, kata versions published, human reviews posted,
    and an *estimated* practice time (the sum of `estimatedMinutes` of the katas passed);
  - **streaks**: the current and the longest run of consecutive active days;
  - **coverage**: the languages, tools, topics and difficulties of the katas the user has passed, each with
    a count of katas.
- **`/dashboard` redesigned** (a **BREAKING** change to the page's contents, not to any api):
  - a heatmap: one cell per day for the last 53 weeks, shaded by how much happened, with a per-kind
    breakdown on hover and on keyboard focus;
  - a row of headline numbers (katas passed, open attempts, submissions, streak, estimated practice time;
    publishing and reviewing numbers only for users who have any);
  - a stacked bar graph of the last 12 weeks, one bar per week, split by kind;
  - "Languages covered": the languages and tools of passed katas with their technology icons and counts,
    the topics, and the mix of difficulties;
  - a slim "Continue" strip: the three most recently active open attempts, with a link to all attempts.
  - The completed-attempts, my-katas and workspaces lists leave the dashboard. Their pages stay in the
    navigation unchanged.
- **Charts are drawn by the app itself** as SVG with the kit's colour tokens, as shared kit components
  (`kt-heatmap`, `kt-stacked-bars`, `kt-stat`), so the admin app can use them later. No chart library.
- The dashboard stays private: nothing of this appears on the public profile `/u/<handle>`.

## Capabilities

### New Capabilities

- `activity`: the signed-in user's own activity aggregate: what counts as activity and on which day,
  totals, streaks and coverage of passed katas, served by `GET /api/v1/me/activity`.

### Modified Capabilities

- `web-app`: requirement "Dashboard" is rewritten: heatmap, numbers, weekly graph, languages covered and
  the Continue strip replace the four lists; live refresh follows the activity's events.

## Impact

- **Backend**: a new read-only endpoint in `backend/internal/attempts` (it already owns attempts,
  submissions and reviews and reads kata versions); no migration, no new table. All numbers are derived
  from timestamps that already exist (`attempts.created_at`, `attempts.passed_at`,
  `submissions.created_at`, `reviews.created_at`, `kata_versions.created_at`).
- **Frontend**: `frontend/projects/www/src/app/pages/dashboard/` rewritten; new chart and stat
  components and chart colour tokens in `frontend/projects/shared`; the `/kit` demo page shows them.
- **CLI, MCP**: none. The endpoint is reachable with a `katalog`-scoped token like the rest of `/api/v1`,
  but no tool or command uses it in this change.
- **Specs**: new `openspec/specs/activity/spec.md`; `web-app` "Dashboard" replaced.
