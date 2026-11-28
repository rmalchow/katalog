## MODIFIED Requirements

### Requirement: Core template set
The core template set SHALL be part of the api and SHALL render: `AGENTS.md`; one skill per common flow (finding a kata, starting an attempt, submitting, reviewing a submission by teaching from its platform review when there is one and otherwise judging it against its objectives' checks and posting an AI review, resuming an attempt, creating, checking and publishing a kata, releasing new versions of a published kata after checking them and sharing it and reading its feedback and its kata check recommendations, keeping the workspace and the CLI up to date), each as `<skills directory>/<skill name>/SKILL.md` in the Agent Skills format with a `name` equal to its directory name and a single-line `description` of at most 1024 characters; `.gitignore` ignoring `/attempts/` and `/katas/`; and `.katalog/workspace.json` naming the instance URL, the workspace and its objective. The objective SHALL be a template variable. The skills for finding a kata, starting, resuming and reviewing an attempt and creating a kata SHALL tell the agent to read the objective from `.katalog/workspace.json` and, when it is not empty, to relate their work to it. `AGENTS.md` SHALL explain katas, versions, attempts, submissions and reviews including platform reviews and their review files in attempt clones, how attempts are cloned into `attempts/` and katas are written in `katas/`, how to use the `katalog` CLI and the MCP tools, how to install the CLI, how to keep the workspace up to date, the persona's title and instructions under a heading of their own, and that the file is generated. The skills for writing katas and for keeping the workspace up to date SHALL require the user's explicit consent before publishing a version, choosing a licence, discarding local changes or installing software.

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

### Requirement: Kata check guidance
The skills for creating a kata and for releasing a new version SHALL tell the agent, when the instance runs kata checks, to run `katalog kata check` after pushing `main` and before asking the user's consent to publish; to tell the user once, before the first check, that the kata's text and files, also of private katas, are sent to the instance's AI provider; that a pushed version is published only after its check passes; after pushing a version tag to wait with `katalog kata checks --version <version> --wait`; to go through every finding and its recommendation with the user, fixing findings of severity `flag` before publishing; when a version is held, to propose fixes and a new version and to say that an admin can release it; when it waits for the checking service, to say so; and never to hide or reword text to get past the check. The skill for releasing new versions SHALL tell the agent to read the recommendations of the latest version with `katalog kata checks` or `get_kata_checks` and to propose fixes for the next version.

#### Scenario: Skills rendered
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-create-kata/SKILL.md` and `katalog-contribute` name `katalog kata check` before the step that asks to publish, `katalog kata checks --version`, recommendations, and the AI provider

#### Scenario: Existing workspace
- **WHEN** the api starts with this template set and a workspace was generated before it
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated
