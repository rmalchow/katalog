# Design: workspace objective and delete

The decisions below were taken by the orchestrating thread on the owner's request of 2026-11-28;
the owner may overturn any of them. Throughout, the running example is Bob (`bob`) with two
workspaces: `go-practice` (persona Socratic questioner, agent Claude Code) and `py-start`
(persona Beginner coach, agent Claude Code).

## Context: how a workspace becomes files

A workspace's files are produced by **rendering**: `workspaces.Render` runs Go `text/template`
over the **core template set** (`backend/internal/workspaces/core/**/*.tmpl`, embedded in the api)
plus the agent definition's own templates, with one `Data` value as input. `Data` holds the
instance name and URL, the workspace's owner, name and clone URL, the persona and the agent. The
result is committed to the workspace repository's `main` by **generation** (`Service.generate`).

After each generation the api stores an **inputs digest**: a SHA-256 over the core templates, the
agent's commit and `json.Marshal(Data)`. A workspace is **outdated** when the digest it would get
now differs from the stored one. That is how "Persona updated" or "Handle renamed" show as
outdated without anyone tracking those events: they change an input.

## Decision 1: the objective is a plain column, one line, ≤ 280 characters

```sql
-- backend/migrations/00020_workspace_objective.sql
ALTER TABLE workspaces ADD COLUMN objective text NOT NULL DEFAULT '';
```

`''` means "no objective", like `users.tagline` (migration 00016) and `display_name`. The api
trims surrounding white space and then requires: at most 280 characters (runes, not bytes, so
`Ich möchte Python lernen` counts 24), no control characters (so no line breaks). Violations are
`400 bad_request`, checked before the repository is created.

Worked example:

| Posted `objective`                    | Stored                    | Answer |
|---------------------------------------|---------------------------|--------|
| `"  I want to learn Python  "`        | `I want to learn Python`  | 201    |
| absent                                | `''`                      | 201    |
| `"Learn Rust\nand Go"`                | -                         | 400    |
| 281 × `a`                             | -                         | 400    |

Why one line: the objective is rendered into JSON (`.katalog/workspace.json`), into skill text the
agent reads, and (by the owner's template) into `AGENTS.md`. A single line can be quoted inside a
Markdown sentence without breaking a list or heading. 280 is a tweet: enough for "I want to learn
Python well enough to automate my spreadsheets at work", short enough to show in a list row.

Rejected:
- **Multi-line free text (a "description").** Tempting for "goals and background", but it would
  need Markdown rendering on the page and careful embedding in templates, and the profile list row
  would need truncation rules. A questionnaire (skill `katalog-ask`) is the right tool for longer
  background.
- **Structured objective (language + level + goal).** The catalogue already has language and
  difficulty filters; asking for them up front duplicates what `katalog-find-kata` asks and makes a
  one-sentence wish into a form. Free text lets the agent interpret "I want to pass my Go interview
  next month".
- **Silently truncating long input.** Surprising; the web input carries `maxlength=280` anyway, so
  only api and CLI callers can hit the limit and they get a clear message.

## Decision 2: the objective is a template variable, so changing it makes the workspace outdated

`WorkspaceData` gains `Objective`:

```go
WorkspaceData struct{ Owner, Name, CloneURL, Objective string } // …, "I want to learn Python"
```

Because the digest marshals all of `Data`, editing the objective changes the digest and the
workspace reports `outdated: true`, exactly like a renamed handle. The existing outdated notice on
the workspace page and `katalog workspace status` then tell the learner to regenerate; the
regeneration commits the new `.katalog/workspace.json`.

`.katalog/workspace.json` before and after, for `py-start`:

```json
{"formatVersion":1,"instanceUrl":"https://www.katalog.acmealias.org","workspace":"bob/py-start"}
{"formatVersion":1,"instanceUrl":"https://www.katalog.acmealias.org","workspace":"bob/py-start","objective":"I want to learn Python"}
```

`objective` is always present (`""` when none), so a skill can read it without checking for the
key. `formatVersion` stays 1: the CLI decodes the file into a struct and ignores unknown fields, so
old CLIs keep working; adding an optional field is not a format break.

The skills are told to read the file rather than having the objective pasted into every skill. One
place to change, and the agent reads the current value even if the learner edited the file locally
(it's their workspace). The lines, per skill:

- `katalog-find-kata`: read the objective first; when set, don't ask what to practise, prefer katas
  that serve it, and say in each "why it fits" line how it does.
- `katalog-start` and `katalog-resume`: when summarising objectives or agreeing on next steps,
  relate the kata to the workspace objective in one line.
- `katalog-review`: after a verdict, say in one line how the attempt moved the learner towards the
  workspace objective, and suggest the next kata in that direction.
- `katalog-create-kata`: the objective hints at what the user knows and wants; use it as a starting
  point for the kata's audience, never as a requirement.

Every existing workspace becomes outdated once when this ships (new core templates, and `Data`
now marshals an `Objective` key even when empty). That is the normal effect of a template change;
the regeneration is one click or `katalog workspace regenerate`.

Rejected:
- **Edit the objective and regenerate in one step.** Saves a click, but writes a commit the learner
  did not ask for and makes `PATCH` fail when git is down. Regenerate already exists, is explicit,
  and the outdated marker is the established way to say "new files are waiting". The workspace page
  shows the outdated notice right after saving.
- **Keep the objective out of the digest** (server-side only, agent asks the api). The agent would
  need a network call and a login to learn something static; and offline agents, or agents without
  MCP, would never see it.

## Decision 3: `AGENTS.md` is the owner's

The natural place to mention the objective is `AGENTS.md`, but
`backend/internal/workspaces/core/files/AGENTS.md.tmpl` is staged by the owner and must not be
touched in this change. The data is in place (`{{.Workspace.Objective}}`); suggested lines are
handed over in the run report for the owner to add. Until then the skills carry the behaviour.

## Decision 4: editing is `PATCH /api/v1/workspaces/{id}` with only `objective`

```http
PATCH /api/v1/workspaces/0193e0c4-… HTTP/1.1
{"objective":"I want to learn Python"}

200 OK
{"id":"0193e0c4-…","name":"py-start","objective":"I want to learn Python","outdated":true, …}
```

The update locks the row (`SELECT … FOR UPDATE`) like regeneration does, so a regeneration running
at the same time either renders the old objective and the workspace stays outdated, or renders the
new one; it never records a digest for an objective it did not render. A body without `objective`
is `400`: there is nothing else to patch, and a silent no-op would hide a typo like `objetive`.
Persona and agent stay on `regenerate`, where changing them already lives.

The change publishes `workspace.updated`, so Bob's other tab with `/bob/workspaces` shows the new
objective at once.

Rejected:
- **`PUT /workspaces/{id}/objective`.** A sub-resource per field doesn't scale to the next editable
  field (say, a display title) and differs from `PATCH /api/v1/katas/{owner}/{name}`, which edits
  name and visibility.

## Decision 5: delete reuses `repos.Service.Delete`; nothing else references a workspace

Draft katas are deleted by `repos.Service.Delete(ctx, repoID, inTx)`: in one transaction it runs
`inTx` (locks and checks), deletes the `repositories` row (cascading through foreign keys) and asks
the git service to remove the storage (`DELETE` on the internal git API). If the storage removal
fails, the transaction rolls back and the caller gets `ErrGitUnavailable` → `503 git_unavailable`;
the workspace stays.

Workspace delete uses exactly that, with `inTx` locking the `workspaces` row for `id AND owner_id`
(so `bob` deleting `alice`'s workspace finds nothing → `404`, indistinguishable from a missing
one, as for every other workspace request) and publishing `workspace.deleted` inside the
transaction (`pg_notify` is delivered on commit, so a rolled-back delete announces nothing).

Foreign keys checked in `backend/migrations/`:

| Table             | Column        | References             | On delete |
|-------------------|---------------|------------------------|-----------|
| `workspaces`      | `id`          | `repositories(id)`     | CASCADE   |
| `workspaces`      | `owner_id`    | `users(id)`            | RESTRICT  |
| `workspaces`      | `persona_id`  | `personas(id)`         | RESTRICT  |
| `workspaces`      | `agent_id`    | `agents(id)`           | RESTRICT  |
| `repository_redirects` | `repository_id` | `repositories(id)` | CASCADE |

No table references `workspaces`: attempts record no workspace (an attempt is cloned *into* a
workspace's `attempts/` folder on the learner's disk, which the server never sees), and neither do
katas or questionnaires. So "attempts are not deleted" holds by construction; nothing needs to be
set to `NULL`. Navigation targets (`katalog open workspace <id>`, MCP `show_in_browser`) resolve
the workspace when called (`backend/internal/navigate/navigate.go`) and so answer 404 afterwards.
Redirects of a renamed workspace cascade away with the repository row. The name becomes free
because the unique `(owner_id, name)` row is gone.

Local clones are not the server's to touch. After the delete, Bob's `~/py-start` still exists;
`git pull` there gets a 404 from the git service, and `katalog workspace status` there answers
`not_found` with "the workspace was deleted or never existed on <instance>", plus a hint that the
folder is no longer connected and a new workspace can be created at `<instance>/bob/workspaces/new`.

Rejected:
- **Soft delete (a `deleted_at` column, restorable for 30 days).** Every query would need the
  filter, the name would stay taken (or need a rename-on-delete dance), and the repository storage
  would linger. Kata drafts are hard-deleted too; the danger zone's typed confirmation is the guard.
- **Archive instead of delete.** Doesn't free the name and isn't what was asked for.
- **Delete the learner's attempts started from the workspace.** The server does not know which
  those are, and attempts carry progress, submissions and reviews that the learner keeps across
  workspaces (`katalog resume` works in any workspace).

## Decision 6: a new event `workspace.deleted`, not a reused `workspace.updated`

Events are invalidations: they carry ids, never state, and pages refetch (live-events "Events are
invalidations"). Reusing `workspace.updated` for deletion would work for the list (it refetches and
the row is gone), but the workspace page would refetch, get 404, and has to guess whether the
workspace was deleted or the request failed. A distinct type lets the page say "This workspace was
deleted" without a request, and keeps `workspace.updated` meaning "it exists and changed". The
browser `Events` service attaches a listener per subscribed type, so a new type costs one entry in
the `on([...])` call of each page.

## Decision 7: web page layout

On `/bob/workspaces/<id>`:

```
py-start                                        [Outdated]
"I want to learn Python"                         ← objective, muted, under the title
┌ Persona  Beginner coach ─ Agent  Claude Code ─ Generated … ─ Commit 3fa2c1e ┐
[Set up on your computer]                         (unchanged)
[Objective]   What do you want to achieve?  [______________________] [Save]
[Regenerate]                                      (unchanged)
[Danger zone]  Type py-start to unlock
   Delete workspace — Deletes the workspace and its repository for good.
   Your attempts and katas are kept; local clones are not touched.   [Delete workspace] → confirm
```

- The objective section is a small form (`kt-section` + `kt-field` + `ktAction`), input
  `maxlength=280`. It is tracked as unsaved input (`UnsavedInput`) while it differs from the saved
  value, as the kata Settings rename field is.
- A live refetch updates the shown objective but does not overwrite what Bob is typing.
- The danger zone is `kt-danger-zone [name]="w.name" entity="workspace"` with one `kt-danger-op`
  and a `kt-confirm` "Delete workspace" / "Delete py-start", the same kit components the kata
  Settings tab uses for "Delete draft". After success: toast "Deleted py-start." and navigate to
  `/bob/workspaces` (with `replaceUrl`, so Back doesn't land on a 404).
- On `workspace.deleted` for its id (deleted in another tab or by the CLI), the page replaces its
  content with a notice "This workspace was deleted." linking to `/bob/workspaces`.

On `/bob/workspaces`, each row's secondary line reads `I want to learn Python · Beginner coach ·
Claude Code`, or just persona and agent when there is no objective. "Its cards": workspaces appear
nowhere else as cards today (the dashboard shows attempts, not workspaces), so the list row is the
only summary that changes.

The creation form gets an optional text input "What do you want to achieve?" with the hint
"Optional. Your AI tutor reads it to suggest katas, e.g. I want to learn Python." between the name
and the persona choice.

## Decision 8: CLI commands

```
katalog workspace create <name> --persona <ref> --agent <ref> [--objective <text>]
katalog workspace edit --objective <text>          # in a workspace clone
katalog workspace delete <name> [--yes]
```

- `create` did not exist; the CLI could only `setup` (clone) a workspace made on the web. It is a
  thin wrapper over `POST /api/v1/workspaces`; `--persona` and `--agent` are required (the api
  requires them and there is no "default persona" concept to invent here). It prints the page URL
  and the `katalog setup bob/py-start` line rather than cloning, so `create` never touches the
  disk, and `setup` stays the one command that clones.
- `edit` acts on the workspace of the current folder (the nearest `.katalog/workspace.json`), like
  `status` and `regenerate`, so an agent inside the workspace can update the objective when the
  learner's goal changes. Output: `Objective saved. Run katalog workspace regenerate, then git pull,
  to bring it into this workspace.`
- `delete` names the workspace explicitly (it may be run anywhere, including inside the clone being
  deleted) and confirms exactly like `kata delete`: type the name on a terminal, or `--yes`;
  without a terminal and without `--yes` it is a usage error before any request.
- `status` shows `Objective:` (or `-`).
- No MCP tool deletes or edits workspaces. Delete follows the rule set for `kata delete` (no
  destructive MCP tools). Editing the objective through MCP was considered and left out: the MCP
  server reads no workspaces at all today, and adding a workspace read surface just for this is
  beyond the request.

Rejected:
- **`katalog workspace set-objective <text>`.** Reads fine, but a command per field; `edit
  --objective` leaves room for later fields.
- **`delete` without a name, acting on the current folder.** Too easy to run by accident in the
  wrong folder; naming it is the CLI's version of the typed confirmation.

## Known gaps

- The first CLI requirement (the command list in `openspec/specs/cli/spec.md`) does not list the
  workspace commands even today; this change does not rewrite that list (it is already incomplete
  for `workspace status` and `regenerate`, and the new requirements stand on their own).
- No limit on the number of workspaces per user (still the ponytail note in `service.go`, minus
  the "no delete" part).
