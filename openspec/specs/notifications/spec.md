# notifications Specification

## Purpose
TBD - created by archiving change notifications. Update Purpose after archive.
## Requirements
### Requirement: Notifications
A notification SHALL be addressed to one user and SHALL have a type, the resources it concerns, a creation time and a read state. Each type SHALL define when a notification is created, its recipients and its default per channel, `inbox` and `email`. A notification SHALL be created in the transaction of the change that causes it and SHALL NOT be created for a user who is not active, when both of the recipient's channels are off for its type, or for the user who caused the change, unless its type delivers to a user what their own agent created for them with a bearer token. A producer MAY give an idempotency key; at most one notification SHALL exist per user and key. The api SHALL render each notification's title, text and links from its type and stored data; a notification SHALL carry the link of the page it concerns and MAY carry further links.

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

#### Scenario: Agent's request to its own user
- **WHEN** `bob`'s agent creates a questionnaire for `bob` with his bearer token
- **THEN** `bob` has a `questionnaire_created` notification, although his credential made the change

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
A signed-in user SHALL be able to list the notifications delivered to their inbox with `GET /api/v1/me/notifications`, newest first, each with id, type, creation time, read state, title, text and links, filtered by `state` `all` (default) or `unread` and paged by `after` (the id of the last notification of the previous page) or by `offset` (0 or more), not both, and by `limit` (1 to 100, default 50), together with `unread`, the number of their unread inbox notifications. When `offset` is given, the answer SHALL contain `total`, the number of notifications the same request would yield without `offset` and `limit`, and `nextOffset`, which SHALL be `offset + limit` when that is less than `total` and `null` otherwise. `GET /api/v1/me/notifications/{id}` SHALL return one of them. A notification of another user, or one not delivered to the inbox, SHALL be answered with status 404 and code `not_found`. Anonymous requests SHALL receive status 401.

#### Scenario: Unread first page
- **WHEN** `alice` has 3 unread and 10 read notifications and requests `GET /api/v1/me/notifications?state=unread`
- **THEN** she receives the 3 unread ones, newest first, and `unread` 3

#### Scenario: Another user's notification
- **WHEN** `bob` requests `GET /api/v1/me/notifications/{id}` with the id of one of `alice`'s notifications
- **THEN** he receives status 404 with code `not_found`

#### Scenario: Email only
- **WHEN** `alice` has inbox off and email on for a type and receives a notification of it
- **THEN** it is not listed in her inbox

#### Scenario: Notifications by offset
- **WHEN** `alice` has 13 inbox notifications and requests `GET /api/v1/me/notifications?offset=10&limit=10`
- **THEN** she receives the 3 oldest with `total` 13 and `nextOffset` `null`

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

### Requirement: Open-attempts reminder
Once per ISO week, from Monday 08:00 UTC on, the api SHALL create a notification of type `attempt_reminder` for every active user who has at least one open attempt that is not abandoned and whose last activity is 7 days or more in the past. It SHALL list those attempts, most recent activity first, at most 10 of them with the number of further ones, each with kata, status, progress and last activity and linking to its attempt page, and SHALL link to the user's open attempts. A user SHALL receive at most one `attempt_reminder` per ISO week, also when several api processes run, and none for a week that has ended. Its defaults SHALL be inbox on and email on.

#### Scenario: Idle attempt
- **WHEN** on Monday 2026-11-30 at 08:00 UTC `bob` has the open attempts `go-worker-pool-1`, last active 2026-11-20, and `rust-threads-2`, last active 2026-11-29
- **THEN** `bob` receives one `attempt_reminder` listing `go-worker-pool-1` only and linking to `/attempts?state=open`

#### Scenario: Recently active only
- **WHEN** all of `carol`'s open attempts had activity in the last 7 days
- **THEN** she receives no reminder that week

#### Scenario: Nothing open
- **WHEN** `dave` has only passed attempts
- **THEN** he receives no reminder

#### Scenario: Several api processes
- **WHEN** two api processes run at Monday 08:00 UTC
- **THEN** `bob` has exactly one reminder for that week and at most one email is sent for it

#### Scenario: Api down at the hour
- **WHEN** the api is down from Monday 07:00 to 10:00 UTC
- **THEN** the reminders of that week are created after it starts again, and none are created for earlier weeks

#### Scenario: Turned off
- **WHEN** `bob` turned off inbox and email for `attempt_reminder`
- **THEN** he receives no reminder

#### Scenario: Many idle attempts
- **WHEN** `bob` has 13 idle open attempts
- **THEN** the reminder lists 10 of them and says that 3 more are open

#### Scenario: Abandoned attempt
- **WHEN** on Monday 2026-11-30 at 08:00 UTC `bob`'s only idle open attempt `go-worker-pool-1` is abandoned
- **THEN** he receives no reminder that week

### Requirement: Questionnaire notifications
When a questionnaire is created with a bearer token, a notification of type `questionnaire_created` SHALL be created for its owner, naming the creating client and the number of questions and linking to the questionnaire's page; a questionnaire created with a session SHALL create none. Its defaults SHALL be inbox on and email off. When the questionnaire becomes submitted, declined, cancelled or expired, its notification SHALL be marked read, SHALL say how the questionnaire ended, and SHALL NOT be emailed any more if it had not been yet. When the questionnaire is deleted, its notification SHALL be deleted.

#### Scenario: Questions arrive in the inbox
- **WHEN** `bob`'s agent, signed in through the OAuth client `Claude Code`, creates a questionnaire with 4 questions
- **THEN** `bob` has an unread `questionnaire_created` notification "Claude Code has 4 questions for you" linking to `/q/<id>`, and no email is sent for it by default

#### Scenario: Created in the browser
- **WHEN** `bob` creates a questionnaire with his session
- **THEN** no notification is created

#### Scenario: Answered
- **WHEN** `bob` submits the questionnaire
- **THEN** its notification is read, says that the questions were answered, and `bob`'s streams carry `notification.read`

#### Scenario: Expired unanswered
- **WHEN** the questionnaire expires while its notification is unread
- **THEN** the notification is read and says that the questions expired

#### Scenario: Deleted
- **WHEN** `bob` deletes the submitted questionnaire
- **THEN** its notification no longer exists

### Requirement: AI budget notifications
When the AI spend of a UTC day or month reaches the warning threshold of the set daily or monthly budget cap, and again when it reaches that cap, a notification of type `ai_budget` SHALL be created for every active admin, stating the cap, the level, the spend, the cap amount and the day or month, and linking to `/admin/ai/usage`; at most one SHALL exist per admin, cap, period, cap amount and level. Its defaults SHALL be inbox on and email on.

#### Scenario: Warning
- **WHEN** the cap is 50 dollars with threshold 80 % and the spend of November 2026 reaches 40.12 dollars
- **THEN** every active admin has one `ai_budget` notification saying 80 % of the budget is spent, $40.12 of $50.00, linking to `/admin/ai/usage`, and is emailed by default

#### Scenario: Once per level
- **WHEN** further jobs finish after the warning while the spend stays below the cap
- **THEN** no further `ai_budget` notification is created

#### Scenario: Exhausted
- **WHEN** the spend reaches 50 dollars
- **THEN** every active admin has a second `ai_budget` notification saying that new platform reviews are refused and kata checks wait

#### Scenario: Daily warning
- **WHEN** the daily cap is 10 dollars with threshold 80 % and the spend of 2026-11-28 reaches 8.03 dollars
- **THEN** every active admin has one `ai_budget` notification saying 80 % of the daily budget is spent, $8.03 of $10.00 on 28 November 2026

#### Scenario: Daily exhausted
- **WHEN** the spend of 2026-11-28 reaches the daily cap of 10 dollars
- **THEN** every active admin has an `ai_budget` notification saying that new platform reviews are refused and kata checks wait until 00:00 UTC or a raised cap, and on 2026-11-29 the levels can be reached again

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

### Requirement: Kata check notifications
When a check of a version is stored, when an admin releases a version, and when a version is published marked as not checked under the policy `allow`, a notification of type `kata_version_checked` SHALL be created for every user who may write the kata, naming the kata, the version, its new state, for a held version its hold reason, and the number of findings with a recommendation, and linking to the kata's Settings tab; at most one SHALL exist per user, version and event. Its defaults SHALL be inbox on and email off. When a version becomes `held`, a notification of type `kata_check_flagged` SHALL be created for every active admin who may not write the kata, naming the kata, the version, the hold reason and the number and paths of the findings of severity `flag`, and linking to `/admin/ai`; at most one SHALL exist per user and check, and its defaults SHALL be inbox on and email on. Neither SHALL contain model-written text. Dry runs and failed checks SHALL NOT create either.

#### Scenario: Published with recommendations
- **WHEN** the check of `alice/go-worker-pool` `v1.1.0` is stored with outcome `advice` and two findings
- **THEN** `alice` has a `kata_version_checked` notification saying `v1.1.0` was published with 2 recommendations, linking to `/katas/alice/go-worker-pool/settings`

#### Scenario: Held
- **WHEN** the check of `v1.1.0` is stored flagged with one `flag` finding in `TEACHER.md`
- **THEN** `alice` has a `kata_version_checked` notification saying `v1.1.0` is held with 1 safety issue, and every active admin has one `kata_check_flagged` notification naming `v1.1.0`, one finding and `TEACHER.md`, linking to `/admin/ai`, and is emailed by default

#### Scenario: Platform kata
- **WHEN** a version of `katalog/go-worker-pool` becomes held
- **THEN** every active admin has a `kata_version_checked` notification and no `kata_check_flagged` notification for it

#### Scenario: Dry run
- **WHEN** `alice`'s dry run of `main` ends flagged
- **THEN** no notification is created

#### Scenario: Held for quality
- **WHEN** the check of `v1.1.0` is stored flagged with only quality flags
- **THEN** `alice` has a `kata_version_checked` notification saying `v1.1.0` is held because it does not meet our quality criteria

