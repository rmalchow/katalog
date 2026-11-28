## MODIFIED Requirements

### Requirement: Public profile
The api SHALL serve a user's profile by handle, matched case-insensitively, containing the handle, display name, tagline, join date and stats, and SHALL NOT include the email address. The tagline SHALL be an empty string when the user has none. The stats SHALL count, over the user's katas that are published and not private, the katas, the stars they have and the attempts started at them, the same for every requester. A profile the requester may not see SHALL be answered exactly like a handle that does not exist, and so SHALL its tagline and stats.

#### Scenario: Visible profile
- **WHEN** an anonymous client requests the profile of an active user whose effective visibility is `public`
- **THEN** it receives status 200 with handle, display name, tagline, join date and stats and no email

#### Scenario: Unknown handle
- **WHEN** a client requests a handle that no user has
- **THEN** it receives status 404 with code `not_found`

#### Scenario: Tagline of a hidden profile
- **WHEN** an anonymous client requests the profile of a user whose effective visibility is `signed_in` and who has a tagline
- **THEN** it receives status 404 with code `not_found` and no part of the tagline

#### Scenario: Stats
- **WHEN** `alice` owns the published katas `go-worker-pool` with 12 stars and 47 attempts and `sql-joins` with 29 stars and 73 attempts, the private kata `rust-threads` with 5 stars and the draft `rust-lifetimes`
- **THEN** her profile's stats are `katas` 2, `stars` 41 and `attemptsStarted` 120, also when `alice` requests it
