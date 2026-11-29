## MODIFIED Requirements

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
