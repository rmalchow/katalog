# kata-manifest Specification

## Purpose
TBD - created by archiving change kata-manifest. Update Purpose after archive.
## Requirements
### Requirement: Manifest file
A kata repository SHALL contain exactly one manifest at its root, named `katalog.yaml`, `katalog.yml` or `katalog.json`. A `.json` manifest SHALL be parsed as JSON and the others as YAML; both SHALL be validated against the same rules. A repository with no manifest or with more than one SHALL be rejected, and no name SHALL take precedence over another.

#### Scenario: YAML manifest
- **WHEN** a repository contains only `katalog.yaml` with a valid manifest
- **THEN** validation succeeds and reports `katalog.yaml` as the manifest file

#### Scenario: Two manifests
- **WHEN** a repository contains both `katalog.yaml` and `katalog.json`
- **THEN** validation fails with an error naming both files

#### Scenario: No manifest
- **WHEN** a repository has no manifest but contains `Katalog.yaml`
- **THEN** validation fails with an error that names the expected file names and mentions `Katalog.yaml`

#### Scenario: JSON file with YAML content
- **WHEN** `katalog.json` contains YAML that is not valid JSON
- **THEN** validation fails with a syntax error

#### Scenario: Same manifest in both syntaxes
- **WHEN** the same manifest is written once as YAML and once as JSON
- **THEN** both validate to equal results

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

### Requirement: Strict decoding
Validation SHALL reject unknown fields, duplicate keys, values of the wrong type, YAML anchors and aliases, and files containing more than one document. A string field SHALL only accept a string value and an integer field only an integer value. The optional top-level field `$schema` SHALL be accepted as an editor hint and otherwise ignored.

#### Scenario: Misspelled field
- **WHEN** an objective contains `titel` instead of `title`
- **THEN** validation fails with the errors `objectives[0].titel: unknown field` and `objectives[0].title: required`

#### Scenario: Duplicate key
- **WHEN** a manifest contains the key `title` twice
- **THEN** validation fails with an error at path `title` naming the line of the first occurrence

#### Scenario: Number where a string is expected
- **WHEN** a manifest has `title: 123`
- **THEN** validation fails with an error at path `title` saying it must be a string

#### Scenario: Editor hint
- **WHEN** a JSON manifest contains `"$schema": "https://example.org/kata-manifest/v1.json"`
- **THEN** that field causes no error

### Requirement: Error reporting
Validation SHALL report every error it finds, not only the first. Each error SHALL carry the manifest file name, the line where known, the path of the offending value and a message. Paths SHALL join field names with `.` and give list positions as zero-based indices in brackets.

#### Scenario: Several errors
- **WHEN** a manifest lacks `summary` and its third objective has an empty `checks` list
- **THEN** validation fails with an error at path `summary` and an error at path `objectives[2].checks`, each with a line number

### Requirement: Identity fields
A manifest SHALL have a single-line `title` and `summary`, at least one author with a `name`, and a `license` that is the identifier of a non-deprecated license on the SPDX License List, in its canonical spelling. An author MAY have an `email` address and an http(s) `url`.

#### Scenario: Unknown license
- **WHEN** a manifest has `license: MTI`
- **THEN** validation fails with an error at path `license`

#### Scenario: License in wrong case
- **WHEN** a manifest has `license: mit`
- **THEN** validation fails with an error at path `license` suggesting `MIT`

#### Scenario: Multi-line title
- **WHEN** a manifest's `title` contains a line break or ends with whitespace
- **THEN** validation fails with an error at path `title`

### Requirement: Classification fields
A manifest SHALL classify the kata by `languages` and `tools` (lowercase slugs, together at least one), `topics` (at least one lowercase slug), `difficulty` (`beginner`, `intermediate` or `advanced`) and `estimatedMinutes` (a positive integer). It MAY list `prerequisites` as natural-language statements. Entries within each list SHALL be unique. Prerequisites SHALL NOT reference other katas.

#### Scenario: Neither language nor tool
- **WHEN** a manifest has neither `languages` nor `tools`
- **THEN** validation fails with an error at path `languages`

#### Scenario: Repeated topic
- **WHEN** `topics` is `[concurrency, concurrency]`
- **THEN** validation fails with an error at path `topics[1]`

#### Scenario: Unknown difficulty
- **WHEN** a manifest has `difficulty: expert`
- **THEN** validation fails with an error at path `difficulty` listing the allowed values

### Requirement: Instructions and starter files
A manifest SHALL have learner instructions at `instructions.learner` and MAY have instructions for the teaching AI or a human mentor at `instructions.teacher`. Each SHALL be given either inline as `text` or as a `file` path relative to the repository root, never both. A referenced file SHALL lie inside the repository, SHALL be a regular file that is not a symbolic link and not the manifest itself, and SHALL be UTF-8 text within the size limit. Instructions SHALL be treated as Markdown. Every file in the repository, including instruction files, SHALL count as starter files.

#### Scenario: Instructions from a file
- **WHEN** `instructions.learner` is `file: README.md` and `README.md` exists
- **THEN** validation succeeds and the learner instructions are the content of `README.md`

#### Scenario: Missing instruction file
- **WHEN** `instructions.teacher` is `file: TEACHER.md` and no such file exists
- **THEN** validation fails with an error at path `instructions.teacher.file`

#### Scenario: Path leaves the repository
- **WHEN** an instruction file is `../secrets.md` or `/etc/passwd`
- **THEN** validation fails with an error at the `file` path

#### Scenario: Symbolic link
- **WHEN** an instruction file is a symbolic link
- **THEN** validation fails with an error at the `file` path

#### Scenario: Both text and file
- **WHEN** `instructions.learner` has both `text` and `file`
- **THEN** validation fails with an error at path `instructions.learner`

### Requirement: Objectives and checks
A manifest SHALL define at least one objective. Objectives SHALL form an unordered set: their order SHALL carry no meaning. Each objective SHALL have an `id` slug unique within the manifest, a single-line `title`, an optional `description`, and one or more `checks`. A check SHALL be a single natural-language statement that a reviewer judges as satisfied or not; an objective SHALL be met when all its checks are satisfied. The format SHALL provide no executable checks. An objective's `id` identifies it across versions of the kata.

#### Scenario: Objective without checks
- **WHEN** the third objective has `checks: []`
- **THEN** validation fails with an error at path `objectives[2].checks`

#### Scenario: Duplicate objective id
- **WHEN** two objectives have the id `all-results`
- **THEN** validation fails with an error at the second objective's `id` naming the first

#### Scenario: Reordered objectives
- **WHEN** two manifests differ only in the order of their objectives
- **THEN** both define the same set of objectives

### Requirement: Suggested persona
A manifest MAY name a `suggestedPersona` as a persona slug, optionally prefixed by an owner handle and `/`. Validation SHALL check only its form; a persona that does not exist SHALL NOT make the manifest invalid.

#### Scenario: Community persona
- **WHEN** a manifest has `suggestedPersona: alice/strict-reviewer`
- **THEN** that field causes no error

#### Scenario: Malformed persona
- **WHEN** a manifest has `suggestedPersona: Socratic Questioner`
- **THEN** validation fails with an error at path `suggestedPersona`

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

### Requirement: Search text
The system SHALL derive a kata's search text from its title, summary, languages, tools, topics, difficulty, prerequisites, objectives (titles, descriptions and checks) and learner instructions, in that order. Teacher instructions, authors, license, estimated time, suggested persona, objective ids and file paths SHALL NOT be part of it.

#### Scenario: Teacher instructions excluded
- **WHEN** a kata's teacher instructions contain the word `spoiler` and no other field does
- **THEN** its search text does not contain `spoiler`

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

