## MODIFIED Requirements

### Requirement: Open-attempts reminder
Once per ISO week, from Monday 08:00 UTC on, the api SHALL create a notification of type `attempt_reminder` for every active user who has at least one open attempt that is not abandoned and whose last activity is 7 days or more in the past. It SHALL list those attempts, most recent activity first, at most 10 of them with the number of further ones, each with kata, status, progress and last activity and linking to its attempt page, and SHALL link to the user's open attempts. A user SHALL receive at most one `attempt_reminder` per ISO week, also when several api processes run, and none for a week that has ended. Its defaults SHALL be inbox on and email on.

#### Scenario: Idle attempt
- **WHEN** on Monday 2026-11-30 at 08:00 UTC `bob` has the open attempts `go-worker-pool-1`, last active 2026-11-20, and `rust-threads-2`, last active 2026-11-29
- **THEN** `bob` receives one `attempt_reminder` listing `go-worker-pool-1` only and linking to `/attempts?state=open`

#### Scenario: Recently active only
- **WHEN** all of `carol`'s open attempts had activity in the last 7 days
- **THEN** she receives no reminder that week

#### Scenario: Nothing open
- **WHEN** `dave` has only passed attempts
- **THEN** he receives no reminder

#### Scenario: Several api processes
- **WHEN** two api processes run at Monday 08:00 UTC
- **THEN** `bob` has exactly one reminder for that week and at most one email is sent for it

#### Scenario: Api down at the hour
- **WHEN** the api is down from Monday 07:00 to 10:00 UTC
- **THEN** the reminders of that week are created after it starts again, and none are created for earlier weeks

#### Scenario: Turned off
- **WHEN** `bob` turned off inbox and email for `attempt_reminder`
- **THEN** he receives no reminder

#### Scenario: Many idle attempts
- **WHEN** `bob` has 13 idle open attempts
- **THEN** the reminder lists 10 of them and says that 3 more are open

#### Scenario: Abandoned attempt
- **WHEN** on Monday 2026-11-30 at 08:00 UTC `bob`'s only idle open attempt `go-worker-pool-1` is abandoned
- **THEN** he receives no reminder that week
