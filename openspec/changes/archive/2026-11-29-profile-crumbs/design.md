## Context

**Breadcrumbs today.** Every page of `www` with a heading is wrapped in the kit's page component
`kt-page` (`frontend/projects/shared/src/kit/core/page.ts`). Its input `[crumbs]` is a list of
`{ label, link? }`; it draws them on one line separated by `/` and links every crumb that has a `link`
except the last, which names the page itself.

`page-breadcrumbs` (archived 2026-11-29, see its design.md) settled the trail of everything *below* a
learner's profile: it starts with `@bob` (linking to `/bob`), then the profile tab the thing lives
under, then what contains what — profile → workspace → attempt → questionnaire. The profile layout
(`pages/profile/profile.ts`, the band with the avatar and the tab row above every `/bob/…` address)
draws `@bob` plus whatever the page below hands it through `useProfileCrumbs`
(`pages/profile/profile-crumbs.ts`); when the page hands nothing, it falls back to `Profiles / @bob`.
That fallback is what every tab shows today. The owner's complaint "'Overview' still has 'Profile' >
<handle>" is about it.

**Questionnaires today.** A questionnaire (`/q/<id>`) is linked to at most one of an attempt, a kata or
a workspace (`questionnaires.attempt_id` / `kata_id` / `workspace_id`, checked by
`num_nonnulls(...) <= 1`), or to nothing. Who creates which:

| Link | Created by | Example |
|---|---|---|
| attempt | a kata quiz (`katalog questionnaire create --from answers/prediction.yaml`), or an agent passing `attempt` | `Prediction` of bob's attempt at `katalog/go-worker-pool` |
| workspace | `katalog questionnaire create maps.yaml --journal` in a workspace clone; an agent passing `workspace` | `Go maps: where am I?` in `go-practice` |
| kata | an agent passing `kata` | `Reflection` about `alice/go-worker-pool` |
| nothing | an agent outside any workspace clone, or one that passed no link; questionnaires older than `page-breadcrumbs` | `Before we start` |

All of them are listed on the own profile's Questionnaires tab, `/bob/questionnaires`. The attempt page
already lists the attempt's questionnaires for the learner ("Questionnaires on the attempt page": every
status, open ones included, each linking to `/q/<id>`, refreshing on `questionnaire.*` events). The
workspace page lists none.

**How an open questionnaire is found today, without the tab.** Checked in the code:

- `questionnaire.created` makes every open `www` tab show a toast "Claude Code has 4 questions for you"
  with an Answer control linking to `/q/<id>` (web-app "Questionnaire toasts");
- the same event leaves an inbox notification of type `questionnaire_created` whose link is "Answer" →
  `/q/<id>` (`backend/internal/questionnaires/notify.go`);
- `create_questionnaire` (MCP) and `katalog questionnaire create` show the page in the learner's
  following tabs, or open the browser, and print the URL.

So no open questionnaire depends on the tab to be found; the tab was the place to find it *again*.

## Goals / Non-Goals

**Goals:**

- One trail shape for every page under a profile: `@bob / <Tab> / …`, the profile's own tabs included.
- The same for the other page with an Overview tab, the kata page.
- No Questionnaires tab; every questionnaire still listed somewhere its owner will look.

**Non-Goals:**

- The Katas section (`/katas`, `/katas/mine`, `/katas/attempts`): it has no crumbs at all today. Its
  heading `Katas` is the top of the trail; `Katas / My katas` would repeat the heading in the row above
  it. Unchanged.
- The admin app (`admin.…`): its own band and its own crumbs, not part of the request.
- A `workspace` filter in MCP `list_questionnaires` and CLI `questionnaire list`: the web app needs it,
  agents have not asked; the api filter is there when they do.

## The crumbs, page by page

`bob` is the learner and viewer unless said otherwise; `alice` another user. A crumb in *italics* is
plain text; every crumb but the last links (target in brackets).

| Page | Before | After |
|---|---|---|
| `/bob` (Overview) | *`Profiles`*` / @bob` | `@bob` [/bob] `/ Overview` |
| `/bob/katas` | *`Profiles`*` / @bob` | `@bob / Katas` |
| `/alice`, viewed by bob | *`Profiles`*` / @alice` | `@alice` [/alice] `/ Overview` |
| `/alice/katas`, viewed by bob | *`Profiles`*` / @alice` | `@alice / Katas` |
| `/bob/inbox` | *`Profiles`*` / @bob` | `@bob / Inbox` |
| `/bob/inbox/<id>` | *`Profiles`*` / @bob` | `@bob / Inbox` [/bob/inbox] `/ Claude Code has 4 questions for you` |
| `/bob/attempts` | *`Profiles`*` / @bob` | `@bob / Attempts` |
| `/bob/workspaces` | *`Profiles`*` / @bob` | `@bob / Workspaces` |
| `/bob/workspaces/<id>` | `@bob / Workspaces / go-practice` | unchanged |
| `/bob/workspaces/new` | `@bob / Workspaces / New workspace` | unchanged |
| `/bob/settings/tokens` | *`Profiles`*` / @bob` | `@bob / Settings` [/bob/settings] `/ Tokens` |
| `/bob/questionnaires` | *`Profiles`*` / @bob` | redirects to `/bob` |
| `/q/<id>`, linked to a kata or to nothing | `@bob / Questionnaires` [/bob/questionnaires] `/ Reflection` | `@bob / Overview` [/bob] `/ Reflection` |
| `/q/<id>`, linked to an attempt or a workspace | `@bob / Workspaces / go-practice / …` | unchanged |
| `/attempts/<id>` | `@bob / Workspaces / go-practice / go-worker-pool` | unchanged |
| `/katas/alice/go-worker-pool` | `Katas` [/katas] `/ go-worker-pool` | `Katas / go-worker-pool` [/katas/alice/go-worker-pool] `/ Overview` |
| `/katas/alice/go-worker-pool/files/main.go` | `Katas / go-worker-pool` | `Katas / go-worker-pool / Files` |
| `…/reviews`, `…/settings` | `Katas / go-worker-pool` | `Katas / go-worker-pool / Reviews`, `… / Settings` |

## Decisions

### 1. A tab names itself in the trail, Overview included

The owner first only objected to `Profiles` ("'Overview' still has 'Profile' > <handle>"). The first
draft of this change answered with `@bob` alone on the Overview and `@bob / Workspaces` on the other
tabs. The owner then added: "we CAN put the overview pages on the breadcrumb too." So every tab, the
Overview too, reads `@bob / <Tab>`, and the tab crumb is plain text there, because it is the page
itself.

This makes the rule a learner can read off any trail the same everywhere: *the second crumb is the
profile tab you are under*. `/bob/workspaces` reads `@bob / Workspaces`, `/bob/workspaces/<id>` reads
`@bob / Workspaces / go-practice`: going one level deeper adds one crumb and changes nothing before it.

`@bob` and `Overview` both lead to `/bob`. That is the price of the uniform shape; `@bob` stays a link
on every trail because on every page but the Overview it is the quickest way back.

*Rejected:*
- `Profiles / @bob` on the tabs (today): `Profiles` is a dead first crumb, there being no directory
  of profiles, and the tabs then read differently from every page below them.
- `@bob` alone on the Overview, `@bob / <Tab>` elsewhere (this change's first draft): the owner
  overruled it.
- No tab crumb on any tab (`@bob` everywhere): then `/bob/workspaces` and `/bob/workspaces/<id>` differ by
  two crumbs, and the trail says nothing the tab row does not.

### 2. A page that picks a sub-tab or an item adds its name

`/bob/settings/tokens` shows the Settings tab with its own second row of tabs (Profile, Security,
Tokens, …) and reads `@bob / Settings / Tokens`; `/bob/inbox/<id>` shows one notification and reads
`@bob / Inbox / <its title>`. This is what the workspace pages already do (`@bob / Workspaces /
go-practice`): the trail follows the address.

`Settings` links to `/bob/settings`, which redirects to `/bob/settings/profile` (web-app "Profile
settings"). The crumb links to the tab rather than a fixed sub-tab so that it says "the Settings tab",
as the tab row's link does.

While the notification loads, its crumb reads `Notification` (the browser tab's title for that route).

*Rejected:* stopping at `@bob / Settings` — the address goes deeper than the trail, unlike everywhere
else.

### 3. The kata page gets the same treatment

The owner asked to check any other page with an overview tab. The kata page is the only one in `www`:
tabs Overview, Files, Reviews and (for writers) Settings. Its trail was `Katas / go-worker-pool` on
every tab; it becomes `Katas / go-worker-pool / <Tab>`, and `go-worker-pool` now links to the kata's
Overview (with the selected `?version=` kept, like the Overview tab's own link). The tab crumb uses the
tab's plain name: `Reviews`, not `Reviews (2)` with the open request count the tab row shows.

A file below the Files tab (`/files/cmd/main.go`) still reads `… / Files`: the Files tab shows the
file's path in its own tree and header, and one crumb per directory would be a second file browser.

*Rejected:* `Katas / alice / go-worker-pool / …` — the owner is in the line under the title already
(page-header-band Decision 4).

### 4. `/bob/questionnaires` redirects to `/bob`

Old links exist: browser history, bookmarks, the agent-navigation target `questionnaires` of older CLI
and MCP builds, earlier e2e notes. A redirect to the profile lands them where the questionnaires
without a better home now are (Decision 5); the query (`?status=open`) is dropped because the Overview
has no such filter. Another user's `/alice/questionnaires` redirects to `/alice` too: it reveals
nothing, the Overview of alice is public to bob anyway.

*Rejected:* the not-found page — it breaks every old link for no gain.

### 5. Where each questionnaire is listed now

| Link | Listed on | Crumb |
|---|---|---|
| attempt | the attempt page's Questionnaires section (unchanged) | `@bob / … / go-worker-pool / Prediction` |
| workspace | a new Questionnaires section on `/bob/workspaces/<id>` | `@bob / Workspaces / go-practice / Go maps: where am I?` |
| kata, nothing | a new Questionnaires section on the own `/bob` Overview | `@bob / Overview / Reflection` |

The workspace page and the Overview share one section component (`kt-questionnaires-section`,
`pages/questionnaire/questionnaires-section.ts`): each row shows the title, the status, and the creation
date — or the time left while open — linking to `/q/<id>`; the Overview's rows also name the linked kata (`alice/go-worker-pool`). The section asks
`GET /api/v1/questionnaires` with its filter (`attempt=<id>`, `workspace=<id>`, or `attempt=none&
workspace=none`) and `limit=100`, refreshes on every `questionnaire.*` event, and is absent when it lists
nothing — the attempt page already behaved so. The attempt page keeps its own list (same columns but the
time left): it only refreshes on events for its attempt and only asks for the learner, and rewriting a
working section was not part of the request. On someone else's profile the Overview never asks (the
api would answer with the *viewer's* questionnaires, which do not belong on alice's page).

Why the Overview for the leftovers: they belong to no workspace or attempt, so the only thing that holds
them is the learner; the Overview is the learner's page that every signed-in visit passes, and the
section is absent for most learners, whose questionnaires all sit in workspaces or attempts.

*Rejected:*
- Under the Inbox: the inbox lists notifications, which are already there for agent-created
  questionnaires (`questionnaire_created`, "Answer"); a second list of a different kind of record in
  the same card would confuse both.
- Under the kata page, for kata-linked ones: a kata link says what the questions are about, not where
  they live; the questionnaire is private and the kata page public (page-breadcrumbs Decision 5).
- Keeping a slimmed Questionnaires tab for the leftovers: the owner wants the tab gone.
- `@bob / Reflection` as the leftover's crumb: it breaks "the second crumb is a tab" (Decision 1).

### 6. Sections are short lists, not paged tabs

The old tab had a status filter (all / open / submitted) and numbered paging. A section shows the newest
100 and, when there are more, says "Showing the newest 100 of 130". A workspace or an attempt collects a
handful of questionnaires; a learner with more than a hundred unlinked ones is not a case worth paging
for yet.

*Rejected:* carrying the filter and pager into each section — three copies of tab machinery, and query
parameters (`?page=2`) on the Overview and the workspace page that would mean nothing to the rest of
those pages.

### 7. The listing api takes `workspace` and `none`

`GET /api/v1/questionnaires?workspace=<id>` lists one workspace's questionnaires, like `attempt=<id>`
already does for attempts. `none` for either means "without that link":
`?attempt=none&workspace=none` lists those linked to a kata or to nothing. The workspace is given by id
because that is what the workspace page has (`/bob/workspaces/<id>`). A malformed value answers
`400 bad_request`, as a malformed `attempt` does today.

*Rejected:*
- A separate parameter (`linked=none`, `holder=profile`): a new vocabulary for something two existing
  filters express.
- Filtering in the browser over all questionnaires: unbounded, and the counts would be wrong.

### 8. The navigate target `questionnaires` shows `/bob`

`POST /api/v1/navigate {"target":"questionnaires"}` (MCP `show_in_browser`, `katalog open
questionnaires`) answered `/bob/questionnaires`. It now answers `/bob`, labelled `@bob` like the
`profile` target. The target stays, so older clients keep working.

*Rejected:* removing the target — `katalog open questionnaires` of a CLI build from yesterday would get
`400 bad_request`.

### 9. Deleting a questionnaire returns to its parent

After a questionnaire is deleted on its page, the browser showed the Questionnaires tab. It now shows
the page its breadcrumb names last before the title: the attempt page, the workspace page, or the
Overview — where the deleted questionnaire was listed.

## Risks / Trade-offs

- [The tab crumb repeats the current tab of the tab row] → accepted by the owner for the uniform shape.
- [Leftover questionnaires on the Overview are less visible than a tab] → open ones are announced by
  toast and inbox notification regardless; most questionnaires live in workspaces and attempts.
- [Sections stop at 100] → said on the page; paging can come when someone has that many.
- [The generated workspace skill `katalog-ask` still says "All of the learner's questionnaires are at
  <instance>/<handle>/questionnaires"] → that address now redirects to the Overview, which lists only
  the unlinked ones. Changing the template would mark every generated workspace outdated (`outdated` is
  true whenever the core template set changed) for one sentence; it is left for the next template
  change, as `page-breadcrumbs` did with its own skill nit.

## Migration Plan

No data change. The route `/<handle>/questionnaires` becomes a redirect; the navigate target's path
changes in place.
