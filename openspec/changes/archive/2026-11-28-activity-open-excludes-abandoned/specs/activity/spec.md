## MODIFIED Requirements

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

### Requirement: Activity of abandoned and deleted attempts
The activity of an abandoned attempt SHALL count as before, except that it SHALL NOT count as an open attempt. A deleted attempt SHALL count in no activity, total or streak.

#### Scenario: Abandoned
- **WHEN** `bob` started and submitted an attempt on 2026-11-20 and abandons it
- **THEN** his day 2026-11-20 still has `started` 1 and `submitted` 1

#### Scenario: Deleted
- **WHEN** `bob` started two attempts on 2026-11-20 and deletes one of them
- **THEN** his day 2026-11-20 has `started` 1
