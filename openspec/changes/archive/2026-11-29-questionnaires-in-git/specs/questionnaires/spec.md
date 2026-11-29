## MODIFIED Requirements

### Requirement: Creating questionnaires
`POST /api/v1/questionnaires`, authenticated by session or bearer token, SHALL create a questionnaire owned by the authenticated user from a body with a plain-text `title` of 1 to 200 characters, an optional Markdown `intro` of at most 4000 characters, an optional `expiresIn` of digits followed by `m`, `h` or `d` between 5 minutes and 7 days (default `24h`), an optional `attempt` or `kata` link, and 1 to 30 `questions`; or, instead of `title`, `intro`, `questions` and `kata`, from a `quiz` with an `attempt` as "Kata quiz questionnaires" defines. It SHALL answer 201 with the questionnaire: its id, its page URL `<public URL>/q/<id>`, status `open`, title, intro, the questions with every default filled in, the label of the creating client, the link, `quiz` (null for other questionnaires), and its creation and expiry times. The client label SHALL be the name of the OAuth client the access token was issued to, `token "<name>"` for a personal access token, and absent for a session; it SHALL be at most 100 characters and SHALL be presented as a label, never as verified. An invalid body SHALL be answered with status 400 and code `bad_request` naming the offending field, and a body over 64 KiB with status 413 and code `too_large`.

#### Scenario: Created by an agent
- **WHEN** `bob`'s agent, signed in through the OAuth client `Claude Code`, posts a questionnaire with four questions and `expiresIn` `24h`
- **THEN** it receives status 201 with `status` `open`, `url` `<public URL>/q/<id>`, `client` `Claude Code`, `quiz` `null` and `expiresAt` 24 hours after `createdAt`

#### Scenario: Created with a personal access token
- **WHEN** `bob` creates a questionnaire with his personal access token named `laptop`
- **THEN** its `client` is `token "laptop"`

#### Scenario: Created in the browser
- **WHEN** `bob` creates a questionnaire with his session
- **THEN** it has no `client`

#### Scenario: Expiry out of range
- **WHEN** a questionnaire is posted with `expiresIn` `2m` or `8d`
- **THEN** it receives status 400 with code `bad_request` naming `expiresIn`

#### Scenario: Too large
- **WHEN** a body of 70 KiB is posted
- **THEN** it receives status 413 with code `too_large`

### Requirement: Questionnaire links
A questionnaire MAY be linked to one attempt of its owner, given by id, or to one kata visible to its owner, given as `<owner>/<name>`, not both; a linked kata SHALL be answered with its current `<owner>/<name>`; an attempt of another user or an unknown attempt SHALL be refused with status 400 and code `unknown_attempt`, and an unknown or invisible kata with code `unknown_kata`. A link SHALL NOT give anyone else access, and the api SHALL NOT write answers into any repository; writing them is left to the owner's clients.

#### Scenario: Linked to the attempt
- **WHEN** `bob`'s agent creates a questionnaire with `attempt` of his attempt at `alice/go-worker-pool`
- **THEN** it is listed for `bob` under that attempt, and `alice` cannot read it

#### Scenario: Renamed kata
- **WHEN** a questionnaire was linked to `alice/go-pool` and the kata was renamed to `alice/go-worker-pool`
- **THEN** the questionnaire answers `kata` `alice/go-worker-pool`

#### Scenario: Someone else's attempt
- **WHEN** `bob`'s agent links a questionnaire to an attempt of `carol`
- **THEN** it receives status 400 with code `unknown_attempt`

#### Scenario: Nothing committed
- **WHEN** `bob` submits a questionnaire linked to his attempt, a kata quiz included
- **THEN** the attempt's repository has no new commit

### Requirement: Questionnaire retention and deletion
The first bearer-authenticated read that returns the answers of a submitted questionnaire SHALL record its time as `fetchedAt`, carried by every read. A submitted questionnaire SHALL be deleted with its answers 7 days after `fetchedAt`, or 30 days after it was submitted when it has no `fetchedAt`. Questionnaires that ended `declined`, `cancelled` or `expired` SHALL be deleted with their answers 30 days after they ended. Every questionnaire SHALL be deleted when the owner's account is deleted. `DELETE /api/v1/questionnaires/{id}` SHALL delete a final questionnaire with its answers, and SHALL answer status 409 with code `questionnaire_open` for an open one.

#### Scenario: Old declined questionnaire
- **WHEN** a questionnaire was declined 31 days ago
- **THEN** it no longer exists

#### Scenario: Fetched by the agent
- **WHEN** `bob`'s agent read the answers of his submitted questionnaire 8 days ago
- **THEN** it no longer exists

#### Scenario: Fetch recorded once
- **WHEN** the agent reads the answers on Monday and again on Tuesday
- **THEN** `fetchedAt` is the time of Monday's read

#### Scenario: Read in the browser
- **WHEN** `bob` reads his submitted questionnaire only in the browser
- **THEN** it has no `fetchedAt` and is deleted 30 days after he submitted it

#### Scenario: Delete while open
- **WHEN** `bob` deletes his open questionnaire
- **THEN** he receives status 409 with code `questionnaire_open`

## ADDED Requirements

### Requirement: Kata quiz questionnaires
A body with `quiz` SHALL name a quiz of the attempted version of the linked `attempt` and SHALL create the questionnaire from the stored quiz of that version, its `expiresIn` taken from the body, else from the quiz, else the default. A body with `quiz` and without `attempt`, or with `title`, `intro`, `questions` or `kata`, SHALL be refused with status 400 and code `bad_request`; a quiz the version does not have with status 400 and code `unknown_quiz`. While a questionnaire for the same attempt and quiz is open, the request SHALL answer status 200 with it and create nothing. Every read of a kata quiz questionnaire SHALL carry `quiz`, the kata as its current `<owner>/<name>` and the version.

#### Scenario: Quiz sent by the agent
- **WHEN** `bob`'s agent posts `{"attempt":"0b6f2c1e-…","quiz":"prediction"}` for his attempt at `katalog/go-dejava-zero-values` v1.1.0
- **THEN** it receives status 201 with the title and questions of `quizzes/prediction.yaml` of `v1.1.0`, `quiz` `prediction`, `kata` `katalog/go-dejava-zero-values` and `version` `v1.1.0`

#### Scenario: Sent twice
- **WHEN** the agent posts the same body while that questionnaire is open
- **THEN** it receives status 200 with the same questionnaire

#### Scenario: Asked again after an answer
- **WHEN** the questionnaire for `prediction` was submitted and the agent posts the same body
- **THEN** a new questionnaire is created with status 201

#### Scenario: Own questions with a quiz
- **WHEN** the body carries `quiz` `prediction` and `questions`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Unknown quiz
- **WHEN** the agent posts `quiz` `prediction` for an attempt at `v1.0.0`, which has no quizzes
- **THEN** it receives status 400 with code `unknown_quiz`
