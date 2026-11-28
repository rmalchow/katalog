## ADDED Requirements

### Requirement: Deleting attempts
The learner SHALL be able to delete an attempt without submissions with `DELETE /api/v1/attempts/{id}`, answered with status 204. Deleting SHALL remove the attempt, its repository with its storage and every notification about the attempt, and SHALL unlink questionnaires linked to it. Afterwards the attempt SHALL be answered with status 404 and SHALL count in no listing, attempt count or activity. An attempt with a submission SHALL NOT be deleted: the request SHALL be answered with status 409 and code `attempt_submitted`. Another user SHALL receive status 403 with code `forbidden`; when the storage cannot be removed the request SHALL fail with status 503 and code `git_unavailable` and the attempt SHALL remain.

#### Scenario: Started by mistake
- **WHEN** `bob` deletes his attempt `go-worker-pool-3`, which has no submission
- **THEN** he receives status 204, `GET /api/v1/attempts/{id}` answers 404, `/git/bob/go-worker-pool-3.git` no longer exists and `alice`'s `attempt_started` notification about it is gone

#### Scenario: Kata counts
- **WHEN** `alice/go-worker-pool` had 2 attempts started and `bob` deletes one of them
- **THEN** `GET /api/v1/katas/alice/go-worker-pool/attempts` answers `started` 1

#### Scenario: Linked questionnaire
- **WHEN** `bob` deletes an attempt his agent linked a questionnaire to
- **THEN** the questionnaire remains, linked to no attempt

#### Scenario: Attempt with a submission
- **WHEN** `bob` deletes an attempt that has `submission/1`
- **THEN** he receives status 409 with code `attempt_submitted` and the attempt is unchanged

#### Scenario: Another user
- **WHEN** `carol` deletes `bob`'s attempt
- **THEN** she receives status 403 with code `forbidden`

### Requirement: Abandoning attempts
The learner SHALL be able to abandon any of their attempts with `PUT /api/v1/attempts/{id}/abandoned` and restore it with `DELETE /api/v1/attempts/{id}/abandoned`, each idempotent and answered with status 200 and the attempt's detail. Attempt responses SHALL carry `abandonedAt`, when the attempt was abandoned, or `null`. Abandoning and restoring SHALL change nothing else about the attempt, its kata's counts or the learner's activity; an abandoned attempt SHALL remain readable, pushable, submittable and reviewable. `GET /api/v1/attempts` and `GET /api/v1/attempts/facets` SHALL take `abandoned`: `exclude` (the default) leaves abandoned attempts out, `include` lists them with the others, `only` lists only them; any other value SHALL be rejected with status 400 and code `bad_request`. Another user SHALL receive status 403 with code `forbidden`.

#### Scenario: Abandon a submitted attempt
- **WHEN** `bob` abandons `go-worker-pool-1`, which has two submissions with reviews
- **THEN** he receives status 200 with `abandonedAt` set, and its submissions, reviews, status, progress and last activity are unchanged

#### Scenario: Left out by default
- **WHEN** `bob` has three attempts, one of them abandoned, and requests `GET /api/v1/attempts`
- **THEN** two attempts are returned with `total` 2

#### Scenario: Abandoned ones on request
- **WHEN** `bob` requests `GET /api/v1/attempts?abandoned=include`, then `?abandoned=only`
- **THEN** the first answer holds all three attempts, the second only the abandoned one

#### Scenario: Restore
- **WHEN** `bob` restores his abandoned attempt
- **THEN** its `abandonedAt` is `null` and `GET /api/v1/attempts` returns it again

#### Scenario: Kata counts unchanged
- **WHEN** `bob` abandons his passed attempt at `alice/go-worker-pool`
- **THEN** the kata's `started` and `passed` counts are unchanged

#### Scenario: Invalid value
- **WHEN** a client requests `GET /api/v1/attempts?abandoned=yes`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Another user
- **WHEN** `carol` requests `PUT /api/v1/attempts/{id}/abandoned` for `bob`'s attempt
- **THEN** she receives status 403 with code `forbidden`
