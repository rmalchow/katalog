## MODIFIED Requirements

### Requirement: Attempt detail
Any signed-in user SHALL be able to read an attempt with `GET /api/v1/attempts/{id}`, including the version's objectives with their state in the latest reviewed submission, and every submission with its reviews, each review with its `details`, the state of the submission's most recent platform review job with when it was queued and started, or `null` when it has none, and `aiReviewAvailability`, the `canRequest` and `reason` of the submission's platform review state for the reader. There SHALL be no spoiler protection. An unknown attempt SHALL be answered with status 404 and code `not_found`.

#### Scenario: Another learner reads an attempt
- **WHEN** `carol` requests `bob`'s attempt
- **THEN** she receives status 200 with its submissions and reviews

#### Scenario: Submissions in order
- **WHEN** an attempt has two submissions with reviews
- **THEN** the detail lists `submission/1` before `submission/2`, each with its reviews

#### Scenario: Platform review in progress
- **WHEN** a platform review of `submission/2` is running
- **THEN** the detail's `submission/2` carries `aiReview` with state `running`

#### Scenario: Platform review already stored
- **WHEN** `bob` reads his attempt whose `submission/1`, the latest, has its one platform review
- **THEN** `submission/1` carries `aiReviewAvailability` with `canRequest` false and `reason.code` `ai_quota_submission`
