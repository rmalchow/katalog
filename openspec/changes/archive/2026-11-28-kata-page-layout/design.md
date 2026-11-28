## Context

The kata page is one Angular parent component, `KataPage` in
`frontend/projects/www/src/app/pages/kata/kata.ts`, with child routes (`app.routes.ts`, `katas/:owner/:name`):
`''` → `KataOverviewPage` (`overview.ts`) and `files/**` → the Files tab (`files.ts`, matched by
`matcher.ts`). The parent loads the kata once (`GET /api/v1/katas/{owner}/{name}`), its versions, and for
signed-in users the version content, the attempt counts (`GET …/attempts`, answer
`{"started":47,"passed":19,"attempts":[…]}`) and the user's own attempts; the children read those signals.
The header is `kt-page` with slots: `badges` (Draft / Private), `meta` (short link and metadata badges),
`actions` (version `<select>` and "Start attempt"). The tab row is `kt-subnav`
(`frontend/projects/shared/src/kit/data/subnav.ts`), a row of router links styled as tabs, shown only for
published katas.

The backend kata detail is `katas.Detail` in `backend/internal/katas/views.go`: `Summary` (owner, name,
draft, visibility, card metadata, latest version) plus short id/URL, clone URL, creation time and
`DetailMeta` (authors, prerequisites, objectives, suggested persona). Attempts live in the table
`attempts` (`backend/migrations/00007_attempts.sql`), with `kata_id` and `passed_at`.

Two terms used throughout:

- **Versioned tab**: a tab whose content depends on the version picked in the header (`?version=v1.0.0`).
  Overview (instructions of that version) and Files (tree of that version, or of `main`) are versioned.
  Reviews (next-but-two change) is not: a review request concerns a submission, and submissions belong to
  attempts at any version.
- **Sidebar card**: a `kt-card` in a narrow right column. Cards are independent boxes with a heading,
  like GitHub's "About" box on a repository page.

## Goals / Non-Goals

**Goals:**
- A frame that `kata-stars` and `review-requests` fill without touching the layout again: a tab row
  where a tab declares whether it is versioned, and a Stats card that accepts more rows.
- Attempt counts visible to everyone, including anonymous visitors, on every tab.
- A header that does not move between tabs.

**Non-Goals:**
- Discussion (settled out of scope; its tab arrives with its own proposal).
- Stars (`kata-stars`), the Reviews tab and open-request count (`review-requests`).
- Changing what Overview shows of a version's content (instructions, objectives, checks).

## Decisions

### 1. The tab row: one row, tabs carry a `versioned` flag

The parent keeps a list of tabs, each `{label, link, versioned}`:

```ts
tabs = [
  { label: 'Overview', link: [base],            versioned: true  },
  { label: 'Files',    link: [base, 'files'],   versioned: true  },
  // review-requests adds: { label: 'Reviews (3)', link: [base, 'reviews'], versioned: false }
];
```

The child sets `page.tab` as today (`this.page.tab.set('overview')`); the parent derives
`versionLocked = !currentTab.versioned`. When locked, the `<select aria-label="Version">` gets `disabled`
and `aria-describedby` pointing at a short text "Reviews cover every version" (the tab supplies the text).
The control keeps its value, so returning to Overview restores the version from the URL.

*Rejected: hiding the picker on non-versioned tabs.* The owner settled "disabled, not hidden": hiding
makes "Start attempt" jump left between tabs.
*Rejected: two rows (content tabs vs. community tabs, as some code forges do).* Settled against by the
owner: one row.

### 2. The sidebar is part of the parent, not of each tab

`KataPage` renders a two-column body: `<div class="body"><main-column><router-outlet/></main-column>
<aside><kt-kata-sidebar/></aside></div>`. A new component `pages/kata/sidebar.ts` reads the parent's
`kata()` signal. Because it lives in the parent, switching tabs does not re-render or refetch it.

The sidebar shows the **latest** version's metadata (what `GET /api/v1/katas/{owner}/{name}` returns),
whatever version is selected. Example: with `?version=v1.0.0` selected on Overview, the About card still
shows the difficulty of `v1.1.0`. *Rejected: following the selected version.* It would make the sidebar
differ between Overview (versioned) and Reviews (not versioned), and it would need the version content
request, which anonymous visitors cannot make.

### 3. Header badges move into the About card

Today's header `meta` slot shows, for `alice/go-worker-pool`:
`k/7m3q9xk2 [copy] · Go · #concurrency · intermediate · ~45 min · MIT`. After this change the header
keeps only title, the Draft/Private badge and the actions. The summary (the manifest's `summary`, today the page lede)
moves out of the header into the Overview tab, above the rendered instructions (README), so it is not shown twice
(owner, 2026-11-28); it is public metadata, so signed-out visitors see it there too. The About card reads:

```
About
by @alice · Alice Example (link)
MIT
Go · #concurrency
intermediate · ~45 min
k/7m3q9xk2            [copy]
git clone https://www.katalog.acmealias.org/git/alice/go-worker-pool.git  [copy]
```

The Overview tab's own "About" section (`kt-props` with licence, difficulty, …, and "Authors:") is removed
as a duplicate; its **prerequisites** stay in Overview because they belong to the selected version's
content. The Overview "Attempts" section (`Started 47 · Passed 19`) is removed: the Stats card has it.

*Rejected: keeping the badges in the header as well.* Two places showing the same thing; and the header
is where the next changes need room for nothing more, so it should be calm.

### 4. Clone command in the About card for signed-in users only

A published kata's repository is readable only by signed-in users (katas spec "Drafts": "its repository
SHALL become readable by signed-in users"). Showing `git clone …` to an anonymous visitor would offer a
command that answers 401. The draft's "Publish this draft" section in the content keeps its own clone
command and tag instructions.

### 5. Attempt counts become public, on the kata detail

`katas.Detail` gains

```go
type Stats struct {
    AttemptsStarted int `json:"attemptsStarted"`
    AttemptsPassed  int `json:"attemptsPassed"`
}
// Detail: Stats Stats `json:"stats"`
```

filled by `SELECT count(*), count(*) FILTER (WHERE passed_at IS NOT NULL) FROM attempts WHERE kata_id = ?`
(the same query `attempts/handlers.go` runs for `GET …/attempts`). The `katas` package reads the
`attempts` table by SQL, as `search` already does for `sort=popular`; no Go import of `attempts`
(which imports `katas`) is needed.

Example answer for an anonymous `GET /api/v1/katas/alice/go-worker-pool`:

```json
{ "owner": "alice", "name": "go-worker-pool", "title": "Worker pool with channels", …,
  "stats": { "attemptsStarted": 47, "attemptsPassed": 19 } }
```

*Rejected: counts for signed-in users only, as today.* The sidebar would be half-empty for visitors, the
very people deciding whether a kata is worth signing up for; the numbers name no learner. Attempts of a
private kata are never visible to non-writers anyway, because the whole kata answers 404.
*Rejected: a separate `GET …/stats` endpoint.* One more request on every page view, for two integers.

The `stats` object is the extension point: `kata-stars` adds `stars`, `review-requests` adds
`openReviewRequests`, each as its own ADDED requirement, so no later change MODIFIES text this change adds.

### 6. Pass rate from 5 attempts on, as a whole percentage

`round(100 * passed / started)` shown as "40 % pass rate" when `started >= 5`, otherwise omitted. Five
is the proposal's threshold; below it a rate is noise ("1 of 1" is not "100 %"). The rate counts every
version, as the counts do.

### 7. Phone and narrow layouts

Breakpoint: the sidebar sits beside the content from 64rem (1024 px) of viewport width, and below
follows the content in one column, Stats then About. In DOM order the sidebar comes after the content
column, so screen readers and the phone layout read content first without CSS reordering. On the Files
tab, the content column at 1024 px is about 700 px wide; the file tree (`kt-file-tree`) then collapses
behind its existing toggle (today it collapses only below the phone breakpoint).

*Rejected: sidebar first on phones.* The tab's content is what the visitor came for; stats are a glance.

## Risks / Trade-offs

- [The Files pane loses ~280 px of width] → the tree collapses earlier; code blocks scroll horizontally
  as they do today.
- [Public attempt counts may embarrass a new author with "0 attempts"] → acceptable; GitHub shows 0 stars
  too. The pass rate is hidden below 5 attempts.
- [`katas` reading the `attempts` table couples the packages through SQL] → the same pattern as search's
  popular order; a column rename in `attempts` fails the katas tests.

## Migration Plan

No migration and no data change. The frontend and backend ship together; an old frontend ignores
`stats`.

## Open Questions

None.
