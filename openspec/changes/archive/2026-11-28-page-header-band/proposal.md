## Why

Every page of the web app (`www`) and of the admin app starts with a **page head**: the block drawn by the
shared component `kt-page` (`frontend/projects/shared/src/kit/core/page.ts`) with, from top to bottom, a
**breadcrumb row** (the small "where am I" trail, e.g. `Katas / alice / go-worker-pool`), the page's title
(its `h1`), an optional **sub-line** under the title (the `[meta]` slot, e.g. a version and commit), optional
actions on the right, and, on some pages, a **tab row** (`kt-subnav`, a row of links that each switch the
page's lower part, e.g. Overview · Files · Reviews).

`colour-accents` (archived 2026-11-28) gave the kata page alone a **band**: head and tab row drawn as one
framed box with a 4px coloured **strip** on top and a **tint** (a pale wash of the kata's language colour,
the CSS custom properties `--tech-hue`, `--tech-tint`, `--tech-ink`) fading into the page. Every other page
kept the old, unframed head. The two heads differ in padding, border and in where the tab row sits, so
moving between pages makes everything jump. Straight from the CSS before this change:

| Page | above the breadcrumb row | left of the `h1` | tab row |
|---|---|---|---|
| `/katas/smoke/python-lemonade-stand` (band) | 4px strip + 1.5rem padding | 1px frame + 1.5rem padding + 4rem tile + 1rem gap | in the band, right under the head |
| `/smoke` (profile, no band) | nothing | 3.5rem avatar + 1rem gap | inside the page body, 1.5rem below the head |
| `/katas` (no band) | nothing | nothing | inside the page body, 1.5rem below the head |

So going from the kata page to its author's profile, the breadcrumb row moved up by 28px, the title 33px to
the left (105px of frame, padding, tile and gap against 72px of avatar and gap) and the tabs by yet another
amount.

On top of that the kata breadcrumb repeated the author (`Katas / smoke / python-lemonade-stand`), and the
profile's breadcrumb row stayed empty, so the first line said something on one page and nothing on the next.

The owner decided on 2026-11-28: **one geometry for every page head**, the one of today's kata band, so that
breadcrumb, headline and tabs stay put when navigating kata → owner's profile → profile Katas tab → `/katas`
→ settings; the kata page keeps its language colour, every other page gets the same band without colour.

## What Changes

- **Every `kt-page` head becomes a band** with the kata band's paddings, borders and radius: a 4px strip on
  top, a 1px frame. Head and tab row are one band, closed below the tab row; a page without tabs gets a head
  that closes itself. The band is **neutral** (strip in the border colour, no tint) everywhere except on the
  kata page, which keeps `tinted` in its language colour.
- **The breadcrumb row is always reserved**, one line high, also on pages without crumbs, with more room
  below it (`--space-3`, 0.75rem, instead of `--space-1`, 0.25rem).
- **Media in a fixed box:** the title's picture (the kata's technology tile, 4rem; the profile's avatar,
  3.5rem) sits in a 4rem box, and the head's main row is at least 4rem high, so title and tab row start at the
  same place whether a page shows a tile, an avatar or nothing.
- **Kata page:** breadcrumb `Katas / python-lemonade-stand` (no author); the sub-line starts with the author
  as a link: `by @smoke · v1.0.0 · published 2026-11-28 · commit 152b67b`, `@smoke` linking to `/smoke`.
- **Profile pages** (others' and one's own): breadcrumb `Profiles / @smoke`, "Profiles" plain text (no
  people list exists yet); the profile's tab row moves into the band; with a display name the `@handle`
  stands beside the name instead of on a line of its own.
- **`/katas`:** its tab row (All · My katas · My attempts) moves into the band; the head shows the neutral
  kata tile, so the title stands where the kata page and the profile have theirs.
- **Admin app:** nothing of its own; it uses the same `kt-page` and gets the neutral band.
- **Backlog:** one item "Profiles directory" in `docs/proposals/post-mvp-backlog/index.html`, which would make
  the "Profiles" crumb a link.

Not in this change: a `/profiles` page; any change to what the heads contain beyond the crumbs, the kata
sub-line and the profile handle; the home page and the sign-in pages, which have no `kt-page` head.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `web-app`: new requirement "Page header band"; "Kata page layout" (breadcrumb, author in the sub-line, the
  band now the general one tinted); "Profile page" (breadcrumb, tabs in the band).
- `admin-app`: "Admin layout" (admin pages use the neutral band).

## Impact

- **Shared kit:** `kit/core/page.ts` (the band for every page, the closed head without tabs, the reserved
  crumbs row, the media box).
- **Frontend (www):** `pages/kata/kata.ts` and `kata.html` (crumbs, sub-line, tile always rendered),
  `pages/profile/profile.ts` (crumbs, tabs in `[tabs]`, handle beside the name),
  `pages/katas-layout/katas-layout.ts` (tabs in `[tabs]`, the tile); unit tests `kata.spec.ts`,
  `profile.spec.ts`.
- **Admin:** no code; every page gets the neutral band through `kt-page`.
- **e2e:** new `e2e/tests/page-header-band.spec.ts`; `kata-settings.spec.ts` compares band edges instead of
  the dashboard's title with the kata band.
- **Backend, CLI, MCP:** none.
