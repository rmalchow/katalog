## ADDED Requirements

### Requirement: Kata checks
`katalog kata check [<owner>/<name>]` SHALL request a check of the kata's pushed `main`, the kata defaulting to the `origin` of the kata clone at the current directory, SHALL print the answer's disclosure line, and SHALL wait for the check as `katalog review wait` waits for a review (rounds of at most 50 seconds, `--timeout` 100 seconds by default, 0 until it ends), or not with `--no-wait`. When the clone's `main` differs from the checked commit it SHALL warn that the local commits are not checked. It SHALL print the outcome and every finding with severity, category, path, line and recommendation, and exit 0 when the check is done with outcome `ok` or `advice` or still running at the timeout, and 1 with code `kata_check_flagged` for outcome `flagged` and with the check's error code when it failed. A refusal SHALL exit 1 with the api's message; `ai_off` SHALL say that kata checks are not enabled on the instance. `katalog kata checks [<owner>/<name>]` SHALL list the kata's versions with their state and the reason a pending version waits, and its checks with target, trigger, state and outcome, and show the findings with recommendations of the newest finished check or, with `--version`, of that version's newest; with `--version` and `--wait` it SHALL wait in the same rounds while the version is `pending_check` with a running or queued check, and exit 0 when it is published or still pending at the timeout and 1 with code `version_held` when it is held. With `--json` both SHALL print the api's object.

#### Scenario: Dry run with advice
- **WHEN** `alice` runs `katalog kata check` in `katas/go-worker-pool/` and the check ends `advice` after 30 seconds
- **THEN** the output names the provider in the disclosure line, the outcome `advice` and each finding with path, line and recommendation, and the exit code is 0

#### Scenario: Flagged
- **WHEN** the check ends `flagged`
- **THEN** the exit code is 1 and the code is `kata_check_flagged`

#### Scenario: Unpushed commits
- **WHEN** `alice`'s local `main` is two commits ahead of the checked commit
- **THEN** a warning on stderr says that those commits are not checked and names `git push`

#### Scenario: Checks off
- **WHEN** the api answers 409 with code `ai_off`
- **THEN** the message says that kata checks are not enabled on the instance and the exit code is 1

#### Scenario: Wait for a pushed version
- **WHEN** `alice` runs `katalog kata checks --version v1.1.0 --wait` after pushing the tag and the check ends `flagged`
- **THEN** the output says `v1.1.0` is held and lists its findings with recommendations, and the exit code is 1 with code `version_held`

#### Scenario: Waiting for the service
- **WHEN** `v1.1.0` is `pending_check` with the reason `budget_exhausted`
- **THEN** `katalog kata checks` says that `v1.1.0` waits for the check because the checking service is unavailable and that an admin can release it
