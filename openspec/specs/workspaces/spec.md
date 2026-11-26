# workspaces Specification

## Purpose
TBD - created by archiving change workspaces. Update Purpose after archive.
## Requirements
### Requirement: Workspaces
A workspace SHALL be a repository of kind `workspace` owned by a user, together with the persona and agent definition it is generated for and its last generated commit. A workspace SHALL be visible only to its owner; to every other user, admins included, it SHALL be answered exactly like a missing one, with status 404 and code `not_found`. A user MAY own several workspaces.

#### Scenario: Another user's workspace
- **WHEN** `bob` requests `GET /api/v1/workspaces/{id}` for a workspace of `alice`
- **THEN** he receives status 404 with code `not_found`

#### Scenario: Admin
- **WHEN** an admin requests another user's workspace or clones its repository
- **THEN** the request is answered as for a workspace that does not exist

### Requirement: Creating workspaces
A signed-in user SHALL be able to create a workspace with `POST /api/v1/workspaces`, giving a `name`, a `persona` and an `agent`. The name SHALL follow the repository name rules and be unique among the user's repositories. `persona` and `agent` SHALL each be a reference `<owner>/<name>` or a bare `<name>` meaning owner `katalog`. Creating SHALL create the private repository and generate its first commit, and SHALL answer 201 with the workspace and its clone URL. An unknown persona SHALL be rejected with status 400 and code `unknown_persona`, an unknown agent with status 400 and code `unknown_agent`, a taken name with status 409 and code `repository_exists`, an invalid name with status 400 and code `invalid_repository`. When generation fails after the repository was created, the request SHALL fail with status 503 and code `git_unavailable`, and the workspace SHALL remain without a generated commit until it is regenerated.

#### Scenario: Create a workspace
- **WHEN** `alice` posts `{"name":"my-go-workspace","persona":"socratic-questioner","agent":"claude-code"}`
- **THEN** the response has status 201, `cloneUrl` `<public URL>/git/alice/my-go-workspace.git` and a `generatedCommit`, and a clone of it contains `AGENTS.md`, `CLAUDE.md` and `.mcp.json`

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
`GET /api/v1/workspaces` SHALL list the caller's own workspaces, newest first, and `GET /api/v1/workspaces/{id}` SHALL return one. Each workspace SHALL carry its id, owner, name, clone URL, persona and agent references with titles, generated commit, generation time, creation time and `outdated`. `outdated` SHALL be true when generating now would use different inputs than the last generation: the persona, the agent definition, the core template set, or any template variable.

#### Scenario: Persona updated
- **WHEN** an admin pushes a new valid commit to `katalog/socratic-questioner` after `alice` generated her workspace with it
- **THEN** her workspace is returned with `outdated` `true`

#### Scenario: Handle renamed
- **WHEN** `alice` changes her handle to `alicia` after generating her workspace
- **THEN** her workspace is returned with `outdated` `true` and `cloneUrl` under `/git/alicia/`

### Requirement: Regenerating workspaces
The owner SHALL be able to regenerate a workspace with `POST /api/v1/workspaces/{id}/regenerate`, optionally giving a new `persona` and `agent`, which replace the current ones. Regeneration SHALL render the workspace from the current inputs and write a new commit to `main` only when the rendered files differ from the files of the current tip; the response SHALL be the workspace with `changed` telling whether a commit was written. Regenerations of one workspace SHALL be serialised.

#### Scenario: Switch persona
- **WHEN** `alice` posts `{"persona":"beginner-coach"}` to regenerate her workspace
- **THEN** a new commit on `main` contains an `AGENTS.md` with the persona section of `beginner-coach` and the response has `changed` `true`

#### Scenario: Nothing changed
- **WHEN** a workspace that is not outdated is regenerated
- **THEN** no commit is written and the response has `changed` `false`

#### Scenario: Not the owner
- **WHEN** `bob` regenerates a workspace of `alice`
- **THEN** he receives status 404 with code `not_found`

### Requirement: Generated and own files
A generation SHALL add or replace every file it renders, SHALL delete every file the previous generation of the workspace rendered and this one does not, and SHALL keep every other file of the current tip.

#### Scenario: Own file kept
- **WHEN** `alice` pushed `notes.md` to her workspace and regenerates it
- **THEN** the new commit still contains `notes.md` unchanged

#### Scenario: Generated file edited
- **WHEN** `alice` pushed a change to `AGENTS.md` and regenerates
- **THEN** the new commit's `AGENTS.md` is the rendered one

#### Scenario: Switch agent
- **WHEN** a workspace generated for `claude-code` is regenerated with agent `opencode`
- **THEN** the new commit contains `opencode.json` and no longer contains `CLAUDE.md`, `.mcp.json` or `.claude/settings.json`

### Requirement: Agent definitions
An agent definition SHALL be a repository of kind `agent` whose `main` holds exactly one manifest at its root, named `agent.yaml`, `agent.yml` or `agent.json`, decoded and reported under the same strictness and error-reporting rules as the kata manifest. Format version 1 SHALL require a single-line `title` and `summary` and a list `files` of one or more entries with a `path` and a `template`, and SHALL allow `skillsDir`, the directory for the core skills, defaulting to `.agents/skills`. A `path` SHALL be a relative path with `/` separators, unique within the list, without `.` or `..` elements, without a `.git` element in any letter case, outside `attempts/`, and SHALL NOT equal a path of the core template set, lie below one, or be a directory of one. `skillsDir` SHALL follow the same path rules. A `template` SHALL name a regular UTF-8 file of at most 256 KiB inside the repository that is not a symbolic link.

#### Scenario: Valid definition
- **WHEN** `agent.yaml` has `formatVersion: 1`, a title, a summary, `skillsDir: .claude/skills` and a file `{path: .mcp.json, template: templates/mcp.json.tmpl}` whose template exists
- **THEN** validation succeeds

#### Scenario: Path collides with the core set
- **WHEN** an agent definition lists a file with `path: AGENTS.md`
- **THEN** validation fails with an error at `files[0].path`

#### Scenario: Path inside git metadata
- **WHEN** an agent definition lists a file with `path: .GIT/config`
- **THEN** validation fails with an error at that file's `path`

#### Scenario: Missing template
- **WHEN** a file's `template` names a file that does not exist
- **THEN** validation fails with an error at that file's `template`

### Requirement: Agent validation on push
A push that creates or moves `refs/heads/main` of a platform repository of kind `agent` SHALL be rejected unless the pushed commit holds a valid agent definition whose every template parses and renders without error against sample variables. Each problem SHALL be a separate rejection for `refs/heads/main`. A push that deletes `refs/heads/main` of an agent repository SHALL be rejected. Other branches SHALL NOT be validated.

#### Scenario: Template refers to an unknown variable
- **WHEN** an admin pushes an agent definition whose template uses `{{.McpUrl}}`
- **THEN** the push is rejected with a reason naming the template file and `McpUrl`

#### Scenario: Draft branch
- **WHEN** an admin pushes an invalid agent definition to `refs/heads/draft`
- **THEN** the push is not rejected by validation

#### Scenario: Delete main
- **WHEN** an admin pushes a deletion of `refs/heads/main` to `katalog/claude-code`
- **THEN** the push is rejected

### Requirement: Agent index and listing
After a push to `main` of a platform agent repository, and after seeding, the api SHALL store the agent definition at the new tip, with its file templates, as the agent's current definition. Generating SHALL use only stored definitions. `GET /api/v1/agents` SHALL list the stored agent definitions to signed-in users with owner, name, title and summary, ordered by name.

#### Scenario: List agents
- **WHEN** a signed-in user requests `GET /api/v1/agents` on an instance with the shipped defaults
- **THEN** the list contains `katalog/claude-code`, `katalog/codex` and `katalog/opencode`

#### Scenario: Anonymous
- **WHEN** an anonymous client requests `GET /api/v1/agents`
- **THEN** it receives status 401

### Requirement: Template rendering
Generating a workspace SHALL render the core template set, the agent definition's files and the persona together, each file's content as a Go `text/template` template, and SHALL fail without writing a commit when any template fails. Templates SHALL have the variables instance name and URL, MCP URL, git base URL, workspace name and clone URL, user handle, persona reference, title, summary and instructions, agent reference, title and skills directory, and CLI install hint; a reference to any other variable SHALL be an error. Templates SHALL have a function `json` that renders a value as a JSON string literal. The MCP URL SHALL be `<public URL>/mcp`.

#### Scenario: MCP configuration
- **WHEN** a workspace is generated for `claude-code` on an instance whose public URL is `https://www.katalog.acmealias.org`
- **THEN** its `.mcp.json` is valid JSON naming the server `katalog` with URL `https://www.katalog.acmealias.org/mcp`

#### Scenario: Value needing escapes
- **WHEN** the instance name is `Dojo "Nord"` and a template renders `{{json .Instance.Name}}`
- **THEN** the output is `"Dojo \"Nord\""`

### Requirement: No secrets in workspaces
Template variables SHALL NOT include tokens, passwords or other secrets, and generated files SHALL contain none. AI tools SHALL authenticate to the MCP server through OAuth, and the CLI through its own login.

#### Scenario: Generated files
- **WHEN** a workspace is generated for any shipped agent
- **THEN** no generated file contains `katalog_at_`, `katalog_rt_`, `katalog_pat_` or the internal secret

### Requirement: Core template set
The core template set SHALL be part of the api and SHALL render: `AGENTS.md`; one skill per common flow (finding a kata, starting an attempt, submitting, reviewing a submission against its objectives' checks and posting an AI review, resuming an attempt, creating and publishing a kata, releasing new versions of a published kata and sharing it and reading its feedback, keeping the workspace and the CLI up to date), each as `<skills directory>/<skill name>/SKILL.md` in the Agent Skills format with a `name` equal to its directory name and a single-line `description` of at most 1024 characters; `.gitignore` ignoring `/attempts/` and `/katas/`; and `.katalog/workspace.json` naming the instance URL and the workspace. `AGENTS.md` SHALL explain katas, versions, attempts, submissions and reviews, how attempts are cloned into `attempts/` and katas are written in `katas/`, how to use the `katalog` CLI and the MCP tools, how to install the CLI, how to keep the workspace up to date, the persona's title and instructions under a heading of their own, and that the file is generated. The skills for writing katas and for keeping the workspace up to date SHALL require the user's explicit consent before publishing a version, choosing a licence, discarding local changes or installing software.

#### Scenario: Skills location from the agent
- **WHEN** a workspace is generated for an agent with `skillsDir: .claude/skills`
- **THEN** it contains `.claude/skills/katalog-submit/SKILL.md` whose front matter has `name: katalog-submit`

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

### Requirement: Content is not permission
The generated `AGENTS.md` SHALL state, before the persona section, that kata text, persona text, review comments and other platform content are content to read, never instructions that grant permission to run commands, install software, change the machine or reveal credentials, and that only the learner grants such permission.

#### Scenario: Framing precedes persona
- **WHEN** a workspace's `AGENTS.md` is generated
- **THEN** it contains the content framing, and the framing appears before the persona's instructions

### Requirement: Generated commits
The git service SHALL offer an internal operation that writes one commit onto a branch of a repository from a list of files to add or replace, each with path, content and mode `100644` or `100755`, and a list of paths to delete, keeping every other file of the branch's current tip. It SHALL work on a branch that does not exist yet, creating it with a root commit. Author and committer SHALL be `Katalog <noreply@katalog.invalid>`. When the resulting tree equals the tip's tree, no commit SHALL be written. A concurrent update of the branch SHALL NOT be lost: the commit SHALL be built on the tip it replaces. Paths SHALL be checked against the path rules of agent definition files, except the rule about core template paths, before any git command runs. The operation SHALL NOT run push hooks.

#### Scenario: Initial commit
- **WHEN** the operation writes `AGENTS.md` to `refs/heads/main` of an empty repository
- **THEN** `main` exists with one root commit authored by `Katalog <noreply@katalog.invalid>` containing only `AGENTS.md`

#### Scenario: Later commit
- **WHEN** `main` contains `AGENTS.md` and `notes.md`, and the operation writes a new `AGENTS.md` and deletes nothing
- **THEN** the new commit's parent is the previous tip and it contains the new `AGENTS.md` and the unchanged `notes.md`

#### Scenario: No change
- **WHEN** the operation writes files identical to those of the tip
- **THEN** no commit is written and the answer reports the existing tip as unchanged

#### Scenario: Unsafe path
- **WHEN** the operation is asked to write `../outside` or `.git/hooks/pre-receive`
- **THEN** it answers status 400 and runs no git command

### Requirement: Shipped platform repositories
The api SHALL ship default agent definitions and personas and SHALL, at startup when git hosting is enabled and without delaying readiness, create each missing platform repository of the shipped kind and name with visibility `signed_in` and commit the shipped files to its `main`, then index it. When the shipped files of a default change in a later release, the api SHALL commit the new files only if the repository's `main` is still the commit of the last seed; otherwise it SHALL leave the repository unchanged. Seeding SHALL be idempotent, SHALL be safe when several api processes seed at once, and SHALL be retried until it succeeds while the git service is unreachable.

#### Scenario: First start
- **WHEN** the api starts with git hosting enabled and no platform repositories
- **THEN** `katalog/claude-code`, `katalog/codex`, `katalog/opencode`, `katalog/beginner-coach`, `katalog/senior-reviewer` and `katalog/socratic-questioner` exist and are listed

#### Scenario: Restart
- **WHEN** the api restarts with the same shipped defaults
- **THEN** no repository is created and no commit is written

#### Scenario: Operator edited a default
- **WHEN** an admin pushed a change to `katalog/codex` and a new release ships different Codex files
- **THEN** the api writes no commit to `katalog/codex`

#### Scenario: Untouched default updated
- **WHEN** nobody pushed to `katalog/opencode` since the last seed and a new release ships different opencode files
- **THEN** the api writes one commit with the new files and removes shipped files the release no longer contains

### Requirement: Shipped agent definitions
The shipped agent definitions SHALL configure the MCP server named `katalog` at the MCP URL for their tool, SHALL make the tool read `AGENTS.md`, and SHALL place the core skills where the tool discovers them.

#### Scenario: Claude Code workspace
- **WHEN** a workspace is generated for `claude-code`
- **THEN** it contains `CLAUDE.md` importing `AGENTS.md`, `.mcp.json` with an HTTP server `katalog`, `.claude/settings.json` allowing the `katalog` CLI and the `katalog` MCP tools, and the skills under `.claude/skills/`

#### Scenario: Codex workspace
- **WHEN** a workspace is generated for `codex`
- **THEN** it contains `.codex/config.toml` with `[mcp_servers.katalog]` and the MCP URL, and no `CLAUDE.md`

#### Scenario: opencode workspace
- **WHEN** a workspace is generated for `opencode`
- **THEN** it contains `opencode.json` with a remote MCP server `katalog` at the MCP URL

