## MODIFIED Requirements

### Requirement: Submitting
`katalog submit` SHALL, in an attempt folder on the attempt's branch, push that branch to `origin` and submit the full object id of `HEAD`, or of the commit given with `--commit`, through the api. On another branch or a detached `HEAD` it SHALL fail with code `wrong_branch` without pushing. Uncommitted changes SHALL produce a warning that they are not part of the submission. After submitting it SHALL read the new submission's platform review state. While a platform review is queued or running it SHALL print the state's disclosure line and wait for the review as `katalog review wait` does, for `--timeout` (default 100 seconds; 0 waits until it ends), unless `--no-wait` is given; a finished review SHALL be shown and its review files written, a failed one SHALL be reported as the submission pushed and the platform review failed, with the state's error message without its own advice to retry as the reason, followed by `katalog review request --ai` when the user may request it again, else the state's reason and how to post an own review, and one still queued or running SHALL be named with `katalog review wait`, each exiting 0. Otherwise it SHALL print the state's reason and, when the user may request a platform review, name `katalog review request --ai`, else how to post an own review. Failing to read the state or to wait SHALL produce a warning and SHALL NOT fail the command. With `--json` the last state read SHALL be added as `aiReview` and written review files as `reviewFiles`.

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

### Requirement: Waiting for and showing platform reviews
`katalog review wait [<attempt>]` SHALL wait for the platform review of the attempt's latest submission, or of the submission given with `--submission`, in rounds of at most 50 seconds until its state is `done` or `failed` or `--timeout` has passed (default 100 seconds; 0 waits until it ends), allowing each round's api request its wait plus 10 seconds. Without `--json` it SHALL show on stderr while it waits whether the review is queued or running and the elapsed seconds. On `done` it SHALL write the review files and show the review; on `failed` it SHALL say that the platform review of the submission failed, give the state's error message without its own advice to retry as the reason, name `katalog review request --ai` when the user may request it again, else the state's reason and how to post an own review, and exit 1 with the state's error code; while still `queued` or `running` at the timeout it SHALL say so and exit 0; without any platform review it SHALL fail with code `no_platform_review` and the state's reason. `katalog review show [<attempt>]` SHALL show every review of the latest submission, or of the one given with `--submission`, the deciding one marked and a platform review with its checks' reasoning, its recommendations and, when it was escalated, the model and confidence of the first answer, and SHALL write the review files. With `--json` both SHALL print the api's platform review state of that submission, `review show` adding the submission's reviews as `reviews` and both adding the written files as `reviewFiles`.

#### Scenario: Wait until done
- **WHEN** `bob` runs `katalog review wait` and the platform review of `submission/2` is stored after 40 seconds
- **THEN** the output shows the verdict, the met checks and the recommendations, names `.katalog/reviews/2.server_ai.md`, and the exit code is 0

#### Scenario: Still running
- **WHEN** `bob` runs `katalog review wait --timeout 60s` and the review is still `running` after 60 seconds
- **THEN** the output says the review is not ready and names `katalog review wait`, and the exit code is 0

#### Scenario: Failed review
- **WHEN** the state of the platform review is `failed` with code `provider_timeout`
- **THEN** the output says the platform review of the submission failed with the state's error message, the hint names `katalog review request --ai`, and the exit code is 1

#### Scenario: Nothing requested
- **WHEN** `bob` runs `katalog review wait` and the latest submission has no platform review
- **THEN** the exit code is 1, the code is `no_platform_review`, and the message names `katalog review request --ai`

#### Scenario: No review on request only
- **WHEN** `bob` runs `katalog review wait` and the state of the latest submission is `none` with `reason.code` `on_request`
- **THEN** the message gives the reason's message and the hint names `katalog review request --ai`

#### Scenario: Escalated review shown
- **WHEN** `bob` runs `katalog review show` and the platform review was escalated from `anthropic/claude-haiku-5.5` with confidence `low`
- **THEN** the output names `anthropic/claude-sonnet-5.5` as the reviewer and says the review was escalated from `anthropic/claude-haiku-5.5` (confidence low)
