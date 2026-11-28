# live-events Specification

## Purpose
TBD - created by archiving change live-events. Update Purpose after archive.
## Requirements
### Requirement: Event stream endpoint
`GET /api/v1/events` SHALL answer a request authenticated by a browser session with a Server-Sent Events stream (`Content-Type: text/event-stream`, `Cache-Control: no-store`, `X-Accel-Buffering: no`) that stays open, begins with a reconnect delay of 5000 ms and an event `hello` whose data names the stream by a random id and states with `follow` whether the stream is following, and carries the events addressed to the session's user. It SHALL answer an anonymous request with status 401 and code `unauthorized`, and a bearer-authenticated request with status 403 and code `session_required`, without opening a stream. Stream records SHALL carry no event ids.

#### Scenario: Stream opens
- **WHEN** signed-in `bob` requests `GET /api/v1/events` with his session cookie
- **THEN** he receives status 200 with `Content-Type: text/event-stream`, a line `retry: 5000`, and an event `hello` with data `{"stream":"<uuid>","follow":false}` before any other event

#### Scenario: Anonymous
- **WHEN** a request without a session cookie or token requests the stream
- **THEN** it receives status 401 with code `unauthorized`

#### Scenario: Bearer token
- **WHEN** a request authenticated with an access token with scope `katalog` requests the stream
- **THEN** it receives status 403 with code `session_required`

### Requirement: Events are invalidations
An event SHALL consist of a type and data naming the changed resources by identifier only (attempt, submission, workspace and user by id, kata as `<owner>/<name>`, version as its tag); it SHALL NOT carry the resource's state, and the stream SHALL NOT reveal an event's other recipients. Clients SHALL learn the current state through the existing endpoints.

#### Scenario: Review posted
- **WHEN** a review is posted on submission `e2a1…` of `bob`'s attempt `0b6f2c1e-…` at `alice/go-worker-pool`
- **THEN** `bob`'s stream carries `event: review.posted` with data `{"attempt":"0b6f2c1e-…","submission":"e2a1…","kata":"alice/go-worker-pool"}` and nothing about the review's verdict or the other recipients

### Requirement: Event types and recipients
The api SHALL publish the following events whatever client made the change: `attempt.updated` when an attempt is started, abandoned or restored or a push to its repository is recorded, `attempt.deleted` when an attempt is deleted, `submission.created` when a submission is recorded and `review.posted` when a review is posted, each to the attempt's learner and the users who may write its kata; `kata.version.published` when a version of a kata becomes published, and `kata.updated` when a push to a kata's repository is recorded, each to the users who may write the kata; `kata.version.updated` with the kata and the version when a version is indexed, changes state or its kata check is stored, to the users who may write the kata and every active admin; `workspace.updated` when a workspace is created, regenerated or its objective changes, and `workspace.deleted` when a workspace is deleted, each to its owner; `admin.users.changed` when a user is created, approved or rejected or changes role or status, to every active admin; and `session.ended` when sessions are deleted by sign-out, password change, password reset or disabling, to the streams of those sessions only. A stream SHALL carry only events addressed to its user.

#### Scenario: Kata owner informed
- **WHEN** `bob` submits his attempt at `alice/go-worker-pool`
- **THEN** streams of `bob` and of `alice` carry `submission.created`, and streams of `carol` do not

#### Scenario: Platform kata
- **WHEN** `bob` starts an attempt at a kata owned by `katalog`
- **THEN** streams of every active admin carry `attempt.updated` for it

#### Scenario: Push to a kata
- **WHEN** `alice`'s agent pushes to `main` of her kata `rust-lifetimes`
- **THEN** streams of `alice` carry `kata.updated` for `alice/rust-lifetimes`, and streams of `bob` do not

#### Scenario: Agent's write reaches the browser
- **WHEN** `bob`'s agent regenerates his workspace with a bearer token
- **THEN** `bob`'s browser streams carry `workspace.updated` with the workspace's id

#### Scenario: Workspace deleted
- **WHEN** `bob` deletes his workspace with the CLI
- **THEN** `bob`'s browser streams carry `workspace.deleted` with the workspace's id

#### Scenario: Sign-up
- **WHEN** `carol` signs up and awaits approval
- **THEN** streams of every active admin carry `admin.users.changed` with `carol`'s id

#### Scenario: Password change keeps the current session
- **WHEN** `bob` changes his password in one browser while another browser has a stream of his
- **THEN** the other browser's stream carries `session.ended` and ends, and the stream of the browser that changed the password continues

#### Scenario: Check finished
- **WHEN** the check of `alice/go-worker-pool` `v1.1.0` is stored and the version is published
- **THEN** streams of `alice` and of every active admin carry `kata.version.updated` naming the kata and `v1.1.0`, and streams of `alice` carry `kata.version.published`

#### Scenario: Attempt deleted
- **WHEN** `bob` deletes his attempt at `alice/go-worker-pool` with the CLI
- **THEN** streams of `bob` and of `alice` carry `attempt.deleted` with the attempt's id

### Requirement: Delivery across processes
Events SHALL be published in the transaction that makes the change, SHALL be delivered only after that transaction commits and never when it rolls back, and SHALL reach the user's streams on every api process sharing the database. Delivery to one stream SHALL NOT wait for another stream.

#### Scenario: Other process
- **WHEN** two api processes run, `bob`'s stream is held by one and his agent's submission is handled by the other
- **THEN** `bob`'s stream carries `submission.created`

#### Scenario: Rolled back
- **WHEN** recording a submission fails after the event was published inside its transaction
- **THEN** no stream carries `submission.created` for it

#### Scenario: Refetch sees the change
- **WHEN** a stream receives `review.posted` and the browser then requests the attempt
- **THEN** the answer includes that review

### Requirement: Catch-up by refetch
The api SHALL NOT replay missed events. Every stream SHALL begin with `hello`, and a stream that may have missed events while open (because its process stopped receiving notifications for a while, or because it could not keep up) SHALL receive `hello` again. Clients SHALL treat every `hello` after their first as a request to refetch everything they show.

#### Scenario: Reconnect
- **WHEN** `bob`'s browser reconnects after its network was down while a review was posted
- **THEN** the new stream begins with `hello` and does not carry `review.posted`

#### Scenario: Notifications interrupted
- **WHEN** an api process's notification connection to the database is lost and restored
- **THEN** every stream on that process receives `hello` again

### Requirement: Heartbeat and session check
Every 25 seconds a stream SHALL send a comment line `: ping` and re-check its session; when the session has expired or been deleted, or its user is no longer active, the stream SHALL send `session.ended` and end. When sessions are deleted, the streams of those sessions SHALL end the same way without waiting for the next heartbeat. An open stream SHALL NOT extend its session's lifetime.

#### Scenario: Idle stream
- **WHEN** nothing happens for 60 seconds on an open stream
- **THEN** the stream has carried at least two `: ping` lines

#### Scenario: Sign-out elsewhere
- **WHEN** `bob` signs out in the tab whose session another of his tabs streams with
- **THEN** that stream carries `event: session.ended` and ends

#### Scenario: Disabled
- **WHEN** an admin disables `bob`
- **THEN** every stream of `bob` carries `session.ended` and ends

#### Scenario: Forgotten tab
- **WHEN** a tab keeps a stream open for longer than the session lifetime without any other request
- **THEN** the session expires and the stream ends with `session.ended`

### Requirement: Stream limits
An api process SHALL hold at most 16 streams per user and SHALL answer a further stream request of that user with status 429 and code `too_many_streams`. A stream that cannot be written to for 10 seconds SHALL be ended.

#### Scenario: Seventeenth stream
- **WHEN** `bob` holds 16 streams on one api process and opens another on it
- **THEN** he receives status 429 with code `too_many_streams`

### Requirement: Streams end on shutdown
When an api process drains for shutdown, it SHALL end its open streams so that the drain does not wait for them.

#### Scenario: Drain
- **WHEN** the api receives SIGTERM while browsers hold streams
- **THEN** the streams end at once and the process exits without waiting for its shutdown grace period

### Requirement: Notification events
The api SHALL publish `notification.created` to the recipient when a notification is delivered to their inbox, with data naming the notification, and `notification.read` to the user when the read state of their notifications changes or unread inbox notifications of theirs are deleted with their attempt, with data naming the notification or, when all were marked or notifications were deleted, the user.

#### Scenario: Notification arrives
- **WHEN** `bob` starts an attempt at `alice/go-worker-pool` while `alice` has a stream open
- **THEN** `alice`'s stream carries `event: notification.created` with data `{"notification":"<id>"}` and `bob`'s stream does not

#### Scenario: Read in another tab
- **WHEN** `alice` marks all notifications read in one tab while another tab of hers has a stream
- **THEN** both streams carry `notification.read` with data `{"user":"<alice's id>"}`

#### Scenario: Email only
- **WHEN** a notification is created for `alice` with inbox off and email on
- **THEN** no `notification.created` is published

#### Scenario: Attempt deleted before it was seen
- **WHEN** `bob` deletes his attempt while `alice` has not read its `attempt_started` notification and has a stream open
- **THEN** `alice`'s stream carries `notification.read` with data `{"user":"<alice's id>"}`

### Requirement: Review request events
The api SHALL publish `review.requested` when a review request is opened and `review.request.withdrawn` when one is withdrawn, to the attempt's learner and the users who may write its kata, with data naming the request, the attempt, the submission and the kata. A request becoming answered SHALL be announced by the `review.posted` of the answering review.

#### Scenario: Request opened
- **WHEN** `bob` requests a review of his submission at `alice/go-worker-pool`
- **THEN** streams of `bob` and `alice` carry `review.requested` with data naming the request, attempt, submission and `alice/go-worker-pool`, and streams of `carol` do not

#### Scenario: Answered
- **WHEN** `alice` posts a `human` review that answers the request
- **THEN** the streams carry `review.posted` and no further event for the request

### Requirement: Questionnaire events
The api SHALL publish, to a questionnaire's owner only and whatever client made the change, `questionnaire.created` when it is created, `questionnaire.answered` when an answer to it is saved or removed, and `questionnaire.submitted`, `questionnaire.declined`, `questionnaire.cancelled` and `questionnaire.expired` when it reaches that state. The data SHALL name the questionnaire, its linked attempt when it has one, and for `questionnaire.answered` the question.

#### Scenario: Questionnaire submitted
- **WHEN** `bob` submits questionnaire `9a3f0c…` linked to his attempt `0b6f2c1e-…` at `alice/go-worker-pool`
- **THEN** `bob`'s streams carry `questionnaire.submitted` with data `{"questionnaire":"9a3f0c…","attempt":"0b6f2c1e-…"}`, and streams of `alice` carry nothing about it

#### Scenario: Draft saved
- **WHEN** `bob` saves an answer to question `notes` of questionnaire `9a3f0c…`
- **THEN** `bob`'s streams carry `questionnaire.answered` with data `{"questionnaire":"9a3f0c…","question":"notes"}`

#### Scenario: Created by the agent
- **WHEN** `bob`'s agent creates a questionnaire with a bearer token
- **THEN** `bob`'s browser streams carry `questionnaire.created` with the questionnaire's id

### Requirement: Following streams
A stream requested with the query parameter `follow=1` SHALL be following, and any other stream SHALL NOT. A following stream SHALL record its presence for its user when it opens, refresh it at every heartbeat and remove it when it ends; a failure to record presence SHALL NOT end the stream. Only following streams SHALL carry `navigate` events.

#### Scenario: Following stream opens
- **WHEN** `bob` requests `GET /api/v1/events?follow=1`
- **THEN** `hello` carries `"follow":true` and a navigate request of his answers `shown` `true` while the stream is open

#### Scenario: Stream closed
- **WHEN** `bob` closes his only following tab
- **THEN** a navigate request of his made afterwards answers `shown` `false`

#### Scenario: Normal stream
- **WHEN** `bob`'s agent asks to show a page while `bob` holds only a stream without `follow=1`
- **THEN** the stream carries no `navigate` event

### Requirement: AI job events
The api SHALL publish `ai.job.updated` whenever an AI job is queued or changes state, to the user who caused the job and to every active admin, with data naming the job, its kind and its subject when it has one.

#### Scenario: Test recorded
- **WHEN** admin `alice` runs Test connection with one model
- **THEN** streams of every active admin carry `ai.job.updated` with data naming the `test` job, and streams of `bob`, role `user`, do not

#### Scenario: Job of a user
- **WHEN** a job caused by `bob` changes from `queued` to `running`
- **THEN** `bob`'s streams carry `ai.job.updated` with the job's id and nothing about its state

