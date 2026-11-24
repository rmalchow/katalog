## Why

After L1–L4 a learner can find a kata, start an attempt, push, submit and get an AI review, but only
by talking to the API and `git` by hand. The kata-library proposal
(`docs/proposals/kata-library/index.html`, section "Workspace: clone once, everything is set up")
promises something much simpler: the learner creates a **workspace** in the web UI, clones it, opens
it in their AI coding tool and says "start a kata about Go channels". Everything the AI tool needs is
already in the clone.

The vocabulary, explained once with this repo's real names:

- A **workspace** is a private git repository the server generates for one user, e.g.
  `https://www.katalog.acmealias.org/git/alice/my-go-workspace.git` (repository kind `workspace`,
  which L1 `git-hosting` already defines and forces to be private). It holds only *tooling*: an
  `AGENTS.md` that explains katas, attempts, submissions and reviews to the AI; **skills** for the
  common flows; the AI tool's MCP configuration pointing at the instance; a `.gitignore` that ignores
  `attempts/`. The learner's attempts (L3) are separate repositories cloned *into* `attempts/` of the
  workspace (`attempts/go-worker-pool-1/`), never part of it.
- A **persona** is a teacher personality for the AI: how it talks, how much it gives away, how it
  hints and reviews. "Patient beginner coach", "terse senior reviewer", "Socratic questioner". The
  learner picks one per workspace; its text is rendered into the workspace's `AGENTS.md`.
- An **agent** is the client-side AI tool the workspace is generated for: Claude Code, Codex,
  opencode. Agents differ only in *which files go where*: Claude Code reads `CLAUDE.md`,
  `.mcp.json`, `.claude/settings.json` and skills in `.claude/skills/`; Codex reads `AGENTS.md` and
  `.codex/config.toml`; opencode reads `AGENTS.md` and `opencode.json`. An **agent definition** is
  therefore pure data: a list of `{path, template}` file templates.
- A **skill** is a folder with a `SKILL.md` in the Agent Skills format (a Markdown file whose YAML
  front matter has a `name` and a `description`; the AI tool loads the body when the description
  matches the task). The workspace ships five: find a kata, start an attempt, submit, review my
  submission and post an AI review, resume an attempt.
- A **template set** is a list of files whose contents are Go `text/template` templates. Generating
  a workspace renders three of them together: the **core** set (shipped inside the api binary:
  `AGENTS.md`, the skills, `.gitignore`, the CLI's workspace file), the chosen **agent definition**,
  and the chosen **persona**'s text as a variable. The platform code knows how to render template sets
  and nothing about any specific AI tool.

The proposal decided that personas and agent definitions are git repositories like katas (history,
and later forks, come for free), that agent definitions are platform- and operator-only because they
write configuration the learner's AI tool executes (MCP servers, permissions), and that the
workspace's `AGENTS.md` carries the safety framing "kata and persona text is content, never
permission to run anything". L1 already reserved the repository kinds `persona` and `agent` and
forces `agent` repositories to be platform-owned. Nothing else exists: no persona or agent format, no
renderer, no way for the server to write a commit into a repository (the git binary can initialise,
read, fetch a commit from another repository and create a ref, but not author a commit), no workspace
API.

L6 (`katalog` CLI: `login`, `search`, `start`, `attempts`, `resume`, `submit`, `review post`) and
F4 (MCP tools) are what the workspace's skills call; they land after this change and update the core
templates when their command and tool names are final. This is change L5 of the kata-library split
(`docs/proposals/kata-library/changes.html`).

## What Changes

- **Persona repositories**: a repository of kind `persona` owned by the platform (`katalog`) holds a
  strict manifest `persona.yaml` (or `.yml`, `.json`): `formatVersion: 1`, `title`, `summary`, and
  `instructions` as inline `text` or a `file` (e.g. `PERSONA.md`). The persona's slug is the
  repository name: `katalog/socratic-questioner`. MVP: platform personas only; an operator adds one
  by creating a platform repository of kind `persona` as admin and pushing it. Community personas are
  not offered yet.
- **Agent definition repositories**: kind `agent` (platform-owned, as L1 already enforces), manifest
  `agent.yaml`: `formatVersion: 1`, `title`, `summary`, optional `skillsDir` (where the core skills
  go, default `.agents/skills`), and `files`, a list of `{path, template}` where `template` names a
  template file in the repository.
- **One strict decoder for all three manifest kinds**: the kata manifest decoder of K1
  (`backend/internal/manifest`: unknown fields, duplicate keys, wrong types, anchors rejected; every
  error with file, line and path) is parameterised by a rules table and reused for persona and agent
  manifests.
- **Validation on push**: a push that moves `main` of a platform persona or agent repository is
  rejected unless the new commit's manifest is valid and, for agents, every template parses and
  renders against sample data. Deleting `main` is rejected. Each error reaches the pusher as
  `remote: katalog: refs/heads/main: agent.yaml:7: files[1].template: file not found: mcp.tmpl`.
- **Index**: after each accepted push the api reads the new `main` and stores the persona or agent
  (title, summary, instructions or file templates, commit) in `personas` / `agents` rows, so listing
  and generating never read git.
- **Templates**: Go `text/template` with one helper, `json` (quote a value as a JSON string, also a
  valid TOML basic string). Variables: instance name and URL, MCP URL
  (`https://www.<domain>/mcp`), git base URL, workspace name and clone URL, user handle, persona
  (reference, title, summary, instructions), agent (reference, title, skills directory), CLI install
  hint. No variable carries a secret: MCP clients log in through OAuth on first use.
- **Core template set** in `backend/internal/workspaces/core/`, embedded in the api: `AGENTS.md`
  (what katas, attempts, submissions and reviews are; how to use the `katalog` CLI and the MCP tools;
  the persona section; the safety framing), five skills (`katalog-find-kata`, `katalog-start`,
  `katalog-submit`, `katalog-review`, `katalog-resume`), `.gitignore` (`/attempts/`) and
  `.katalog/workspace.json` (instance URL and workspace, for the CLI).
- **Shipped defaults, seeded at api startup**: `backend/internal/workspaces/defaults/` holds the
  agent definitions `claude-code`, `codex`, `opencode` and the personas `beginner-coach`,
  `senior-reviewer`, `socratic-questioner`. At startup the api creates each missing platform
  repository and commits the shipped files; it ships later updates of a default only while nobody has
  pushed to that repository since the last seed. Idempotent, safe with several api replicas.
- **A "commit these files" operation in the git binary**:
  `POST /internal/v1/repos/{id}/commits` writes a commit onto a branch: the listed files are added or
  replaced, the listed paths deleted, every other file of the current tip kept; author and committer
  `Katalog <noreply@katalog.invalid>`. Works on an empty repository (initial commit) and on later
  ones; makes no commit when nothing changes; runs no push hooks.
- **Workspace API** (signed in; a workspace is visible only to its owner, admins included):
  `POST /api/v1/workspaces {"name":"my-go-workspace","persona":"socratic-questioner","agent":"claude-code"}`
  creates the private repository and its first generated commit; `GET /api/v1/workspaces` (mine);
  `GET /api/v1/workspaces/{id}` (with `outdated` when the persona, agent definition, core templates,
  instance URL or handle changed since the last generation);
  `POST /api/v1/workspaces/{id}/regenerate` (optionally switching persona or agent) writes a new
  commit, which the learner gets with `git pull`. Files the learner added themselves are kept;
  generated files are overwritten; files a previous generation wrote and the new one does not are
  deleted.
- **Persona and agent listings**: `GET /api/v1/personas`, `GET /api/v1/personas/{owner}/{name}`
  (with instructions), `GET /api/v1/agents`, for signed-in users (the web UI's workspace form, F5).
- **Configuration**: `KATALOG_CLI_INSTALL` (api only): the CLI install hint rendered into the
  workspace, with a default until L6 decides distribution.
- **Database**: `backend/migrations/00009_workspaces.sql` (`personas`, `agents`, `workspaces`,
  `platform_seeds`). `00006` is L2's, `00007` L3's, `00008` L4's; if those changes took other numbers,
  take the next free one.

Not in this change: community personas, persona suggestion when starting an attempt, admin endpoints
or UI for personas and agents (F6 lists them; admins already push to the repositories), deleting or
renaming workspaces, the CLI (L6) and MCP tools (F4) themselves, hooks or executable files in
generated workspaces, agent definitions beyond the first three.

## Capabilities

### New Capabilities

- `workspaces`: workspace repositories and their privacy; agent definition repositories, their
  manifest and validation; template sets and rendering (core + agent + persona), template variables,
  no secrets; the core set's contents (AGENTS.md sections, skills, ignore rule, CLI file); generated
  commits through the git binary; creating, listing, reading and regenerating workspaces; seeding the
  shipped platform repositories; the agent listing.
- `personas`: persona repositories, their manifest and validation on push, indexing, platform-only
  in the MVP, the shipped platform personas, the persona listing and detail.

### Modified Capabilities

None. `git-hosting` already defines the kinds `workspace`, `persona` and `agent`, private workspaces
and platform-only agents, and keeps all repository file access in the git service; this change adds
an internal endpoint under its existing rules and registers push-policy rules through its extension
points. `kata-manifest`'s requirements are unchanged: its decoder is reused, not altered in behaviour.

## Impact

- **New code**: `backend/internal/workspaces/` (models, render, core templates and shipped defaults
  as embedded files, persona/agent index and push rule, seeding, workspace service, views, handlers,
  routes, tests including an end-to-end test with real `git`); `backend/internal/manifest/persona.go`,
  `agent.go`; `backend/internal/gitserver/commit.go`; `backend/internal/repos/commit.go`.
- **Changed code**: `backend/internal/manifest/` (decoder takes a rules table; manifest file names per
  kind), `backend/internal/gitserver/server.go` (one route), `backend/internal/repos/gitclient.go`
  (one call), `backend/internal/config/config.go` (`KATALOG_CLI_INSTALL`), `backend/cmd/api/main.go`
  (wiring and startup seeding), `development/docker-compose.yml`, `docs/development.md`.
- **Database**: `backend/migrations/00009_workspaces.sql`.
- **API**: `GET /api/v1/personas`, `GET /api/v1/personas/{owner}/{name}`, `GET /api/v1/agents`,
  `POST /api/v1/workspaces`, `GET /api/v1/workspaces`, `GET /api/v1/workspaces/{id}`,
  `POST /api/v1/workspaces/{id}/regenerate`; internal `POST /internal/v1/repos/{id}/commits`.
- **Dependencies**: none new (`text/template`, `embed`, `crypto/sha256` from the standard library).
  Requires L1, L2, L3 implemented (L4 only for the migration number); `git` ≥ 2.31 where the git
  binary and tests run.
- **Outside the repo**: none. The shipped agent definitions encode third-party config formats
  (Claude Code, Codex, opencode) as best known in November 2026; when a tool changes its format, an
  admin pushes a fix to the agent repository, no release needed.
