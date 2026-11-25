# personas Specification

## Purpose
TBD - created by archiving change workspaces. Update Purpose after archive.
## Requirements
### Requirement: Personas
A persona SHALL be a repository of kind `persona` owned by the platform, addressed as `katalog/<repository name>`. Persona repositories owned by users SHALL NOT be offered, listed or usable for workspaces.

#### Scenario: Operator adds a persona
- **WHEN** an admin creates the platform repository `strict-mentor` of kind `persona` and pushes a valid persona to its `main`
- **THEN** `katalog/strict-mentor` is listed and can be chosen for a workspace

#### Scenario: User-owned persona repository
- **WHEN** a repository of kind `persona` owned by `alice` holds a valid persona
- **THEN** it is not listed and creating a workspace with `"persona":"alice/<name>"` is rejected with code `unknown_persona`

### Requirement: Persona manifest
A persona's `main` SHALL hold exactly one manifest at its root, named `persona.yaml`, `persona.yml` or `persona.json`, decoded and reported under the same strictness and error-reporting rules as the kata manifest. Format version 1 SHALL require a single-line `title` and `summary` and `instructions` given either inline as `text` or as a `file`, never both, under the same file rules as kata instructions. Instructions SHALL be treated as Markdown.

#### Scenario: Instructions from a file
- **WHEN** `persona.yaml` has `instructions: {file: PERSONA.md}` and `PERSONA.md` exists
- **THEN** validation succeeds and the persona's instructions are the content of `PERSONA.md`

#### Scenario: Unknown field
- **WHEN** `persona.yaml` contains `tone: friendly`
- **THEN** validation fails with the error `persona.yaml:<line>: tone: unknown field`

#### Scenario: Kata manifest in a persona repository
- **WHEN** a persona repository contains `katalog.yaml` and no `persona.yaml`
- **THEN** validation fails with an error naming the expected file names

### Requirement: Persona validation on push
A push that creates or moves `refs/heads/main` of a platform persona repository SHALL be rejected unless the pushed commit holds a valid persona manifest, with each problem a separate rejection for `refs/heads/main`. A push that deletes `refs/heads/main` of a persona repository SHALL be rejected. Other branches SHALL NOT be validated.

#### Scenario: Missing instructions file
- **WHEN** an admin pushes a persona whose `instructions.file` names a missing file
- **THEN** the push is rejected and the pusher sees `remote: katalog: refs/heads/main: persona.yaml:` followed by the line, `instructions.file` and the message

### Requirement: Persona index
After a push to `main` of a platform persona repository, and after seeding, the api SHALL store the persona at the new tip (title, summary, resolved instructions, commit) as its current version. Workspaces SHALL be generated from the stored version.

#### Scenario: Updated persona
- **WHEN** an admin pushes a new valid commit to `katalog/beginner-coach`
- **THEN** the persona's stored instructions and commit are those of the new commit

### Requirement: Shipped personas
The api SHALL ship platform personas that differ in tone, in how much they give away and in how they hint and review, seeded as shipped platform repositories.

#### Scenario: Shipped set
- **WHEN** a fresh instance has finished seeding
- **THEN** the personas `katalog/beginner-coach`, `katalog/senior-reviewer` and `katalog/socratic-questioner` exist

### Requirement: Persona listing
`GET /api/v1/personas` SHALL list the stored personas to signed-in users with owner, name, title and summary, ordered by name. `GET /api/v1/personas/{owner}/{name}` SHALL return one persona with its instructions and commit; an unknown persona SHALL be answered with status 404 and code `not_found`.

#### Scenario: Persona detail
- **WHEN** a signed-in user requests `GET /api/v1/personas/katalog/socratic-questioner`
- **THEN** the response has status 200 with `title` `Socratic questioner` and the instructions

#### Scenario: Anonymous
- **WHEN** an anonymous client requests `GET /api/v1/personas`
- **THEN** it receives status 401

