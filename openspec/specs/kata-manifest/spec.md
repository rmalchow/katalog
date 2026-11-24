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
A manifest SHALL declare an integer `formatVersion`. The only supported format version SHALL be `1`. A manifest with a missing or unsupported format version SHALL be rejected with that single error and no further validation. A published format version SHALL NOT change meaning; any change to the format SHALL introduce a new format version, and existing manifests SHALL NOT be migrated.

#### Scenario: Unsupported version
- **WHEN** a manifest declares `formatVersion: 2` and also contains unknown fields
- **THEN** validation fails with exactly one error, at path `formatVersion`, naming the supported version

#### Scenario: Missing version
- **WHEN** a manifest has no `formatVersion`
- **THEN** validation fails with one error at path `formatVersion`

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
The system SHALL maintain a JSON Schema for each supported format version that forbids unknown fields and describes every field. Every manifest that validation accepts SHALL also be valid against the schema. The api SHALL serve the format version 1 schema without authentication at `GET /api/v1/schemas/kata-manifest/v1.json` with content type `application/schema+json`.

#### Scenario: Fetch the schema
- **WHEN** an anonymous client requests `GET /api/v1/schemas/kata-manifest/v1.json`
- **THEN** it receives status 200 with content type `application/schema+json` and the schema

#### Scenario: Schema and validator agree on structure
- **WHEN** a field, a required field or a limit exists in the validator but not in the schema, or the other way round
- **THEN** the test suite fails

### Requirement: Search text
The system SHALL derive a kata's search text from its title, summary, languages, tools, topics, difficulty, prerequisites, objectives (titles, descriptions and checks) and learner instructions, in that order. Teacher instructions, authors, license, estimated time, suggested persona, objective ids and file paths SHALL NOT be part of it.

#### Scenario: Teacher instructions excluded
- **WHEN** a kata's teacher instructions contain the word `spoiler` and no other field does
- **THEN** its search text does not contain `spoiler`

