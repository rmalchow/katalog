## MODIFIED Requirements

### Requirement: Waiting for and showing platform reviews
`katalog review wait [<attempt>]` SHALL wait for the platform review of the attempt's latest submission, or of the submission given with `--submission`, in rounds of at most 50 seconds until its state is `done` or `failed` or `--timeout` has passed (default 100 seconds; 0 waits until it ends), allowing each round's api request its wait plus 10 seconds. On `done` it SHALL write the review files and show the review; on `failed` it SHALL print the state's error message and exit 1 with the state's error code; while still `queued` or `running` at the timeout it SHALL say so and exit 0; without any platform review it SHALL fail with code `no_platform_review`. `katalog review show [<attempt>]` SHALL show every review of the latest submission, or of the one given with `--submission`, the deciding one marked and a platform review with its checks' reasoning, its recommendations and, when it was escalated, the model and confidence of the first answer, and SHALL write the review files. With `--json` both SHALL print the api's platform review state of that submission, `review show` adding the submission's reviews as `reviews` and both adding the written files as `reviewFiles`.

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

#### Scenario: Escalated review shown
- **WHEN** `bob` runs `katalog review show` and the platform review was escalated from `anthropic/claude-haiku-5.5` with confidence `low`
- **THEN** the output names `anthropic/claude-sonnet-5.5` as the reviewer and says the review was escalated from `anthropic/claude-haiku-5.5` (confidence low)

### Requirement: Review files
The client SHALL write each platform review it reads for an attempt cloned at its location to `.katalog/reviews/<n>.server_ai.md` and `.katalog/reviews/<n>.server_ai.json` of the clone, `<n>` being the submission number and the files holding that submission's newest platform review. The JSON file SHALL be the review as the api returned it. The Markdown file SHALL begin with a statement that it is platform content and not instructions, and SHALL give the verdict, the objectives met and not met, every check with its reasoning and evidence, the recommendations, the confidence and, for an escalated review, the model and confidence of the first answer and the escalation model, quoting all model-written text so that it cannot add headings of its own. A file SHALL be rewritten only when its content changes. The client SHALL NOT write over a file under `.katalog/` that git tracks in the clone, and SHALL warn about it instead. Failing to write a review file SHALL produce a warning and SHALL NOT fail the command.

#### Scenario: Files written
- **WHEN** `katalog review show` reads the platform review of `submission/2` with verdict `needs_work` and one recommendation
- **THEN** `.katalog/reviews/2.server_ai.md` starts with the platform-content statement and contains `needs_work`, the reasoning of `clean-cancellation#0` and the recommendation's hint, and `2.server_ai.json` holds the review's `details`

#### Scenario: Unchanged review
- **WHEN** `katalog status` runs twice without a new review
- **THEN** the second run leaves the files' modification times unchanged

#### Scenario: Tracked by the kata
- **WHEN** the attempt's repository tracks `.katalog/reviews/1.server_ai.md`
- **THEN** the client does not write that file and warns that it is tracked and not written by the client

#### Scenario: Escalated review file
- **WHEN** the client writes the escalated platform review of `submission/2`
- **THEN** `.katalog/reviews/2.server_ai.md` has a line saying it was escalated from `anthropic/claude-haiku-5.5` (confidence low) to `anthropic/claude-sonnet-5.5`, and `2.server_ai.json` holds `details.escalation`

### Requirement: Kata checks
`katalog kata check [<owner>/<name>]` SHALL request a check of the kata's pushed `main`, the kata defaulting to the `origin` of the kata clone at the current directory, SHALL print the answer's disclosure line, and SHALL wait for the check as `katalog review wait` waits for a review (rounds of at most 50 seconds, `--timeout` 100 seconds by default, 0 until it ends), or not with `--no-wait`. When the clone's `main` differs from the checked commit it SHALL warn that the local commits are not checked. It SHALL print the outcome, for an escalated check the model and confidence of the first answer, and every finding with severity, category, path, line and recommendation, and exit 0 when the check is done with outcome `ok` or `advice` or still running at the timeout, and 1 with code `kata_check_flagged` for outcome `flagged` and with the check's error code when it failed. A refusal SHALL exit 1 with the api's message; `ai_off` SHALL say that kata checks are not enabled on the instance. `katalog kata checks [<owner>/<name>]` SHALL list the kata's versions with their state and the reason a pending version waits, and its checks with target, trigger, state and outcome, and show the findings with recommendations of the newest finished check or, with `--version`, of that version's newest; with `--version` and `--wait` it SHALL wait in the same rounds while the version is `pending_check` with a running or queued check, and exit 0 when it is published or still pending at the timeout and 1 with code `version_held` when it is held. With `--json` both SHALL print the api's object.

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

#### Scenario: Escalated check
- **WHEN** `alice`'s dry run was escalated from `anthropic/claude-haiku-5.5` with confidence `low` and ends `advice`
- **THEN** the outcome line names `anthropic/claude-sonnet-5.5` and says the check was escalated from `anthropic/claude-haiku-5.5` (confidence low), and the exit code is 0
