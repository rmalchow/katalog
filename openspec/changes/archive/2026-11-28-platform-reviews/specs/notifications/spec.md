## ADDED Requirements

### Requirement: Platform review notifications
When a platform review is stored, a notification of type `ai_review_ready` SHALL be created for the learner of the attempt, naming the submission number, the verdict and the objectives met, and linking to the attempt page; at most one SHALL exist per review. Its defaults SHALL be inbox on and email off. A platform review job that fails SHALL NOT create a notification.

#### Scenario: Review ready
- **WHEN** a platform review with verdict `needs_work` and 2 of 3 objectives met is stored for `bob`'s `submission/2`
- **THEN** `bob` has an unread `ai_review_ready` notification naming submission 2, "needs work" and 2 of 3, linking to `/attempts/<id>`, and no email is sent for it by default

#### Scenario: Requested by the learner
- **WHEN** `bob` himself requested the platform review
- **THEN** he still receives the `ai_review_ready` notification, because the platform, not `bob`, posted the review

#### Scenario: Failed job
- **WHEN** a platform review job fails with `provider_timeout`
- **THEN** no `ai_review_ready` notification is created
