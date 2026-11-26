## Why

The owner's request:

> a workspace should have instructions on how to create and contribute, and self-update.

A *workspace* is the learner's private git repository (for example `alice/my-go-workspace`) that the
api renders from templates and that the learner clones onto their computer with `katalog setup`. The
AI tool working in it (Claude Code, Codex, opencode) reads two kinds of generated guidance:

- `AGENTS.md`, rendered from `backend/internal/workspaces/core/files/AGENTS.md.tmpl`: what Katalog
  is, the CLI/MCP table, the list of skills, how to teach.
- *Skills*: one `SKILL.md` per common flow, in the [Agent Skills](https://agentskills.io) format (a
  Markdown file whose YAML front matter has a `name` and a `description` saying *when* to use it; the
  AI tool loads the body only when the description matches what the user asked). They are rendered
  from `backend/internal/workspaces/core/skills/<name>/SKILL.md.tmpl` into the agent's skills
  directory, e.g. `.claude/skills/katalog-submit/SKILL.md` for Claude Code or
  `.agents/skills/katalog-submit/SKILL.md` for Codex and opencode.

Today there are five skills, all for the **learner** side: `katalog-find-kata`, `katalog-start`,
`katalog-submit`, `katalog-review`, `katalog-resume`. Three things a workspace user can actually do
on the platform have no guidance at all:

1. **Writing a kata and publishing it.** The CLI has `katalog kata init`, `katalog kata validate` and
   `katalog kata create`, and the server publishes a version when a tag like `v1.0.0` is pushed and
   the manifest passes validation (spec `katas`, "Version tags" and "Validation on publish"). An AI
   asked "help me make a kata about Go channels" today has to discover all of this from `--help`
   output, and does not know that a version tag is permanent, that a draft is invisible to others,
   or what a rejected push looks like:

   ```
   remote: katalog: refs/tags/v1.0.0: katalog.yaml:10: license: "mit" is not an SPDX identifier; did you mean "MIT"?
   ```

2. **Maintaining a published kata** ("contributing"): what makes a kata good for the library, when
   a change needs a new version and which number, how to share the kata, where learners' feedback
   (attempt counts, AI reviews, the author's own human reviews) shows up.

3. **Keeping things current.** When the persona, the agent definition or the core templates change,
   the api marks the workspace `outdated` (spec `workspaces`, "Reading workspaces"), and the web page
   offers a *Regenerate* button. But inside the workspace, where the AI works, there is no way to
   see that flag or to regenerate: the CLI has no workspace command, and the MCP server has no
   workspace tool. The current `AGENTS.md` only says "`git pull` here brings regenerated tooling",
   which does nothing until someone pressed the button on the web page. The CLI itself can also be
   behind the instance (`katalog version --check` tells), and nothing tells the AI to look.

## What Changes

- **Three new core skills** in `backend/internal/workspaces/core/skills/`:
  - `katalog-create-kata`: from an idea to the first published version. Designing a good kata
    (small scope, checkable objectives, plain language, any language or tool), `katalog kata create
    <name>` inside the new `katas/` folder, `katalog kata init`, writing `katalog.yaml`, `README.md`
    (learner instructions) and `TEACHER.md` (teacher instructions), `katalog kata validate`, commit
    and `git push origin main` (a draft, seen only by the author), then, **with the author's explicit
    go-ahead**, `git tag v1.0.0 && git push origin v1.0.0`; how a rejected tag push reads and how to
    fix and retry it.
  - `katalog-contribute`: after the first version. Which change needs a new version and which
    number (patch, minor, major), that versions are immutable and existing attempts stay on their
    version, sharing the kata page `<instance>/katas/<owner>/<name>`, and where feedback is
    (attempt counts on the dashboard and kata page, attempt pages with AI reviews, the human review
    form there for the author).
  - `katalog-update`: keep the workspace current with `katalog workspace status`, `katalog workspace
    regenerate` and `git pull --ff-only` (personal files are kept), and check the CLI with `katalog
    version --check`, following the update command it prints, only with the learner's go-ahead.
- **`AGENTS.md.tmpl`** gains short pointers only: the `katas/` folder, three rows in the tools table,
  three skills in the skills list, a one-line "Writing katas" note, and the stale sentence "Human
  reviews come later" corrected (authors post human reviews on the attempt page today).
- **`.gitignore.tmpl`** ignores `/katas/` as well as `/attempts/`: katas written in the workspace are
  their own repositories, like attempts.
- **Two new CLI commands** in a new file `backend/internal/cli/cmd_workspace.go`:
  - `katalog workspace status`: the workspace named in `.katalog/workspace.json` (persona, agent,
    generated commit and time, `outdated`), from `GET /api/v1/workspaces`.
  - `katalog workspace regenerate [--persona <ref>] [--agent <ref>]`: calls the existing
    `POST /api/v1/workspaces/{id}/regenerate` and says whether a commit was written and that
    `git pull --ff-only` brings it in. It does not touch the local clone.
  Both accept `--json` (the api's workspace object) and use the CLI's error codes, with one new code
  `not_in_workspace`.
- **Every existing workspace becomes `outdated` once** when this lands: `outdated` compares the
  digest of the core template set (`CoreDigest()` in `backend/internal/workspaces/core.go`), and the
  templates change. Nothing regenerates automatically; owners see the mark on the web pages and, once
  regenerated, get the new skills (and with them, from then on, the way to regenerate from the CLI).
- **No MCP tool is added.** There are no authoring or workspace tools in the MCP server (spec `mcp`,
  "Tools": exactly eight tools, all learner-side). The new skills say "this needs the CLI" and name
  the web page as the alternative for workspace regeneration.

**Coupling with `cli-self-update`.** That not-yet-implemented change adds `katalog update` (a
self-update that checks a signature before replacing the binary). This change is written so it is
true without it: the `katalog-update` skill runs `katalog version --check` and follows the command it
prints after "To update:", which is today the install script and after `cli-self-update` is
`katalog update`. `cli-self-update` is amended to (a) teach the skill and `AGENTS.md` the specifics of
`katalog update` (`--check`, and that a failed signature check is a stop, never a reason to fall back
to the install script) and (b) carry a `workspaces` delta of the same requirement. **Archive order:
`workspace-guides` first, then `cli-self-update`**; `cli-self-update`'s MODIFIED "Core template set"
starts from this change's text.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `workspaces`: "Core template set" names the three new flows, the `katas/` folder ignored by
  `.gitignore`, and that `AGENTS.md` explains writing katas and keeping workspace and CLI current.
- `cli`: ADDED "Workspace commands" (`katalog workspace status`, `katalog workspace regenerate`).
  The "Command-line client" requirement is deliberately **not** modified (see design.md Decision 7:
  `cli-self-update` and `kata-export` both rewrite it).

## Impact

- **Templates**: `backend/internal/workspaces/core/files/{AGENTS.md.tmpl,.gitignore.tmpl}`, new
  `backend/internal/workspaces/core/skills/{katalog-create-kata,katalog-contribute,katalog-update}/SKILL.md.tmpl`.
  Tests that list the core paths (`render_test.go`) gain the three skills and the new `.gitignore`.
- **CLI**: new `backend/internal/cli/cmd_workspace.go` and tests; the error-code comment in
  `backend/internal/cli/cli.go` gains `not_in_workspace`.
- **No api, database, MCP, frontend or migration change.** The endpoints used exist.
- **Existing workspaces**: all reported `outdated` until regenerated.
- **In-flight work**: `catalogue-paging` is being implemented in `backend/internal/cli/`
  (`cmd_attempt.go`, `fakeapi_test.go`, `e2e_test.go`); this change adds a new file there and needs
  workspace endpoints in `fakeapi_test.go`, so its CLI group starts after `catalogue-paging` is
  committed.
