## ADDED Requirements

### Requirement: Kata stats
The kata detail `GET /api/v1/katas/{owner}/{name}` SHALL carry, to everyone who may read the kata, `stats` with `attemptsStarted` and `attemptsPassed`: the number of attempts started at any version of the kata and the number of those passed. The counts SHALL name no learner and SHALL equal those of the attempts of the kata.

#### Scenario: Counts for an anonymous visitor
- **WHEN** 47 attempts at `alice/go-worker-pool` exist, 19 of them passed, and an anonymous client requests `GET /api/v1/katas/alice/go-worker-pool`
- **THEN** the response has `stats` with `attemptsStarted` 47 and `attemptsPassed` 19

#### Scenario: Every version counts
- **WHEN** `bob` started an attempt at `v1.0.0` and `carol` one at `v1.1.0` of the same kata
- **THEN** `stats.attemptsStarted` is 2

#### Scenario: Draft
- **WHEN** `alice` requests her draft `rust-lifetimes`
- **THEN** its `stats` has `attemptsStarted` 0 and `attemptsPassed` 0
