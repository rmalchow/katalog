# profiles Specification

## Purpose
TBD - created by archiving change identity. Update Purpose after archive.
## Requirements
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

### Requirement: Profile visibility
Each profile SHALL have an effective visibility: the user's own setting, or the instance default when the user has none. `public` profiles SHALL be visible to everyone, `signed_in` profiles to signed-in users, and `private` profiles only to their owner and admins. Profiles of pending or disabled users SHALL be visible only to admins.

#### Scenario: Signed-in only, anonymous requester
- **WHEN** an anonymous client requests a profile whose effective visibility is `signed_in`
- **THEN** it receives status 404 with code `not_found`

#### Scenario: Signed-in only, signed-in requester
- **WHEN** a signed-in user requests another user's profile whose effective visibility is `signed_in`
- **THEN** it receives status 200

#### Scenario: Private profile
- **WHEN** a signed-in user who is neither the owner nor an admin requests a `private` profile
- **THEN** it receives status 404 with code `not_found`

#### Scenario: Owner and admin
- **WHEN** the owner or an admin requests a `private` profile
- **THEN** it receives status 200

#### Scenario: Pending user
- **WHEN** a non-admin requests the profile of a pending user
- **THEN** it receives status 404 with code `not_found`

### Requirement: Instance default visibility
The instance SHALL store a default profile visibility as an instance setting, seeded on first start from `KATALOG_PROFILE_VISIBILITY`, whose default is `public` under the `saas` profile and `signed_in` under the `selfhosted` profile. Users without their own setting SHALL follow the stored default, including after it changes.

#### Scenario: Profile default
- **WHEN** the instance is first started with profile `selfhosted` and no `KATALOG_PROFILE_VISIBILITY`
- **THEN** the stored default profile visibility is `signed_in`

#### Scenario: Explicit seed
- **WHEN** the instance is first started with profile `saas` and `KATALOG_PROFILE_VISIBILITY=private`
- **THEN** the stored default profile visibility is `private`

#### Scenario: Invalid value
- **WHEN** the api starts with `KATALOG_PROFILE_VISIBILITY=friends`
- **THEN** it refuses to start with an error naming `KATALOG_PROFILE_VISIBILITY`

#### Scenario: User follows default
- **WHEN** a user has no own visibility setting and the stored default changes from `public` to `private`
- **THEN** the user's effective visibility is `private`

### Requirement: Own visibility setting
A signed-in user SHALL be able to set their profile visibility to `public`, `signed_in` or `private`, or clear it to follow the instance default, and SHALL be shown both their own setting and the instance default.

#### Scenario: Set private
- **WHEN** a user sets their profile visibility to `private`
- **THEN** their profile is visible only to them and admins

#### Scenario: Clear setting
- **WHEN** a user clears their profile visibility
- **THEN** their effective visibility is the instance default

