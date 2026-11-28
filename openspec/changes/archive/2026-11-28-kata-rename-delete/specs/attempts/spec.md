## ADDED Requirements

### Requirement: Attempts at private katas
Attempts at a kata that became private SHALL remain readable, listable, submittable and reviewable as before, with the kata's owner, name and title and the attempted version's objectives. In attempt responses the kata SHALL carry `available`, false when the requester may not read the kata. Starting an attempt at a private kata SHALL be answered with status 404 and code `not_found`, also for users who may write it.

#### Scenario: Learner keeps working
- **WHEN** `alice` makes `go-worker-pool` private while `bob` has the attempt `go-worker-pool-1`
- **THEN** `bob` can read, push to and submit his attempt, its detail names `alice/go-worker-pool` with `available` false, and an AI review can be posted on his submission

#### Scenario: Author still reviews
- **WHEN** `alice` reads `bob`'s attempt at her private kata
- **THEN** its kata carries `available` true and she can post a human review

#### Scenario: Kata repository not fetchable
- **WHEN** `bob` fetches from `/git/alice/go-worker-pool.git` after the kata became private
- **THEN** he receives status 404

#### Scenario: Start at a private kata
- **WHEN** `alice` starts an attempt at her own private kata
- **THEN** she receives status 404 with code `not_found`
