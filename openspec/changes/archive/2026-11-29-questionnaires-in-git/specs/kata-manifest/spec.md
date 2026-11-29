## MODIFIED Requirements

### Requirement: Format version
A manifest SHALL declare an integer `formatVersion`. The supported format versions SHALL be `1` and `2`; version `2` SHALL be version `1` with the optional field `quizzes`. A manifest with a missing or unsupported format version SHALL be rejected with that single error and no further validation. A published format version SHALL NOT change meaning; any change to the format SHALL introduce a new format version, and existing manifests SHALL NOT be migrated.

#### Scenario: Unsupported version
- **WHEN** a manifest declares `formatVersion: 3` and also contains unknown fields
- **THEN** validation fails with exactly one error, at path `formatVersion`, naming the supported versions

#### Scenario: Missing version
- **WHEN** a manifest has no `formatVersion`
- **THEN** validation fails with one error at path `formatVersion`

#### Scenario: Version 2 field in version 1
- **WHEN** a manifest declares `formatVersion: 1` and has `quizzes`
- **THEN** validation fails with the error `quizzes: unknown field`

#### Scenario: Version 1 unchanged
- **WHEN** the manifest of `examples/katas/go-worker-pool` with `formatVersion: 1` is validated
- **THEN** validation succeeds as before

### Requirement: Published JSON Schema
The system SHALL maintain a JSON Schema for each supported format version that forbids unknown fields and describes every field. Every manifest that validation accepts SHALL also be valid against the schema of its format version. The api SHALL serve the schema of format version `<n>` without authentication at `GET /api/v1/schemas/kata-manifest/v<n>.json` with content type `application/schema+json`.

#### Scenario: Fetch the schema
- **WHEN** an anonymous client requests `GET /api/v1/schemas/kata-manifest/v2.json`
- **THEN** it receives status 200 with content type `application/schema+json` and the schema, which describes `quizzes`

#### Scenario: Version 1 schema still served
- **WHEN** an anonymous client requests `GET /api/v1/schemas/kata-manifest/v1.json`
- **THEN** it receives status 200 with the version 1 schema, which does not describe `quizzes`

#### Scenario: Schema and validator agree on structure
- **WHEN** a field, a required field or a limit exists in the validator but not in the schema of its format version, or the other way round
- **THEN** the test suite fails

## ADDED Requirements

### Requirement: Kata quizzes
A format version 2 manifest MAY list under `quizzes` at most 10 quizzes, each with an `id` matching `^[a-z0-9-]{1,40}$` and unique within the manifest, a `file` following the rules for instruction files, and `when`: `before_work`, `before_submit` or `after_pass`. A quiz file SHALL hold a questionnaire in the shape of the questionnaire creation body, in YAML or JSON by its extension, with `title`, optional `intro`, `questions` and optional `expiresIn`, decoded strictly and satisfying the questionnaire rules; link fields and `quiz` SHALL be refused. Errors in a quiz file SHALL be reported at the quiz's `file` path, naming the quiz file, its line and the path inside it. The repository of a format version 2 kata SHALL NOT contain a path `answers` or a path below `answers/`. Quizzes SHALL NOT be part of the search text.

#### Scenario: Quiz defined
- **WHEN** a manifest with `formatVersion: 2` has `quizzes: [{id: prediction, file: quizzes/prediction.yaml, when: before_work}]` and `quizzes/prediction.yaml` holds a title and three questions
- **THEN** validation succeeds and the kata has the quiz `prediction`, asked before work

#### Scenario: Invalid question in a quiz file
- **WHEN** the second question of `quizzes/prediction.yaml` is a `scale` with `min` 0 and `max` 11
- **THEN** validation fails with an error at path `quizzes[0].file` naming `quizzes/prediction.yaml`, its line and `questions[1]`

#### Scenario: Correct answer in a quiz file
- **WHEN** a question of a quiz file carries `correct: a`
- **THEN** validation fails with an error at path `quizzes[0].file`

#### Scenario: Unknown moment
- **WHEN** a quiz has `when: during_work`
- **THEN** validation fails with an error at path `quizzes[0].when` listing the allowed values

#### Scenario: Answers shipped with the kata
- **WHEN** the repository of a format version 2 kata contains `answers/prediction.yaml`
- **THEN** validation fails with an error naming `answers/prediction.yaml`

#### Scenario: Quiz text not searchable
- **WHEN** only a quiz file contains the word `spoiler`
- **THEN** the kata's search text does not contain `spoiler`

### Requirement: Answer files
An answer file SHALL be a YAML file `answers/<quiz id>.yaml` holding `formatVersion` `1`, `quiz`, `kata` as `<owner>/<name>`, `version`, `when`, `questionnaire` (a questionnaire id or null), `submittedAt` (a time or null), the quiz's `title` and optional `intro`, and its `questions` in the quiz file's shape, each with an `answer` that is null or an answer in the questionnaire's answer shape for its type. A journal entry SHALL use the same shape without `quiz`, `version` and `when`, with `client`, `topics` (at most 5 slugs), `createdAt` and optionally `attempt` and `kata`. A file SHALL be checked against a quiz by these rules: it parses strictly; `quiz`, `kata` and `version` match; its questions equal the quiz's questions apart from `answer`; every answer fits its question under the questionnaire's draft rules; and it is answered when every required question has an answer and every `multiple` answer has at least `min` choices. Each problem SHALL be reported with the file, the line where known and the question.

#### Scenario: Answered file
- **WHEN** `answers/prediction.yaml` of an attempt at `katalog/go-dejava-zero-values` v1.1.0 has the quiz's three questions and answers `panics: a`, a text for `why` and `confidence: 4`
- **THEN** the check reports it answered without problems

#### Scenario: Unknown option typed in the editor
- **WHEN** the learner sets the answer of `panics` to `d`
- **THEN** the check reports a problem naming the file, the line and `panics`, listing the options `a`, `b` and `c`

#### Scenario: Edited question
- **WHEN** the learner changed the prompt of `why` in the answer file
- **THEN** the check reports that the questions differ from the quiz of `v1.1.0`

#### Scenario: Required answer missing
- **WHEN** the answer to the required question `why` is null
- **THEN** the check reports the file as not answered, naming `why`
