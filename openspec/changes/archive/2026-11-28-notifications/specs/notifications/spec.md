## ADDED Requirements

### Requirement: Notifications
A notification SHALL be addressed to one user and SHALL have a type, the resources it concerns, a creation time and a read state. Each type SHALL define when a notification is created, its recipients and its default per channel, `inbox` and `email`. A notification SHALL be created in the transaction of the change that causes it and SHALL NOT be created for the user who caused the change, for a user who is not active, or when both of the recipient's channels are off for its type. A producer MAY give an idempotency key; at most one notification SHALL exist per user and key. The api SHALL render each notification's title, text and links from its type and stored data; a notification SHALL carry the link of the page it concerns and MAY carry further links.

#### Scenario: Not for the actor
- **WHEN** `alice` starts an attempt at her own kata
- **THEN** no notification is created for her

#### Scenario: Both channels off
- **WHEN** `alice` turned off inbox and email for `attempt_started` and `bob` starts an attempt at her kata
- **THEN** no notification is created for her

#### Scenario: Idempotency key
- **WHEN** a producer creates two notifications for `bob` with the same key
- **THEN** only the first exists

#### Scenario: Rolled back
- **WHEN** the change that would cause a notification fails and its transaction rolls back
- **THEN** no notification exists and no email is sent

### Requirement: Notification preferences
A signed-in user SHALL be able to read their preferences with `GET /api/v1/me/notification-preferences`, listing every notification type with its label, whether `inbox` and `email` are on, and its defaults, and SHALL be able to set them with `PUT` on the same path carrying any subset of types, each with both channels. A type without a stored preference SHALL use its defaults. An unknown type or a missing channel SHALL be rejected with status 400 and code `bad_request`, and nothing SHALL be stored.

#### Scenario: Defaults
- **WHEN** `alice`, who never changed a preference, requests her preferences
- **THEN** `attempt_started` has `inbox` true and `email` false, as its defaults

#### Scenario: Turn email on
- **WHEN** `alice` puts `{"types":[{"type":"attempt_started","inbox":true,"email":true}]}`
- **THEN** the answer lists `attempt_started` with `email` true and every other type unchanged

#### Scenario: Unknown type
- **WHEN** `alice` puts a preference for the type `newsletter`
- **THEN** she receives status 400 with code `bad_request` and her preferences are unchanged

### Requirement: Reading notifications
A signed-in user SHALL be able to list the notifications delivered to their inbox with `GET /api/v1/me/notifications`, newest first, each with id, type, creation time, read state, title, text and links, filtered by `state` `all` (default) or `unread` and paged by `after` and `limit` (1 to 100, default 50), together with `unread`, the number of their unread inbox notifications. `GET /api/v1/me/notifications/{id}` SHALL return one of them. A notification of another user, or one not delivered to the inbox, SHALL be answered with status 404 and code `not_found`. Anonymous requests SHALL receive status 401.

#### Scenario: Unread first page
- **WHEN** `alice` has 3 unread and 10 read notifications and requests `GET /api/v1/me/notifications?state=unread`
- **THEN** she receives the 3 unread ones, newest first, and `unread` 3

#### Scenario: Another user's notification
- **WHEN** `bob` requests `GET /api/v1/me/notifications/{id}` with the id of one of `alice`'s notifications
- **THEN** he receives status 404 with code `not_found`

#### Scenario: Email only
- **WHEN** `alice` has inbox off and email on for a type and receives a notification of it
- **THEN** it is not listed in her inbox

### Requirement: Marking notifications read
A user SHALL be able to mark one of their notifications read or unread with `PATCH /api/v1/me/notifications/{id}` and `{"read": true|false}`, and all of them read with `PATCH /api/v1/me/notifications` and `{"read": true}`, optionally limited by `until` to those created at or before that time. Each SHALL answer with the resulting `unread` count. A body without a boolean `read`, or `read` false for all, SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Read one
- **WHEN** `alice` patches an unread notification with `{"read":true}` while she has 3 unread
- **THEN** the notification is read and the answer has `unread` 2

#### Scenario: Mark all read up to the shown list
- **WHEN** `alice`'s inbox was rendered with the newest notification created at `2026-11-28T09:00:00Z`, a new one arrives at `09:01`, and she patches all with `{"read":true,"until":"2026-11-28T09:00:00Z"}`
- **THEN** every notification up to `09:00` is read and the one of `09:01` stays unread

### Requirement: Notification email
When a notification's email channel is on and its recipient has a verified email address, the api SHALL send one email for it through the outbound email after the creating transaction has committed, with the notification's title as subject prefixed by the instance name, its text, the absolute link of the page it concerns and the absolute link of the notification settings page. A notification SHALL be emailed at most once. A failed send SHALL be logged and retried, at most three attempts in all, and SHALL NOT affect the request that created the notification. Recipients without a verified address SHALL receive no email. Sending SHALL work, and send each email once, with several api processes sharing the database.

#### Scenario: Email to the author
- **WHEN** a notification with email on is created for `alice`, whose address is verified, on the instance `Katalog`
- **THEN** one email reaches her with a subject beginning `[Katalog]`, a link beginning `https://www.katalog.acmealias.org/` to the page it concerns, and a link to `https://www.katalog.acmealias.org/account/notifications`

#### Scenario: Unverified address
- **WHEN** `bob`'s email address is not verified and a notification with email on is created for him
- **THEN** no email is sent and the notification is in his inbox if inbox is on

#### Scenario: Two api processes
- **WHEN** two api processes run while a notification with email on is created
- **THEN** exactly one email is sent for it

#### Scenario: SMTP down
- **WHEN** the SMTP server refuses the first attempt and accepts the second
- **THEN** one email is delivered and the failure is logged

### Requirement: Notification retention
Notifications SHALL be deleted 180 days after their creation.

#### Scenario: Old notification
- **WHEN** a notification of `alice` was created 181 days ago
- **THEN** it is no longer listed and `GET` on it answers 404

### Requirement: Attempt started notifications
When a user starts an attempt at a kata, a notification of type `attempt_started` SHALL be created for every other user who may write the kata, linking to the attempt. Its defaults SHALL be inbox on and email off.

#### Scenario: Learner starts
- **WHEN** `bob` starts an attempt `go-worker-pool-1` at `alice/go-worker-pool`
- **THEN** `alice` has an unread `attempt_started` notification naming `bob` and the kata and linking to `/attempts/<id>`, and no email is sent for it by default

#### Scenario: Platform kata
- **WHEN** `bob` starts an attempt at a kata owned by `katalog`
- **THEN** every active admin except `bob` receives an `attempt_started` notification

### Requirement: Kata starred notifications
When a user stars a kata they had not starred, a notification of type `kata_starred` SHALL be created for every other user who may write the kata, linking to the kata page, at most once per kata and starring user. Removing a star SHALL create no notification and SHALL remove none. Its defaults SHALL be inbox on and email off.

#### Scenario: Starred
- **WHEN** `bob` stars `alice/go-worker-pool`
- **THEN** `alice` has a `kata_starred` notification naming `bob` and linking to `/katas/alice/go-worker-pool`

#### Scenario: Star toggled
- **WHEN** `bob` unstars `alice/go-worker-pool` and stars it again
- **THEN** `alice` has still exactly one `kata_starred` notification about `bob` and that kata
