# activity Specification

## Purpose
TBD - created by archiving change dashboard-insights. Update Purpose after archive.
## Requirements
### Requirement: Own activity
A signed-in user SHALL be able to read an aggregate of their own activity with `GET /api/v1/me/activity`. Activity SHALL be of five kinds, each dated by its own recorded time: `started` (an attempt of the user was started), `submitted` (a submission was recorded on an attempt of the user), `passed` (an attempt of the user reached `passed`), `published` (a version of a kata the user owns was published) and `reviewed` (the user posted a `human` review). Days SHALL be calendar days in the IANA time zone named by the parameter `tz`, or UTC without it; an unknown time zone SHALL be rejected with status 400 and code `bad_request`. The response SHALL name the time zone, the first and last day of the window, and, for each day in the window with any activity, the day and its count per kind, in ascending order. The window SHALL begin on the Monday 52 weeks before the Monday of the current week and end on the current day. The aggregate SHALL contain only activity of the requesting user, and an anonymous request SHALL be answered with status 401.

#### Scenario: Day in the learner's time zone
- **WHEN** `bob` submitted at 2026-11-24T23:30:00Z and requests `GET /api/v1/me/activity?tz=Europe/Berlin`
- **THEN** the day 2026-11-25 has `submitted` 1 and the day 2026-11-24 carries no submission

#### Scenario: Several kinds on one day
- **WHEN** on 2026-11-20 `bob` started an attempt, submitted it twice and it passed
- **THEN** that day has `started` 1, `submitted` 2, `passed` 1, `published` 0 and `reviewed` 0

#### Scenario: Window
- **WHEN** `bob` requests his activity on Saturday 2026-11-28 in UTC
- **THEN** the window runs from 2025-11-24 to 2026-11-28 and activity before 2025-11-24 is in no day

#### Scenario: Author and reviewer
- **WHEN** `alice` publishes `go-worker-pool` 1.1.0 and posts a `human` review on `bob`'s submission on the same day
- **THEN** `alice`'s day has `published` 1 and `reviewed` 1, and `bob`'s activity counts neither

#### Scenario: Learner's own AI review
- **WHEN** `bob` posts an `ai` review on his own submission
- **THEN** his activity counts no `reviewed` for it

#### Scenario: Unknown time zone
- **WHEN** `bob` requests `GET /api/v1/me/activity?tz=Mars/Olympus`
- **THEN** he receives status 400 with code `bad_request`

#### Scenario: Anonymous
- **WHEN** an anonymous client requests `GET /api/v1/me/activity`
- **THEN** it receives status 401

### Requirement: Activity totals and streaks
The activity aggregate SHALL carry, over all time: the number of distinct katas the user has passed, of the user's open attempts (neither passed nor abandoned), of submissions on the user's attempts, of kata versions published of katas the user owns and of `human` reviews the user posted, and an estimated practice time in minutes, the sum of the estimated minutes of the passed katas, each counted once at its most recently passed version. It SHALL carry the longest run of consecutive days with any activity, and the current run: the run ending on the current day, or on the day before when the current day has no activity yet, otherwise 0.

#### Scenario: Kata passed twice
- **WHEN** `bob` passed `alice/go-worker-pool` at 1.0.0 (estimated 45 minutes) and again at 1.1.0 (estimated 60 minutes)
- **THEN** the totals count 1 kata passed and 60 minutes of practice

#### Scenario: Current streak survives a quiet morning
- **WHEN** `bob` was active on each of the three days before today and not yet today
- **THEN** his current streak is 3

#### Scenario: Streak broken
- **WHEN** `bob` was last active two days ago
- **THEN** his current streak is 0 and his longest streak is unchanged

#### Scenario: Abandoned attempt not open
- **WHEN** `bob` has started three attempts, passed none and abandoned one
- **THEN** the totals count 2 open attempts

### Requirement: Coverage of passed katas
The activity aggregate SHALL carry the coverage of the katas the user has passed, each kata counted once at its most recently passed version: per language, per tool and per topic the number of katas listing it, ordered by count descending and then by slug, and per difficulty the number of katas.

#### Scenario: Languages covered
- **WHEN** `bob` has passed two katas listing `go` and one listing `typescript` and the tool `docker`
- **THEN** coverage lists the languages `go` 2 then `typescript` 1, the tool `docker` 1

#### Scenario: Nothing passed
- **WHEN** `carol` has passed no kata
- **THEN** coverage has empty lists and every difficulty count is 0

### Requirement: Shared activity
The api SHALL serve a user's activity by handle with `GET /api/v1/users/{handle}/activity` to every requester who may see that user's profile, signed in or not. The response SHALL name the time zone, the first and last day of the window and the days with their counts per kind exactly as the user's own activity does, and the current and longest streak as defined for the user's own activity, and SHALL contain nothing else: no totals, no coverage, and no name or id of any kata, version, attempt, submission or review. The time zone SHALL be taken from `tz` as for the user's own activity, and an unknown time zone SHALL be rejected with status 400 and code `bad_request` before the handle is looked up. A user whose profile the requester may not see SHALL be answered exactly like a handle that does not exist, and so SHALL a user who does not share their activity, except when the requester is that user.

#### Scenario: Visible profile
- **WHEN** an anonymous client requests `GET /api/v1/users/bob/activity?tz=Europe/Berlin` on 2026-11-28, `bob`'s effective visibility is `public` and he submitted at 2026-11-24T23:30:00Z
- **THEN** it receives status 200 with time zone `Europe/Berlin`, window 2025-11-24 to 2026-11-28, the day 2026-11-25 with `submitted` 1, and `bob`'s current and longest streak

#### Scenario: Nothing beyond days and streaks
- **WHEN** `alice` requests the activity of `bob`, who has passed `alice/go-worker-pool` and has two open attempts
- **THEN** the response has only the fields time zone, window, days and streaks, each day only its date and its counts per kind, and no part of it names or identifies `go-worker-pool`, an attempt or a submission

#### Scenario: Private kata counted, not named
- **WHEN** `alice` published `v1.0.0` of her private kata `rust-threads` on 2026-11-20 and `bob` requests her activity
- **THEN** the day 2026-11-20 has `published` 1 and the response does not name the kata

#### Scenario: Hidden profile
- **WHEN** an anonymous client requests the activity of a user whose effective visibility is `signed_in`
- **THEN** it receives status 404 with code `not_found`, as for a handle that no user has

#### Scenario: Sharing off
- **WHEN** `bob` does not share his activity and `alice`, or an admin, requests it
- **THEN** they receive status 404 with code `not_found`

#### Scenario: Own activity with sharing off
- **WHEN** `bob` does not share his activity and requests `GET /api/v1/users/bob/activity`
- **THEN** he receives status 200 with his days and streaks

#### Scenario: Unknown time zone
- **WHEN** a client requests `GET /api/v1/users/nobody/activity?tz=Mars/Olympus` and no user has the handle `nobody`
- **THEN** it receives status 400 with code `bad_request`, as for any existing handle

### Requirement: Activity of abandoned and deleted attempts
The activity of an abandoned attempt SHALL count as before, except that it SHALL NOT count as an open attempt. A deleted attempt SHALL count in no activity, total or streak.

#### Scenario: Abandoned
- **WHEN** `bob` started and submitted an attempt on 2026-11-20 and abandons it
- **THEN** his day 2026-11-20 still has `started` 1 and `submitted` 1

#### Scenario: Deleted
- **WHEN** `bob` started two attempts on 2026-11-20 and deletes one of them
- **THEN** his day 2026-11-20 has `started` 1

