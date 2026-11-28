## MODIFIED Requirements

### Requirement: Failed platform reviews
A platform review job that fails SHALL store no review, SHALL keep the attempt unchanged, and SHALL expose its error code (`submission_too_large`, `submission_deleted`, `ai_budget_exhausted` naming the cap, `ai_call_limit`, a provider code such as `provider_timeout`, `breaker_open`, `model_refused`, `invalid_output`, `interrupted`, `git_unavailable`, `submission_unreadable`, `worker_lost` or `internal`) with a message saying that the request was not counted against the quota. A submission whose files cannot be read or assembled from git SHALL fail its job at once, within a bounded time, with `git_unavailable` or `submission_unreadable` and a reason. A review cut off by a restart SHALL say so and ask to request it again. There SHALL be no server-side time limit on a review as a whole. The learner MAY request the review again.

#### Scenario: Provider unavailable
- **WHEN** every configured review model times out on every try
- **THEN** the state is `failed` with code `provider_timeout`, the message says the request was not counted, and `bob` may request again

#### Scenario: Call limit
- **WHEN** a review job reaches the instance's limit of model calls per job
- **THEN** the state is `failed` with code `ai_call_limit`, the message says the request was not counted, and `bob` may request again

#### Scenario: Interrupted by a restart
- **WHEN** the api restarts while `bob`'s review of `submission/2` waits for the model
- **THEN** the state is `failed` with code `interrupted` and the message "The review was interrupted (server restart). Request it again." followed by the note that the request was not counted, and `bob` may request again

#### Scenario: Unreadable submission
- **WHEN** the commit of `submission/2` cannot be read from the attempt repository
- **THEN** the job fails at once with code `submission_unreadable` and is not tried again
