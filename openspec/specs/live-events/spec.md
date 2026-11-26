# live-events Specification

## Purpose
TBD - created by archiving change live-events. Update Purpose after archive.
## Requirements
### Requirement: Event stream endpoint
`GET /api/v1/events` SHALL answer a request authenticated by a browser session with a Server-Sent Events stream (`Content-Type: text/event-stream`, `Cache-Control: no-store`, `X-Accel-Buffering: no`) that stays open, begins with a reconnect delay of 5000 ms and an event `hello` whose data names the stream by a random id, and carries the events addressed to the session's user. It SHALL answer an anonymous request with status 401 and code `unauthorized`, and a bearer-authenticated request with status 403 and code `session_required`, without opening a stream. Stream records SHALL carry no event ids.

#### Scenario: Stream opens
- **WHEN** signed-in `bob` requests `GET /api/v1/events` with his session cookie
- **THEN** he receives status 200 with `Content-Type: text/event-stream`, a line `retry: 5000`, and an event `hello` with data `{"stream":"<uuid>"}` before any other event

#### Scenario: Admin host
- **WHEN** an admin's browser requests `https://admin.<domain>/api/v1/events` with the shared session cookie
- **THEN** a stream opens as on the public host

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
The api SHALL publish the following events whatever client made the change: `attempt.updated` when an attempt is started or a push to its repository is recorded, `submission.created` when a submission is recorded and `review.posted` when a review is posted, each to the attempt's learner and the users who may write its kata; `kata.version.published` when indexing adds a version of a kata, to the users who may write the kata; `workspace.updated` when a workspace is created or regenerated, to its owner; `admin.users.changed` when a user is created, approved or rejected or changes role or status, to every active admin; and `session.ended` when sessions are deleted by sign-out, password change, password reset or disabling, to the streams of those sessions only. A stream SHALL carry only events addressed to its user.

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

