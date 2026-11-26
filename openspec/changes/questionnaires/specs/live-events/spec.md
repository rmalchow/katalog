## MODIFIED Requirements

### Requirement: Event types and recipients
The api SHALL publish the following events whatever client made the change: `attempt.updated` when an attempt is started or a push to its repository is recorded, `submission.created` when a submission is recorded and `review.posted` when a review is posted, each to the attempt's learner and the users who may write its kata; `kata.version.published` when indexing adds a version of a kata, to the users who may write the kata; `workspace.updated` when a workspace is created or regenerated, to its owner; `admin.users.changed` when a user is created, approved or rejected or changes role or status, to every active admin; `session.ended` when sessions are deleted by sign-out, password change, password reset or disabling, to the streams of those sessions only; and, to a questionnaire's owner only, `questionnaire.created`, `questionnaire.answered` (an answer saved or removed), `questionnaire.submitted`, `questionnaire.declined`, `questionnaire.cancelled` and `questionnaire.expired`, whose data names the questionnaire, its linked attempt when it has one, and for `questionnaire.answered` the question. A stream SHALL carry only events addressed to its user.

#### Scenario: Kata owner informed
- **WHEN** `bob` submits his attempt at `alice/go-worker-pool`
- **THEN** streams of `bob` and of `alice` carry `submission.created`, and streams of `carol` do not

#### Scenario: Platform kata
- **WHEN** `bob` starts an attempt at a kata owned by `katalog`
- **THEN** streams of every active admin carry `attempt.updated` for it

#### Scenario: Agent's write reaches the browser
- **WHEN** `bob`'s agent regenerates his workspace with a bearer token
- **THEN** `bob`'s browser streams carry `workspace.updated` with the workspace's id

#### Scenario: Sign-up
- **WHEN** `carol` signs up and awaits approval
- **THEN** streams of every active admin carry `admin.users.changed` with `carol`'s id

#### Scenario: Password change keeps the current session
- **WHEN** `bob` changes his password in one browser while another browser has a stream of his
- **THEN** the other browser's stream carries `session.ended` and ends, and the stream of the browser that changed the password continues

#### Scenario: Questionnaire submitted
- **WHEN** `bob` submits questionnaire `9a3f0c…` linked to his attempt `0b6f2c1e-…` at `alice/go-worker-pool`
- **THEN** `bob`'s streams carry `questionnaire.submitted` with data `{"questionnaire":"9a3f0c…","attempt":"0b6f2c1e-…"}`, and streams of `alice` carry nothing about it

#### Scenario: Draft saved
- **WHEN** `bob` saves an answer to question `notes` of questionnaire `9a3f0c…`
- **THEN** `bob`'s streams carry `questionnaire.answered` with data `{"questionnaire":"9a3f0c…","question":"notes"}`
