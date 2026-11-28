## ADDED Requirements

### Requirement: AI job events
The api SHALL publish `ai.job.updated` whenever an AI job is queued or changes state, to the user who caused the job and to every active admin, with data naming the job, its kind and its subject when it has one.

#### Scenario: Test recorded
- **WHEN** admin `alice` runs Test connection with one model
- **THEN** streams of every active admin carry `ai.job.updated` with data naming the `test` job, and streams of `bob`, role `user`, do not

#### Scenario: Job of a user
- **WHEN** a job caused by `bob` changes from `queued` to `running`
- **THEN** `bob`'s streams carry `ai.job.updated` with the job's id and nothing about its state
