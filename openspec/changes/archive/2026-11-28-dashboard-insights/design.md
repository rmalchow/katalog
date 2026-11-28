## Context

`/dashboard` (`frontend/projects/www/src/app/pages/dashboard/`) currently renders four `kt-list`s, each
fed by an existing endpoint:

| Section            | Request                                   | Also shown at  |
|--------------------|-------------------------------------------|----------------|
| Open attempts      | `GET /api/v1/attempts?state=open`         | `/attempts`    |
| Completed attempts | `GET /api/v1/attempts?state=completed`    | `/attempts`    |
| My katas           | `GET /api/v1/katas?owner=<me>` + one `GET …/attempts?limit=1` per kata for the counts | `/katas/mine` |
| Workspaces         | `GET /api/v1/workspaces`                  | `/workspaces`  |

Every section repeats a page that is already one click away in the side navigation. The owner wants the
dashboard to show what no other page shows: a picture of *how* and *how much* the user practises.

Owner decisions (2026-11-28), asked before this change was written:

1. Heatmap sources: **learning + authoring + reviewing** (not learning only, not submissions only).
2. Graph: **stacked weekly activity over 12 weeks** (not a cumulative "katas passed" line, not practice
   time per month).
3. The lists: **a slim "Continue" strip** of three open attempts; the rest leaves the dashboard.
4. Visibility: **dashboard only**; nothing on the public profile in this change.

### Vocabulary used below

- **Heatmap**: GitHub's "contribution graph". A grid of small squares, one per day, laid out in columns of
  seven (one column per week, Monday at the top). The darker the square, the more happened that day.
  53 columns cover a year plus the partial current week.
- **Activity kind**: one of the five things that make a day count. Each is a row that already exists in
  the database with its own timestamp, so nothing new has to be recorded:

  | Kind        | Source row                                                           | Timestamp column          |
  |-------------|----------------------------------------------------------------------|---------------------------|
  | `started`   | `attempts` joined to `repositories` with `owner_id` = me              | `attempts.created_at`     |
  | `submitted` | `submissions` of those attempts                                       | `submissions.created_at`  |
  | `passed`    | those attempts with `status = 'passed'`                               | `attempts.passed_at`      |
  | `published` | `kata_versions` of `katas` whose repository `owner_id` = me           | `kata_versions.created_at`|
  | `reviewed`  | `reviews` with `reviewer_id` = me and `reviewer_kind = 'human'`        | `reviews.created_at`      |

- **Streak**: consecutive calendar days, each with at least one activity of any kind.
- **Coverage**: what the user's *passed* katas taught: their `languages`, `tools`, `topics` and
  `difficulty`, taken from the manifest (`kata_versions.manifest`) of the version the user passed.

## Goals / Non-Goals

**Goals:**

- One request (`GET /api/v1/me/activity`) gives the whole picture; the page draws it.
- Days are the *learner's* days: a submission at 00:30 in Berlin belongs to that Berlin day.
- Charts are readable in light and dark mode, keyboard-operable, and have a text alternative.
- The chart components live in the shared kit so the admin app can reuse them (instance-wide activity is
  an obvious later use).

**Non-Goals:**

- Public profile display, badges, scores, leaderboards. Scoring is a deferred proposal
  (`docs/proposals/scoring/`) and must not be pre-empted by numbers invented here.
- Measured practice time. Katalog does not observe how long anyone works; the only time it knows is the
  author's `estimatedMinutes`. The number is labelled "estimated" everywhere.
- Push activity (git pushes that are not submissions). `repositories.pushed_at` only keeps the *last*
  push, so a history cannot be derived without a new table. See Decision 2.
- A chart library.

## Decisions

### Decision 1: One aggregate endpoint under `/api/v1/me`, served by the attempts package

`GET /api/v1/me/activity?tz=Europe/Berlin` answers, for `bob` on Saturday 2026-11-28:

```json
{
  "timeZone": "Europe/Berlin",
  "from": "2025-11-24",
  "to": "2026-11-28",
  "days": [
    { "date": "2026-11-20", "started": 1, "submitted": 2, "passed": 1, "published": 0, "reviewed": 0 },
    { "date": "2026-11-25", "started": 0, "submitted": 2, "passed": 1, "published": 0, "reviewed": 0 }
  ],
  "totals": {
    "katasPassed": 3, "openAttempts": 2, "submissions": 14,
    "versionsPublished": 0, "reviewsPosted": 0, "practiceMinutes": 150
  },
  "streaks": { "current": 0, "longest": 4 },
  "coverage": {
    "languages": [ { "slug": "go", "katas": 2 }, { "slug": "typescript", "katas": 1 } ],
    "tools":     [ { "slug": "docker", "katas": 1 } ],
    "topics":    [ { "slug": "concurrency", "katas": 2 }, { "slug": "testing", "katas": 1 } ],
    "difficulty": { "beginner": 1, "intermediate": 2, "advanced": 0 }
  }
}
```

- **Only days with activity are listed.** A year has up to 371 cells; most are empty for most people.
  The client fills the gaps from `from`/`to`. This keeps the payload small and the shape obvious.
- **`/me/…` rather than `/users/{handle}/activity`**: the data is private (owner decision 4). A
  `/users/{handle}` path would invite "why can't I read someone else's?" and need a visibility rule this
  change does not want to define. A public variant can be added later beside it.
- **Mounted from `backend/internal/attempts`**: four of the five kinds and all of coverage come from
  attempts, submissions and reviews, which that package owns; `kata_versions` it already reads (see
  `PassedKataIDs` in `passed.go`). `identity` owns the other `/api/v1/me` routes, but it knows nothing
  of attempts. Pulling the aggregation into a new `activity` package was considered and rejected: it would
  be a package with one handler that reaches into another package's tables.
- **Rejected: reusing the existing list endpoints and aggregating in the browser.** `GET /api/v1/attempts`
  returns attempts but not submission timestamps, nor review or publishing history; the page would need
  one detail request per attempt (`N+1`, the same shape the old "My katas" counts already had, see the
  `ponytail` comment in `dashboard.ts`). One server-side aggregate replaces all of that.

### Decision 2: Derive activity from existing timestamps, no event table

Every kind maps to a row with a creation time (table in *Vocabulary*). One `UNION ALL` query yields
`(kind, at)` rows for the user; Go buckets them into days. No migration.

- **Rejected: a new `activity_events` table written on every action.** It would record exactly what the
  existing rows already record, and it would need back-filling for everything that happened before. It
  is the right tool for the deferred scoring proposal (whose *event log* is its first part), not for this.
- **Consequence: plain pushes don't count.** A learner who pushes ten times and never submits shows an
  empty day. That matches the vocabulary: a *submission* is the unit of work in Katalog (attempts spec,
  "Submissions"); pushes are saving. Recorded as a non-goal above.
- **Passed is counted once per attempt**, on `passed_at`. An attempt can receive several passing reviews;
  `passed_at` is set by the first (attempts spec, "Attempt status and progress"), so later ones don't
  inflate the day.
- **The learner's own `ai` reviews do not count as `reviewed`.** The learner's agent posts them on the
  learner's behalf right after each submission (reviews spec, "Reviewer kinds"), so they would double
  every submission. `reviewed` means *reviewing someone else's work*, which only `human` reviews are.

### Decision 3: Bucket days in Go with the browser's IANA time zone

The page sends `Intl.DateTimeFormat().resolvedOptions().timeZone` (for example `Europe/Berlin`) as `tz`.
The handler checks it with `time.LoadLocation`; failure is `400 bad_request`. Each timestamp is converted
with `t.In(loc)` and its date taken. Worked example:

| Recorded (UTC)          | `tz=UTC`   | `tz=Europe/Berlin` | `tz=America/New_York` |
|-------------------------|------------|--------------------|-----------------------|
| 2026-11-24T23:30:00Z    | 2026-11-24 | **2026-11-25**     | 2026-11-24            |
| 2026-11-25T03:00:00Z    | 2026-11-25 | 2026-11-25         | **2026-11-24**        |

- **Why Go and not `AT TIME ZONE` in SQL:** Postgres and Go each carry their own copy of the time-zone
  database. A name one accepts and the other doesn't would give a 500 instead of a 400. Bucketing in Go
  validates and converts with the same table. The binary imports `time/tzdata` so the result does not
  depend on the container image having `/usr/share/zoneinfo`.
- **Cost:** the query returns one row per activity, all time (streaks need all time, Decision 4). For a
  single user that is hundreds to low thousands of rows. Fine. If it ever is not, the upgrade is to
  group by UTC hour in SQL and bucket hours in Go, which is still exact for every zone with whole-hour
  offsets (and needs a quarter-hour grouping for the few without).
- **Rejected: bucketing in the browser** from raw timestamps. It would mean shipping every timestamp to
  the browser, and totals and streaks would have to be computed twice (browser for the page, server for
  any later CLI/MCP use).

### Decision 4: The window, streaks and totals

- **Window**: from the Monday 52 weeks before the Monday of the current week, to today. On Saturday
  2026-11-28 that is `2025-11-24` … `2026-11-28`: 52 full weeks plus the current partial week = 53
  columns, the last one ending on Saturday. Weeks start on **Monday** (ISO 8601, and the owner's locale).
  GitHub starts on Sunday; there is no reason to copy that.
- **Totals are all-time**, not per window. "Katas passed: 3" that silently drops a kata passed 13 months ago
  would read as a bug.
- **Current streak** includes a grace day: if today has no activity *yet*, the run ending yesterday
  still counts. Otherwise every streak would read 0 each morning until the learner did something, which is
  discouraging and not what anyone means by "my streak". Worked example, today = Saturday 28:

  | Active days                   | current | longest |
  |-------------------------------|---------|---------|
  | 25, 26, 27, 28                | 4       | ≥ 4     |
  | 25, 26, 27 (nothing today yet)| 3       | ≥ 3     |
  | 24, 25, 26 (nothing 27, 28)   | 0       | ≥ 3     |

- **Longest streak is all-time**, computed over all activity days, also outside the window.
- **Practice time** = sum of `estimatedMinutes` of each distinct passed kata, taken from the
  **most recently passed** version. `bob` passed `go-worker-pool` 1.0.0 (45 min) and later 1.1.0 (60 min):
  60 minutes, one kata. Summing both would reward re-doing the same kata, and the newest version is the
  author's current estimate.
- **Rejected: weighting the heatmap by kind** (for example *passed* = 3 points). Any weight is an
  invented score, which belongs to the scoring proposal. A day's shade is the plain count of activities.

### Decision 5: Coverage from passed versions' manifests

For each distinct passed kata, take the manifest of the most recently passed version (same rule as practice
time) and count its `languages`, `tools`, `topics` and `difficulty`. Lists are sorted by count descending,
then slug, so the order is stable between refreshes. Coverage returns slugs only; the page turns `go` into
"Go" with its icon through the existing tech registry (`frontend/projects/shared/src/kit/tech/registry.ts`),
the same way the catalogue filters do.

- **Rejected: coverage from all attempts, including open ones.** "Languages covered" was asked as
  "completed katas"; an attempt abandoned after five minutes covered nothing.
- **Rejected: classification from the kata's *latest* version** rather than the passed one. If the author
  adds `docker` in 2.0.0, a learner who passed 1.0.0 did not practise Docker.

### Decision 6: Page layout

```
┌──────────────────────────────────────────────────────────────────────────────┐
│ Welcome back, @bob                                                           │
│ ┌────────┐ ┌────────┐ ┌────────┐ ┌──────────────┐ ┌───────────────────┐      │
│ │   3    │ │   2    │ │   14   │ │  0 days      │ │  2 h 30 min       │      │
│ │ passed │ │ open   │ │ submis.│ │ streak · 4   │ │ practice (est.)   │      │
│ └────────┘ └────────┘ └────────┘ │ longest      │ └───────────────────┘      │
│                                  └──────────────┘                            │
│ Activity · 31 in the last year                                               │
│      Dec  Jan  Feb  Mar  Apr  May  Jun  Jul  Aug  Sep  Oct  Nov              │
│ Mon  ▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▣                  │
│ Wed  ▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▣■                  │
│ Fri  ▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▢▣▢▢                  │
│                                                Less ▢ ▣ ▣ ■ ■ More           │
├────────────────────────────────────┬─────────────────────────────────────────┤
│ Last 12 weeks                      │ Languages covered                       │
│      ▆                             │ [go] Go ··············· 2               │
│   ▃  █     ▂        ▅  █           │ [ts] TypeScript ······· 1               │
│ ▁ █  █  ▂  █     ▃  █  █  ▂        │ Tools  [docker] Docker 1                │
│ ─────────────────────────────────  │ Topics #concurrency 2 · #testing 1      │
│ ■ started ■ submitted ■ passed …   │ Difficulty ▕██▏▕████▏▕  ▏ 1 · 2 · 0      │
├────────────────────────────────────┴─────────────────────────────────────────┤
│ Continue                                                     All attempts →  │
│ [go] Worker pool     needs corrections   2/3 ▓▓▓▓░░  2 h ago                 │
│ [ts] Typed events    in progress         0/4 ░░░░░░  yesterday               │
└──────────────────────────────────────────────────────────────────────────────┘
```

- Numbers first: they answer "how am I doing" at a glance; the heatmap explains them.
- On phones the heatmap scrolls horizontally inside its own focusable region (like the tables already do,
  UAT round 2), scrolled to the right end (today) on first render, and the two-column row stacks.
- The authoring numbers (versions published, reviews posted) appear as extra stat tiles only when non-zero,
  so a pure learner does not see two zeros about things they never do.
- "Continue" uses the existing `GET /api/v1/attempts?state=open` (already ordered by last activity) and
  shows the first three rows in the existing `kt-row` layout. It is a separate request so it fails
  independently of the activity (spec scenario "Section failure").

### Decision 7: Charts are kit components drawn as SVG

Three new components in `frontend/projects/shared/src/kit/data/` (`kt-progress` stays in `kit/core/`):

- `kt-stat`: value, label, optional secondary line. Plain HTML, not a chart.
- `kt-heatmap`: inputs `from`, `to`, `days` (date → counts per kind), `kinds` (labels). Renders one SVG
  `rect` per day.
  - **Shade levels**: 0 for an empty day; levels 1–4 by the quartiles of the *non-zero* day totals in the
    window, which is GitHub's approach. A fixed scale (1, 2–3, 4–6, 7+) was rejected: a heavy author and a
    once-a-week learner would each see a one-colour grid.
  - **Keyboard**: the grid is one tab stop (`role="grid"`, roving `tabindex`). Arrow keys move by day (up
    and down) and by week (left and right), Home/End jump to the first and last day. The focused or
    hovered cell shows the existing `kt-tooltip` with "Tue 25 Nov 2026 · 2 submitted · 1 passed".
    Rejected: one tab stop per cell (371 stops to get past it).
  - **Text alternative**: the SVG has an `aria-label` summary ("31 activities in the last year, busiest
    day 2026-11-25 with 3"); each cell's accessible name is its tooltip text, so a screen reader exploring
    the grid hears the same as a sighted user.
- `kt-stacked-bars`: inputs `series` (kind, label, colour token) and `groups` (label, values). One SVG bar
  per group, segments stacked in series order, a legend, and a visually hidden `<table>` with the same
  numbers as the text alternative. The dashboard groups `days` into the last 12 ISO weeks on the client;
  the server does not need a second shape.

**Colour tokens.** The kit has only one blue ramp and status colours today. This change adds
`--heat-0` … `--heat-4` (a single-hue blue ramp from the surface colour to `--blue-700`) and
`--chart-1` … `--chart-5` (five categorical colours for the five kinds), each redefined in the dark theme in
`frontend/projects/shared/src/styles/_tokens.scss`. Colours are chosen with the `dataviz` skill's
validator (contrast against the surface, distinguishable with common colour-vision deficiencies);
the series are also distinguishable by their order in the stack and the legend, not only by colour.

- **Rejected: chart.js** (what the owner's automation v3 app uses, per the UI direction note). A heatmap is
  371 rectangles and a stacked bar is a few dozen. A canvas library would add ~70 kB, would need its own
  dark-mode wiring and would draw to `<canvas>`, which is opaque to keyboard and screen readers. Plain
  SVG uses the CSS tokens directly and is easy to test in the DOM.

### Decision 8: Live refresh

The page subscribes through the existing `Events` service (web-app "Live updates") and refetches both
the activity and the Continue strip on `attempt.updated`, `submission.created`, `review.posted` and
`kata.version.published`. All four are already delivered to the learner and to the kata's writers
(live-events spec, "Event types and recipients"), which covers every kind:

| Kind        | Event that reaches the user                                   |
|-------------|---------------------------------------------------------------|
| started     | `attempt.updated` (the learner)                               |
| submitted   | `submission.created` (the learner)                            |
| passed      | `review.posted` (the learner)                                 |
| published   | `kata.version.published` (the kata's writers)                 |
| reviewed    | `review.posted` (the kata's writers, which the reviewer is)   |

An author also receives events about *other* learners' attempts at their katas; the refetch then returns the
same numbers. That costs one cheap request per coalesced burst and was accepted rather than filtering
events by "is this mine", which the events (invalidations, not data) can't tell anyway.

## Risks / Trade-offs

- [Activity looks thin for users whose work is mostly pushes] → Decision 2 records why submissions are
  the unit. If owners find the heatmap too sparse, a push log is a separate, small change (a
  `repository_pushes` table written by the git server).
- [All-time row scan per request] → bounded by one user's history; Decision 3 names the upgrade path.
- [Streaks may push people toward daily grinding] → shown, but not emphasised (one tile among five, no
  badge, no notification). Scoring, if it ever comes, decides about incentives.
- [The browser reports a time zone Go does not know (very new IANA names)] → the page falls back to
  requesting without `tz` (UTC) when it receives `400 bad_request`, so the dashboard still renders.
- [Removing lists people used from the dashboard] → every removed list has its own page in the side
  navigation, and the Continue strip links to `/attempts`.

## Migration Plan

No data migration. Deploy api and ui together as usual; an old ui against the new api still works (the
old endpoints are unchanged), and the new ui needs the new endpoint. Rollback = revert the commit.

## Open Questions

None. The four product questions were settled by the owner on 2026-11-28 (Context).
