## MODIFIED Requirements

### Requirement: Platform review state
`GET /api/v1/submissions/{id}/ai-review?wait=<seconds>`, with `wait` from 0 to 110 (default 0), SHALL answer with the state of the submission's most recent platform review job (`none`, `queued`, `running`, `done` or `failed`), the job, the stored review with its details when done, the job's error code and message when failed, the instance's review mode and the disclosure line, for the learner the quota used and allowed, whether the user may request a platform review of the submission now (`canRequest`), and `reason`, saying why no platform review is coming or none may be requested. `reason` SHALL carry a code and a message: the code of the refusal a request would get (`ai_off`, `not_latest_submission`, `ai_quota_submission`, `ai_quota_daily` or `ai_budget_exhausted`), otherwise, while the state is `none`, `on_request` or `not_queued`. It SHALL be null while a job is queued or running, and when the state is `done` or `failed` and a review may be requested. It SHALL answer at once when the state is `none`, `done` or `failed`, and otherwise as soon as the job is done or failed or when `wait` seconds have passed, also when the job finishes on another api process. Any user who may read the attempt SHALL be able to read it; a submission the user may not read SHALL be answered with status 404 and code `not_found`. A `wait` outside 0 to 110 SHALL be refused with status 400 and code `bad_request`; an api process SHALL hold at most 16 waiting requests per user and answer a further one with status 429 and code `too_many_waits`. A waiting request SHALL end at once when the api process drains for shutdown.

#### Scenario: Done while waiting
- **WHEN** `bob`'s agent waits with `wait=110` and the job finishes after 40 seconds on another api process
- **THEN** the request answers within a second of it with `state` `done` and the review

#### Scenario: Still running
- **WHEN** the agent waits with `wait=30` and the job is still running after 30 seconds
- **THEN** the request answers with `state` `running`

#### Scenario: Never requested
- **WHEN** a client reads the state of a submission without a platform review job
- **THEN** it receives status 200 with `state` `none`, `job` `null` and `review` `null`

#### Scenario: Daily quota used on submit
- **WHEN** the review mode is `on_submit`, `bob` used his 5 platform reviews of the last 24 hours and submits `submission/3`
- **THEN** the state of `submission/3` is `none` with `canRequest` false and `reason.code` `ai_quota_daily`

#### Scenario: Already reviewed
- **WHEN** `submission/1` has a stored platform review and the quota per submission is 1
- **THEN** its state is `done` with `canRequest` false and `reason.code` `ai_quota_submission`

#### Scenario: Only on request
- **WHEN** the review mode is `on_request` and `bob` reads the state of his latest submission without a job
- **THEN** the state is `none` with `canRequest` true and `reason.code` `on_request`

#### Scenario: Queued
- **WHEN** a platform review of the submission is queued
- **THEN** `reason` is null
