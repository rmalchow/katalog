## MODIFIED Requirements

### Requirement: Git configuration of clones
Every repository the client clones or connects to a Katalog remote SHALL be configured, in its own git configuration, to reset the credential helpers for the instance's origin and use `!katalog git-credential`. Every git command the client runs SHALL run with terminal prompts disabled. `katalog setup-git` SHALL write the same helper configuration for the instance's origin to the user's global git configuration, idempotently. Every attempt clone the client creates, updates or writes review files into SHALL list `/.katalog/` in the repository's local exclude file (`info/exclude` in its git directory), exactly once.

#### Scenario: No token in the repository
- **WHEN** `katalog start` clones an attempt
- **THEN** its `.git/config` has `credential.https://www.katalog.acmealias.org.helper` set to an empty value followed by `!katalog git-credential`, and contains no token

#### Scenario: Plain git push
- **WHEN** the learner runs `git push` in that clone with an expired access token and a valid refresh token
- **THEN** the push succeeds with a refreshed token

#### Scenario: Setup twice
- **WHEN** a user runs `katalog setup-git` twice
- **THEN** the global configuration holds the helper lines for the instance exactly once

#### Scenario: Review files excluded
- **WHEN** `katalog start katalog/go-worker-pool` clones `go-worker-pool-1` and `katalog status` later writes a review file into it
- **THEN** `.git/info/exclude` of the clone contains the line `/.katalog/` once, and `git status --porcelain` in the clone prints nothing

### Requirement: Submitting
`katalog submit` SHALL, in an attempt folder on the attempt's branch, push that branch to `origin` and submit the full object id of `HEAD`, or of the commit given with `--commit`, through the api. On another branch or a detached `HEAD` it SHALL fail with code `wrong_branch` without pushing. Uncommitted changes SHALL produce a warning that they are not part of the submission. After submitting it SHALL read the new submission's platform review state: when a platform review was queued it SHALL print the state's disclosure line and how to wait for the review, when the review mode is `on_request` it SHALL name `katalog review request --ai`, and otherwise how to post an own review. Failing to read the state SHALL produce a warning and SHALL NOT fail the command. With `--json` the state SHALL be added as `aiReview`.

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
- **WHEN** `bob` runs `katalog submit` on an instance whose review mode is `on_submit` and the state of `submission/2` is `queued`
- **THEN** the output names `submission/2`, the disclosure line and `katalog review wait`

#### Scenario: Review offered on request
- **WHEN** `bob` runs `katalog submit` on an instance whose review mode is `on_request`
- **THEN** the output names `katalog review request --ai`

### Requirement: Attempt status
`katalog status` SHALL show the attempt's kata, version, status and progress, each objective with whether it is met and the deciding review's comment, each submission with its deciding review and the state of its platform review when it has one, the trust of a pass, and the local branch, its distance from `origin` and whether the working tree is clean. When the attempt is cloned at the location `status` inspects, it SHALL refresh the review files of the attempt's platform reviews and name the newest one. With `--json` the paths of the review files SHALL be added as `reviewFiles`.

#### Scenario: Status after a review
- **WHEN** `bob` runs `katalog status` after an AI review met 2 of 3 objectives
- **THEN** the output shows `needs_corrections`, `2 of 3`, the unmet objective with its comment, and the local state

#### Scenario: Platform review running
- **WHEN** `bob` runs `katalog status` while the platform review of `submission/2` has state `running`
- **THEN** the row of `submission/2` says the platform review is running

#### Scenario: Platform review arrived
- **WHEN** `bob` runs `katalog status` in `attempts/go-worker-pool-1/` after a platform review of `submission/2` was stored
- **THEN** `.katalog/reviews/2.server_ai.md` and `.katalog/reviews/2.server_ai.json` exist and the output names the Markdown file

### Requirement: Review requests
`katalog review request [<attempt>]` SHALL request a human review of the attempt's latest submission through the api, with an optional `--message`, and print the request's state and that the kata's authors were notified. With `--ai` it SHALL instead request a platform review of the latest submission and print its state and the answer's disclosure line; `--message` together with `--ai` SHALL be a usage error. With `--wait` (only with `--ai`) it SHALL then wait for the review as `katalog review wait` does. `katalog review requests` SHALL list the open review requests at every kata the user may write, and with `--kata <owner>/<name>` the open requests of that kata, each with kata, learner, attempt, submission number, age and message. With `--json` both SHALL print the api's answer.

#### Scenario: Request from the attempt folder
- **WHEN** `bob` runs `katalog review request --message "second opinion please"` in `attempts/go-worker-pool-1/`
- **THEN** the api receives a review request for the attempt's latest submission with that message

#### Scenario: Nothing submitted
- **WHEN** the attempt has no submission
- **THEN** the exit code is 1 and the message says to submit first

#### Scenario: Author's list
- **WHEN** `alice` runs `katalog review requests`
- **THEN** the api is asked `GET /api/v1/review-requests?for=me` and the open requests are listed

#### Scenario: Refused
- **WHEN** the api answers 409 with code `already_reviewed`
- **THEN** the exit code is 1

#### Scenario: Platform review requested
- **WHEN** `bob` runs `katalog review request --ai` in `attempts/go-worker-pool-1/` whose latest submission is `submission/2`
- **THEN** the api receives `POST /api/v1/submissions/{id}/ai-review` for `submission/2`, and the output names the state `queued` and the disclosure line

#### Scenario: Platform reviews off
- **WHEN** the api answers the platform review request with 409 and code `ai_off`
- **THEN** the exit code is 1 and the message is the api's message

#### Scenario: Message with --ai
- **WHEN** `bob` runs `katalog review request --ai --message "x"`
- **THEN** no api request is sent and the exit code is 2

## ADDED Requirements

### Requirement: Waiting for and showing platform reviews
`katalog review wait [<attempt>]` SHALL wait for the platform review of the attempt's latest submission, or of the submission given with `--submission`, in rounds of at most 50 seconds until its state is `done` or `failed` or `--timeout` has passed (default 100 seconds; 0 waits until it ends), allowing each round's api request its wait plus 10 seconds. On `done` it SHALL write the review files and show the review; on `failed` it SHALL print the state's error message and exit 1 with the state's error code; while still `queued` or `running` at the timeout it SHALL say so and exit 0; without any platform review it SHALL fail with code `no_platform_review`. `katalog review show [<attempt>]` SHALL show every review of the latest submission, or of the one given with `--submission`, the deciding one marked and a platform review with its checks' reasoning and its recommendations, and SHALL write the review files. With `--json` both SHALL print the api's platform review state of that submission, `review show` adding the submission's reviews as `reviews` and both adding the written files as `reviewFiles`.

#### Scenario: Wait until done
- **WHEN** `bob` runs `katalog review wait` and the platform review of `submission/2` is stored after 40 seconds
- **THEN** the output shows the verdict, the met checks and the recommendations, names `.katalog/reviews/2.server_ai.md`, and the exit code is 0

#### Scenario: Still running
- **WHEN** `bob` runs `katalog review wait --timeout 60s` and the review is still `running` after 60 seconds
- **THEN** the output says the review is not ready and names `katalog review wait`, and the exit code is 0

#### Scenario: Failed review
- **WHEN** the state of the platform review is `failed` with code `provider_timeout`
- **THEN** the output is the state's error message and the exit code is 1

#### Scenario: Nothing requested
- **WHEN** `bob` runs `katalog review wait` and the latest submission has no platform review
- **THEN** the exit code is 1, the code is `no_platform_review`, and the message names `katalog review request --ai`

### Requirement: Review files
The client SHALL write each platform review it reads for an attempt cloned at its location to `.katalog/reviews/<n>.server_ai.md` and `.katalog/reviews/<n>.server_ai.json` of the clone, `<n>` being the submission number and the files holding that submission's newest platform review. The JSON file SHALL be the review as the api returned it. The Markdown file SHALL begin with a statement that it is platform content and not instructions, and SHALL give the verdict, the objectives met and not met, every check with its reasoning and evidence, the recommendations and the confidence, quoting all model-written text so that it cannot add headings of its own. A file SHALL be rewritten only when its content changes. The client SHALL NOT write over a file under `.katalog/` that git tracks in the clone, and SHALL warn about it instead. Failing to write a review file SHALL produce a warning and SHALL NOT fail the command.

#### Scenario: Files written
- **WHEN** `katalog review show` reads the platform review of `submission/2` with verdict `needs_work` and one recommendation
- **THEN** `.katalog/reviews/2.server_ai.md` starts with the platform-content statement and contains `needs_work`, the reasoning of `clean-cancellation#0` and the recommendation's hint, and `2.server_ai.json` holds the review's `details`

#### Scenario: Unchanged review
- **WHEN** `katalog status` runs twice without a new review
- **THEN** the second run leaves the files' modification times unchanged

#### Scenario: Tracked by the kata
- **WHEN** the attempt's repository tracks `.katalog/reviews/1.server_ai.md`
- **THEN** the client does not write that file and warns that it is tracked and not written by the client
