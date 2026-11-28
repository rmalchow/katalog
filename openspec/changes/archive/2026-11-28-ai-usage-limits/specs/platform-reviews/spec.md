## MODIFIED Requirements

### Requirement: Requesting a platform review
The learner of an attempt SHALL be able to request a platform review of the attempt's latest submission with `POST /api/v1/submissions/{id}/ai-review`, which SHALL queue a job of kind `review` and answer status 202 with the platform review state. While a job for the submission is queued or running, the request SHALL answer status 200 with that state and queue nothing. No consent step SHALL be required. The request SHALL be refused with status 404 and code `not_found` for a submission the user may not read, 403 `forbidden` for anyone but the learner, 409 `not_latest_submission` for an earlier submission, 409 `ai_off` while the instance's effective review mode is `off`, 409 `ai_budget_exhausted` with a message naming the cap while the AI budget is exhausted, and 422 `submission_too_large` when the submission's changed files do not fit the input limit; in each case nothing SHALL be queued.

#### Scenario: Requested
- **WHEN** `bob` requests a platform review of `submission/2`, his latest, on an instance with review mode `on_request`
- **THEN** the response has status 202 with `state` `queued` and a disclosure line naming the provider, and an `ai.job.updated` event reaches `bob`

#### Scenario: Requested twice
- **WHEN** `bob`'s agent repeats the request while the job is running
- **THEN** the response has status 200 with `state` `running` and no second job exists

#### Scenario: Off
- **WHEN** the instance's provider is `off` and `bob` requests a platform review
- **THEN** he receives status 409 with code `ai_off`

#### Scenario: Not the learner
- **WHEN** `alice`, the kata's owner, requests a platform review of `bob`'s submission
- **THEN** she receives status 403 with code `forbidden`

#### Scenario: Too large
- **WHEN** `bob`'s changed files need more tokens than the configured maximum input tokens
- **THEN** he receives status 422 with code `submission_too_large`, no job is queued and his quota is unchanged

#### Scenario: Daily budget used up
- **WHEN** the instance's daily AI budget is exhausted and `bob` requests a platform review
- **THEN** he receives status 409 with code `ai_budget_exhausted` and a message saying that today's budget is used up until 00:00 UTC

### Requirement: Failed platform reviews
A platform review job that fails SHALL store no review, SHALL keep the attempt unchanged, and SHALL expose its error code (`submission_too_large`, `submission_deleted`, `ai_budget_exhausted` naming the cap, `ai_call_limit`, a provider code such as `provider_timeout`, `breaker_open`, `model_refused`, `invalid_output`, `worker_lost` or `internal`) with a message saying that the request was not counted against the quota. The learner MAY request the review again.

#### Scenario: Provider unavailable
- **WHEN** every configured review model times out on every try
- **THEN** the state is `failed` with code `provider_timeout`, the message says the request was not counted, and `bob` may request again

#### Scenario: Call limit
- **WHEN** a review job reaches the instance's limit of model calls per job
- **THEN** the state is `failed` with code `ai_call_limit`, the message says the request was not counted, and `bob` may request again
