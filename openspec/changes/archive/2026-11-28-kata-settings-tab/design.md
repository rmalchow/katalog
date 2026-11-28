## Context

The kata page is one Angular *layout route* (a parent route whose component renders the shared frame,
here heading, version control, tab row and sidebar, and a `<router-outlet>` for the child) with one
child route per tab, declared in `frontend/projects/www/src/app/app.routes.ts`:

```ts
{ path: 'katas/:owner/:name', loadComponent: … KataPage, children: [
    { path: '', pathMatch: 'full', … KataOverviewPage },     // /katas/alice/go-worker-pool
    { matcher: filesMatcher, … KataFilesPage },              // …/files, …/files/pool.go
    { path: 'reviews', … KataReviewsPage },                   // …/reviews
] }
```

Each child injects the parent `KataPage` and reads its signals (`kata`, `mayWrite`, `clone`, …); in its
constructor it sets `page.tab` so the parent knows which tab is current (that drives the version
control: Overview and Files are *versioned*, they show the version selected in the header; Reviews is
not, and the control is disabled with a note).

The owner of a kata is the only person (plus admins for `katalog`'s katas) who may rename it, change
its visibility, publish a draft or delete one. `KataPage.mayWrite` is the browser's guess of that
(`k.owner === me.handle || (k.owner === 'katalog' && me.role === 'admin')`); the api decides and
answers `403 forbidden` otherwise.

## Goals / Non-Goals

**Goals:** one place for the kata's housekeeping, reachable by URL, invisible to everyone else; the
clone command readable on one line where there is room for it.

**Non-goals:** new operations (transfer ownership, archive a published kata, edit the manifest in the
browser); any api, CLI or MCP change; the admin app.

## Decisions

### Decision 1: Settings is a fourth tab, not versioned, last in the row

```
alice:  Overview | Files | Reviews | Settings
bob:    Overview | Files | Reviews
```

It is a sibling child route `{ path: 'settings', … KataSettingsPage }`. In `KataPage.tabs` it is a
`KataTab` with `key: 'settings'`, `versioned: false`, `note: 'Settings cover every version'`, pushed
only when `mayWrite()` is true. Not versioned because nothing on it depends on the selected version:
renaming `go-worker-pool` renames all its versions. The header keeps the disabled version control
exactly as on Reviews, so the header does not jump.

Last in the row, because it is the tab a learner never needs, as on GitHub and GitLab where Settings is
the last repository tab.

*Rejected:* a gear button in the header opening a dialog. A dialog has no address, so "Publish this
draft" could not be linked from the draft's Overview, and the e2e tests could not open it directly.
*Rejected:* keeping the danger zone below the outlet but only on Overview. The Overview is what
learners read; housekeeping there is noise for the author too, and the owner asked for a separate tab.

### Decision 2: who reaches `/settings`, and what everyone else gets

Three visitors open `https://www.katalog.acmealias.org/katas/alice/go-worker-pool/settings`:

| visitor | gets |
|---|---|
| `alice` (owner) | the kata page, Settings tab current |
| `bob`, signed in | the not-found page, *without* the kata's header and tabs |
| signed out | `/signin?returnTo=%2Fkatas%2Falice%2Fgo-worker-pool%2Fsettings` |

This copies the convention the spec already has for own-only profile tabs (requirement "Own profile
tabs": `bob` opening `/alice/inbox` sees the not-found page, as for `/nobody/inbox`; signed-out
visitors go to sign-in). Not-found rather than "forbidden" because it tells `bob` nothing he could not
learn otherwise, and because it is what the app already does everywhere for things a user may not see
(drafts and private katas are answered 404 by the api).

**Mechanism.** The profile tabs use a `canMatch` guard (`ownTab` in `pages/profile/own-tab.ts`): a
route whose `canMatch` returns `false` is skipped as if it did not exist, the router keeps looking, and
`/katas/alice/go-worker-pool/settings` ends at the app's last route `{ path: '**' }`, the not-found
page. Since that page is not inside the kata's layout route, the kata's header is not shown, and the
settings component is never created. The new guard `kataWriter` (`pages/kata/kata-writer.ts`):

1. signed out → `true` (match), and the route's `canActivate: [authGuard]` sends to sign-in with
   `returnTo`;
2. the owner segment of the URL equals the user's handle (case-insensitive) → `true`;
3. otherwise one `GET /api/v1/katas/<owner>/<name>`: `true` when the user may write the answer
   (owner equals handle, or `katalog` and the user is an admin), `false` on any other answer, a 404
   included.

Step 3 covers admins on `katalog`'s katas and an owner whose handle changed (`/katas/alicia-old/…`
still reaches the kata through the api's redirect). Step 2 keeps the common case free of a request.

*Rejected:* rendering `kt-not-found` from `KataPage` when the tab is `settings` and `mayWrite()` is
false. The page loads first, so the header would flash; and the router outlet lives inside the
`@if (kata())` branch, so swapping the whole page out also removes the outlet, after which no child
can set `tab` back: following a link to Overview from the not-found branch would stay stuck on it.
*Rejected:* redirecting `bob` to the Overview. It hides that the address was wrong and differs from
the profile tabs.

The guard is a convenience, not security: the api still answers every write with `403` for a user
who may not write. When the session ends while Settings is open, the tab disappears from the row and
the settings component shows nothing (its template is behind `mayWrite()`).

### Decision 3: what the tab holds, and which parts stay locked

```
┌ Publish this draft ────────────────────────────── (drafts)
│ Clone the repository, push your files to main, then publish the first version by pushing a tag.
│ $ git clone https://www.katalog.acmealias.org/git/alice/rust-lifetimes.git   [copy]
│ $ git tag v1.0.0 && git push origin v1.0.0                                    [copy]
└
┌ General ──────────────────────────────────────────────────────────
│ Visibility                                                   [Make private]   (published)
│ Signed-in users can find and read the kata. Making it private hides it …
│ ────────────────────────────────────────────────────────────────
│ Rename                                    New name [___________] [Rename]
│ Old links and clones keep working through a redirect, until the name is used again.
└
┌ Danger zone ─────────────── Type rust-lifetimes to unlock [______] (drafts)
│ Delete draft                                                 [Delete draft]
└
```

- *Rename* and *Visibility* leave the lock. The lock (typing the name) exists so that an irreversible
  step is not one stray click away. Renaming is reversible (rename back; the old name keeps
  redirecting) and so is making a kata private ("Make readable" undoes it). Behind the lock they also
  made a two-field ritual of an ordinary edit.
- *Make private* still takes two clicks: it uses the kit's `kt-confirm` ("Make private" → "✓ Make
  go-worker-pool private" / "Cancel"), because the first click immediately hides the kata from every
  learner who is browsing it. *Make readable* is one click: nothing is lost by it.
- *Delete draft* stays in the danger zone, with lock and confirmation, as today: it deletes the
  repository for good.
- The rows reuse `kt-danger-op` (heading, muted text, controls at the right edge) inside a plain
  `kt-section` "General". Despite its name the component has no danger styling of its own; the red
  border belongs to the section with `tone="danger"`. Reusing it keeps the same row rhythm in both
  sections and gives `kt-confirm` the right-edge alignment (`CONFIRM_ALIGN = 'end'`, so the confirm
  button appears where the first click was).
- After a rename the browser goes to `/katas/alice/go-bounded-workers/settings`, staying on the tab
  where the user acted (before: the Overview, from which a draft then bounced to Files).

*Rejected:* one section per setting ("Visibility", "Rename" each a `kt-section`). Two one-line boxes
read heavier than one section with two rows, and each would repeat its heading as the row's heading.
*Rejected:* keeping everything inside the danger zone, only moved to the tab. The owner listed
visibility and rename next to, not inside, the danger zone.

### Decision 4: the Overview always opens with Clone, Summary, README

The owner asked (2026-11-28, while this change was in progress) that the Overview have the *same
structure for every kata*: draft, published, private, any version selected. Three sections, always, in
this order, each saying so when it has nothing to show instead of disappearing:

```
signed in, published alice/go-worker-pool          signed in, empty draft alice/rust-lifetimes
┌ Clone ─────────────────────────────────────┐     ┌ Clone ─────────────────────────────────────┐
│ $ git clone https://www.katalog.acmealias… │     │ $ git clone https://…/rust-lifetimes.git   │
└────────────────────────────────────────────┘     └────────────────────────────────────────────┘
┌ Summary ───────────────────────────────────┐     ┌ Summary ───────────────────────────────────┐
│ Process a batch of jobs with a fixed …     │     │ No summary yet.                            │
└────────────────────────────────────────────┘     └────────────────────────────────────────────┘
┌ README ────────────────────────────────────┐     ┌ README ────────────────────────────────────┐
│ What is a worker pool? …  (rendered)       │     │ No README yet.                             │
└────────────────────────────────────────────┘     └────────────────────────────────────────────┘
Your attempts · Teacher instructions ·
Objectives · Prerequisites · Suggested persona
```

- **Clone**: the existing `kt-copy-command` (monospace block, copy button, wraps instead of
  scrolling), unchanged, now across the whole content column: about 80 rem on a laptop, so the
  command fits on one line; on a phone it wraps to three. Signed out the section says "Sign in to clone
  the repository." (the git endpoint answers anonymous clients 401). The URL comes from the kata
  detail's `cloneUrl`, falling back to `<origin>/git/<owner>/<name>.git`, so in practice it is always
  there; the "No clone URL is available" text exists for the empty case the owner named.
- **Summary**: the manifest's `summary` of the selected version, or "No summary yet." (every draft:
  without a published version there is no manifest the api has read).
- **README**: `GET /api/v1/katas/<owner>/<name>/files/README.md`, with `ref` = the `?version=` in the
  address, or none, so the api picks its default: the latest version, `main` for a draft. That is
  exactly what the Files tab shows first. A 404 (no such file, or a draft without commits) reads "No
  README yet."; a binary or too large file says so; other errors show the error in the section. Signed
  out the section offers sign-in and nothing is requested (the files api answers 401). The README
  refreshes on `kata.updated` (a push to a draft's `main`) and `kata.version.published`.

**What about the learner instructions?** Until now the Overview's main section was "Instructions",
the version's resolved learner instructions. In practice they *are* the README: the example
`examples/katas/go-worker-pool/katalog.yaml` says `instructions: learner: file: README.md`, and so does
the template authors start from. Showing both would print the same page twice. So an "Instructions"
section appears after the README only when the learner instructions differ from the README's text
(the manifest names another file or inline text); otherwise the README section is the instructions.

**Which sections stay after the three?** The owner's "nothing else on Overview" came with "(publish /
visibility / rename / danger zone live in Settings)". We read it as: no housekeeping on the Overview.
The learner's material (own attempts, teacher instructions, objectives with their checks,
prerequisites, suggested persona) stays below the three fixed sections for a published kata; removing
it would take away what a learner reads before starting and is not something the request spelled out.
A draft has none of it, so a draft's Overview is exactly the three sections. *Flagged for the owner.*

The draft hint "No version published yet, see Settings" that an earlier draft of this change put on
the draft's Overview was dropped again: the Settings tab is visible in the tab row, and the owner asked
for nothing but the three sections.

*Rejected:* keeping the clone command in the About card with `white-space: nowrap` and horizontal
scrolling: a 17.5-rem box that scrolls hides most of the URL. *Rejected:* only a copy button ("Copy
clone URL"): the command should stay visible so people see what they copy. *Rejected:* hiding empty
sections: the owner wants the Overview to look the same for every kata, so an author sees at a glance
what is missing.

### Decision 5: the sidebar stands beside the full content column, not inside it

The owner also asked (2026-11-28) that the sidebar stop squeezing the tab. Before, the page's header,
the tab row and a two-column grid (`minmax(0, 1fr) 17.5rem`) all lived in the shell's content column,
`main` with `max-width: calc(--content-max-width + 2 × --space-6)` (80 rem + padding, in
`frontend/projects/shared/src/kit/shell/shell.scss`). The tab underline ran to the column's right
edge, but the tab's content got only 80 − 17.5 − 1.5 = 61 rem; on Files the tree and the code shared
that.

Now the header, the tab row and the tab's content have the full regular column (80 rem, the width of
every other page) and the sidebar hangs to the right of it:

```
1920 px viewport (www has no side nav, so main may use the whole width)
│← (1920 − 1584)/2 →│ header ······························· │      │                 │
                    │ Overview  Files  Reviews  Settings      │      │                 │
                    │─────────────────────────────────────────│ 24px │ ┌ Stats ──────┐ │
                    │ tab content, 1280 px = 80rem            │      │ └─────────────┘ │
                    │                                         │      │ ┌ About ──────┐ │
                    │                                         │      │ 280 px = 17.5rem│
1440 px: 80 + 1.5 + 17.5 rem do not fit → column as on any page, sidebar below the tab content
```

Two pieces, both in the shared kit, no negative margins:

1. **A shell layout `aside`** (`ShellLayout` in `shell.ts`): like `app`, but `main`'s max-width is
   `--content-max-width + --space-5 + --page-aside-width + 2 × --space-6` (new token
   `--page-aside-width: 17.5rem` in `_tokens.scss`). The kata route sets `data: { layout: 'aside' }`.
   The shell reads `data.layout` from the deepest activated route; that now means the deepest route
   *that sets one*, because the kata's tab routes (`files`, `reviews`, `settings`) do not inherit their
   parent's data under Angular's default `paramsInheritanceStrategy: 'emptyOnly'`. No existing route
   with a layout has children, so nothing else changes.
2. **`kt-page` slots `[tabs]` and `[aside]`** (`kit/core/page.ts`): the page wraps head, tabs, body
   and aside in a grid capped at `--content-max-width` and centred, which is where a regular page's
   column is anyway. A container query on `kt-page` (`min-width: 99rem` = 80 + 1.5 + 17.5; container
   queries take no `var()`) switches to two columns, areas `'head .' 'tabs .' 'body aside'`, so the
   aside's top is level with the tab's content and the column stays exactly 80 rem. Below 99 rem the
   aside follows the body: on a 1440 px laptop the Stats and About cards come after the tab's content,
   as on phones. Slots that receive nothing collapse, so every other page renders as before.

On which viewports is the sidebar beside the content? `main` needs 80 + 1.5 + 17.5 rem + 2 × 2 rem
padding = 103 rem = 1648 px. So from about 1650 px wide; below that the column is never narrowed and
the sidebar moves below. That makes 1440 px laptops show the cards after the content, which is the
trade the owner asked for ("the column must never be squeezed").

*Rejected:* negative margins or `position: absolute` to push the aside into `main`'s padding: at 1920
px a centred 80-rem column leaves only (1680 − 1328)/2 ≈ 176 px on the right, too little for 17.5 rem,
and an absolutely positioned sidebar no longer pushes the footer down. *Rejected:* a CSS `:has()`
rule widening `main` when a page has an aside: it reaches across component boundaries from a global
stylesheet; the route data says the same thing explicitly. *Rejected:* shrinking the sidebar (e.g.
14 rem) so it fits at 1440 px: the About card already wraps its topics and the owner asked for the
column to win.

### Decision 6: the Files tab keeps its own clone commands

The Files tab shows the clone command for an empty draft ("Nothing pushed yet") and for a file too
large to show. Those are answers to "how do I get this file", in place; they are not the sidebar's
clone command and stay.

## Risks / Trade-offs

- [The guard makes one extra `GET` of the kata when the URL's owner is not the user's handle] → only
  on `/settings` and only for admins or stale handles; the request is small.
- [Bookmarks into the old danger zone] → there were none: the danger zone never had an address.
- [Admins see Settings on every `katalog` kata] → intended: they may already rename and delete those.
- [Laptops (1440 px) lose the sidebar beside the content] → it follows the content instead; the
  owner chose the full column over the sidebar.
- [The README is one more request per Overview visit] → small, and it replaces reading the same text
  from the instructions twice.

## Migration Plan

None: frontend only, no stored state.
