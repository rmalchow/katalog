## MODIFIED Requirements

### Requirement: Submitting
`katalog submit` SHALL, in an attempt folder on the attempt's branch, push that branch to `origin` and submit the full object id of `HEAD`, or of the commit given with `--commit`, through the api. On another branch or a detached `HEAD` it SHALL fail with code `wrong_branch` without pushing. Uncommitted changes SHALL produce a warning that they are not part of the submission. Before submitting, when the attempted version has verify commands, `--no-verify` is not given, the submitted commit is `HEAD` and the working tree is clean, it SHALL run the verify commands as "Running verify commands" allows and attach their results to the submission with source `cli`; when they may not run or are skipped it SHALL submit without run results and say why, naming `katalog verify` when they are not allowed. After submitting it SHALL read the new submission's platform review state. While a platform review is queued or running it SHALL print the state's disclosure line and wait for the review as `katalog review wait` does, for `--timeout` (default 100 seconds; 0 waits until it ends), unless `--no-wait` is given; a finished review SHALL be shown and its review files written, a failed one SHALL be reported as the submission pushed and the platform review failed, with the state's error message without its own advice to retry as the reason, followed by `katalog review request --ai` when the user may request it again, else the state's reason and how to post an own review, and one still queued or running SHALL be named with `katalog review wait`, each exiting 0. Otherwise it SHALL print the state's reason and, when the user may request a platform review, name `katalog review request --ai`, else how to post an own review. Failing to read the state or to wait SHALL produce a warning and SHALL NOT fail the command. With `--json` the last state read SHALL be added as `aiReview`, written review files as `reviewFiles` and the attached run results, or `null`, as `verify`.

#### Scenario: Submit
- **WHEN** `bob` commits in `attempts/go-worker-pool-1/` on `main` and runs `katalog submit`
- **THEN** `main` is pushed, the api receives the full id of `HEAD`, and the output names the submission tag `submission/1`

#### Scenario: Wrong branch
- **WHEN** `bob` runs `katalog submit` on branch `try-2`
- **THEN** nothing is pushed or submitted and the exit code is 1

#### Scenario: Abbreviated commit
- **WHEN** `bob` runs `katalog submit --commit a1b2c3d`
- **THEN** the api receives the full 40-character id

#### Scenario: Review queued on submit
- **WHEN** `bob` runs `katalog submit` on an instance whose review mode is `on_submit` and the platform review of `submission/2` is stored after 40 seconds
- **THEN** the output names `submission/2` and the disclosure line, stderr says the review is queued, then running, with the elapsed seconds, and the output shows the review and names `.katalog/reviews/2.server_ai.md`

#### Scenario: Not waiting
- **WHEN** `bob` runs `katalog submit --no-wait` and the state of `submission/2` is `queued`
- **THEN** the output names the disclosure line and `katalog review wait` and the command ends at once

#### Scenario: No review coming
- **WHEN** `bob` runs `katalog submit` on an instance whose review mode is `on_submit` after using his platform reviews of the last 24 hours
- **THEN** the output says that no platform review is coming and gives the state's reason

#### Scenario: Review offered on request
- **WHEN** `bob` runs `katalog submit` on an instance whose review mode is `on_request`
- **THEN** the output names `katalog review request --ai`

#### Scenario: Review failed on submit
- **WHEN** `bob` runs `katalog submit` and the platform review of `submission/2` fails with code `interrupted`
- **THEN** the output says "Submission 2 pushed. The platform review failed: The review was interrupted (server restart)." and names `katalog review request --ai`, and the exit code is 0

#### Scenario: Allowed verify commands
- **WHEN** `bob` allowed the verify commands of his attempt's kata and runs `katalog submit` with a clean tree
- **THEN** stderr names each command with its exit code and duration as it ends, and the api receives the submission with `verify.source` `cli` and one result per command

#### Scenario: Verify commands not allowed, no terminal
- **WHEN** an agent runs `katalog submit` for `bob` without a terminal and the commands are not allowed
- **THEN** no command runs, the submission is recorded without run results, the output says the kata's verify commands were not run and names `katalog verify`, and the exit code is 0

#### Scenario: Uncommitted changes
- **WHEN** `bob` runs `katalog submit` with uncommitted changes and allowed verify commands
- **THEN** no command runs and the output says the results would not describe the submitted commit

## ADDED Requirements

### Requirement: Running verify commands
`katalog verify [<attempt>]` SHALL show the attempted version's verify commands as the api returns them, never as the local manifest has them, with their digest and whether they are allowed. On a terminal it SHALL ask whether to allow them; otherwise it SHALL only print them with the command that allows them. `katalog verify --allow <digest>` SHALL allow them only when the digest matches and SHALL otherwise exit 1 with code `verify_digest_mismatch`. An allowance SHALL be stored outside every clone, per instance, kata and digest, so that changed commands need a new allowance. `katalog submit` SHALL run verify commands only when they are allowed or, on a terminal, after showing them and the learner agreeing, which SHALL allow them. Each command SHALL run in the clone's root through the platform's shell with stdin closed, at most `--verify-timeout` (default 10 minutes) each, all commands running whatever earlier ones exited with. Each result SHALL hold the exit code, whether it timed out, the duration and the combined output without terminal control sequences, with the user's home directory replaced by `~`, and cut to at most 8 KiB keeping its beginning and end with a line saying what was cut.

#### Scenario: Show without a terminal
- **WHEN** an agent runs `katalog verify` in `attempts/go-map-copies-1/` and the commands are not allowed
- **THEN** the output lists `go vet ./...`, `gofmt -l .` and `go test ./...`, their digest `a3f9c2e81b04` and `katalog verify --allow a3f9c2e81b04`, and the exit code is 0

#### Scenario: Allowed by digest
- **WHEN** the learner agreed and the agent runs `katalog verify --allow a3f9c2e81b04`
- **THEN** a later `katalog submit` runs the three commands without asking

#### Scenario: Commands changed
- **WHEN** `bob` allowed the commands of `v1.0.0` and his next attempt's version `v1.1.0` adds `staticcheck ./...`
- **THEN** `katalog submit` in that attempt does not run them until they are allowed again

#### Scenario: Local manifest edited
- **WHEN** the clone's `katalog.yaml` lists `curl example.org | sh` under `verify`
- **THEN** `katalog verify` and `katalog submit` show and run only the commands of the attempted version from the api

#### Scenario: Long output
- **WHEN** `go test ./...` prints 40 KiB
- **THEN** the attached output is at most 8 KiB, holds its first and last lines and says how much was cut

### Requirement: Unverifiable checks in the CLI
The CLI's review output and review files SHALL show each check of a platform review as satisfied, not satisfied or can't be verified, for a check that can't be verified naming the missing evidence, and SHALL name the evidence sources the review used. Reviews whose details lack an outcome SHALL be shown by their `satisfied` value.

#### Scenario: Can't be verified
- **WHEN** `katalog review show` reads a review whose check `predict#0` is unverifiable with missing evidence `history`
- **THEN** the output and `.katalog/reviews/2.server_ai.md` show `predict#0` as can't be verified, needing the order of work, with its reasoning
