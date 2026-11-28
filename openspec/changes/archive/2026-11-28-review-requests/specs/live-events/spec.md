## ADDED Requirements

### Requirement: Review request events
The api SHALL publish `review.requested` when a review request is opened and `review.request.withdrawn` when one is withdrawn, to the attempt's learner and the users who may write its kata, with data naming the request, the attempt, the submission and the kata. A request becoming answered SHALL be announced by the `review.posted` of the answering review.

#### Scenario: Request opened
- **WHEN** `bob` requests a review of his submission at `alice/go-worker-pool`
- **THEN** streams of `bob` and `alice` carry `review.requested` with data naming the request, attempt, submission and `alice/go-worker-pool`, and streams of `carol` do not

#### Scenario: Answered
- **WHEN** `alice` posts a `human` review that answers the request
- **THEN** the streams carry `review.posted` and no further event for the request
