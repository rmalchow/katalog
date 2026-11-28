## MODIFIED Requirements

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
