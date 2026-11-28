## Why

The kata page `/katas/<owner>/<name>` (Angular component `frontend/projects/www/src/app/pages/kata/kata.ts`
with the child routes `overview.ts` and `files.ts`) shows today, top to bottom:

```
Worker pool with channels                                   [v1.1.0 ▾] [Start attempt]
k/7m3q9xk2 [copy]  Go  #concurrency  intermediate  ~45 min  MIT        ← "metadata badges" in the header
Overview | Files                                                       ← the tab row (kt-subnav)
  Your attempts …
  Attempts:  Started 47 · Passed 19                                    ← only for signed-in users
  About:     licence, difficulty …, prerequisites, authors
  Instructions …
```

It is a page about the kata's *content*. The shaping proposal `docs/proposals/kata-sections/` wants it to
become the home of *everything* about a kata: stars (change `kata-stars`), review requests (change
`review-requests`, with a third tab "Reviews") and later a Discussion tab. None of those has a place on
today's page: the header is already a strip of badges, and a count like "3 open review requests" would
have to go somewhere in the Overview content, where it disappears on the Files tab.

This change builds the frame the next changes fill: a row of tabs, a sidebar that is the same on every
tab, and attempt counts that anyone can see. It is the first of five changes split out of the proposal
(`docs/proposals/kata-sections/changes.html`, S1), and it has no dependency.

## What Changes

- **One row of tabs** below the header: Overview and Files today; Reviews (change `review-requests`) and a
  later Discussion join the same row. The owner settled "one row of tabs" on 2026-11-28 (proposal, Settled).
  A tab is either **versioned** (its content depends on the version picked in the header: Overview shows
  that version's instructions, Files that version's tree) or **not versioned** (Reviews covers every
  version). On a tab that is not versioned the version picker stays exactly where it is but is
  **disabled**, so the header does not jump when switching tabs; "Start attempt" stays enabled
  everywhere.
- **A sidebar of cards**, the same on every tab:
  - **Stats**: attempts started and passed, and a pass rate once 5 attempts exist ("1 of 1 passed" must
    not read as "100 %"). The star button (`kata-stars`) and the open review requests (`review-requests`)
    join this card later.
  - **About**: everything the header shows as badges today (languages and tools with their icons,
    topics, difficulty, estimated minutes, licence) plus the owner and authors, the short link with its
    copy control (moved from the header), and the clone command for signed-in users.
- **Phones**: the sidebar drops below the tab's content, Stats first.
- **Files**: keeps its fixed-height pane, now in a content column narrower by the sidebar's width; the
  tree collapses behind a button earlier.
- **api**: the kata detail `GET /api/v1/katas/{owner}/{name}` gains `stats: {attemptsStarted,
  attemptsPassed}`, readable by everyone who may read the kata, anonymous visitors included. Today the
  same numbers come from `GET /api/v1/katas/{owner}/{name}/attempts` (field `started`, `passed`), which
  needs sign-in; that endpoint stays unchanged.

Not in this change: Discussion (out of scope by the owner's decision; it arrives with its own proposal),
the star button, the Reviews tab.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `katas`: ADDED requirement "Kata stats" (attempt counts on the kata detail, public).
- `web-app`: ADDED "Kata page layout" (tab row, versioned tabs, disabled picker, sidebar, phone layout)
  and "Kata sidebar" (Stats and About cards); MODIFIED "Kata page" (attempt counts and the clone command
  leave the content), "Kata files" (Files is a versioned tab in a narrower column) and "Kata short link"
  (moves from the header into the About card).

## Impact

- Backend: `backend/internal/katas/views.go` (`Detail` gains `Stats`), `handlers.go` (`detail` counts
  attempts with one aggregate query over `attempts` by `kata_id`). No migration, no new endpoint, no new
  environment variable.
- Frontend: `pages/kata/kata.html|ts` (header without badges, tab row, two-column body, sidebar),
  new `pages/kata/sidebar.ts`, `overview.html|ts` (drops its "Attempts" and "About" sections; keeps
  prerequisites, persona and instructions), `files.ts` (narrower column, earlier collapse). Kit:
  `kt-card` and `kt-stat` exist; the `kt-subnav` tab row is reused.
- Specs: `katas`, `web-app`. Other drafts: `kata-export` adds an export menu to the kata page's header
  actions, which this change keeps in place.
