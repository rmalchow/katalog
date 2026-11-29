## MODIFIED Requirements

### Requirement: Questionnaire ownership
Only the questionnaire's owner SHALL be able to list, wait for, answer, submit, decline, cancel or delete it. Only the owner SHALL be able to read it, except that a user who may write a kata SHALL be able to read, with its answers once it is submitted and without drafts, a questionnaire created from a quiz of that kata for an attempt at it. Every other user, administrators included, SHALL receive status 404 with code `not_found`.

#### Scenario: Another user
- **WHEN** `alice` requests `GET /api/v1/questionnaires/<id>` of a questionnaire `bob`'s agent created
- **THEN** she receives status 404 with code `not_found`

#### Scenario: Administrator
- **WHEN** an admin requests `bob`'s questionnaire
- **THEN** the admin receives status 404

#### Scenario: Author reads a kata quiz
- **WHEN** `alice`, owner of `alice/go-map-copies`, requests `bob`'s submitted questionnaire created from the quiz `prediction` of his attempt at that kata
- **THEN** she receives it with its answers, and a `POST …/cancel` by her receives status 404

#### Scenario: Author and an open kata quiz
- **WHEN** `alice` requests that questionnaire while it is open with drafts
- **THEN** she receives it without answers and without a count of them

## ADDED Requirements

### Requirement: Questionnaires from kata quizzes
`POST /api/v1/questionnaires` with `attempt` and `quiz`, the id of a quiz of the attempted version, SHALL create the questionnaire from that version's quiz file as the server stored it, and the body SHALL carry no `title`, `intro`, `questions` or `expiresIn`. The questionnaire SHALL carry `quiz`, its quiz id, on every read, and `null` when it was not created from a quiz. When the attempt has an open questionnaire from that quiz the request SHALL answer 200 with it and create nothing; when it has a submitted one it SHALL be refused with status 409 and code `quiz_answered`. An unknown quiz id SHALL be refused with status 400 and code `unknown_quiz`, a `quiz` without `attempt` or with question fields with status 400 and code `bad_request`.

#### Scenario: Created from the kata
- **WHEN** `bob`'s agent posts `{"attempt":"0b6f2c1e-…","quiz":"prediction"}` for his attempt at `alice/go-map-copies` `v1.0.0`
- **THEN** it receives status 201 with the title and questions of `quiz/prediction.yaml` at `v1.0.0` and `quiz` `prediction`

#### Scenario: Local quiz file edited
- **WHEN** `bob` changed `quiz/prediction.yaml` in his clone and pushed it, and his agent creates the quiz
- **THEN** the questionnaire has the questions of the version, not of his commit

#### Scenario: Created twice
- **WHEN** the agent posts the same request while that questionnaire is open
- **THEN** it receives status 200 with the open questionnaire and no second one exists

#### Scenario: Already answered
- **WHEN** `bob` submitted the questionnaire of `prediction` and the agent posts the request again
- **THEN** it receives status 409 with code `quiz_answered`

#### Scenario: Unknown quiz
- **WHEN** the agent posts `quiz` `reflection` and the version defines no such quiz
- **THEN** it receives status 400 with code `unknown_quiz`
