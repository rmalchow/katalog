## MODIFIED Requirements

### Requirement: Abandoning attempts
The learner SHALL be able to abandon any of their attempts with `PUT /api/v1/attempts/{id}/abandoned` and restore it with `DELETE /api/v1/attempts/{id}/abandoned`, each idempotent and answered with status 200 and the attempt's detail. Attempt responses SHALL carry `abandonedAt`, when the attempt was abandoned, or `null`. Abandoning and restoring SHALL change nothing else about the attempt, its kata's counts or the learner's activity, except that an abandoned attempt is not counted among the learner's open attempts; an abandoned attempt SHALL remain readable, pushable, submittable and reviewable. `GET /api/v1/attempts` and `GET /api/v1/attempts/facets` SHALL take `abandoned`: `exclude` (the default) leaves abandoned attempts out, `include` lists them with the others, `only` lists only them; any other value SHALL be rejected with status 400 and code `bad_request`. Another user SHALL receive status 403 with code `forbidden`.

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
