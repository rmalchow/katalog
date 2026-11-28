# review-requests Specification

## Purpose
TBD - created by archiving change review-requests. Update Purpose after archive.
## Requirements
### Requirement: Requesting a human review
The learner of an attempt SHALL be able to ask the users who may write its kata for a human review of the attempt's latest submission with `POST /api/v1/submissions/{id}/review-requests`, optionally carrying a plain-text `message` of at most 2000 characters, and SHALL receive status 201 with the request in state `open`. A submission SHALL have at most one open request: requesting again while one is open SHALL answer status 200 with the existing request unchanged. A request on a submission SHALL withdraw an open request on an earlier submission of the same attempt. The request SHALL be refused with status 403 and code `forbidden` for anyone but the learner, with status 409 and code `not_latest_submission` for an earlier submission, with status 409 and code `already_reviewed` for a submission that has a `human` review, and with status 409 and code `no_reviewer` when no active user other than the learner may write the kata. An unknown submission SHALL be answered with status 404 and code `not_found`, and a message that is too long with status 400 and code `bad_request`.

#### Scenario: Request with a message
- **WHEN** `bob` posts `{"message":"Is my cancellation handling idiomatic?"}` to the review requests of `submission/2`, the latest of his attempt at `alice/go-worker-pool`
- **THEN** he receives status 201 with `state` `open`, the message, the submission number 2 and the kata `alice/go-worker-pool`

#### Scenario: Requested twice
- **WHEN** `bob` requests a review of the same submission again while the first request is open
- **THEN** he receives status 200 with the first request

#### Scenario: Later submission
- **WHEN** `bob` has an open request on `submission/1`, submits `submission/2` and requests a review of it
- **THEN** the request on `submission/1` is `withdrawn` and the new request is `open`

#### Scenario: Not the learner
- **WHEN** `carol` requests a review of `bob`'s submission
- **THEN** she receives status 403 with code `forbidden`

#### Scenario: Already reviewed by a human
- **WHEN** `alice` posted a `human` review on `bob`'s latest submission and `bob` requests a review of it
- **THEN** he receives status 409 with code `already_reviewed`

#### Scenario: Nobody to answer
- **WHEN** `alice` requests a review of her own attempt at her own kata, which nobody else may write
- **THEN** she receives status 409 with code `no_reviewer`

### Requirement: Withdrawing a review request
The learner SHALL be able to withdraw their open request with `DELETE /api/v1/review-requests/{id}`, which SHALL set its state to `withdrawn`, record when it was closed and answer status 200 with the request. Withdrawing a request that is not open SHALL be answered with status 409 and code `request_closed`; anyone but the learner SHALL receive status 403 with code `forbidden`, and an unknown request status 404 with code `not_found`.

#### Scenario: Withdraw
- **WHEN** `bob` deletes his open request
- **THEN** it is `withdrawn` with a closing time and no longer listed as open

#### Scenario: Already answered
- **WHEN** `bob` deletes a request that was answered
- **THEN** he receives status 409 with code `request_closed`

### Requirement: Answering a review request
When a `human` review is posted on a submission with an open request, the request SHALL become `answered` in the same transaction, recording when it was closed and the answering review. The human review SHALL decide the submission as any human review does.

#### Scenario: Author answers
- **WHEN** `alice` posts a `human` review with verdict `needs_work` on `bob`'s submission that has an open request
- **THEN** the request is `answered`, names `alice`'s review, and the attempt's status is `needs_corrections`

#### Scenario: AI review does not answer
- **WHEN** `bob`'s agent posts an `ai` review on the submission with an open request
- **THEN** the request stays `open`

### Requirement: Review requests of a kata
Any signed-in user who may read a kata SHALL be able to list its review requests with `GET /api/v1/katas/{owner}/{name}/review-requests`, filtered by `state` `open` (default), `answered`, `withdrawn` or `all`, newest first, paged by the `after` cursor and `limit` (default 50, at most 100) with a `next` cursor, as a learner's attempts. Each request SHALL carry its id, state, message, creation and closing time, the learner's handle, the attempt's id and repository name, and the submission's id and number. A kata the requester may not read SHALL be answered with status 404, an invalid `state` with status 400 and code `bad_request`, and anonymous requests with status 401.

#### Scenario: Open queue
- **WHEN** `carol` requests `GET /api/v1/katas/alice/go-worker-pool/review-requests`
- **THEN** she receives the open requests, newest first, each naming the learner, the attempt and the submission number

#### Scenario: Private kata
- **WHEN** `bob` requests the review requests of `alice`'s private kata
- **THEN** he receives status 404

### Requirement: Review requests for me
`GET /api/v1/review-requests?for=me` SHALL list, newest first and paged as a kata's review requests, the open requests at every kata the signed-in user may write, each with the fields of a kata's review requests and the kata's owner, name and title. Any other or missing `for` SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Author's list
- **WHEN** `alice` owns `go-worker-pool` with two open requests and `rust-lifetimes` with one, and requests `GET /api/v1/review-requests?for=me`
- **THEN** she receives the three requests, each naming its kata

#### Scenario: Admin and platform katas
- **WHEN** an admin requests `GET /api/v1/review-requests?for=me` while a platform kata has an open request
- **THEN** that request is listed

### Requirement: Review requests in attempts
In the attempt detail every submission SHALL carry `reviewRequest`, its most recent review request with id, state, message and creation and closing time, or `null` when it has none, and the attempt's kata SHALL carry `humanReviewers`, whether an active user other than the learner may write the kata.

#### Scenario: Requested submission
- **WHEN** `alice` reads `bob`'s attempt whose `submission/2` has an open request
- **THEN** `submission/2` carries `reviewRequest` with `state` `open` and `submission/1` carries `null`

#### Scenario: Own kata
- **WHEN** `alice` reads her own attempt at her kata `go-worker-pool`, which nobody else may write
- **THEN** its kata carries `humanReviewers` false

### Requirement: Open review request count
The kata's `stats` SHALL carry `openReviewRequests`, the number of its open review requests.

#### Scenario: Count on the kata
- **WHEN** `alice/go-worker-pool` has three open and two answered requests
- **THEN** `GET /api/v1/katas/alice/go-worker-pool` has `stats.openReviewRequests` 3

### Requirement: Review request notifications
The notification types SHALL include `review_requested`, created for every user who may write the kata when a request is opened, with the defaults inbox on and email on; `review_posted`, created for the learner when a `human` review is posted on their submission, with the defaults inbox on and email on; and `request_withdrawn`, created for every user who may write the kata when the learner withdraws a request, with the defaults inbox on and email off. A request withdrawn by a request on a later submission SHALL NOT create `request_withdrawn`. Each SHALL link to the attempt page.

#### Scenario: Author notified
- **WHEN** `bob` requests a review with a message at `alice/go-worker-pool`
- **THEN** `alice` has a `review_requested` notification naming `bob`, the kata, the submission number and the message, and an email is sent to her verified address

#### Scenario: Learner notified
- **WHEN** `alice` posts a `human` review on `bob`'s submission
- **THEN** `bob` has a `review_posted` notification linking to his attempt

#### Scenario: Replaced request
- **WHEN** `bob`'s request on `submission/2` withdraws his open request on `submission/1`
- **THEN** `alice` receives a `review_requested` notification and no `request_withdrawn`

