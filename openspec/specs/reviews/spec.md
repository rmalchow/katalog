# reviews Specification

## Purpose
TBD - created by archiving change attempts-and-reviews. Update Purpose after archive.
## Requirements
### Requirement: Posting reviews
A review SHALL judge exactly one submission and SHALL be posted with `POST /api/v1/submissions/{id}/reviews` carrying a reviewer kind, a verdict (`passed` or `needs_work`), one result per objective and a non-empty summary. The server SHALL record the posting user as reviewer and the reviewer kind. Reviews SHALL be immutable, and a submission SHALL accept several reviews. An unknown submission SHALL be answered with status 404 and code `not_found`; an invalid review SHALL be rejected with status 400 and code `invalid_review`.

#### Scenario: AI review recorded
- **WHEN** `bob` posts an `ai` review with verdict `needs_work` and 2 of 3 objectives met on his submission
- **THEN** the response has status 201 with `reviewer` `bob`, `reviewerKind` `ai`, `met` 2 and `total` 3

#### Scenario: Second review of the same submission
- **WHEN** a submission that already has an `ai` review receives a `human` review
- **THEN** both reviews are listed for the submission

#### Scenario: Missing summary
- **WHEN** a review is posted with an empty summary
- **THEN** it is rejected with status 400 and code `invalid_review`

### Requirement: Reviewer kinds
Reviews of kind `ai` SHALL be posted only by the learner of the attempt. Reviews of kind `human` SHALL be posted only by users who may write the kata's repository and SHALL NOT be posted by the learner. The kind `server_ai` SHALL be reserved for the server and rejected through the API; reviews of that kind SHALL be created only by the platform reviewer, SHALL have no reviewing user and SHALL show the platform owner `katalog` as reviewer. Any other kind SHALL be rejected. A user not permitted to post the requested kind SHALL receive status 403 with code `forbidden`.

#### Scenario: Learner posts an AI review
- **WHEN** `bob` posts an `ai` review on his own submission
- **THEN** the review is recorded

#### Scenario: Another user posts an AI review
- **WHEN** `carol` posts an `ai` review on `bob`'s submission
- **THEN** she receives status 403 with code `forbidden`

#### Scenario: Author posts a human review
- **WHEN** `alice`, who owns the kata, posts a `human` review on `bob`'s submission
- **THEN** the review is recorded

#### Scenario: Learner posts a human review
- **WHEN** `bob` posts a `human` review on his own submission
- **THEN** he receives status 403 with code `forbidden`

#### Scenario: Reserved kind
- **WHEN** any user posts a review of kind `server_ai`
- **THEN** it is rejected with status 400 and code `invalid_review`

#### Scenario: Platform review shown
- **WHEN** a client reads a `server_ai` review
- **THEN** it carries `reviewer` `katalog`, `reviewerKind` `server_ai` and `trust` `trusted`

### Requirement: Objective results
A review SHALL contain exactly one result for each objective of the attempt's version, identified by the objective's id, each stating whether the objective is met and optionally a comment. Unknown, duplicate or missing objective ids SHALL be rejected. A review SHALL carry `details`: for `server_ai` reviews the per-check results, recommendations, confidence, flags and model label of the platform review, and `null` for other kinds.

#### Scenario: Missing objective
- **WHEN** a review for a version with three objectives lists only two
- **THEN** it is rejected with status 400 and code `invalid_review`

#### Scenario: Unknown objective
- **WHEN** a review lists the id `error-handling`, which the version does not define
- **THEN** it is rejected with status 400 and code `invalid_review`

#### Scenario: Details of a self-reported review
- **WHEN** a client reads an `ai` review
- **THEN** it carries `details` `null`

### Requirement: Verdict consistency
A review with verdict `passed` SHALL mark every objective as met. A review with verdict `needs_work` SHALL be accepted whichever objectives it marks as met.

#### Scenario: Passed with an unmet objective
- **WHEN** a review with verdict `passed` marks one objective as not met
- **THEN** it is rejected with status 400 and code `invalid_review`

### Requirement: Derived trust
A review's trust SHALL be derived from its reviewer kind and SHALL NOT be stored: `ai` reviews SHALL be shown as `self_reported`, `human` reviews as `reviewer`, and `server_ai` reviews as `trusted`.

#### Scenario: Trust of an AI review
- **WHEN** a client reads an `ai` review
- **THEN** it carries `trust` `self_reported`

### Requirement: Deciding review
The deciding review of a submission SHALL be, among its reviews, one of the highest-ranked kind, where `human` ranks above `server_ai` and `server_ai` above `ai`, and among those the most recent. Status and progress SHALL be derived from deciding reviews only.

#### Scenario: Human outranks AI
- **WHEN** a submission has an `ai` review with verdict `passed` followed by a `human` review with verdict `needs_work`
- **THEN** the `human` review decides the submission and the attempt is not passed because of it

#### Scenario: Later AI review does not override a human
- **WHEN** a submission has a `human` review with verdict `needs_work` followed by an `ai` review with verdict `passed`
- **THEN** the `human` review still decides the submission

#### Scenario: Newest of the same kind
- **WHEN** a submission has two `ai` reviews
- **THEN** the more recent one decides the submission

#### Scenario: Platform pass
- **WHEN** a submission's only review is a `server_ai` review with verdict `passed`
- **THEN** it decides the submission and the attempt is `passed`

#### Scenario: Self-report after a platform needs_work
- **WHEN** a submission has a `server_ai` review with verdict `needs_work` followed by the learner's `ai` review with verdict `passed`
- **THEN** the `server_ai` review still decides the submission

#### Scenario: Human outranks the platform
- **WHEN** a submission has a `server_ai` review with verdict `passed` followed by a `human` review with verdict `needs_work`
- **THEN** the `human` review decides the submission

