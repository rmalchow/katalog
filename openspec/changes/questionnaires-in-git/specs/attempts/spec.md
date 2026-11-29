## ADDED Requirements

### Requirement: Quizzes of an attempt
The attempt detail SHALL carry `quizzes`, one entry per quiz of the attempted version, each with id, title, `when`, `path` `answers/<id>.yaml`, `state`, `submittedAt`, `answers` and `problems`, read from the answer file at the tip of the attempt's `main` and checked by the answer file rules. `state` SHALL be `missing` without a file, `unanswered` without any answer, `partial` when an answer is present but the file is not answered, `answered` when it is, and `unknown` when the files cannot be read, which SHALL NOT fail the request. `answers` SHALL map question ids to the answers present, null in states `missing`, `unanswered` and `unknown`. Every reader of the attempt SHALL receive `quizzes`.

#### Scenario: Prediction answered
- **WHEN** `carol` reads `bob`'s attempt at `katalog/go-dejava-zero-values` v1.1.0 whose `main` has an answered `answers/prediction.yaml` and an empty `answers/reflection.yaml`
- **THEN** `quizzes` holds `prediction` with `state` `answered`, its `submittedAt` and answers, and `reflection` with `state` `unanswered`

#### Scenario: Files not written yet
- **WHEN** `bob` started his attempt on the web and never ran the CLI
- **THEN** both quizzes have `state` `missing`

#### Scenario: Typed with a problem
- **WHEN** `answers/prediction.yaml` answers `panics` with `d`
- **THEN** `prediction` has `state` `partial` and a problem naming `panics`

#### Scenario: Git unavailable
- **WHEN** the git service cannot be reached while `bob` reads his attempt
- **THEN** he receives status 200 and every quiz has `state` `unknown`

#### Scenario: Version without quizzes
- **WHEN** an attempt is at a format version 1 version
- **THEN** `quizzes` is `[]`
