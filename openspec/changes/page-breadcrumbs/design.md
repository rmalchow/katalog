## Context

**Breadcrumbs today.** Every page of `www` that has a heading is wrapped in the kit's page component
`kt-page` (`frontend/projects/shared/src/kit/core/page.ts`). Its input `[crumbs]` is a list of
`{ label, link? }`; the component draws them in one line, separated by `/`, links every crumb that has
a `link` except the last, which names the page itself. Who sets what:

- the kata page: `Katas / python-lemonade-stand` (`Katas` → `/katas`);
- the profile layout (`pages/profile/profile.ts`, the band above every profile tab): `Profiles / @bob`,
  `Profiles` plain text because there is no profiles directory — on *every* address below `/bob`,
  including `/bob/workspaces/<id>`, because the workspace pages are children of the profile layout and
  render below its band;
- the attempt page: `Attempts / go-worker-pool-1` (`Attempts` → `/katas/attempts`);
- the questionnaire page: `Questionnaires / <title>` (`Questionnaires` → `/bob/questionnaires`).

**Who may see what.** This decides which crumbs may be links:

- A **workspace** (`workspaces` spec) is a private repository of kind `workspace`: only its owner can
  read it; everybody else, admins included, gets `404 not_found`. `/bob/workspaces…` is an *own tab*:
  the route guard `ownTab` lets another user's request fall through to the not-found page.
- An **attempt** is readable by every signed-in user (`GET /api/v1/attempts/{id}`, "Attempt detail");
  in practice the kata's author and requested reviewers open other people's attempts. `/bob/attempts`
  (the Attempts tab) is an own tab.
- A **questionnaire** is readable only by its owner (`questionnaires` spec, "Questionnaire ownership"),
  so the questionnaire page is only ever seen by the learner it belongs to.
- A profile `/bob` is readable by every signed-in user.

**What links exist today.**

- `questionnaires.attempt_id` / `questionnaires.kata_id`, at most one (`CHECK (attempt_id IS NULL OR
  kata_id IS NULL)` in `00018_questionnaires.sql`). A kata quiz (a questionnaire the kata author wrote,
  sent with `{"attempt": …, "quiz": "prediction"}`) is always attempt-linked.
- Attempts know nothing of workspaces. The CLI does: `katalog start` run inside a workspace clone (a
  folder with `.katalog/workspace.json`, which holds `{"workspace": "bob/go-practice", "instanceUrl": …}`)
  clones the attempt and links it into the workspace's `attempts/` folder. The server never hears of it.

## Goals / Non-Goals

**Goals:**

- Breadcrumbs on the attempt page, the questionnaire page and the workspace sub-pages that follow the
  owner's hierarchy: profile → workspace → attempt → questionnaire.
- The facts those crumbs need, stored on the server: an attempt's workspace and an ad-hoc
  questionnaire's workspace.
- No crumb links to a page the viewer cannot open; no crumb reveals a private workspace to anyone else.

**Non-Goals:**

- Crumbs of the profile's tabs themselves (`/bob`, `/bob/katas`, `/bob/workspaces`, …) and of the inbox
  detail `/bob/inbox/<id>`: they keep `Profiles / @bob`. The request was about attempts, questionnaires
  and workspaces; the tab row already says which tab is open.
- Changing the generated workspace skills (`katalog-ask`). The agent learns about `workspace` from the
  MCP tool's argument description; a template change would mark every generated workspace outdated
  (`outdated` is true whenever the core template set changed) for a UI nit.
- Linking an attempt to more than one workspace. The local layout lets one attempt clone show up in
  every workspace (`katalog resume` in `rust-practice` finds the clone made from `go-practice`); the link
  records one — the first.

## The crumbs, page by page

`bob` is the learner, `alice` the kata's author, `go-practice` bob's workspace, `katalog/go-worker-pool`
the kata, `go-worker-pool-1` bob's attempt at it. A crumb in *italics* is plain text; every other crumb
but the last is a link (target in brackets).

The owner fixed the pattern (`|` in his message only marked the crumb boundaries; the kit's `/` stays):
`<profile> / Workspaces / <workspace> / <attempt>`, `… / <workspace> / <questionnaire>` for an ad-hoc one,
`… / <workspace> / <attempt> / <questionnaire>` for a kata quiz.

| Page | Viewer | Before | After |
|---|---|---|---|
| `/attempts/<id>`, worked in `go-practice` | bob | `Attempts / go-worker-pool-1` | `@bob` [/bob] `/ Workspaces` [/bob/workspaces] `/ go-practice` [/bob/workspaces/<ws id>] `/ go-worker-pool` |
| `/attempts/<id>`, no workspace link | bob | `Attempts / go-worker-pool-1` | `@bob` [/bob] `/ Attempts` [/bob/attempts] `/ go-worker-pool` |
| `/attempts/<id>` (either) | alice | `Attempts / go-worker-pool-1` | `@bob` [/bob] `/ `*`Attempts`*` / go-worker-pool` |
| `/attempts/<id>` deleted while open | bob | `Attempts / go-worker-pool-1` | the same crumbs as before the deletion |
| `/q/<id>`, kata quiz or ad-hoc, linked to that attempt | bob | `Questionnaires / Prediction` | `@bob / Workspaces / go-practice / go-worker-pool` [/attempts/<id>] `/ Prediction` |
| `/q/<id>`, linked to an attempt without a workspace | bob | `Questionnaires / Prediction` | `@bob / Attempts / go-worker-pool` [/attempts/<id>] `/ Prediction` |
| `/q/<id>`, linked to the workspace `go-practice` | bob | `Questionnaires / Go maps: where am I?` | `@bob / Workspaces / go-practice / Go maps: where am I?` |
| `/q/<id>`, linked to a kata, or to nothing | bob | `Questionnaires / Reflection` | `@bob / Questionnaires` [/bob/questionnaires] `/ Reflection` |
| `/bob/workspaces/<id>` | bob | `Profiles / @bob` | `@bob / Workspaces / go-practice` |
| `/bob/workspaces/new` | bob | `Profiles / @bob` | `@bob / Workspaces / New workspace` |
| `/bob`, `/bob/katas`, `/bob/workspaces`, `/bob/questionnaires`, … (tabs) | anyone | `Profiles / @bob` | unchanged |

Pages "beneath an attempt": there are none with their own address. Reviews, review requests,
submissions, platform reviews and kata quizzes are sections of `/attempts/<id>`; the only page that hangs
below an attempt is a questionnaire linked to it (`/q/<id>`), covered above.

## Decisions

### 1. The trail starts with `@bob`, not with `Profiles`

The owner wrote `<Profile> > Attempts > …`. `Profiles` is plain text everywhere (there is no directory
of profiles to link to), so on a deep page it would be a dead first crumb that pushes the useful ones off
a phone screen. `@bob` links to `/bob`. The profile's own tabs keep `Profiles / @bob`: there `@bob` is
the current page, and `Profiles` says what kind of page it is.

*Rejected:* `Profiles / @bob / Workspaces / go-practice / …` on every deep page — six or seven crumbs
for a questionnaire, the first never a link.

### 2. `Workspaces` stays between the profile and the workspace

The owner's literal wording for a workspace questionnaire starts with "workspaces", and the existing
workspace page lives at `/bob/workspaces/<id>`, below the profile's Workspaces tab. The crumbs mirror the
address: `@bob / Workspaces / go-practice`. Without the `Workspaces` crumb, `go-practice` would look
like a sibling of the profile's tabs and there would be no one-click way back to the list.

*Rejected:* `@bob / go-practice / …` without the tab crumb — it breaks the rule "a crumb is a page on
the way up" for the list page, and reads differently from the workspace page's own trail. The owner
confirmed the `Workspaces` crumb.

### 3. An attempt is one crumb, named after its kata

The attempt crumb reads the kata's name (`go-worker-pool`) and links to the attempt page; on the attempt
page itself it is the last crumb, so it is plain text. The heading below the crumbs still says whose
attempt it is ("Your attempt", "Attempt by @bob"), as before.

The kata's name rather than the attempt's repository name `go-worker-pool-1`: it is what the learner
recognises. The repository name stays in the resume and clone commands on the page and in the browser tab
title (`go-worker-pool-1 · bob`). The kata page is one click away in the summary card.

*Rejected:*
- `… / <kata> / Your attempt` (two crumbs, the owner's first wording, which this change first followed):
  the owner then fixed the shape to one attempt crumb, `… / <workspace> / <attempt>`. It also made a
  questionnaire's trail six crumbs long.
- `Attempts / <kata>` below the workspace: the owner ruled it out; an attempt with a workspace lives in
  that workspace.
- Linking the attempt crumb to the kata page: the crumb stands for the attempt, and below it hang the
  attempt's questionnaires.

### 4. Where an attempt hangs: its workspace for the learner, `Attempts` otherwise

An attempt worked in a workspace sits under it: `@bob / Workspaces / go-practice / …`. Without a
workspace link (attempts started before this change, attempts started on the web or by an agent that
did not pass one) it sits under the Attempts tab: `@bob / Attempts / …`.

For anyone but the learner the api never returns the workspace (Decision 6), and the page uses
`@bob / Attempts / …` with `Attempts` as plain text: `/bob/attempts` is bob's own tab, alice would land on
the not-found page.

*Rejected:* `@bob / go-worker-pool` for other viewers (no `Attempts` at all) — then the learner's and
the reviewer's trails differ in shape, not just in which crumbs are links.

### 5. A questionnaire hangs under what holds it, else under the Questionnaires tab

- Linked to an attempt: under the attempt, wherever that hangs (Decision 4). The page reads the attempt
  (`GET /api/v1/attempts/{id}`, which it may: the questionnaire's owner is the attempt's learner) for
  the kata name and workspace. The attempt's workspace is *not* copied onto the questionnaire: it would
  be stored twice and could disagree.
- Linked to a workspace: under the workspace.
- Linked to a kata, or to nothing: under `@bob / Questionnaires`. A kata link says what the questions are
  *about*, not where they *live*: the questionnaire is private, the kata page public; and the kata may
  have turned invisible to bob since the link was made, so `Katas / <kata>` could link to a not-found
  page. The Questionnaires tab already shows the kata.
- While the attempt is being read, or when reading it fails: `@bob / Questionnaires / <title>`, so the
  row is never empty for long and never wrong.

*Rejected:* `Katas / go-worker-pool / Reflection` for kata-linked questionnaires (see above).

### 6. The attempt's workspace is a learner-only fact

`GET /api/v1/attempts/{id}` is readable by every signed-in user and the kata author's attempt list
(`GET /api/v1/katas/{owner}/{name}/attempts`) shows other people's attempts. A workspace is private —
even its *name* (`job-hunt-prep`) may say something bob does not want to share. So `workspace` and
`workspaceId` are filled only when the reader is the learner, and are `null` for everyone else, on every
read that returns attempts.

### 7. Links are given as `<owner>/<name>`, returned as `<owner>/<name>` plus `workspaceId`

The CLI knows the workspace as `bob/go-practice` (`.katalog/workspace.json`), and so does an agent working
in it; neither knows the workspace's id without another request. Kata links already use
`<owner>/<name>` and are answered with the kata's *current* path, so renames never break them; the
workspace link does the same. The web app's workspace page is addressed by id (`/bob/workspaces/<id>`),
so reads also carry `workspaceId`.

*Rejected:* a nested object `{"workspace": {"id", "owner", "name"}}` — every other link on these
objects is a flat field (`attempt`, `kata`).

### 8. One link per questionnaire

`attempt`, `kata` and `workspace` stay mutually exclusive (a body with two is `400 bad_request`; the
table's check becomes `num_nonnulls(attempt_id, kata_id, workspace_id) <= 1`). An attempt-linked
questionnaire reaches its workspace through the attempt (Decision 5). A kata quiz body (`quiz`) refuses
`workspace` like it refuses `kata`.

### 9. Refusals

A workspace that does not exist, is not a workspace (`bob/go-worker-pool-1` is an attempt) or is not the
caller's is refused with `400 unknown_workspace` — the same answer for all three, as a workspace of
alice's must look like a missing one (the `workspaces` spec's privacy rule). This mirrors
`unknown_attempt`.

### 10. How the attempt link is set

- `POST /api/v1/attempts {"kata": "katalog/go-worker-pool", "workspace": "bob/go-practice"}` — at start.
  A bad workspace is refused before the fork, so nothing is created.
- `PUT /api/v1/attempts/{id}/workspace {"workspace": "bob/go-practice"}` — later, by the learner only
  (another user's attempt answers `403 forbidden`, as abandoning does). It replaces a link; the CLI only calls
  it when there is none.
- Deleting the workspace sets the link to NULL (`ON DELETE SET NULL`); the attempt falls back to the
  `Attempts` trail.

*Rejected:* only a PUT, called by the CLI after the start — two requests, and an agent using the MCP
tool `start_attempt` could not link in one call.

### 11. CLI

- `katalog start` inside a workspace clone whose `instanceUrl` is the instance it talks to sends
  `workspace` from `.katalog/workspace.json`. If the api answers `unknown_workspace` (the workspace was
  deleted, or the clone belongs to another account), the CLI warns and starts again without the link:
  a stale workspace file must not stop a learner from starting a kata.
- `katalog resume` adds the link with the PUT when the attempt has none and the command runs in such a
  workspace clone; a failure only warns.
- `katalog questionnaire create <file> --journal` sends `workspace` unless the body already has an
  `attempt` or `kata` link or `--attempt` is given (then the attempt link wins; journaling it still works).

### 12. Long trails on a phone

`kt-page` draws the crumbs in one line, every crumb but the last at full width. Five crumbs
(`@bob / Workspaces / job-hunt-practice / go-dejava-zero-values / Prediction: what does a nil map print?`) do not fit 390 px. Every crumb may now shrink and ends in an ellipsis, the last one shrinking least, and the row clips
instead of scrolling the page sideways. The full text stays in the DOM for assistive technology.

*Rejected:* hiding the middle crumbs behind a `…` menu — a new control for a nit.

## Risks / Trade-offs

- [Existing attempts have no workspace] → they keep the `Attempts` trail until `katalog resume` runs in a
  workspace; nothing breaks.
- [The workspace link records one workspace although the clone is visible from several] → it records the
  one the attempt was started (or first resumed) in, which is the one it is worked in for most learners.
- [The questionnaire page makes one more request for attempt-linked questionnaires] → one small read,
  only for the owner, only on load.

## Migration Plan

`00034_workspace_links.sql` adds the two nullable columns with `ON DELETE SET NULL` foreign keys to
`workspaces (id)` and swaps the questionnaire link check. No backfill: the server cannot know where
earlier attempts were worked. Down drops both columns and restores the old check (refusing while a
questionnaire is workspace-linked would be pointless; Down deletes the link first).
