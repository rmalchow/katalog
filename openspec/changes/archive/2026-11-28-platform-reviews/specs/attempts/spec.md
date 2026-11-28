## MODIFIED Requirements

### Requirement: Submissions
The learner SHALL be able to submit a commit with `POST /api/v1/attempts/{id}/submissions` giving its full object id. The commit SHALL be present in the attempt repository and reachable from `main`. The server SHALL number submissions per attempt from 1, create the tag `submission/<number>` on the commit, and record the submission. Only the learner SHALL be able to submit. A commit SHALL be submitted at most once per attempt. While the instance's review mode is `on_submit`, recording a submission SHALL also queue a platform review of it within the review quotas; a submission SHALL be recorded whether or not the review can be queued.

#### Scenario: Submit a pushed commit
- **WHEN** `bob` has pushed `a1b2c3…` to `main` and submits it as his first submission
- **THEN** the response has status 201, `number` 1 and `tag` `submission/1`, and the attempt repository has `refs/tags/submission/1` pointing at `a1b2c3…`

#### Scenario: Commit not pushed
- **WHEN** `bob` submits a commit id the attempt repository does not contain
- **THEN** he receives status 422 with code `unknown_commit`

#### Scenario: Commit not on main
- **WHEN** `bob` submits a commit that is only on another branch
- **THEN** he receives status 422 with code `commit_not_on_branch`

#### Scenario: Abbreviated commit id
- **WHEN** `bob` submits `{"commit":"a1b2c3"}`
- **THEN** he receives status 400 with code `bad_request`

#### Scenario: Same commit twice
- **WHEN** `bob` submits a commit that is already a submission of the attempt
- **THEN** he receives status 409 with code `already_submitted`

#### Scenario: Another user submits
- **WHEN** `carol` posts a submission to `bob`'s attempt
- **THEN** she receives status 403 with code `forbidden`

#### Scenario: Review queued on submit
- **WHEN** the review mode is `on_submit` and `bob` submits his attempt
- **THEN** the submission is recorded and a platform review of it is queued

#### Scenario: Quota used up on submit
- **WHEN** the review mode is `on_submit` and `bob` has used his daily platform reviews
- **THEN** the submission is recorded with status 201 and no platform review is queued

### Requirement: Attempt status and progress
An attempt's status SHALL be `in_progress` while it has no submission; otherwise `passed` once the deciding review of any of its submissions has the verdict `passed`; otherwise `needs_corrections` when the deciding review of its latest submission has the verdict `needs_work`; otherwise `submitted`. Its progress SHALL be the number of objectives met in the deciding review of its latest reviewed submission, out of the number of objectives of its version, and SHALL be 0 before any review. A passed attempt SHALL carry `passedTrust`, the trust of the highest-ranked deciding review with verdict `passed` among its submissions (`self_reported`, `trusted` or `reviewer`); an attempt that is not passed SHALL carry `passedTrust` `null`. The status, progress and `passedTrust` SHALL be updated whenever a submission or review is added.

#### Scenario: Needs corrections
- **WHEN** the only submission's deciding review has verdict `needs_work` with 2 of 3 objectives met
- **THEN** the attempt's status is `needs_corrections` and its progress is 2 of 3

#### Scenario: Resubmitted
- **WHEN** a second submission is added after a `needs_work` review of the first
- **THEN** the status is `submitted` and the progress is still that of the first submission

#### Scenario: Passed
- **WHEN** the deciding review of the latest submission has verdict `passed`
- **THEN** the status is `passed`, the progress is 3 of 3 and the attempt records when it was passed

#### Scenario: Passed stays passed after a later submission
- **WHEN** a submission after a passed one receives a `needs_work` review
- **THEN** the status stays `passed` and the progress is that of the later submission

#### Scenario: Trust of a self-reported pass
- **WHEN** the attempt was passed by the deciding `ai` review of its only submission
- **THEN** its `passedTrust` is `self_reported`

#### Scenario: Platform pass after a self-reported pass
- **WHEN** `submission/1` was passed by an `ai` review and `submission/2` is passed by a `server_ai` review
- **THEN** the attempt's `passedTrust` is `trusted` and it keeps the time it was first passed

### Requirement: Attempt detail
Any signed-in user SHALL be able to read an attempt with `GET /api/v1/attempts/{id}`, including the version's objectives with their state in the latest reviewed submission, and every submission with its reviews, each review with its `details`, and the state of the submission's most recent platform review job or `null` when it has none. There SHALL be no spoiler protection. An unknown attempt SHALL be answered with status 404 and code `not_found`.

#### Scenario: Another learner reads an attempt
- **WHEN** `carol` requests `bob`'s attempt
- **THEN** she receives status 200 with its submissions and reviews

#### Scenario: Submissions in order
- **WHEN** an attempt has two submissions with reviews
- **THEN** the detail lists `submission/1` before `submission/2`, each with its reviews

#### Scenario: Platform review in progress
- **WHEN** a platform review of `submission/2` is running
- **THEN** the detail's `submission/2` carries `aiReview` with state `running`

