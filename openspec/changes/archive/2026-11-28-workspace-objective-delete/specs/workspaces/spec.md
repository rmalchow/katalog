## MODIFIED Requirements

### Requirement: Creating workspaces
A signed-in user SHALL be able to create a workspace with `POST /api/v1/workspaces`, giving a `name`, a `persona`, an `agent` and optionally an `objective`. The name SHALL follow the repository name rules and be unique among the user's repositories. `persona` and `agent` SHALL each be a reference `<owner>/<name>` or a bare `<name>` meaning owner `katalog`. Creating SHALL create the private repository and generate its first commit, and SHALL answer 201 with the workspace and its clone URL. An unknown persona SHALL be rejected with status 400 and code `unknown_persona`, an unknown agent with status 400 and code `unknown_agent`, a taken name with status 409 and code `repository_exists`, an invalid name with status 400 and code `invalid_repository`. The objective SHALL be the user's goal for the workspace: one line of plain text, without control characters, of at most 280 characters after surrounding white space is trimmed, the empty string meaning none; it SHALL be stored trimmed, and an invalid objective SHALL be rejected with status 400 and code `bad_request` before any repository is created. When generation fails after the repository was created, the request SHALL fail with status 503 and code `git_unavailable`, and the workspace SHALL remain without a generated commit until it is regenerated.

#### Scenario: Create a workspace
- **WHEN** `alice` posts `{"name":"my-go-workspace","persona":"socratic-questioner","agent":"claude-code"}`
- **THEN** the response has status 201, `cloneUrl` `<public URL>/git/alice/my-go-workspace.git` and a `generatedCommit`, and a clone of it contains `AGENTS.md`, `CLAUDE.md` and `.mcp.json`

#### Scenario: Create with an objective
- **WHEN** `alice` posts `{"name":"py-start","persona":"beginner-coach","agent":"claude-code","objective":"  I want to learn Python  "}`
- **THEN** the response has status 201 and `objective` `I want to learn Python`

#### Scenario: Objective too long
- **WHEN** a user creates a workspace with an objective of 281 characters, or one containing a line break
- **THEN** the request is rejected with status 400 and code `bad_request` and no repository is created

#### Scenario: Unknown persona
- **WHEN** a user creates a workspace with `"persona":"drill-sergeant"` and no such persona exists
- **THEN** the request is rejected with status 400 and code `unknown_persona` and no repository is created

#### Scenario: Name taken by an attempt
- **WHEN** `bob` owns the attempt repository `go-worker-pool-1` and creates a workspace with that name
- **THEN** the request is rejected with status 409 and code `repository_exists`

#### Scenario: Git service fails during generation
- **WHEN** the git service fails after the workspace repository was created
- **THEN** the request fails with status 503, the workspace is listed with `generatedCommit` `null`, and a later regeneration completes it

### Requirement: Reading workspaces
`GET /api/v1/workspaces` SHALL list the caller's own workspaces, newest first, and `GET /api/v1/workspaces/{id}` SHALL return one. Each workspace SHALL carry its id, owner, name, objective (the empty string when it has none), clone URL, persona and agent references with titles, generated commit, generation time, creation time and `outdated`. `outdated` SHALL be true when generating now would use different inputs than the last generation: the persona, the agent definition, the core template set, or any template variable. The listing's parameter `q` (at most 500 characters) SHALL match a workspace when each of its words, as runs of letters and digits, occurs case-insensitively in the workspace's name or objective or its persona's or agent's name or title, and `outdated` (`true` or `false`) SHALL match workspaces with that value; the two SHALL be combined with AND. The parameters `offset` (0 or more, default 0) and `limit` (1 to 100) SHALL select the positions `offset + 1` to `offset + limit` of the listing; without `limit` every workspace from `offset` on SHALL be returned. Every listing answer SHALL contain `total`, the number of workspaces the same request would yield without `offset` and `limit`, and `nextOffset`, which SHALL be `offset + limit` when `limit` is given and that is less than `total`, and `null` otherwise. Invalid parameters SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Persona updated
- **WHEN** an admin pushes a new valid commit to `katalog/socratic-questioner` after `alice` generated her workspace with it
- **THEN** her workspace is returned with `outdated` `true`

#### Scenario: Handle renamed
- **WHEN** `alice` changes her handle to `alicia` after generating her workspace
- **THEN** her workspace is returned with `outdated` `true` and `cloneUrl` under `/git/alicia/`

#### Scenario: Objective changed
- **WHEN** `alice` changes the objective of her up-to-date workspace
- **THEN** it is returned with `outdated` `true` until it is regenerated

#### Scenario: Objective matched
- **WHEN** `alice`'s workspace `py-start` has the objective `I want to learn Python` and she requests `q=python`
- **THEN** `py-start` is returned

#### Scenario: Words
- **WHEN** `alice` has the workspaces `go-practice` (persona Socratic questioner, agent Claude Code) and `sql-notes` (persona Beginner coach, agent OpenCode) and requests `GET /api/v1/workspaces?q=coach%20open`
- **THEN** only `sql-notes` is returned, with `total` 1

#### Scenario: Outdated only
- **WHEN** only `go-practice` of those is outdated and `alice` requests `outdated=true`
- **THEN** only `go-practice` is returned

#### Scenario: Paged
- **WHEN** `alice` has 12 workspaces and requests `offset=10&limit=10`
- **THEN** the two oldest are returned with `total` 12 and `nextOffset` `null`, and `offset=0&limit=10` answers `nextOffset` 10

#### Scenario: Unpaged
- **WHEN** `alice` has 12 workspaces and requests `GET /api/v1/workspaces` without parameters
- **THEN** all 12 are returned with `total` 12 and `nextOffset` `null`

### Requirement: Core template set
The core template set SHALL be part of the api and SHALL render: `AGENTS.md`; one skill per common flow (finding a kata, starting an attempt, submitting, reviewing a submission against its objectives' checks and posting an AI review, resuming an attempt, creating and publishing a kata, releasing new versions of a published kata and sharing it and reading its feedback, keeping the workspace and the CLI up to date), each as `<skills directory>/<skill name>/SKILL.md` in the Agent Skills format with a `name` equal to its directory name and a single-line `description` of at most 1024 characters; `.gitignore` ignoring `/attempts/` and `/katas/`; and `.katalog/workspace.json` naming the instance URL, the workspace and its objective. The objective SHALL be a template variable. The skills for finding a kata, starting, resuming and reviewing an attempt and creating a kata SHALL tell the agent to read the objective from `.katalog/workspace.json` and, when it is not empty, to relate their work to it. `AGENTS.md` SHALL explain katas, versions, attempts, submissions and reviews, how attempts are cloned into `attempts/` and katas are written in `katas/`, how to use the `katalog` CLI and the MCP tools, how to install the CLI, how to keep the workspace up to date, the persona's title and instructions under a heading of their own, and that the file is generated. The skills for writing katas and for keeping the workspace up to date SHALL require the user's explicit consent before publishing a version, choosing a licence, discarding local changes or installing software.

#### Scenario: Skills location from the agent
- **WHEN** a workspace is generated for an agent with `skillsDir: .claude/skills`
- **THEN** it contains `.claude/skills/katalog-submit/SKILL.md` whose front matter has `name: katalog-submit`

#### Scenario: Objective in the workspace
- **WHEN** `alice`'s workspace with the objective `I want to learn Python` is generated
- **THEN** its `.katalog/workspace.json` has `"objective":"I want to learn Python"` and the skill `katalog-find-kata` tells the agent to prefer katas that serve the objective

#### Scenario: Default skills location
- **WHEN** a workspace is generated for an agent without `skillsDir`
- **THEN** its skills are under `.agents/skills/`

#### Scenario: Authoring and update skills
- **WHEN** a workspace is generated for `claude-code`
- **THEN** it contains `.claude/skills/katalog-create-kata/SKILL.md`, `.claude/skills/katalog-contribute/SKILL.md` and `.claude/skills/katalog-update/SKILL.md`, and `AGENTS.md` names all three

#### Scenario: Attempts ignored
- **WHEN** the learner clones an attempt into `attempts/go-worker-pool-1/` of the workspace
- **THEN** `git status` in the workspace reports no change

#### Scenario: Katas ignored
- **WHEN** the user creates the kata `go-fan-out` from the workspace's `katas/` folder
- **THEN** it is cloned into `katas/go-fan-out/` and `git status` in the workspace reports no change

#### Scenario: Templates changed
- **WHEN** the api starts with a core template set that differs from the one a workspace was last generated with
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated

## ADDED Requirements

### Requirement: Editing workspaces
The owner SHALL be able to change a workspace's objective with `PATCH /api/v1/workspaces/{id}` and the body `{"objective": <text>}`, under the objective rules of creating workspaces, the empty text clearing it. The response SHALL be the workspace. Editing SHALL NOT write a commit; the new objective SHALL reach the repository with the next regeneration. Editing SHALL be serialised with regenerations of the same workspace. A body without `objective` or with an invalid one SHALL be rejected with status 400 and code `bad_request`; another user's workspace SHALL be answered with status 404 and code `not_found`.

#### Scenario: Set an objective
- **WHEN** `alice` patches her up-to-date workspace with `{"objective":"I want to learn Python"}`
- **THEN** the response has status 200, `objective` `I want to learn Python` and `outdated` `true`, and the repository's `main` is unchanged

#### Scenario: Clear the objective
- **WHEN** `alice` patches her workspace with `{"objective":""}`
- **THEN** the workspace has the objective `""`

#### Scenario: Not the owner
- **WHEN** `bob` patches a workspace of `alice`
- **THEN** he receives status 404 with code `not_found` and the workspace is unchanged

### Requirement: Deleting workspaces
The owner SHALL be able to delete a workspace with `DELETE /api/v1/workspaces/{id}`, answered with status 204. Deleting SHALL remove the workspace and its repository, including the repository's storage, at once and for good; the workspace's name SHALL become free for a new repository of the owner. Deleting SHALL NOT delete or change the owner's attempts, katas or questionnaires, wherever they were cloned. Afterwards the workspace SHALL be answered as missing, by the api and by the git service. Deleting SHALL be serialised with regenerations and edits of the same workspace. Another user's workspace SHALL be answered with status 404 and code `not_found`. When the git service cannot remove the storage, the request SHALL fail with status 503 and code `git_unavailable` and the workspace SHALL remain.

#### Scenario: Delete
- **WHEN** `alice` deletes her workspace `py-start`
- **THEN** the response has status 204, `GET /api/v1/workspaces/{id}` answers 404, cloning `/git/alice/py-start.git` answers as for a missing repository, and she can create a new workspace named `py-start`

#### Scenario: Attempts kept
- **WHEN** `alice` deletes the workspace into which she cloned her attempt `go-worker-pool-1`
- **THEN** the attempt, its submissions and reviews are unchanged and `katalog resume go-worker-pool-1` works in another workspace

#### Scenario: Not the owner
- **WHEN** `bob` deletes a workspace of `alice`
- **THEN** he receives status 404 with code `not_found` and the workspace remains

#### Scenario: Git service down
- **WHEN** the git service fails while `alice` deletes her workspace
- **THEN** the request fails with status 503 and code `git_unavailable` and the workspace is still listed
