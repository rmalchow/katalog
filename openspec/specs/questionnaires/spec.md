# questionnaires Specification

## Purpose
TBD - created by archiving change questionnaires. Update Purpose after archive.
## Requirements
### Requirement: Creating questionnaires
`POST /api/v1/questionnaires`, authenticated by session or bearer token, SHALL create a questionnaire owned by the authenticated user from a body with a plain-text `title` of 1 to 200 characters, an optional Markdown `intro` of at most 4000 characters, an optional `expiresIn` of digits followed by `m`, `h` or `d` between 5 minutes and 7 days (default `24h`), an optional `attempt`, `kata` or `workspace` link, and 1 to 30 `questions`; or, instead of `title`, `intro`, `questions` and `kata`, from a `quiz` with an `attempt` as "Kata quiz questionnaires" defines. It SHALL answer 201 with the questionnaire: its id, its page URL `<public URL>/q/<id>`, status `open`, title, intro, the questions with every default filled in, the label of the creating client, the link, `quiz` (null for other questionnaires), and its creation and expiry times. The client label SHALL be the name of the OAuth client the access token was issued to, `token "<name>"` for a personal access token, and absent for a session; it SHALL be at most 100 characters and SHALL be presented as a label, never as verified. An invalid body SHALL be answered with status 400 and code `bad_request` naming the offending field, and a body over 64 KiB with status 413 and code `too_large`.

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

### Requirement: Question types and answers
Every question SHALL have an `id` matching `^[a-z0-9-]{1,40}$` and unique within its questionnaire, a `type`, a Markdown `prompt` of 1 to 4000 characters, an optional plain-text `label` of at most 40 characters and `required` (default false). The types SHALL be `single` (2 to 20 options, optional free-text `other`; answer: an option id, or `{"other": text}` of at most 500 characters when `other` is allowed), `multiple` (2 to 20 options, `min` default 0, `max` default the number of options; answer: a list of distinct option ids), `text` (`multiline` default false, `maxLength` from 1 to 10000, default 2000; answer: a string) and `scale` (integers `min` and `max` spanning 2 to 11 steps, optional `minLabel` and `maxLabel` of at most 100 characters; answer: an integer from `min` to `max`). Options SHALL have an id following the question id pattern, unique within the question, and a plain-text label of 1 to 200 characters. Fields that do not belong to a question's type SHALL be refused. The api SHALL NOT store or evaluate correct answers.

#### Scenario: Scale with too many steps
- **WHEN** a `scale` question has `min` 0 and `max` 11
- **THEN** creation answers status 400 naming that question

#### Scenario: Field of another type
- **WHEN** a `scale` question carries `options`
- **THEN** creation answers status 400 with code `bad_request`

#### Scenario: Correct answer field
- **WHEN** a `single` question carries `"correct": "a"`
- **THEN** creation answers status 400 with code `bad_request`

### Requirement: Questionnaire limits
A questionnaire SHALL have at most 30 questions and every choice question at most 20 options. A user SHALL have at most 20 open questionnaires that have not passed their expiry; a further creation SHALL be answered with status 429 and code `too_many_questionnaires`.

#### Scenario: Twenty-first open questionnaire
- **WHEN** `bob` has 20 open questionnaires and his agent creates another
- **THEN** it receives status 429 with code `too_many_questionnaires`

#### Scenario: Thirty-one questions
- **WHEN** a questionnaire with 31 questions is posted
- **THEN** it receives status 400 with code `bad_request`

### Requirement: Questionnaire ownership
Only the questionnaire's owner SHALL be able to read, list, wait for, answer, submit, decline, cancel or delete it. Every other user, administrators included, SHALL receive status 404 with code `not_found`.

#### Scenario: Another user
- **WHEN** `alice` requests `GET /api/v1/questionnaires/<id>` of `bob`'s questionnaire
- **THEN** she receives status 404 with code `not_found`

#### Scenario: Administrator
- **WHEN** an admin requests `bob`'s questionnaire
- **THEN** the admin receives status 404

### Requirement: Questionnaire lifecycle
A questionnaire SHALL be `open` until it becomes `submitted`, `declined`, `cancelled` or `expired`; these states SHALL be final. It SHALL become `expired` once its expiry passes while open, and SHALL be treated as expired by every request from that moment even before it is recorded so; the api SHALL record and announce expiries within about a minute without any request. `POST /api/v1/questionnaires/{id}/cancel`, by session or bearer token, SHALL cancel an open questionnaire. Saving an answer to, submitting, declining or cancelling a final questionnaire SHALL be answered with status 409 and code `questionnaire_closed`, except that cancelling a cancelled questionnaire SHALL answer 200 with it unchanged.

#### Scenario: Agent cancels
- **WHEN** `bob`'s agent posts `cancel` for his open questionnaire
- **THEN** it receives the questionnaire with `status` `cancelled`, and a later draft save answers 409 with code `questionnaire_closed`

#### Scenario: Cancel repeated
- **WHEN** the agent posts `cancel` again
- **THEN** it receives status 200 with `status` `cancelled`

#### Scenario: Expired unseen
- **WHEN** a questionnaire's expiry passes and nobody requests it
- **THEN** within two minutes it has `status` `expired` and `bob`'s streams have carried `questionnaire.expired`

#### Scenario: Submit after expiry
- **WHEN** `bob` submits one second after the expiry of his questionnaire
- **THEN** he receives status 409 with code `questionnaire_closed` and the questionnaire is `expired`

### Requirement: Answering
Only a browser session SHALL save answers, submit and decline. `PUT /api/v1/questionnaires/{id}/answers/{questionId}` with `{"value": answer}` SHALL store the answer to that question as a draft, independently of the other questions; a `null`, empty string or empty list value SHALL remove the draft. A draft SHALL be refused with status 400 when its shape does not fit the question or it exceeds an upper bound (unknown option, more than `max` choices, longer than `maxLength`, outside the scale). `POST …/submit` SHALL make the questionnaire `submitted` when every required question has an answer and every `multiple` answer has at least `min` choices, and SHALL otherwise answer status 409 with code `answers_incomplete` naming the questions. `POST …/decline` SHALL make it `declined`.

#### Scenario: Drafts from two tabs
- **WHEN** `bob` saves an answer to `goroutines` in one tab and to `notes` in another
- **THEN** the questionnaire holds both answers

#### Scenario: Partial multiple choice saved
- **WHEN** `bob` saves one choice to a `multiple` question with `min` 2
- **THEN** the draft is stored, and submitting answers 409 with code `answers_incomplete` naming that question

#### Scenario: Unknown option
- **WHEN** a draft for a `single` question names an option id the question does not have
- **THEN** it is refused with status 400

#### Scenario: Required question missing
- **WHEN** `bob` submits without answering the required question `goroutines`
- **THEN** he receives status 409 with code `answers_incomplete` naming `goroutines`

### Requirement: Answers withheld from tokens until submitted
A bearer-authenticated read of a questionnaire SHALL include its answers only when it is `submitted`, and SHALL NOT reveal how many questions have drafts. A session read SHALL include the answers in every state and the number of answered questions.

#### Scenario: Agent reads drafts
- **WHEN** `bob` has drafted three of four answers and his agent requests the questionnaire
- **THEN** the answer has `status` `open` and neither answers nor a count of them

#### Scenario: Declined
- **WHEN** `bob` declines after drafting answers and his agent requests the questionnaire
- **THEN** the answer has `status` `declined` and no answers

#### Scenario: Learner reads drafts
- **WHEN** `bob` requests his open questionnaire in the browser
- **THEN** the answer includes his drafts and `answered` 3

### Requirement: Waiting for the result
`GET /api/v1/questionnaires/{id}/result?wait=<seconds>`, with `wait` from 0 to 110 (default 0), SHALL answer at once when the questionnaire is final, and otherwise SHALL answer as soon as it becomes final or when `wait` seconds have passed, whichever comes first, also when the change is made through another api process. The answer SHALL carry the id and status, the answers and submission time when submitted, and the expiry while open. A saved draft SHALL NOT end the wait. A waiting request SHALL end at once when the api process drains for shutdown. An api process SHALL hold at most 16 waiting requests per user and SHALL answer a further one with status 429 and code `too_many_waits`.

#### Scenario: Submitted while waiting
- **WHEN** `bob`'s agent waits with `wait=50` on one api process and `bob` submits through another after 20 seconds
- **THEN** the waiting request answers within a second of the submit with `status` `submitted` and the answers

#### Scenario: Not answered in time
- **WHEN** the agent waits with `wait=50` and nothing is submitted
- **THEN** after 50 seconds it receives `status` `open` and the expiry

#### Scenario: Expires while waiting
- **WHEN** the questionnaire's expiry passes 10 seconds into a 50-second wait
- **THEN** the request answers at the expiry with `status` `expired`

#### Scenario: Wait too long
- **WHEN** the agent requests `wait=120`
- **THEN** it receives status 400 with code `bad_request`

### Requirement: Listing questionnaires
`GET /api/v1/questionnaires` SHALL list the authenticated user's questionnaires, newest first, without answers, filtered, when given, by `status` and by `attempt` and `workspace`, each an id or `none` for the questionnaires without that link, with offset paging answering `items`, `total` and `nextOffset`.

#### Scenario: Open ones
- **WHEN** `bob` requests `GET /api/v1/questionnaires?status=open`
- **THEN** he receives only his open questionnaires, without answers

#### Scenario: By attempt
- **WHEN** `bob` requests `GET /api/v1/questionnaires?attempt=0b6f2c1e-…`
- **THEN** he receives the questionnaires linked to that attempt

#### Scenario: By workspace
- **WHEN** `bob` requests `GET /api/v1/questionnaires?workspace=<id of go-practice>`
- **THEN** he receives the questionnaires linked to `go-practice`

#### Scenario: Held by neither
- **WHEN** `bob` requests `GET /api/v1/questionnaires?attempt=none&workspace=none`
- **THEN** he receives his questionnaires linked to a kata or to nothing

### Requirement: Questionnaire links
A questionnaire MAY be linked to one attempt of its owner, given by id, to one kata visible to its owner, or to one workspace of its owner, each given as `<owner>/<name>`, to at most one of them; two links SHALL be refused with status 400 and code `bad_request`. A linked kata or workspace SHALL be answered with its current `<owner>/<name>`, a workspace also with `workspaceId`; an attempt of another user or an unknown attempt SHALL be refused with status 400 and code `unknown_attempt`, an unknown or invisible kata with code `unknown_kata`, and a workspace that does not exist or is not the owner's with code `unknown_workspace`. Deleting the workspace SHALL remove the link. A link SHALL NOT give anyone else access, and the api SHALL NOT write answers into any repository; writing them is left to the owner's clients.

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

#### Scenario: Linked to a workspace
- **WHEN** `bob`'s agent creates a questionnaire with `workspace` `bob/go-practice`
- **THEN** it receives status 201 with `workspace` `bob/go-practice` and `workspaceId` that workspace's id, and `attempt` and `kata` null

#### Scenario: Someone else's workspace
- **WHEN** `bob`'s agent links a questionnaire to `alice/go-practice`
- **THEN** it receives status 400 with code `unknown_workspace`

#### Scenario: Two links
- **WHEN** a body carries `attempt` and `workspace`
- **THEN** it receives status 400 with code `bad_request`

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

### Requirement: Kata quiz questionnaires
A body with `quiz` SHALL name a quiz of the attempted version of the linked `attempt` and SHALL create the questionnaire from the stored quiz of that version, its `expiresIn` taken from the body, else from the quiz, else the default. A body with `quiz` and without `attempt`, or with `title`, `intro`, `questions`, `kata` or `workspace`, SHALL be refused with status 400 and code `bad_request`; a quiz the version does not have with status 400 and code `unknown_quiz`. While a questionnaire for the same attempt and quiz is open, the request SHALL answer status 200 with it and create nothing. Every read of a kata quiz questionnaire SHALL carry `quiz`, the kata as its current `<owner>/<name>` and the version.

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

