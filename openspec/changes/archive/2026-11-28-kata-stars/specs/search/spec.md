## MODIFIED Requirements

### Requirement: Browse order
Without query text, `sort=newest` SHALL order by kata creation, newest first; `sort=title` SHALL order by title case-insensitively, using the kata's name when it has no title; `sort=popular` SHALL order by the number of distinct learners who started an attempt at the kata in the last 90 days, highest first; and `sort=stars` SHALL order by the kata's number of stars, highest first. Ties in every order SHALL be broken by newer kata first.

#### Scenario: By title
- **WHEN** the published katas are titled `Worker pool with channels`, `go for Python developers` and `Goroutines for asyncio users` and a client requests `sort=title`
- **THEN** they are returned as `go for Python developers`, `Goroutines for asyncio users`, `Worker pool with channels`

#### Scenario: Popular counts learners, not attempts
- **WHEN** within the last 90 days `bob` started two attempts at `katalog/go-worker-pool` and `bob` and `dave` one attempt each at `carol/rust-threads`
- **THEN** with `sort=popular` `carol/rust-threads` comes before `katalog/go-worker-pool`

#### Scenario: Old attempts do not count
- **WHEN** the only attempts at a kata were started more than 90 days ago
- **THEN** with `sort=popular` the kata is ordered among the katas without attempts, newest first

#### Scenario: By stars
- **WHEN** `katalog/go-worker-pool` has 12 stars, `carol/rust-threads` 30 and `alice/sql-joins` none, and a client requests `sort=stars`
- **THEN** they are returned as `carol/rust-threads`, `katalog/go-worker-pool`, `alice/sql-joins`
