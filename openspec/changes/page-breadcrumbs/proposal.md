## Why

The breadcrumb is the one-line trail above a page's heading (`Katas / python-lemonade-stand` on a kata
page): each part, a *crumb*, names a page above the current one and links to it. On the pages that
belong to one learner the trail says little today:

| Page | Crumbs today |
|---|---|
| `/attempts/<id>` (bob's attempt at `katalog/go-worker-pool`) | `Attempts / go-worker-pool-1` |
| `/q/<id>` (any questionnaire, whatever it is linked to) | `Questionnaires / Go maps: where am I?` |
| `/bob/workspaces/<id>` (bob's workspace `go-practice`) | `Profiles / @bob` (the profile's own trail) |

The owner's request, verbatim: "ui nit: a questionnaire under a workspace should get workspaces >
<workspacename> > <questionnaire> breadcrumb. under the "attempt", it should be <Profile> > Attempts >
<Kata> > Your Attempt (similar breadcrumbs for all those pages)". He then fixed the hierarchy: an ad-hoc
questionnaire (one the agent writes itself, outside any kata) lives in a **workspace** — the learner's
private repository their coding agent runs in — which lives in the **profile**; a kata quiz lives in an
**attempt** (the learner's own copy of a kata, worked in a workspace), which lives in a workspace, which
lives in the profile.

Two facts the server does not know yet stand in the way:

- A questionnaire can be linked to an attempt or a kata (`questionnaires` spec, "Questionnaire links"),
  never to a workspace. The CLI writes ad-hoc answers into the workspace's `journal/`
  (`katalog questionnaire create maps.yaml --journal`), but the server never learns which workspace.
- An attempt does not know the workspace it is worked in. `katalog start` clones it into
  `~/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1/` and links that folder into the workspace it runs in,
  but the api only sees `POST /api/v1/attempts {"kata":"katalog/go-worker-pool"}`.

## What Changes

- **Breadcrumbs of personal pages** (web app): every page beneath a learner's profile follows the
  containment profile → workspace → attempt → questionnaire, starting with `@bob`:
  - attempt worked in a workspace: `@bob / Workspaces / go-practice / go-worker-pool` (the attempt is one crumb, named after its kata);
  - attempt without a workspace (older ones, started on the web): `@bob / Attempts / go-worker-pool`;
  - someone else viewing it (kata author, reviewer): `@bob / Attempts / go-worker-pool`,
    never naming bob's private workspace, and `Attempts` not linked (that tab is bob's own);
  - questionnaire: its attempt's or workspace's trail plus its title, otherwise `@bob / Questionnaires / <title>`;
  - workspace page and new-workspace page: `@bob / Workspaces / go-practice`, `@bob / Workspaces / New workspace`.
  - A crumb links only to a page the viewer can open.
- **Workspace link on attempts** (attempts api): `POST /api/v1/attempts` takes an optional
  `workspace` (`<owner>/<name>`), `PUT /api/v1/attempts/{id}/workspace` sets it later; reads carry
  `workspace` and `workspaceId` to the learner only. Unknown or foreign workspaces: 400 `unknown_workspace`.
- **Workspace link on questionnaires** (questionnaires api): an optional `workspace` link, exclusive with
  `attempt` and `kata`, refused with `unknown_workspace` like the attempt's.
- **CLI**: `katalog start` links the attempt to the workspace it runs in, `katalog resume` adds the link
  when the attempt has none, `katalog questionnaire create … --journal` links the questionnaire to the
  workspace it journals into.
- **MCP**: `start_attempt` and `create_questionnaire` accept `workspace` (they take the api's fields).
- One migration: `attempts.workspace_id` and `questionnaires.workspace_id`, both set to NULL when the
  workspace is deleted.

The api still writes into no repository; the links are rows, not commits.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-app`: new requirement "Breadcrumbs of personal pages"; "Profile page" keeps `Profiles / @bob`
  only on its tabs; "Questionnaires tab" shows a workspace link.
- `attempts`: new requirement "Attempt workspace".
- `questionnaires`: "Creating questionnaires", "Questionnaire links" and "Kata quiz questionnaires" take
  the workspace link.
- `cli`: "Starting attempts", "Resuming attempts" and "Writing answers back" set the links.

## Impact

- Backend: `backend/migrations/00034_workspace_links.sql`, `internal/repos` (resolving a caller's own
  workspace), `internal/attempts` (start, new PUT, views), `internal/questionnaires` (form, links, view),
  `internal/cli` (start, resume, questionnaire create), `internal/mcpserver` (two tool inputs).
- Frontend: `projects/www` attempt, questionnaire, workspace and new-workspace pages, the profile layout,
  the Questionnaires tab; the kit's breadcrumb row learns to shorten crumbs on a narrow screen.
- No workspace template change: generated workspaces are not marked outdated by this change.
