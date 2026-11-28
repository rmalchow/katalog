# Workspace objective and delete

## Why

The owner asked (2026-11-28): "Workspaces: each workspace should have an 'objective' ('I want to
learn Python') and also have an option to delete."

Today a **workspace** is a private git repository (kind `workspace` in the `repositories` table,
plus a row in `workspaces`) that Katalog renders for one learner: an `AGENTS.md` for their AI tool,
a set of **skills** (Markdown instructions under e.g. `.claude/skills/katalog-find-kata/SKILL.md`
that tell the agent how to find, start, review a kata), and `.katalog/workspace.json`, which tells
the `katalog` CLI which instance and workspace a folder belongs to. A learner may own several
workspaces, e.g. `bob/go-practice` and `bob/py-start`, but nothing says *why* a workspace exists.
The agent in `py-start` has no idea that Bob wants to learn Python, so `katalog-find-kata` asks him
again every time ("What do you want to practise?"), and the list at `/bob/workspaces` shows only
names, personas and agents.

And there is no way to get rid of a workspace. The code even says so:
`backend/internal/workspaces/service.go` carries the comment "ponytail: no limit on workspaces per
user and no delete". A learner who made `my-workspace` while trying things out keeps it forever,
and its name stays taken.

## What changes

- **Objective.** Every workspace gets an optional one-line `objective` (at most 280 characters,
  e.g. `I want to learn Python`).
  - Set when creating: the web form asks "What do you want to achieve?"; the api takes
    `objective` in `POST /api/v1/workspaces`; the CLI gets a new `katalog workspace create`
    with `--objective`.
  - Changed later: `PATCH /api/v1/workspaces/{id}` (new), on the workspace page, and with
    `katalog workspace edit --objective`.
  - Shown: on the workspace page, in each row of the profile's Workspaces tab, in
    `katalog workspace status`; the list filter `q` also searches it.
  - Rendered into the workspace so the agent sees it: `.katalog/workspace.json` gains
    `"objective"`, and the skills `katalog-find-kata`, `katalog-start`, `katalog-resume`,
    `katalog-review` and `katalog-create-kata` tell the agent to read it and relate its work to it.
    The objective is a template variable (`.Workspace.Objective`), so changing it marks the
    workspace **outdated** (Katalog's word for "regenerating now would produce different files")
    and the next regeneration commits it.
- **Delete.** The owner can delete a workspace for good.
  - `DELETE /api/v1/workspaces/{id}` (new) removes the `workspaces` row and the repository,
    including its storage on the git service, through the same path that deletes draft katas
    (`repos.Service.Delete`).
  - Attempts, katas and questionnaires are untouched: they belong to the user, not to the
    workspace (no table references a workspace).
  - Web: a danger zone at the bottom of the workspace page, unlocked by typing the workspace's
    name, as on the kata Settings tab.
  - CLI: `katalog workspace delete <name> [--yes]`, confirmed like `katalog kata delete`. Not in
    MCP: like kata delete, no destructive MCP tool.
  - Live: a new event `workspace.deleted`, so open lists drop the workspace and an open workspace
    page says it is gone.
  - The CLI inside a clone of a deleted workspace says the workspace was deleted or never existed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `workspaces`: objective on create and read, editing (new requirement), deleting (new
  requirement), objective in `.katalog/workspace.json` and the skills.
- `web-app`: Workspace pages: objective in the creation form, on the page and in the list; danger
  zone with delete; reaction to `workspace.deleted`.
- `cli`: Workspace commands gain `workspace edit` and a clearer `not_found`; new requirements
  Workspace create and Workspace delete.
- `live-events`: `workspace.updated` also on objective changes; new `workspace.deleted`.

`mcp` is not touched: the MCP server reads no workspaces (it only names them as a
`show_in_browser` target, which resolves at call time and so answers 404 for a deleted one).

## Impact

- **Backend:** migration `backend/migrations/00020_workspace_objective.sql`;
  `backend/internal/workspaces` (model, service, handlers, routes, views, render data, core
  templates); `backend/internal/cli/cmd_workspace.go`.
- **Frontend:** `frontend/projects/shared/src/models.ts` (`Workspace.objective`),
  `frontend/projects/www/src/app/pages/profile/workspaces/{workspace,workspace-new,workspaces}.ts`.
- **Every existing workspace becomes outdated once** after this lands: the core templates change
  and the template data gains a field, so the inputs digest differs. Regenerating brings the new
  skills; nothing else breaks.
- **`AGENTS.md`:** its template `backend/internal/workspaces/core/files/AGENTS.md.tmpl` is staged
  by the owner and left untouched; suggested lines for it are handed over separately. The data
  (`.Workspace.Objective`) is available to it.
- No new binaries, compose services, secrets, DNS or registries.
