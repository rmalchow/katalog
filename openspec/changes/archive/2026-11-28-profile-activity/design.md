## Context

**Where activity lives today.** `dashboard-insights` (archived 2026-11-28) built `/dashboard` on one
aggregate endpoint, `GET /api/v1/me/activity?tz=…`, implemented in
`backend/internal/attempts/activity.go`. "Activity" there means five **kinds** of dated events, all
derived from timestamps that already exist (no event table):

| kind | source row | timestamp |
|---|---|---|
| `started` | `attempts` (the user owns the attempt's repository) | `attempts.created_at` |
| `submitted` | `submissions` on the user's attempts | `submissions.created_at` |
| `passed` | `attempts` that reached `passed` | `attempts.passed_at` |
| `published` | `kata_versions` of katas the user owns | `kata_versions.created_at` |
| `reviewed` | `reviews` with `reviewer_kind = 'human'` posted by the user | `reviews.created_at` |

`Service.Activity` runs one `UNION ALL` query over those five sources, then:
- `bucket` assigns every event to a **calendar day in the requested time zone** (`tz` is an IANA name
  such as `Europe/Berlin`; a submission at `2026-11-24T23:30:00Z` is on 2026-11-25 in Berlin) and fills
  the **window** (`from` = the Monday 52 weeks before this week's Monday, `to` = today; for Saturday
  2026-11-28 that is 2025-11-24 … 2026-11-28, which is exactly the 53 columns of the heatmap) and the
  **streaks** (`longest`: the longest run of consecutive days with any activity, over all time;
  `current`: the run ending today, or yesterday while today is still empty, otherwise 0);
- `cover` reads the manifest of every passed kata to compute the **coverage** (languages, tools, topics,
  difficulties) and the practice minutes;
- the totals (katas passed, open attempts, submissions, versions published, reviews posted) are counted.

The dashboard spec closes with "Nothing of the dashboard SHALL appear on the public profile", and
`dashboard-insights` design.md Decision 1 put the route under `/me` precisely so that no visibility
rule was needed, adding "a public variant can be added later beside it". This change is that variant.

**Who may see a profile.** profiles "Profile visibility": every user has an **effective visibility**,
their own setting (`users.profile_visibility`) or, when they have none, the instance default stored in
`instance_settings`. `public` → everyone; `signed_in` → any signed-in user; `private` → the owner and
admins; pending or disabled users → admins only. The check is `profiles.CanSee(viewer, target,
effective)` in `backend/internal/profiles/profiles.go`. Anyone who may not see a profile gets the
**same** `404 not_found` as for a handle nobody has ("hidden looks like missing"), so a 404 never
confirms that a user exists.

**In-flight changes this one builds on.**
- `profile-hub` (being implemented now) turns `/<handle>` into a page with tabs; its **Overview** tab
  shows three author numbers (`stats`: published katas, their stars, attempts started at them) and the
  three newest katas (`pages/profile/overview.ts` already exists on branch `mvp`). It also renames
  "Account pages" to **"Profile settings"** and makes `/<handle>/settings` one page of stacked sections
  (Profile, Security, Tokens, Applications, Notifications). This change's MODIFIED "Profile settings"
  is written against the text `profile-hub` gives it, and this change's ADDED "Profile activity" refers
  to the Overview tab that `profile-hub` defines in "Profile page" (which this change therefore does
  **not** modify). If `profile-hub` is archived first, as planned, both apply cleanly.
- `top-bar` (in flight, after `profile-hub`) modifies "Dashboard" to add the "Browse katas" link. This
  change's MODIFIED "Dashboard" is written against `top-bar`'s text, so it keeps that link and its
  scenario. Archive order therefore: `profile-hub`, `top-bar`, then `profile-activity`. If this change
  must be archived before `top-bar`, drop the "Browse katas" sentence and scenario from this delta
  first, and `top-bar` then carries both edits.
- `questionnaires` (a draft) also has a MODIFIED "Dashboard" written against an older dashboard; it is
  stale against both `top-bar` and this change and must be rebased whichever lands first.

## Goals / Non-Goals

**Goals:**
- Anyone who may see `/bob` sees *how much and when* `bob` has been active, GitHub-style, unless `bob`
  turned it off.
- No new way to learn *what* `bob` did: no kata names, ids, counts of open (abandoned) attempts, or
  coverage.
- No new way to learn *whether* a hidden user exists.
- Reuse the existing aggregation and heatmap; no second implementation of days or streaks.

**Non-Goals:**
- A CLI command or MCP tool for another user's activity.
- An instance-wide default for activity sharing (beyond the profile visibility that already gates it).
- Live refresh of the profile's activity.
- A finer opt-out (per kind, or "hide private katas only").

## Decisions

### Decision 1: A separate route `GET /api/v1/users/{handle}/activity`, not a field on the profile

`alice` opens `/bob`; the page makes two requests:

```
GET /api/v1/users/bob                              → 200 { handle, displayName, tagline, createdAt, stats }
GET /api/v1/users/bob/activity?tz=Europe%2FBerlin  → 200 { timeZone, from, to, days, streaks }
```

- The profile itself has no time zone; activity needs one (days are calendar days *of the viewer*,
  Decision 4). Putting `?tz=` on `GET /api/v1/users/bob` would make a cacheable, tz-free resource
  depend on a parameter only half of it uses.
- The two load and fail independently: a slow activity query (it reads all of a user's events) must not
  delay the header and the tabs.
- **Rejected: embedding activity in the profile response.** Every consumer of the profile (the Katas tab,
  the own-only tabs, any later CLI `katalog user bob`) would pay for the all-time event query.
- **Rejected: widening `/api/v1/me/activity` with `?user=bob`.** `/me` means "the caller"; a parameter
  that points it at someone else reads wrong and invites the private fields (totals, coverage) to leak
  through the same serializer.

### Decision 2: Content is days and streaks only; no totals, no coverage, no kata identifiers

The response, for `bob` requested on Saturday 2026-11-28 in Berlin:

```json
{
  "timeZone": "Europe/Berlin",
  "from": "2025-11-24",
  "to": "2026-11-28",
  "days": [
    { "date": "2026-11-20", "started": 1, "submitted": 2, "passed": 1, "published": 0, "reviewed": 0 },
    { "date": "2026-11-25", "started": 0, "submitted": 2, "passed": 1, "published": 0, "reviewed": 0 }
  ],
  "streaks": { "current": 4, "longest": 9 }
}
```

Compare `GET /api/v1/me/activity` (dashboard-insights Decision 1): it also has `totals`
(`katasPassed`, `openAttempts`, `submissions`, `versionsPublished`, `reviewsPosted`,
`practiceMinutes`) and `coverage` (`languages`, `tools`, `topics`, `difficulty`). Those stay on `/me`:

- **Coverage says *what***: "bob has passed Go katas but no TypeScript katas". The owner's line is
  "others see how much and when, not what".
- **`openAttempts` is the most sensitive number**: started minus passed, i.e. how much `bob` has
  abandoned. **`practiceMinutes` and `katasPassed`** are derived from the passed katas' manifests and
  again say *what*. The per-kind sums of `days` (submissions etc. in the last year) are derivable by the
  viewer anyway, but all-time totals are not; leaving all totals out keeps the rule simple: what the
  heatmap shows, nothing more.
- **Streaks are included** because they are the "how regularly" headline that makes the heatmap
  readable, and they are computed from the same days.
- The day entries carry only `date` and the five counts; there is no id field in `ActivityDay` today, and
  the handler test pins the exact key set so none can be added by accident (Decision 6).

**Activity at private katas and drafts is counted, not hidden.** If `alice` publishes `v1.0.0` of her
private kata `rust-threads` on 2026-11-20, her shared day 2026-11-20 says `published: 1`. Nothing names
the kata. GitHub counts private contributions anonymously in the same way (as an option); here it is
the only behaviour, because filtering would need a visibility join in four of the five branches of the
query and would make the shared heatmap disagree with the user's own dashboard for no gain in privacy:
"alice published something on the 20th" reveals nothing about `rust-threads`.
- **Rejected: excluding events at private katas.** More query, two heatmaps that disagree, and the
  opt-out already covers a user who wants nothing shown.

### Decision 3: Who gets an answer: the profile's rule, then the opt-out, `tz` first

The handler, in this order:

1. Parse `tz` (absent → `UTC`; unknown or `Local` → `400 bad_request`). This comes **before** the handle
   lookup so that a bad `tz` gets the same 400 for `nobody`, for a hidden `carol` and for a visible
   `alice`; otherwise the order of errors would tell a hidden user apart from a missing one.
2. Look the user up by handle, case-insensitively, and apply `profiles.CanSee`. Missing or not visible →
   `httpx.NotFound`, byte-identical to `GET /api/v1/users/nobody`.
3. If `users.show_activity` is false and the requester is not that user → the same `httpx.NotFound`.
4. Aggregate and answer 200.

Worked matrix (`alice` is `public`, `carol` is `signed_in`, `dave` is `private`, `erin` has sharing off):

| requester | `/users/alice/activity` | `/users/carol/activity` | `/users/dave/activity` | `/users/erin/activity` |
|---|---|---|---|---|
| anonymous | 200 | 404 | 404 | 404 |
| `bob` (signed in) | 200 | 200 | 404 | 404 |
| `dave` himself | 200 | 200 | 200 | 404 |
| `erin` herself | 200 | 200 | 404 | 200 |
| an admin | 200 | 200 | 200 | 404 |

- **Admins get 404 when sharing is off.** Admins may see every profile because they administer
  accounts; they do not need a user's practice calendar for that, and the owner's rule is "404 likewise
  when the user has turned activity sharing off (unless the requester is that user)". The admin app has
  no activity view, so nothing is lost.
- **Rejected: `403 forbidden` for sharing off.** A 403 says "this user exists and hides something"; for a
  `private` profile that would leak existence, and for a visible one it gives the page a second error
  path for no benefit. 404 lets the page treat "no activity to show" uniformly (Decision 7).
- **Rejected: `200` with an empty `days` and zero streaks when sharing is off.** It would show "never
  active" — a false statement about the user — and a reader could not tell it from a genuinely new user.

**Where the code goes.** The route is mounted by `attempts.Mount` (the package that owns the query,
as dashboard-insights Decision 1 argued), but without `identity.RequireUser`, since anonymous visitors
may read `public` profiles; `identity.UserFrom` is set by the session middleware whenever there is a
session, exactly as `profiles.Handler` relies on today. The lookup-and-check half of
`profiles.Handler` becomes an exported function, e.g.
`profiles.Visible(ctx, gdb, viewer, handle) (identity.User, bool, error)`, used by both handlers so
the visibility rule exists once. `attempts` importing `profiles` creates no cycle (`profiles` imports
only `identity`, `instance` and `httpx`).
- **Rejected: mounting the route in `profiles` and calling into `attempts`.** That makes `profiles`
  depend on the attempts aggregation and its tables; the dependency the other way is smaller (one
  lookup function).

### Decision 4: The viewer's time zone, not the profile owner's

`bob` lives in Berlin and submitted at `2026-11-24T23:30:00Z`. `alice` in New York opens `/bob`; the page
requests `?tz=America%2FNew_York`, and the submission lands on **2026-11-24**. `bob` on his own
dashboard sees it on **2026-11-25**.

- Katalog stores no time zone per user; the only zone it knows is the requesting browser's
  (`Intl.DateTimeFormat().resolvedOptions().timeZone`, as `dashboard.ts` does).
- Streaks can differ slightly between viewers for the same reason (a late-evening session can join or
  split days). That is accepted; GitHub has the same effect.
- **Rejected: storing a time zone on the user** (a new setting, a migration, a settings field) only so
  others see "his" days. Nobody asked for it, and the owner's recommended shape says "the page requests
  it in the viewer's time zone".

### Decision 5: `showActivity` is a boolean column on `users`, default `true`, set through `/api/v1/me`

Migration (number = next free one at implementation time; `00017` today, after `00016_user_tagline.sql`):

```sql
-- +goose Up
-- Whether the user's activity (days and streaks) is shown on their profile; the owner can always see it.
ALTER TABLE users ADD COLUMN show_activity boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE users DROP COLUMN show_activity;
```

`GET /api/v1/me` gains `"showActivity": true`; `PATCH /api/v1/me` accepts `{"showActivity": false}`.
Absent means unchanged, like every other field of that PATCH; `null`, strings and numbers are
`400 bad_request`.

- **Default `true` (opt-out)** is the owner's decision ("like GitHub"). It also applies to existing rows:
  `DEFAULT true` on `ADD COLUMN` fills them. See Risks.
- **`null` is rejected rather than meaning "back to the default"** as it does for `profileVisibility`:
  there is no instance default for this setting, so a nullable column would have two spellings of "on".
- **Rejected: an instance setting `KATALOG_SHOW_ACTIVITY` with a per-user override**, mirroring profile
  visibility. A self-hosted instance that wants activity hidden from strangers already has it: its
  default profile visibility is `signed_in`, and activity follows the profile. A second instance knob
  would double the matrix in Decision 3 for no requested need.
- **Rejected: a tri-state (`everyone` / `signed_in` / `nobody`)**, independent of profile visibility.
  It would let a `public` profile show activity only to signed-in users — conceivable, but nobody asked,
  and "same audience as the profile" is the rule users already understand.
- **Rejected: a separate `PUT /api/v1/me/activity-sharing`.** Notification preferences have their own
  route because they are a table of rows; this is one field on the user, like the tagline.

### Decision 6: Reuse the aggregation; skip the coverage query

`Service.Activity` today runs two queries: the events `UNION ALL`, and the manifests of passed katas for
coverage. The shared route needs only the first. Refactor:

```
events(ctx, userID) ([]event, error)          // the UNION ALL, unchanged
Activity(ctx, userID, loc, now)                // events + bucket + manifests/cover + totals (as today)
SharedActivity(ctx, userID, loc, now)          // events + bucket → { TimeZone, From, To, Days, Streaks }
```

`SharedActivity` returns its own struct type rather than an `Activity` with fields blanked, so the JSON
shape is fixed by the type: there is no `totals` or `coverage` field to forget to clear.
`ActivityHandler`'s `tz` parsing moves into a small helper both handlers call.

Tests in `backend/internal/attempts/` (with the existing e2e harness that runs against Postgres):
- the visibility matrix of Decision 3, including that every 404 body equals the body for `nobody`;
- the opt-out, for another user, an admin and the user;
- **no leakage**: decode the body into `map[string]any` and assert the top-level keys are exactly
  `timeZone, from, to, days, streaks` and each day's keys exactly `date, started, submitted, passed,
  published, reviewed`; also assert the raw body contains neither the kata's slug, its short id, nor any
  attempt or submission UUID of the fixture;
- `tz` before handle (`?tz=Mars/Olympus` on `nobody` → 400).

- **Rejected: calling `Service.Activity` and copying fields.** It would run the manifest query (one
  JSON decode per passed kata) on every profile view, for data that is then thrown away.

### Decision 7: The profile Overview section

```
(B)  Bob Example
     @bob
     Joined Mar 2026
Overview | Katas
──────────────────────────────────────────────────────────
0 katas      0 stars      0 attempts
Activity
  [kt-heatmap: 53 week columns, Mon–Sun rows, Less ░▒▓█ More]
  Current streak 4 days      Longest streak 9 days
  (own profile, sharing off:)  Only you can see this · Change in settings → /bob/settings#profile
Newest katas
  No katas yet.
```

- **Placement: between the stats and "Newest katas".** Most users are learners with no katas; for them
  the activity is the substance of the profile, and below an empty kata list it would be easy to miss.
- **Same component**, `kt-heatmap` (`frontend/projects/shared/src/kit/data/heatmap.ts`), with the same
  `KINDS` labels as `dashboard.ts`, so the tooltip reads identically: "2026-11-25", "2 submitted",
  "1 passed". It already has a single tab stop, arrow keys and an accessible name per cell.
- **Streaks as two `kt-stat`s**, the component the Overview's author numbers already use.
- **404 for the activity → no section at all**, not the not-found page: the profile answered 200, so the
  profile exists; the user simply does not share (or the viewer may not see it). Other errors show the
  section with an error and a retry, like the dashboard's independent sections.
- **Own profile, sharing off:** the page knows it is the own profile (`ProfileLayout.mine()`) and reads
  `showActivity` from the signed-in user's `/me`. The api still answers 200 to the owner, so the section
  renders with the muted note "Only you can see this", linking to `/bob/settings#profile` where the
  switch is. With sharing on, no note: the default needs no explanation, and the settings switch says it.
- **The own profile uses the same route**, `/api/v1/users/bob/activity`, not `/me/activity`, so `bob`
  sees exactly what others see (no totals, no coverage).
- **No live refresh.** Live events (`submission.created` etc.) are delivered only to the acting user's
  own sessions; another viewer receives none. Refreshing only on the own profile would be a special case
  for a page whose live counterpart, the dashboard, already exists.
- **Rejected: a smaller heatmap (e.g. the last 12 weeks) on the profile.** One window everywhere keeps
  the api single-shaped and matches what users know from GitHub.

### Decision 8: The settings switch

In the Profile section of `/bob/settings`, below profile visibility:

```
[x] Show my activity on my profile
    Days and how much you did on each, without kata names, for everyone who can see your profile.
                                                                          [Save]
```

It is saved with the section's other fields by the section's Save (`PATCH /api/v1/me` with
`showActivity`), not on change like the notification switches: the Profile section is a form with one
Save button, and one control saving on its own would be inconsistent within the form.

## Risks / Trade-offs

- [Existing users' activity becomes visible without their action] → This is the owner's decision
  (opt-out, like GitHub). Mitigations within scope: activity follows profile visibility, so `private`
  and `signed_in` profiles do not expose it to strangers; nothing names a kata; the switch is one click
  in Settings. Announcing the change (release note, a notification) is outside this change.
- [All-time event scan per profile view, now also for anonymous visitors] → bounded by one user's
  history (hundreds to thousands of rows); dashboard-insights Decision 3 names the upgrade path (group
  by UTC hour in SQL). The coverage query is skipped on this route (Decision 6).
- [Streaks differ by viewer time zone] → accepted (Decision 4).
- [Archive order with `top-bar`] → see Context; the "Dashboard" delta here assumes `top-bar` landed.
- [Activity counts reveal *that* a private kata exists in the form "published 1 on 2026-11-20"] →
  accepted (Decision 2); the opt-out covers users who want nothing shown.

## Migration Plan

- One additive migration (`users.show_activity boolean NOT NULL DEFAULT true`); `Down` drops the column.
- No data backfill beyond the default; no change to existing routes' responses except the new
  `showActivity` field in `GET /api/v1/me`.
- Rollback: revert the code and run the `Down` migration; profiles return to showing no activity.

## Open Questions

(none; the shape was settled by the owner on 2026-11-28)
