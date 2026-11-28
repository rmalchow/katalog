## Why

The kata page `/katas/<owner>/<name>` (Angular parent component
`frontend/projects/www/src/app/pages/kata/kata.ts`, one child component per tab: `overview.ts`,
`files.ts`, `reviews.ts`) has a row of tabs and a sidebar of two cards, Stats and About (change
`kata-page-layout`, archived 2026-11-28). The housekeeping of a kata, the things only its author does,
was added before the tabs existed and never moved into them:

```
Worker pool with channels                                  [v1.2.0 ▾] [Start attempt]
Overview | Files | Reviews                                   ┌ Stats ───────────────┐
┌ Open ───────────────────────────────┐                      │ 12 attempts · 5 pass │
│ @bob · go-worker-pool-1 · …         │                      └──────────────────────┘
└─────────────────────────────────────┘                      ┌ About ───────────────┐
┌ Danger zone ─── Type go-worker-pool to unlock [______] ┐   │ by @alice · MIT      │
│ Rename · Make private                                  │   │ k/7m3q9xk2 [copy]    │
└────────────────────────────────────────────────────────┘   │ $ git clone https:// │
                                                             │ www.katalog.acmeali… │
                                                             │ /git/alice/go-worke… │
                                                             └──────────────────────┘
```

- The **danger zone** (the kit component `kt-danger-zone`: a red-bordered section that stays locked
  until you type the kata's name, then reveals its operations) is rendered by `kt-kata-danger`
  directly below the `<router-outlet>` in `kata.html`. So it ends *every* tab: on the Reviews tab above
  it looks like it belongs to the review requests. On Files it sits below a 40-rem file viewer.
- **"Publish this draft"** (clone, push to `main`, push a tag `v1.0.0`) sits on the draft's Overview
  tab, mixed with what a learner would read there.
- The **clone command** (`git clone https://www.katalog.acmealias.org/git/alice/go-worker-pool.git`)
  sits in the About card. The card is 17.5 rem wide, the command has no spaces in its URL, so it breaks
  into three or four lines at arbitrary characters (the `kt-copy-command` component wraps "anywhere"
  rather than scroll).

The owner asked on 2026-11-28 for a separate Settings tab for the housekeeping, and for the clone
command to move to the Overview at full width.

## What Changes

- **A fourth tab, Settings**, at `/katas/<owner>/<name>/settings`, offered only to users who *may
  write* the kata. "May write" is the api's existing rule (`repos.CanWrite` in
  `backend/internal/repos/access.go`): the kata's owner, or an admin for a kata owned by `katalog`
  (repositories without an owning user). It is the same rule that already decides who may rename,
  delete or set the visibility, so nobody gains or loses a capability.
- The tab holds, top to bottom:
  1. **Publish this draft** (drafts only): the clone command and `git tag v1.0.0 && git push origin
     v1.0.0`, moved unchanged from the Overview.
  2. **General**: *Visibility* (published katas only: "Make private", now behind a two-step
     confirmation, or "Make readable") and *Rename* (a name field and a button). Both used to be behind
     the danger zone's lock.
  3. **Danger zone** (drafts only): "Delete draft", still locked by typing the name, still two-step.
     A published kata cannot be deleted (the api answers `409 kata_published`), so it has no danger
     zone at all.
- **Nothing of this stays on Overview, Files or Reviews.** `kt-kata-danger` below the outlet is gone.
- **The Overview always opens with three sections**, in this order, for drafts and published katas
  alike, each saying so when empty (owner, 2026-11-28): **Clone** (the command across the full content
  width with its copy button; signed out: "Sign in to clone the repository."), **Summary** (or "No
  summary yet.") and **README** (the repository's `README.md` at the selected version, `main` for a
  draft, rendered; or "No README yet."). A separate "Instructions" section appears after them only
  when the learner instructions are not the README itself. The learner material (own attempts,
  objectives, prerequisites, persona) follows for published katas. See design.md Decision 4.
- **The sidebar moves out of the content column** (owner, 2026-11-28): header, tab row and tab
  content get the regular 80-rem column of every page; the Stats and About cards stand to its right
  where the viewport has room (from about 1650 px), otherwise below the content. Before, the cards took
  17.5 rem out of the column and squeezed every tab, Files most. See design.md Decision 5.
- **The About card loses the clone command.** It keeps owner, authors, licence, technologies,
  topics, difficulty, minutes and the short link.
- **Other users at `/settings`**: another signed-in user gets the app's not-found page, exactly like
  for a kata that does not exist; a signed-out visitor is sent to sign-in. This mirrors the own-only
  profile tabs (`/<handle>/inbox`, `/<handle>/settings`). See design.md Decision 2.
- Short links need nothing new: `/k/<short id>/settings` is already redirected by the api to
  `/katas/<owner>/<name>/settings` (requirement "Short links" in `katas`).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-app`: ADDED "Kata settings tab"; MODIFIED "Kata page" (fixed Overview sections Clone, Summary,
  README), "Kata page layout" (sidebar beside the full content column), "Kata sidebar" (no clone
  command); REMOVED "Kata danger zone" (its content is part of the Settings tab).

## Impact

- `frontend/projects/www`: `app.routes.ts` (new child route with a guard, `layout: 'aside'`),
  `pages/kata/kata.ts|html` (tab list, README loading, no danger zone below the outlet, tabs and
  sidebar into `kt-page` slots), new `pages/kata/settings.ts` replacing `danger.ts`, new
  `pages/kata/kata-writer.ts` (guard), `overview.html|ts` (Clone, Summary, README), `sidebar.ts` (no
  clone), unit specs.
- `frontend/projects/shared`: `kit/core/page.ts` (`[tabs]`, `[aside]` slots), `kit/shell/shell.ts|scss`
  (layout `aside`), `styles/_tokens.scss` (`--page-aside-width`).
- `e2e/tests`: `delete-draft.spec.ts`, `lifecycle.spec.ts`, `kata-page.spec.ts` follow the controls
  to the Settings tab; a new check for the tab's visibility per user.
- No api, CLI or MCP change. No migration.
