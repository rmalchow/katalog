## ADDED Requirements

### Requirement: Activity of abandoned and deleted attempts
The activity of an abandoned attempt SHALL count as before. A deleted attempt SHALL count in no activity, total or streak.

#### Scenario: Abandoned
- **WHEN** `bob` started and submitted an attempt on 2026-11-20 and abandons it
- **THEN** his day 2026-11-20 still has `started` 1 and `submitted` 1

#### Scenario: Deleted
- **WHEN** `bob` started two attempts on 2026-11-20 and deletes one of them
- **THEN** his day 2026-11-20 has `started` 1
