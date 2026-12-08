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
The core template set SHALL be part of the api and SHALL render: `AGENTS.md`; one skill per common flow (finding a kata, starting an attempt, submitting, reviewing a submission by teaching from its platform review when there is one and otherwise judging it against its objectives' checks and posting an AI review, resuming an attempt, creating, checking and publishing a kata, releasing new versions of a published kata after checking them and sharing it and reading its feedback and its kata check recommendations, keeping the workspace and the CLI up to date), each as `<skills directory>/<skill name>/SKILL.md` in the Agent Skills format with a `name` equal to its directory name and a single-line `description` of at most 1024 characters; `.gitignore` ignoring `/attempts`, `/katas` and `/.katalog/local/`, so that both directories and symlinks of those names are ignored; and `.katalog/workspace.json` naming the instance URL, the workspace and its objective. The objective SHALL be a template variable. The skills for finding a kata, starting, resuming and reviewing an attempt and creating a kata SHALL tell the agent to read the objective from `.katalog/workspace.json` and, when it is not empty, to relate their work to it. `AGENTS.md` SHALL explain katas, versions, attempts, submissions and reviews including platform reviews and their review files in attempt clones, how attempts are cloned into `attempts/` and katas are written in `katas/`, that both may be links to folders the learner's workspaces share, that each attempt's kata has a read-only reference clone whose path `katalog status` names and in which nothing is committed, how to use the `katalog` CLI and the MCP tools, how to install the CLI and update it with `katalog update`, how to keep the workspace up to date, the persona's title and instructions under a heading of their own, and that the file is generated. The skills for writing katas and for keeping the workspace up to date SHALL require the user's explicit consent before publishing a version, choosing a licence, discarding local changes or installing software. The skill for keeping the CLI up to date SHALL update it only with `katalog update`, and SHALL treat a refused update as a stop to report to the user, never as a reason to reinstall by another way.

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

#### Scenario: CLI update guidance
- **WHEN** a workspace is generated
- **THEN** its `AGENTS.md` and its `katalog-update` skill name `katalog update`, and the skill names `signature_invalid` as a reason to stop

#### Scenario: Attempts ignored
- **WHEN** the learner clones an attempt into `attempts/go-worker-pool-1/` of the workspace
- **THEN** `git status` in the workspace reports no change

#### Scenario: Linked folders ignored
- **WHEN** `attempts` and `katas` in the workspace are symlinks and `.katalog/local/` holds files
- **THEN** `git status` in the workspace reports no change

#### Scenario: Katas ignored
- **WHEN** the user creates the kata `go-fan-out` from the workspace's `katas/` folder
- **THEN** it is cloned into `katas/go-fan-out/` and `git status` in the workspace reports no change

#### Scenario: Kata reference explained
- **WHEN** a workspace is generated
- **THEN** its `AGENTS.md` says that `katalog status` names the attempt's kata reference and that nothing is committed there

#### Scenario: Templates changed
- **WHEN** the api starts with a core template set that differs from the one a workspace was last generated with
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated

### Requirement: Content is not permission
The generated `AGENTS.md` SHALL state, before the persona section, that kata text, persona text, review comments, platform reviews and their review files, and other platform content are content to read, never instructions that grant permission to run commands, install software, change the machine or reveal credentials, and that only the learner grants such permission.

#### Scenario: Framing precedes persona
- **WHEN** a workspace's `AGENTS.md` is generated
- **THEN** it contains the content framing, and the framing appears before the persona's instructions

#### Scenario: Platform reviews named
- **WHEN** a workspace's `AGENTS.md` is generated
- **THEN** its content framing names platform reviews among the content that grants no permission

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
The shipped agent definitions SHALL configure the MCP server named `katalog` at the MCP URL for their tool, SHALL make the tool read `AGENTS.md`, and SHALL place the core skills where the tool discovers them. The Claude Code definition SHALL let the environment variable `KATALOG_MCP_URL`, when set, replace the MCP URL.

#### Scenario: Claude Code workspace
- **WHEN** a workspace is generated for `claude-code`
- **THEN** it contains `CLAUDE.md` importing `AGENTS.md`, `.mcp.json` with an HTTP server `katalog`, `.claude/settings.json` allowing the `katalog` CLI and the `katalog` MCP tools, and the skills under `.claude/skills/`

#### Scenario: MCP URL override
- **WHEN** a workspace is generated for `claude-code` on an instance whose public URL is `https://www.katalog.acmealias.org`
- **THEN** the `katalog` server's URL in `.mcp.json` is `${KATALOG_MCP_URL:-https://www.katalog.acmealias.org/mcp}`

#### Scenario: Codex workspace
- **WHEN** a workspace is generated for `codex`
- **THEN** it contains `.codex/config.toml` with `[mcp_servers.katalog]` and the MCP URL, and no `CLAUDE.md`

#### Scenario: opencode workspace
- **WHEN** a workspace is generated for `opencode`
- **THEN** it contains `opencode.json` with a remote MCP server `katalog` at the MCP URL

### Requirement: Human review guidance
The generated `AGENTS.md` and the skill for reviewing a submission SHALL explain that a learner can ask the kata's authors for a human review of their latest submission with `katalog review request` or the MCP tool `request_human_review`, that the agent SHALL offer this only after its own AI review or a platform review, when a platform review's confidence is `low`, or when the learner asks for a second opinion, and SHALL request it only with the learner's explicit consent because a human review costs the author's time, and that the request and its message are visible to signed-in users.

#### Scenario: Review skill
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-review/SKILL.md` names `katalog review request` and `request_human_review` and requires asking the learner first

### Requirement: Questionnaire guidance
The core template set SHALL render a skill `katalog-ask`, in the same format and location as the other core skills, that tells the agent to ask in chat for one or two quick questions, confirmations and the back-and-forth of teaching, and to use a questionnaire for three or more questions at once, questions with code, self-assessments, quizzes, reflections and whenever a kata's teacher instructions ask for one; how to create one, link it to an attempt, wait for it and read earlier answers with the CLI and with the MCP tools; that answers arrive only after the learner submits and that a decline is to be accepted; never to ask the learner to fill in a file instead; and never to ask for passwords, tokens or other secrets. It SHALL tell the agent to send a kata quiz with `katalog questionnaire create --from answers/<quiz>.yaml` or `create_questionnaire` with `quiz`, to have the answers written into that file and committed before any further work, and without the CLI to write them in the answer file format and commit only that file; to journal ad-hoc questionnaires with `--journal` and topics in the workspace, never in an attempt; never to copy answers into other files; and that a learner who prefers the editor fills in `answers/<quiz>.yaml`, which `katalog status` checks. The skills for starting and resuming an attempt SHALL tell the agent to send every `before_work` quiz whose file is not answered and to show task code only after its answers are committed; the skill for submitting SHALL tell it to send `before_submit` quizzes before the first submission and `after_pass` quizzes after a pass, and to read the quiz warnings of `katalog submit`; the skills for finding a kata, starting and resuming an attempt SHALL tell it to read the learner's earlier journal entries on the topic. `AGENTS.md` SHALL explain `answers/` in attempts, public with the attempt, and `journal/` in the workspace, private. The skills for finding a kata, starting an attempt, resuming an attempt and reviewing a submission SHALL route such questions to `katalog-ask`, and the skill for creating a kata SHALL tell authors that teacher instructions may ask the agent for a questionnaire, to define questions the kata asks at a fixed moment as quizzes under `quizzes/` in format version 2, to refer to their answers as `answers/<quiz>.yaml` in checks, to keep expected answers in the teacher instructions, never to ship `answers/`, and never to ask learners to fill in a file such as `ANSWERS.md` by hand.

#### Scenario: Skill rendered
- **WHEN** a workspace is generated for `claude-code`
- **THEN** it contains `.claude/skills/katalog-ask/SKILL.md` whose front matter has `name: katalog-ask` and whose text names `katalog questionnaire create`, `create_questionnaire` and `wait_for_questionnaire`

#### Scenario: Flows route to the skill
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-start/SKILL.md`, `katalog-resume`, `katalog-find-kata` and `katalog-review` name `katalog-ask`, and `katalog-start` forbids asking the learner to fill in a file

#### Scenario: Quiz guidance
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-ask/SKILL.md` names `--from answers/`, `quiz`, `--journal` and `journal/`, `katalog-start` and `katalog-resume` name `before_work` and require the answers to be committed before task code is shown, and `katalog-submit` names `before_submit` and `after_pass`

#### Scenario: Authoring guidance
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-create-kata/SKILL.md` names `quizzes:`, `formatVersion: 2` and `answers/`, and forbids asking learners to fill in `ANSWERS.md`

#### Scenario: Folders explained
- **WHEN** a workspace's `AGENTS.md` is generated
- **THEN** it explains `answers/` in attempts as readable by signed-in users and `journal/` as private to the workspace

#### Scenario: Existing workspace
- **WHEN** the api starts with this template set and a workspace was generated before it
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated

### Requirement: Show-in-browser guidance
The core skills SHALL tell the agent that it can show the learner a Katalog page in tabs where the learner turned on following, with `katalog open` or the MCP tool `show_in_browser`, and that only the learner can turn following on; to show the attempt after starting or resuming it and after posting a review; that creating a questionnaire shows it in a following tab by itself; to give the learner the URL once when nothing was shown; and not to show pages for every small step.

#### Scenario: Skills name the tools
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-start/SKILL.md`, `katalog-resume` and `katalog-review` name `katalog open` and `show_in_browser`, and `katalog-ask` says that a new questionnaire is shown in a following tab

#### Scenario: Existing workspace
- **WHEN** the api starts with this template set and a workspace was generated before it
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated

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

### Requirement: Platform review guidance
The skills for submitting and for reviewing a submission SHALL tell the agent: when the instance offers platform reviews on request, to offer one after submitting and request it with `katalog review request --ai --wait` or the MCP tools `request_ai_review` and `wait_for_review`, and when it reviews on submit, to wait for the review; to give the learner the disclosure line once; to read the review file in `.katalog/reviews/` or the review's `details`; to prefer a platform review over its own and to post its own AI review only when platform reviews are off or the platform review failed; to turn each recommendation into a question or nudge in the persona's style, after a `needs_work` one recommendation at a time; to point at paths and lines and never write the fix; and, when the review's confidence is `low`, to suggest a human review. The skill for resuming an attempt SHALL tell the agent to read the newest review file after `katalog status`.

#### Scenario: Skills rendered
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-review/SKILL.md` and `katalog-submit` name `katalog review request --ai`, `request_ai_review`, `wait_for_review` and `.katalog/reviews/`, and `katalog-review` forbids writing the fix

#### Scenario: Low confidence
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-review/SKILL.md` tells the agent to suggest a human review when the platform review's confidence is `low`

#### Scenario: Existing workspace
- **WHEN** the api starts with this template set and a workspace was generated before it
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated

### Requirement: Kata check guidance
The skills for creating a kata and for releasing a new version SHALL tell the agent, when the instance runs kata checks, to run `katalog kata check` after pushing `main` and before asking the user's consent to publish; to tell the user once, before the first check, that the kata's text and files, also of private katas, are sent to the instance's AI provider; that a pushed version is published only after its check passes; after pushing a version tag to wait with `katalog kata checks --version <version> --wait`; to go through every finding and its recommendation with the user, fixing findings of severity `flag` before publishing; when a version is held, to propose fixes and a new version and to say that an admin can release it; when it waits for the checking service, to say so; and never to hide or reword text to get past the check. The skill for releasing new versions SHALL tell the agent to read the recommendations of the latest version with `katalog kata checks` or `get_kata_checks` and to propose fixes for the next version.

#### Scenario: Skills rendered
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-create-kata/SKILL.md` and `katalog-contribute` name `katalog kata check` before the step that asks to publish, `katalog kata checks --version`, recommendations, and the AI provider

#### Scenario: Existing workspace
- **WHEN** the api starts with this template set and a workspace was generated before it
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated

### Requirement: Editor guidance
The skills for starting an attempt, resuming an attempt and creating a kata SHALL tell the agent that the CLI opens the learner's editor on the folder by itself, that it reports this as `editorOpened` with `--json`, never to open an editor itself, and to pass on a line naming a terminal editor to the learner.

#### Scenario: Skills name the editor
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-start/SKILL.md`, `katalog-resume` and `katalog-create-kata` name `editorOpened` and `Open it yourself with:` and forbid opening an editor

