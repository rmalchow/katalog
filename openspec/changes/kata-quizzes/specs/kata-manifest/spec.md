## MODIFIED Requirements

### Requirement: Format version
A manifest SHALL declare an integer `formatVersion`. The supported format versions SHALL be `1` and `2`; version `2` SHALL be version `1` with the optional fields `quizzes` and `verify`. A manifest with a missing or unsupported format version SHALL be rejected with that single error and no further validation. A published format version SHALL NOT change meaning; any change to the format SHALL introduce a new format version, and existing manifests SHALL NOT be migrated.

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

### Requirement: Objectives and checks
A manifest SHALL define at least one objective. Objectives SHALL form an unordered set: their order SHALL carry no meaning. Each objective SHALL have an `id` slug unique within the manifest, a single-line `title`, an optional `description`, and one or more `checks`. A check SHALL be a single natural-language statement that a reviewer judges; an objective's result SHALL be derived from its checks' results as the reviewing capability defines. A check SHALL NOT be a command; commands whose output a reviewer needs SHALL be named under `verify`, and a check MAY refer to a quiz by its id. An objective's `id` identifies it across versions of the kata.

#### Scenario: Objective without checks
- **WHEN** the third objective has `checks: []`
- **THEN** validation fails with an error at path `objectives[2].checks`

#### Scenario: Duplicate objective id
- **WHEN** two objectives have the id `all-results`
- **THEN** validation fails with an error at the second objective's `id` naming the first

#### Scenario: Reordered objectives
- **WHEN** two manifests differ only in the order of their objectives
- **THEN** both define the same set of objectives

### Requirement: Published JSON Schema
The system SHALL maintain a JSON Schema for each supported format version that forbids unknown fields and describes every field. Every manifest that validation accepts SHALL also be valid against the schema of its format version. The api SHALL serve the schema of format version `<n>` without authentication at `GET /api/v1/schemas/kata-manifest/v<n>.json` with content type `application/schema+json`.

#### Scenario: Fetch the schema
- **WHEN** an anonymous client requests `GET /api/v1/schemas/kata-manifest/v2.json`
- **THEN** it receives status 200 with content type `application/schema+json` and the schema, which describes `quizzes` and `verify`

#### Scenario: Schema and validator agree on structure
- **WHEN** a field, a required field or a limit exists in the validator but not in the schema of its format version, or the other way round
- **THEN** the test suite fails

## ADDED Requirements

### Requirement: Kata quizzes
A format version 2 manifest MAY list under `quizzes` at most 10 quizzes, each with an `id` matching `^[a-z0-9-]{1,40}$` and unique within the manifest, a `file` following the rules for instruction files, and `when`: `before_work`, `before_submit` or `after_pass`. A quiz file SHALL hold a questionnaire in the shape of the questionnaire creation body, in YAML or JSON by its extension, with `title`, optional `intro`, `questions` and optional `expiresIn`, and SHALL satisfy the questionnaire rules; a link field SHALL be refused. Errors in a quiz file SHALL be reported at the quiz's `file` path, naming the quiz file, its line and the path inside it. Quizzes SHALL NOT be part of the search text.

#### Scenario: Quiz defined
- **WHEN** a manifest with `formatVersion: 2` has `quizzes: [{id: prediction, file: quiz/prediction.yaml, when: before_work}]` and `quiz/prediction.yaml` holds a title and two questions
- **THEN** validation succeeds and the kata has the quiz `prediction`, due before work

#### Scenario: Invalid question in a quiz file
- **WHEN** the second question of `quiz/prediction.yaml` is a `scale` with `min` 0 and `max` 11
- **THEN** validation fails with an error at path `quizzes[0].file` naming `quiz/prediction.yaml`, its line and `questions[1]`

#### Scenario: Correct answer in a quiz file
- **WHEN** a question of a quiz file carries `correct: a`
- **THEN** validation fails with an error at path `quizzes[0].file`

#### Scenario: Unknown stage
- **WHEN** a quiz has `when: during_work`
- **THEN** validation fails with an error at path `quizzes[0].when` listing the allowed values

### Requirement: Verify commands
A format version 2 manifest MAY list under `verify` 1 to 5 unique commands, each a single-line string of 1 to 300 characters without leading or trailing whitespace, naming shell commands whose output a reviewer may use as evidence for the kata's checks. Verify commands SHALL be content: nothing SHALL run them except as the learner allows. They SHALL NOT be part of the search text.

#### Scenario: Verify commands
- **WHEN** a manifest with `formatVersion: 2` has `verify: ["go vet ./...", "gofmt -l .", "go test ./..."]`
- **THEN** validation succeeds and the manifest's verify commands are those three, in that order

#### Scenario: Too many commands
- **WHEN** `verify` lists 6 commands
- **THEN** validation fails with an error at path `verify`

#### Scenario: Multi-line command
- **WHEN** `verify[1]` contains a line break
- **THEN** validation fails with an error at path `verify[1]`
