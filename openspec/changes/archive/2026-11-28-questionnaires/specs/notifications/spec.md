## MODIFIED Requirements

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

## ADDED Requirements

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
