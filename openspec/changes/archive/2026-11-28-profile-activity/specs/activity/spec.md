## ADDED Requirements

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
