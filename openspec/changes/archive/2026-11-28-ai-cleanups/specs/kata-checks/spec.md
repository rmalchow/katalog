## MODIFIED Requirements

### Requirement: Kata checks
A kata check SHALL judge one commit of a kata by reading its files as bytes, never executing, building or installing anything, and SHALL be stored as a record holding the kata, the commit, the version when the commit is checked as a version, the trigger (`publish`, `dry_run`, `deferred` or `recheck`), who requested it, its state (`queued`, `running`, `done` or `failed`), and once done its outcome, findings, summary, confidence and model label. Kata checks SHALL be configured while the instance's provider is not `off`, kata checks are enabled and at least one kata check model is configured. Checks of every trigger SHALL be sent as single requests when the worker claims them. A check cut off by a restart SHALL fail with code `interrupted` and a message saying whether it runs again by itself (a publish check) or is to be requested again. A check of a version SHALL NOT be repeated automatically when the prompt, the model or the settings change.

#### Scenario: Re-check runs at once
- **WHEN** an admin re-checks the latest version of `alice/go-worker-pool` while the provider is `anthropic`
- **THEN** the check is sent as a single request as soon as the worker claims it

#### Scenario: Interrupted dry run
- **WHEN** the api restarts while `alice`'s dry run of `alice/go-worker-pool` waits for the model
- **THEN** the dry run is `failed` with code `interrupted` and its message says to request it again

#### Scenario: Model changed
- **WHEN** an admin changes the kata check model
- **THEN** no check of an existing version is queued

### Requirement: Kata re-checks
An admin SHALL be able to queue a check of the latest version of one kata with `POST /api/v1/admin/katas/{owner}/{name}/recheck`, answering status 202 with whether it was queued; a latest version with a queued or running check SHALL NOT be checked again and the answer SHALL say it was not queued. A kata without a latest version SHALL be refused with status 409 and code `no_version`, and while kata checks are not configured the request SHALL be refused with status 409 and code `ai_off`. There SHALL be no request that re-checks every kata at once.

#### Scenario: Re-check
- **WHEN** admin `carol` re-checks `alice/go-worker-pool`, whose latest version `v1.2.0` has no queued or running check
- **THEN** she receives status 202 with `queued` true and a check of `v1.2.0` with trigger `recheck` is queued

#### Scenario: Check already running
- **WHEN** `carol` re-checks `alice/go-worker-pool` again while that check is still queued
- **THEN** she receives status 202 with `queued` false and no second check is queued

#### Scenario: Kata without a version
- **WHEN** `carol` re-checks a kata that has no published version
- **THEN** she receives status 409 with code `no_version`
