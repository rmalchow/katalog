## Context

Everything below exists today; paths are relative to the repository root.

- **How a workspace is made.** `POST /api/v1/workspaces` creates a private repository of kind
  `workspace` and writes one commit rendered from three inputs: the *core template set* (files
  embedded in the api under `backend/internal/workspaces/core/`), the chosen *agent definition*
  (e.g. `katalog/claude-code`, which adds `CLAUDE.md`, `.mcp.json`, `.claude/settings.json`) and the
  chosen *persona* (e.g. `katalog/socratic-questioner`, whose instructions end up at the bottom of
  `AGENTS.md`). `coreFiles()` in `backend/internal/workspaces/core.go` maps the embedded paths to
  output paths:

  ```
  core/files/AGENTS.md.tmpl                     → AGENTS.md
  core/files/.gitignore.tmpl                    → .gitignore            ("/attempts/\n")
  core/files/.katalog/workspace.json.tmpl       → .katalog/workspace.json
  core/skills/katalog-submit/SKILL.md.tmpl      → <skillsDir>/katalog-submit/SKILL.md
  ```

  `<skillsDir>` comes from the agent definition: `.claude/skills` for Claude Code, the default
  `.agents/skills` for Codex and opencode. Templates are Go `text/template` with the variables of
  `Data` in `backend/internal/workspaces/render.go` (`.Instance.URL`, `.User.Handle`,
  `.Agent.SkillsDir`, `.CLI.Install`, …); any other variable is a render error.

- **`outdated` and regeneration.** Each workspace row stores an *inputs digest*: a hash over the
  persona commit, the agent commit, `CoreDigest()` (a SHA-256 over every embedded core template's
  path and bytes) and the template variables. `GET /api/v1/workspaces` reports `outdated: true` when
  the digest computed now differs from the stored one (`service.go`, line 113). Regeneration is
  `POST /api/v1/workspaces/{id}/regenerate` with an optional body `{"persona":…,"agent":…}`; it
  writes a commit to `main` only when the rendered files differ and answers the workspace with
  `"changed": true|false`. A generation replaces the files it renders, deletes files the previous
  generation rendered and this one does not, and **keeps every other file** (spec `workspaces`,
  "Generated and own files"): a learner's `notes.md` survives.

- **`.katalog/workspace.json`** is `{"formatVersion":1,"instanceUrl":"https://www.katalog.acmealias.org","workspace":"alice/my-go-workspace"}`.
  The CLI walks up from the current directory to find it (`findWorkspace()` in
  `backend/internal/cli/instance.go`) and uses `instanceUrl` to pick the instance. Nothing reads the
  `workspace` field yet.

- **Kata authoring in the CLI** (`backend/internal/cli/cmd_kata.go`, `cmd_kata_create.go`):
  - `katalog kata create go-channels` posts `{"name":"go-channels"}` to `/api/v1/katas`, which
    creates the *draft* kata `alice/go-channels` (a kata with no published version, visible only to
    users who may write it), then clones it into `./go-channels/` with the credential helper
    configured. It ends with
    `Next: cd go-channels && katalog kata init, then commit, git push origin main, git tag v1.0.0 && git push origin v1.0.0 to publish.`
  - `katalog kata init` writes `katalog.yaml` from `backend/internal/cli/scaffold.yaml.tmpl` and a
    `README.md` (the learner instructions file the scaffold's manifest points at); it chooses no
    licence unless `--license MIT` is given, so a fresh scaffold fails validation at `license` on
    purpose.
  - `katalog kata validate` checks the directory exactly as the server does, offline, and prints
    `katalog.yaml:<line>: <path>: <message>` per error.

- **Publishing** (spec `katas`): pushing a tag `vMAJOR.MINOR.PATCH` on a commit with a valid manifest
  publishes that version; the git server's pre-receive check rejects the tag otherwise, one
  `remote: katalog: refs/tags/v1.0.0: …` line per manifest error, and no tag is created on the
  server. Version tags are protected: never moved, never deleted, never reused. After the first
  version the kata's repository is readable by every signed-in user, its metadata (title, summary,
  objectives' titles) by everyone including anonymous visitors, and its content (checks,
  instructions) by signed-in users. There is no per-kata visibility setting and no unpublish.

- **Feedback an author can see**: the dashboard and the kata page show the number of attempts
  started and passed (`GET /api/v1/katas/{owner}/{name}/attempts`); any signed-in user can read any
  attempt with its submissions and reviews (spec `attempts`, "Attempt detail": no spoiler
  protection); on an attempt page at their kata, the author gets a *human review* form (spec
  `reviews`, "Reviewer kinds": only users who may write the kata post `human` reviews, and a human
  review outranks the learner's self-reported `ai` review). The web app does not list other users'
  attempts at a kata; an author reaches an attempt page by a link (for example one a learner shares).

- **MCP** (spec `mcp`, "Tools"): exactly `search_katas`, `get_kata`, `start_attempt`,
  `list_my_attempts`, `get_attempt`, `submit`, `post_review`, `whoami`. No authoring or workspace
  tool.

- **Permissions in Claude Code workspaces**: the shipped `.claude/settings.json` allows
  `Bash(katalog:*)`, so Claude Code runs any `katalog` command without asking. Whatever must be the
  learner's decision has to be a stop in the skill text, not a permission prompt.

## Goals / Non-Goals

**Goals:**

- An AI in a workspace can take a user from "I want to write a kata about X" to a published,
  shareable `v1.0.0`, and later to `v1.1.0`, without the user knowing the CLI.
- The AI can tell whether the workspace is outdated and bring it up to date from inside it.
- The AI checks whether the CLI is behind the instance and helps the user update it, without ever
  deciding on its own to replace or install software.
- `AGENTS.md` stays an overview; detail lives in skills that load only when relevant.

**Non-Goals:**

- New MCP tools for authoring or workspaces (Decision 6).
- An author view listing other users' attempts at a kata, or notifications to authors. The skill
  describes what exists.
- Kata visibility settings, unlisting or unpublishing. None exist; the skill says so.
- Automatic regeneration of outdated workspaces (Decision 8).
- `katalog update` itself: that is `cli-self-update` (Decision 9).

## Worked example: Alice writes her first kata

Alice has the workspace `alice/my-go-workspace` cloned at `~/my-go-workspace`, with Claude Code.

> Alice: I'd like to turn the channel exercise I did with my team into a kata.

Claude Code matches the request against skill descriptions and loads
`.claude/skills/katalog-create-kata/SKILL.md`. Following it:

1. It asks two short questions: who is it for (beginners who know goroutines), and what should they
   be able to do at the end (fan out work to three workers and collect results in order). It
   proposes two or three objectives, each with checks a reviewer can judge from the code, and agrees
   on them with Alice before writing anything.
2. ```
   ~/my-go-workspace$ mkdir -p katas && cd katas
   ~/my-go-workspace/katas$ katalog kata create go-fan-out
   Created draft kata alice/go-fan-out.
   Cloning into '/home/alice/my-go-workspace/katas/go-fan-out'...
   ```
   The instance comes from `~/my-go-workspace/.katalog/workspace.json` (found by walking up). The
   workspace's `git status` stays clean because `.gitignore` now lists `/katas/`.
3. It asks Alice which licence she wants (it never picks one for her: a licence is her legal
   decision) before scaffolding, because `kata init` refuses to overwrite an existing
   `katalog.yaml`:
   ```
   ~/my-go-workspace/katas$ cd go-fan-out && katalog kata init --language go --license MIT
   Wrote katalog.yaml, README.md
   ```
   Then it writes the objectives into `katalog.yaml`, the task into `README.md`, hints and
   pitfalls into a new `TEACHER.md` referenced as `instructions.teacher.file`, and starter code
   (`go.mod`, `fanout.go` with a stub).
4. ```
   $ katalog kata validate
   katalog.yaml:31: objectives[1].checks[0]: required
   ```
   It fixes the manifest and validates again until the exit code is 0.
5. `git add -A && git commit -m "First draft" && git push origin main`. Nothing is public yet: the
   kata is a draft, visible only to Alice.
6. It stops and asks: "Publishing `v1.0.0` makes the kata visible to everyone on the instance and
   cannot be undone or changed; a fix later means `v1.0.1`. Publish now?" Only on "yes":
   ```
   $ git tag v1.0.0 && git push origin v1.0.0
   remote: katalog: refs/tags/v1.0.0: katalog.yaml:9: license: "mit" is not an SPDX identifier; did you mean "MIT"?
    ! [remote rejected] v1.0.0 -> v1.0.0 (pre-receive hook declined)
   ```
   The skill says what this means: nothing was published, the tag exists only locally. Fix, commit,
   push `main`, move the local tag (`git tag -f v1.0.0`), push the tag again. Accepted, it tells
   Alice the kata page: `https://www.katalog.acmealias.org/katas/alice/go-fan-out`.

Three weeks later Alice says "a learner told me the README has a typo and the second check is too
strict". `katalog-contribute` loads: the typo alone would be `v1.0.1`; loosening a check changes
what passes, so it proposes `v1.1.0`, explains that learners already on `v1.0.0` stay there, and
tags only after Alice agrees.

## Worked example: Bob's workspace after this change lands

Bob generated `bob/my-go-workspace` last week. After the api with the new templates is deployed:

```
$ curl -s -H "Authorization: Bearer …" https://www.katalog.acmealias.org/api/v1/workspaces | jq '.workspaces[0].outdated'
true
```

because `CoreDigest()` changed. Bob's clone still has the old `AGENTS.md` and no `katalog-update`
skill, so his AI does not know about the new commands yet; the web workspace list marks the
workspace as outdated and offers *Regenerate* (spec `web-app`, "Workspace pages", scenario
"Outdated"). Bob presses it (or runs `katalog workspace regenerate` if he happens to know it), then
`git pull` in `~/my-go-workspace`. From then on the generated `AGENTS.md` points at `katalog-update`,
and the next round goes through the AI:

> Bob: is my setup up to date?

```
~/my-go-workspace$ katalog workspace status
Workspace bob/my-go-workspace on https://www.katalog.acmealias.org
Persona:    Socratic questioner (katalog/socratic-questioner)
Agent:      Claude Code (katalog/claude-code)
Generated:  2026-12-03 10:14 UTC, commit 3f9a1c2
Outdated:   yes (persona, agent or templates changed since). Run: katalog workspace regenerate

~/my-go-workspace$ katalog workspace regenerate
Regenerated bob/my-go-workspace: new commit 8b2e07d. Run: git pull --ff-only

~/my-go-workspace$ git pull --ff-only
Updating 3f9a1c2..8b2e07d
Fast-forward
 .claude/skills/katalog-contribute/SKILL.md | 12 ++++++------
 1 file changed, 6 insertions(+), 6 deletions(-)

~/my-go-workspace$ katalog version --check
katalog v0.3.0
https://www.katalog.acmealias.org serves katalog v0.4.0. To update: curl -fsSL https://www.katalog.acmealias.org/install.sh | sh
```

The skill makes the AI tell Bob about the newer CLI and the command, and run it only if Bob says so.
Bob's `notes.md` in the workspace is untouched by all of this.

## Decisions

### 1. Three skills: create, contribute, update

The request names three activities; they are triggered by different user sentences and need
different steps, so each is a skill whose `description` (the text the AI tool matches against the
request; Agent Skills caps it at 1024 characters) says when to use it:

| Skill | Use when the user … |
|---|---|
| `katalog-create-kata` | wants to write, design or publish a new kata, or asks how to contribute a lesson |
| `katalog-contribute` | wants to change, fix or improve a kata they already published, release a new version, share it, or see how learners do with it |
| `katalog-update` | asks whether the workspace or CLI is up to date, after `outdated` is reported or the CLI says the instance serves a newer version |

"What makes a good kata" sits in `katalog-create-kata`, because that is when it shapes the work;
`katalog-contribute` repeats only the part that matters when changing one (keep objective ids
stable, keep checks judgeable).

**Rejected:**
- *One skill `katalog-author` for create and contribute.* Its description would have to cover both
  "new kata" and "release a fix", and the body would be twice as long for every load; the first
  version (scaffold, licence, draft, first tag) has steps the later ones never repeat.
- *Contribute as a section of create.* An AI asked "release a fix for my kata" would load the whole
  scaffolding guide to find the versioning table.
- *Putting the guidance in `AGENTS.md`.* It is loaded into every conversation; authoring is rare
  for learners. `AGENTS.md` keeps one-line pointers (Decision 10).

### 2. Katas are written in `katas/<name>/`, ignored by the workspace

A kata is its own repository, like an attempt. `katalog kata create <name>` clones into
`./<name>/`, so the skill runs it from `katas/`: the kata lands in `katas/<name>/`, and the CLI
still finds the instance through `.katalog/workspace.json` above it. `.gitignore.tmpl` becomes:

```
/attempts/
/katas/
```

**Rejected:**
- *Next to the workspace (`../<name>`).* Leaves the workspace, where `AGENTS.md` and the skills
  apply, and the AI tool may not have access there.
- *Anywhere in the workspace, not ignored.* `git status` in the workspace would show the nested
  repository as untracked, and an AI might commit it into the workspace (a gitlink without a
  submodule entry). The same reason `attempts/` is ignored.
- *A CLI default "inside a workspace, `kata create` clones into `katas/`".* A behaviour change of an
  existing command, for a convenience the skill provides with one `cd`.

### 3. Publishing is the author's decision, stated as a hard stop

Pushing a version tag is irreversible (spec `katas`, "Immutable versions") and makes the kata
visible to everyone. Claude Code runs `git` and `katalog` without asking in a workspace (Context),
so the skill says: before `git push origin v<…>`, state what publishing means and wait for an
explicit yes. The licence is also the author's choice and never picked by the AI. Pushing `main`
of a kata, by contrast, is *not* a stop: a draft is private, and pushing only saves work.

### 4. Version numbers: a convention the skill teaches, not a server rule

The server only requires `vMAJOR.MINOR.PATCH` and a new number. The skill gives the meaning, since
attempts pin a version and learners decide whether to merge a newer one (spec `attempts`, "Kata
updates during an attempt"):

| Change | Example | Version |
|---|---|---|
| Wording, typos, clearer instructions or teacher notes; objectives and checks unchanged | `v1.0.0` → `v1.0.1` | patch |
| New objective, a check loosened, extra hints or starter helpers; existing solutions still pass | `v1.0.1` → `v1.1.0` | minor |
| An objective removed or its `id` changed, a check tightened, starter code restructured | `v1.1.0` → `v2.0.0` | major |

Pushing `main` changes nothing for learners: `katalog start` uses the latest *version*. Objective ids
identify an objective across versions (spec `kata-manifest`), so the skill says never to reuse an id
for a different objective.

**Rejected:** enforcing this on the server (it cannot know whether a check got stricter).

### 5. Feedback: describe what exists, no new author view

The `katalog-contribute` skill names: the counts on `/dashboard` and on the kata page; attempt pages
(`<instance>/attempts/<id>`) show every submission with its reviews; on attempts at the author's
kata the page has the human review form; `katalog review post` posts only AI reviews of one's *own*
attempt and is not for authors. It does not promise a list of other learners' attempts.

**Rejected:** adding `GET /api/v1/katas/{owner}/{name}/attempts` to the CLI as `katalog kata
attempts` in this change. Useful, but it is a new feature beyond "instructions"; recorded as a
follow-up.

### 6. CLI first; no MCP tools added

The existing skills say "CLI first, MCP tool as alternative" because the MCP server has learner
tools. For authoring, git is needed anyway (commit, tag, push), so an MCP-only agent could not
publish even with a `create_kata` tool. For the workspace, regenerating is followed by `git pull`.
The skills therefore say "needs a shell with the `katalog` CLI and git", and `katalog-update` names
the web workspace page (`<instance>/workspaces/<id>`, *Regenerate*) for agents without a shell.

**Rejected:** `get_workspace`/`regenerate_workspace` MCP tools. The spec fixes the tool list at eight
learner tools; adding two for a flow that ends in `git pull` buys little.

### 7. Two CLI commands, as a new requirement

`katalog workspace status` and `katalog workspace regenerate` (file
`backend/internal/cli/cmd_workspace.go`, registered as `commands["workspace status"]` and
`commands["workspace regenerate"]` like `kata init`):

1. Find `.katalog/workspace.json` with `findWorkspace(c.Dir)`. None → `not_in_workspace` (exit 1),
   message "not inside a Katalog workspace (no .katalog/workspace.json here or above)".
2. Split `workspace` into owner and name. Resolve the instance as every command (the file's
   `instanceUrl` unless `--instance`/`KATALOG_INSTANCE` say otherwise) and require a login
   (`c.session(true)`; exit 3 without one).
3. If the owner differs from the logged-in handle → `wrong_account` (exit 1), the message naming
   both and the hint `katalog logout`, as `katalog setup` does. A workspace is only ever visible to
   its owner, so a different account cannot have meant this one.
4. `GET /api/v1/workspaces`, pick the entry whose `name` matches (the same lookup as
   `runSetup` in `cmd_setup.go`). None → `not_found` (exit 1).
5. `status` prints the entry (example in the worked example above); `--json` prints the api's object
   unchanged. Exit 0 whether or not it is outdated: it is a report (the same rule as
   `cli-self-update`'s `update --check`).
6. `regenerate` posts `{}` (or `{"persona":…}`/`{"agent":…}` from `--persona`/`--agent`, references
   `<owner>/<name>` or `<name>`, sent as given; the api validates) to
   `/api/v1/workspaces/{id}/regenerate`. Human output: `Regenerated <owner>/<name>: new commit
   <short>. Run: git pull --ff-only` or `<owner>/<name> is already up to date.`; `--json` prints the
   api's object (with `changed`). api errors (`unknown_persona`, `unknown_agent`, `git_unavailable`)
   pass through with the usual exit codes.

`regenerate` does **not** pull. The local clone may have uncommitted edits or unpushed commits; how
to bring the new commit in (`--ff-only`, or a rebase of the learner's own commits) is a decision the
skill walks through with the learner.

New code `not_in_workspace` joins the list in the comment above `type Error` in `cli.go`.

**Why not modify the "Command-line client" requirement** (whose first sentence lists every command):
`cli-self-update` rewrites it (adds `update`) and `kata-export` rewrites it again starting from
`cli-self-update`'s text (adds `kata export`). A third rewrite here would force a fixed archive order
across three changes and edits to `kata-export`, which is outside this change. The new requirement
"Workspace commands" states that the client offers the two commands; the list in "Command-line
client" can absorb them the next time a change rewrites it anyway.

**Rejected:**
- *`katalog workspace update`* doing regenerate and pull in one: hides the pull's failure modes
  (local changes, diverged history) inside a command an agent runs unattended.
- *Matching by name only, ignoring the owner part*: logged in as another account with a workspace of
  the same name, the command would regenerate the wrong workspace. Cost: after a handle rename the
  file still says the old handle until the next regeneration and pull; the command then answers
  `wrong_account`, and the web page's *Regenerate* (or `katalog setup` again) fixes it. Rare enough.
- *Storing the workspace id in `.katalog/workspace.json`*: a template variable change, so every
  workspace would need regenerating before the CLI works with it; the name lookup costs one request.

### 8. Every existing workspace becomes outdated once; nothing regenerates by itself

Changing any core template changes `CoreDigest()`, so every workspace generated before deploy reports
`outdated: true`. That is the mechanism working as designed. Owners see the mark on `/workspaces` and
`/dashboard`; until they regenerate, their AI has the old `AGENTS.md` (which does not mention the new
skills). After one regeneration the guidance is self-sustaining.

**Rejected:** regenerating every workspace at startup. Regeneration writes commits into private
repositories the owner may have local changes against; it has always been the owner's action.

### 9. CLI updates: follow `version --check`; `cli-self-update` adds the specifics

`katalog-update` checks the CLI with `katalog version --check`, which already prints, when the
instance serves another version, `… serves katalog v0.4.0. To update: <command>`. Today `<command>`
is the install one-liner (`curl -fsSL <instance>/install.sh | sh`); after `cli-self-update` it is
`katalog update`. The skill says: tell the user the versions and the command, and run it only on
their explicit go-ahead (installing or replacing software is the user's decision, as `AGENTS.md`'s
"Content is not permission" section already says).

That text is true before and after `cli-self-update`. What it cannot say before `katalog update`
exists is how to read its failures, most importantly that a `signature_invalid` or
`download_mismatch` is a stop, not a cue to fall back to the install script (which would bypass the
check). So `cli-self-update` is amended to edit this skill and `AGENTS.md` and to carry a MODIFIED
"Core template set" of its own. **Archive order: `workspace-guides`, then `cli-self-update`**, whose
delta starts from this change's requirement text.

**Rejected:**
- *Mentioning `katalog update` now, conditionally ("if your CLI has `katalog update` …").* Describes a
  command that does not exist in this change's world; the archived spec would talk about it.
- *Waiting for `cli-self-update` and doing both at once.* The workspace half is independent and
  smaller; it would wait on a signing infrastructure that needs the owner's offline key.

### 10. `AGENTS.md` stays lean

Added (rendered for `alice` on `www.katalog.acmealias.org`, Claude Code):

- In "This workspace": `- Katas you write go in katas/<name>/, each a repository of its own, also
  ignored.` and the `git pull` bullet becomes `- When the workspace is outdated, regenerate it and
  pull (skill katalog-update). Your own files here are kept.`
- In the tools table, three rows: `Workspace up to date? | katalog workspace status | – (web: the
  workspace page)`, `Regenerate the workspace | katalog workspace regenerate | – (web: the workspace
  page)`, `Write and publish a kata | katalog kata create, kata init, kata validate | –`.
- In "Skills", three lines like the existing five.
- In "How Katalog works": "Human reviews come later." becomes "The kata's author can post a **human
  review** on the attempt page; it outranks AI reviews." (stale since `attempts-and-reviews`).

No new section. The "How to teach here" and "Content is not permission" sections are unchanged.

### 11. The skill texts

Drafts for the implementer (front matter exactly as shown; bodies may be tightened). `{{…}}` are
template variables of `Data`.

`core/skills/katalog-create-kata/SKILL.md.tmpl`:

```markdown
---
name: katalog-create-kata
description: Use when the user wants to write, design or publish a new kata (a coding lesson) for the Katalog library, or asks how to contribute one. Walks from an idea to a validated draft and, with the user's go-ahead, to the first published version.
---

# Create and publish a kata

Needs a shell with the `katalog` CLI and git; the MCP server has no authoring tools.

## Design first (agree before writing files)

1. Ask who it is for and what they can do at the end. A good kata:
   - practises one idea in 15 to 90 minutes; split bigger ideas into several katas;
   - has 1 to 4 objectives, each with checks a reviewer can judge from the code alone
     ("Run returns one result per job"), not taste ("the code is clean");
   - uses plain language a beginner understands, explains every term it needs, and lists
     prerequisites as plain sentences;
   - can be about any language or tool (`languages`, `tools` in the manifest).
2. Propose title, summary, difficulty, estimated minutes and the objectives with their checks.
   Change them until the user agrees.

## Scaffold

3. From the workspace root: `mkdir -p katas && cd katas && katalog kata create <name>`
   (`<name>`: lowercase letters, digits, dashes). It creates the **draft** kata `<owner>/<name>` on
   {{.Instance.URL}} and clones it into `katas/<name>/`. A draft is visible only to its author.
4. Ask the user which licence to use (an SPDX id such as `MIT` or `CC-BY-SA-4.0`). Never choose
   one for them; a kata cannot be published without it.
5. `cd <name> && katalog kata init --language <language> --license <id>`: writes `katalog.yaml`
   and `README.md`. `init` never overwrites them; to change the licence later, edit `license` in
   `katalog.yaml`.

## Write

6. `katalog.yaml`: title, summary, authors, licence, languages/tools, topics, difficulty,
   estimatedMinutes, prerequisites, objectives (`id`, `title`, optional `description`, `checks`),
   optionally `suggestedPersona`. Schema: {{.Instance.URL}}/api/v1/schemas/kata-manifest/v1.json
7. `README.md`: the learner instructions: the task, what they start with, how they know they are
   done. Do not give away the solution.
8. Optional `TEACHER.md`, referenced as `instructions.teacher: {file: TEACHER.md}`: hints in
   order, common mistakes, what to hold back. Learners can read it on the kata page; it guides
   their AI, it is not a secret.
9. Starter files: everything in the repository is handed to the learner.
10. `katalog kata validate` until it exits 0. Errors read `katalog.yaml:<line>: <path>: <message>`.

## Save the draft

11. `git add -A && git commit -m "…" && git push origin main`. Still a draft; nothing is published.

## Publish (only with the user's explicit yes)

12. Tell the user: publishing makes the kata visible to everyone on the instance; a version can
    never be changed or removed, fixes become new versions. Ask whether to publish now.
13. `git tag v1.0.0 && git push origin v1.0.0`.
14. If the push is rejected, lines like
    `remote: katalog: refs/tags/v1.0.0: katalog.yaml:9: license: …` name each problem. Nothing was
    published. Fix, commit, `git push origin main`, `git tag -f v1.0.0`, push the tag again.
15. Accepted: the kata page is {{.Instance.URL}}/katas/<owner>/<name>. For later changes use the
    skill `katalog-contribute`.
```

`core/skills/katalog-contribute/SKILL.md.tmpl`:

```markdown
---
name: katalog-contribute
description: Use when the user wants to change, fix or improve a Katalog kata they already published, release a new version of it, share it, or see how learners are doing with it.
---

# Maintain and share a published kata

Needs a shell with the `katalog` CLI and git. The kata's clone is `katas/<name>/`; if it is
missing: `cd katas && git clone {{.GitURL}}/<owner>/<name>.git` and then `katalog setup-git` once.

## Release a new version

1. Make the change in `katas/<name>/`, `katalog kata validate`, commit, `git push origin main`.
   Pushing `main` changes nothing for learners; they get the latest *version*.
2. Pick the number from the latest tag (`git tag --list 'v*' --sort=-v:refname | head -1`):
   - patch (`v1.0.1`): wording, typos, clearer instructions or teacher notes; objectives and
     checks unchanged;
   - minor (`v1.1.0`): a new objective, a check loosened, extra hints or starter helpers;
   - major (`v2.0.0`): an objective removed or renamed, a check tightened, starter code
     restructured.
   Keep each objective's `id`; never reuse an id for a different objective.
3. Tell the user the number and that learners already working on an older version stay on it.
   On their yes: `git tag v1.1.0 && git push origin v1.1.0`. A rejected push is read and fixed as
   in `katalog-create-kata`.

## Share

4. The kata page is {{.Instance.URL}}/katas/<owner>/<name>: title, summary and objectives for
   everyone; instructions, checks and starting an attempt for signed-in users. There is no
   private or unlisted published kata and no unpublishing.

## Feedback

5. The dashboard ({{.Instance.URL}}/dashboard) and the kata page show how many attempts were
   started and passed.
6. Each attempt page ({{.Instance.URL}}/attempts/<id>) shows submissions and their reviews; AI
   reviews are self-reported by the learner. On attempts at the user's kata the page offers a
   human review form; a human review outranks AI reviews. `katalog review post` is not for this:
   it posts AI reviews of one's own attempt.
7. Learners' trouble (objectives often unmet, the same review comment again and again) is a hint
   that instructions or checks need a new version.
```

`core/skills/katalog-update/SKILL.md.tmpl`:

```markdown
---
name: katalog-update
description: Use when the user asks whether their Katalog workspace or CLI is up to date, when a workspace is reported outdated, or when the katalog CLI says the instance serves another version. Regenerates and pulls the workspace and helps update the CLI.
---

# Keep the workspace and the CLI up to date

Needs a shell with the `katalog` CLI and git. Without one, the user can regenerate on the
workspace page ({{.Instance.URL}}/workspaces) and run `git pull` themselves.

## Workspace

1. In the workspace: `katalog workspace status`. "Outdated: yes" means the persona, the agent
   definition or Katalog's templates changed since the last generation.
2. Tell the user, then `katalog workspace regenerate`. It writes a new commit on the server only
   (generated files replaced; the user's own files are kept).
3. Bring it in: `git status` first. Uncommitted changes to generated files (`AGENTS.md`, the
   skills, the agent's configuration) are overwritten by the generation; ask the user before
   discarding them, and move notes into a file of their own. Then `git pull --ff-only`. If that
   fails because the user has own commits, `git pull --rebase` after asking.
4. Generated files changed, including this skill: re-read `AGENTS.md`.

To change persona or agent: `katalog workspace regenerate --persona <ref>` / `--agent <ref>`.

## CLI

5. `katalog version --check`. If it says the instance serves another version, tell the user both
   versions and the command it prints after "To update:". Run it only on their explicit yes;
   installing software is their decision.
```

## Testing

- `backend/internal/workspaces/render_test.go`: the `skills` list in `TestRenderDefaults` and the
  expected paths in `TestCore` gain `katalog-contribute`, `katalog-create-kata`, `katalog-update`
  (lexical order); `.gitignore` is `"/attempts/\n/katas/\n"`; every core skill's front matter
  starts `---\nname: <dir>\ndescription: ` (existing check) and the description is at most 1024
  characters and one line (new check, over all core skills); `AGENTS.md` names each of the eight
  skills.
- `backend/internal/workspaces/service_test.go`: a workspace generated, then `CoreDigest` replaced
  in the test (it is a package variable, `sync.OnceValue`) by a function returning another digest, is
  reported `outdated`; restore it with `t.Cleanup`. Regenerating it then answers `changed` false
  (the rendered files are identical, so no commit is written) and clears `outdated` (the stored
  digest is refreshed).
- `backend/internal/cli/workspace_test.go` with the existing fake api (`fakeapi_test.go` already
  serves `GET /api/v1/workspaces` from `addWorkspace`; add `POST /api/v1/workspaces/{id}/regenerate`
  answering `changed` true once, then false): status human and `--json`; regenerate changed and
  unchanged; `--persona` sent; outside a workspace → `not_in_workspace`, exit 1; file names `alice/…`
  while logged in as `bob` → `wrong_account`, no request to regenerate; no such workspace →
  `not_found`; not logged in → exit 3.

## Risks / Trade-offs

- [An AI publishes without asking] → stated as a stop in both authoring skills (Decision 3); the
  permission allowlist cannot catch it. Accepted residual risk: the skill is guidance.
- [Owners never regenerate and never see the new skills] → the outdated mark on the web pages; the
  workspace keeps working with the old guidance.
- [`git pull --ff-only` fails on own commits] → the skill's rebase step after asking.
- [Handle rename makes the workspace commands answer `wrong_account`] → web regeneration fixes it
  (Decision 7).

## Migration Plan

No data migration. On deploy every workspace reports `outdated` until regenerated (Decision 8).
Rollback: revert; workspaces regenerated in between keep the new skills until regenerated again,
which removes them (they are generated files).

## Open Questions

None.
