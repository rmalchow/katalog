## Why

The breadcrumb is the one-line trail above a page's heading: each part, a *crumb*, names a page above
the current one and links to it; the last crumb names the page itself and is plain text. The change
`page-breadcrumbs` (archived today) gave every page *below* a learner's profile a trail that starts at
the profile: `@bob / Workspaces / go-practice / go-worker-pool`. It deliberately left the profile's own
tabs alone, so they still read `Profiles / @bob` — `Profiles` as dead plain text, because there is no
directory of profiles to link to. Opening `/bob`, then `/bob/workspaces`, then one workspace, the
trail jumps between two shapes:

| Address | Crumbs today |
|---|---|
| `/bob` (Overview) | `Profiles / @bob` |
| `/bob/workspaces` | `Profiles / @bob` |
| `/bob/workspaces/<id>` | `@bob / Workspaces / go-practice` |

The owner, verbatim: "'Overview' still has 'Profile' > <handle> .... also, take out the
'Questionnaire' tab on the profile page - it should be reachable via the attempt or via the workspace,
depending on the type". And, while this change was being written: "we CAN put the overview pages on
the breadcrumb too."

A *questionnaire* is a short form an agent (or a kata's author, for a *kata quiz*) asks the learner to
fill in on `/q/<id>`. Since `page-breadcrumbs` it is linked to at most one of: an **attempt** (the
learner's own copy of a kata), a **workspace** (the learner's private repository their agent runs in),
or a **kata** — or to nothing. Today all of them are also listed on the profile tab
`/bob/questionnaires`, which the owner wants gone: a questionnaire belongs with what holds it.

## What Changes

- **Profile tab crumbs** (web app): every profile tab reads `@bob / <Tab>` — `@bob / Overview`,
  `@bob / Katas`, `@bob / Inbox`, `@bob / Attempts`, `@bob / Workspaces`, `@bob / Settings / Tokens`,
  `@bob / Inbox / <notification title>`. `@bob` links to `/bob`. Someone else's profile has the same
  shape: `@alice / Overview`, `@alice / Katas`.
- **Kata tab crumbs** (web app): the kata page, the other page with an Overview tab, gets the same
  treatment: `Katas / go-worker-pool / Overview`, `… / Files`, `… / Reviews`, `… / Settings`, the
  kata's name linking to its Overview.
- **No Questionnaires tab**: the profile loses the tab; `/bob/questionnaires` redirects to `/bob`.
  Questionnaires are listed with what holds them:
  - linked to an attempt: on the attempt page (already so);
  - linked to a workspace: a new Questionnaires section on the workspace page;
  - linked to a kata or to nothing: a new Questionnaires section on the own profile's Overview, shown
    only when there are any. Their crumb becomes `@bob / Overview / <title>`.
- **Listing api**: `GET /api/v1/questionnaires` takes `workspace=<id>`, and `attempt=none` /
  `workspace=none` for "without that link".
- **Navigate target** `questionnaires` (the agent's "show the user this page" call) now shows `/bob`.
- Deleting a questionnaire on its page returns to the page its crumb names above it (attempt,
  workspace or Overview) instead of the removed tab.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-app`: "Kata page layout", "Profile page", "Own profile tabs", "Questionnaire page" and
  "Breadcrumbs of personal pages" modified; "Questionnaire lists" added; "Questionnaires tab" removed.
- `questionnaires`: "Listing questionnaires" takes `workspace` and `none`.
- `agent-navigation`: "Navigate endpoint" maps `questionnaires` to `/<handle>`.

## Impact

- Backend: `internal/questionnaires` (list filter), `internal/navigate` (one path). No migration.
- Frontend (`projects/www`): profile layout, kata page, inbox detail, workspace page, profile Overview,
  questionnaire page, routes; the Questionnaires tab component is deleted, its list becomes a section
  component used by the workspace page and the Overview.
- e2e: assertions on `Profiles / @…`, `Katas / <name>` and `/bob/questionnaires` updated.
- MCP `list_questionnaires` and CLI `questionnaire list` keep their filters; they do not need the
  workspace filter for this change.
