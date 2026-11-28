## Context

**The page head today.** Every page of `www` and of the admin app that has a title is wrapped in the shared
component `kt-page` (`frontend/projects/shared/src/kit/core/page.ts`). It renders, inside a centred column
(`.frame`, as wide as the application's content column, 80rem):

```
<header class="head">
  <div class="crumbs">  Katas / smoke / python-lemonade-stand      ← breadcrumb row ("crumbs")
  <div class="main">    [media] h1 [badges]          [actions]      ← title row; media = tile or avatar
                               [meta]                             ← sub-line under the title
<div class="tabs">      Overview  Files  Reviews                    ← [tabs] slot: a kt-subnav
<div class="aside">     (sidebar, kata page only)
<div class="body">      the page's content
```

A page fills these **slots** by putting an attribute on the element it projects: `<kt-subnav tabs …>` goes
to `.tabs`, `<p meta …>` to the sub-line, `<kt-avatar media …>` to the media place. Angular projects an
element into a named slot only when it is a direct child of the `<kt-page>` element or the only element of an
`@if` block (kata.html already notes "One element per block: only then is it projected into kt-page's [tabs]
and [aside]").

**The band.** `colour-accents` (archived 2026-11-28, design.md Decision 6) added a boolean input `tinted`. With
it the head gets `padding: 1.5rem 1.5rem 1rem`, a 1px frame in `--color-border`, a 4px top border (the
**strip**) in `--tech-hue`, a background gradient from `--tech-tint` (a pale wash of the technology colour)
to the surface, and rounded top corners; the tab row below gets the rest of the frame (sides, bottom, rounded
bottom corners), drawn as inset box shadows so it takes no room. Only the kata page sets `tinted`, with the
three properties derived from the kata's lead technology (for `smoke/python-lemonade-stand`, from Python's
brand blue).

**Who uses `kt-page`.** In `www`: kata, attempt, dashboard, questionnaire, device, legal pages, the kit page,
not-found, the profile layout (`pages/profile/profile.ts`) and the Katas layout
(`pages/katas-layout/katas-layout.ts`). In admin: users, user, invite user, approvals, settings, AI area,
definitions, repositories, OIDC, forbidden. Two of them have tabs but put their `kt-subnav` into the body
instead of the `[tabs]` slot: the profile (Overview · Katas · Inbox · …) and the Katas layout (All · My
katas · My attempts); the kata page and the admin AI area use the slot. The own settings
(`/<handle>/settings/…`) are a tab of the profile and have no `kt-page` of their own; their second, smaller
tab row (Profile · Security · …) is part of the tab's content and stays there.

**The owner's decisions (2026-11-28)**, which this change implements:

1. One band geometry for every head, identical paddings, borders and positions, so breadcrumb, headline and
   tabs never jump between kata → owner profile → profile Katas tab → `/katas` → settings. Kata pages keep
   the language-coloured band; every other page gets a neutral band without accent colour.
2. The breadcrumb row is always reserved, the same height on every page, with a bit more room below it.
3. Kata breadcrumb `Katas / <slug>`; the author moves into the sub-line as a link
   (`by @smoke · v1.0.0 · published 2026-11-28 · commit 152b67b`).
4. Profile breadcrumb `Profiles / @handle`, "Profiles" plain text until a people list exists (one backlog
   item for it).

## Goals / Non-Goals

**Goals:** the decisions above; an end-to-end test that measures the positions across those pages at 1440 px
and 390 px.

**Non-Goals:** a `/profiles` page; colour on any page but the kata page; changing the content of heads beyond
crumbs, the kata sub-line and where the profile handle stands; the home and sign-in pages, which have no
`kt-page` head.

## Decisions

### Decision 1: the band is `kt-page`'s only head; `tinted` only chooses the colours

Every head now gets the band's paddings, frame, strip and radius. The colours go through three properties on
the host, set to neutral values by default and to the technology values by `tinted`:

```css
:host        { --band-strip: var(--color-border); --band-wash: var(--color-surface); --subnav-accent: var(--color-primary); }
:host(.tinted) {
  --band-strip: var(--tech-hue, var(--color-border));
  --band-wash:  var(--tech-tint, var(--color-surface));
  --subnav-accent: var(--tech-ink, var(--color-primary));
}
.head { padding: var(--space-5) var(--space-5) var(--space-4); border: 1px solid var(--color-border);
        border-top: 4px solid var(--band-strip); border-bottom: 0;
        background: linear-gradient(180deg, var(--band-wash), var(--color-surface) 92%); … }
```

Rendered, for the same 1440 px window:

```
before                                         after
Katas / smoke / python-lemonade-stand          ┏━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┓ ← strip, Python's colour
[py] The Lemonade Stand        [v1.0.0 ▾]      ┃ Katas / python-lemonade-stand              ┃
     v1.0.0 · published … · commit 152b67b     ┃ [py] The Lemonade Stand       [v1.0.0 ▾]   ┃
(tinted band, only here)                       ┃      by @smoke · v1.0.0 · published …      ┃
                                               ┃ Overview  Files  Reviews                   ┃
@smoke  (no band, tabs in the body)            ┗━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┛
Overview  Katas                                ┏────────────────────────────────────────────┓ ← strip, border colour
                                               │ Profiles / @smoke                          │
                                               │ (S)  @smoke                                │
                                               │      Joined Nov 2026                       │
                                               │ Overview  Katas                            │
                                               └────────────────────────────────────────────┘
```

Measured on the local stack after the change, signed out: breadcrumb row top 104 px, `h1` at x 185 / y 136,
tab row top 216 px on `/katas/smoke/python-lemonade-stand`, `/smoke` and `/smoke/katas` alike; `/katas`
(signed out, no tabs) and the legal page have the same breadcrumb row and `h1` top.

The neutral strip is the border colour (`--color-border`, a light grey; in the dark theme a dark one), so a
neutral band reads as a frame with a slightly heavier top edge and no colour. The kata page without a
recognised lead technology falls back to exactly this neutral band (before it had a grey strip in
`--color-border-strong` and a gradient from `--color-surface-sunken`, a second, slightly different "neutral").

*Rejected:*
- **A second input (`band`) that pages opt into.** Every page would have to remember it, and the point is that
  no page can have a different geometry; the admin app would need the same edits page by page.
- **Neutral strip in `--color-border-strong`** (the old fallback). A dark grey 4px bar on every admin and list
  page draws more attention than the content and looks like a colour that failed to load; the owner asked for
  "no accent colour".
- **A neutral tint (`--color-surface-sunken` gradient)**. The owner asked for "neutral/no tint"; a grey wash
  on every page makes the kata page's tint less of a signal.

### Decision 2: a head without tabs closes itself; the title row is at least 4rem high

With a tab row, the head has no bottom border and the tab row draws the sides, the bottom and the rounded
bottom corners (as before on the kata page). Without one, the `.tabs` slot is empty (`display: none`), and the
head closes itself:

```css
.head:has(+ .tabs:empty) { margin-bottom: var(--space-5); border-bottom: 1px solid var(--color-border);
                           border-radius: var(--radius-m); box-shadow: var(--shadow-section); }
```

`:empty` matches an element whose only children are comments, which is what Angular leaves in a slot whose
`@if` is false; the existing `.tabs:empty { display: none }` already relies on it.

So that the tab row starts at the same height on every page, the title row (`.main`) is at least 4rem high,
the height of the kata tile. A title with one line under it (`h1` 2.03rem + gap 0.25rem + a sub-line of
1.31rem = 3.6rem) fits; so do the actions (one row of 2rem controls). A page without media (admin pages, the
dashboard) gets the same height, so its tab row, where it has one, stands where everyone else's does.

*Rejected:* **closing every head below itself and drawing the tab row as a second box.** The kata band was
designed as one box (colour-accents Decision 6), and two boxes would add a gap or a double border between head
and tabs.

### Decision 3: the breadcrumb row is always one line, with 0.75rem below it

`kt-page` already rendered an empty `<div class="crumbs">` when a page had no crumbs, with `min-height:
1.25rem`. A long trail could still wrap to two lines on a phone and push the title down. Now the row is
exactly one line (`height` and `line-height` 1.25rem), the items do not wrap, and the last item (the current
page, e.g. the kata's slug) is cut with an ellipsis when it does not fit. The space below the row grows from
`--space-1` (0.25rem) to `--space-3` (0.75rem) on every page, so the trail reads as a line of its own and not
as part of the title.

*Rejected:* **letting the row wrap** (the old `flex-wrap: wrap`): on a 390 px phone `Katas /
python-lemonade-stand-for-absolute-beginners` would take two lines on one kata and one on the next, and the
title would move.

### Decision 4: kata breadcrumb `Katas / <slug>`, author in the sub-line

`kata.ts` builds the crumbs from the route: before `[Katas → /katas, smoke → /smoke, python-lemonade-stand]`,
now `[Katas → /katas, python-lemonade-stand]`. The author moves to the start of the sub-line, linked:

```
before:  v1.0.0 · published 2026-11-28 · commit 152b67b
after:   by @smoke · v1.0.0 · published 2026-11-28 · commit 152b67b      (@smoke → /smoke)
```

The line uses `kata.owner` from the api (so a renamed account's new handle shows), and it is shown as soon as
the kata has loaded: a draft without versions shows `by @alice` alone. The full title stays the `h1`. The kata
tile is rendered from the start (the kata glyph until the kata has loaded, then the technology), so the title
does not move sideways when the kata arrives.

*Rejected:* **keeping the author in the breadcrumb and dropping it from the About card.** The breadcrumb is
navigation ("where am I in the site"), and `Katas / smoke` suggested a "smoke's katas" level that is really
the profile's Katas tab at `/smoke/katas`.

### Decision 5: profile breadcrumb `Profiles / @handle`; the tab row moves into the band

`ProfileLayout` sets `[crumbs]="[{ label: 'Profiles' }, { label: '@smoke' }]"`. A crumb without `link` is
rendered as plain text by `kt-page`, so "Profiles" is not a link until a people list exists (the backlog item
"Profiles directory" in `docs/proposals/post-mvp-backlog/index.html`). The handle in the crumb is the
profile's handle once loaded, the address's lower-cased handle before.

The profile's `kt-subnav` moves from the body into `[tabs]`, so it is part of the band. The template keeps the
rule that one `@if` block holds one element:

```html
@if (profile()) { <kt-subnav tabs label="Profile" [links]="tabs()" /> }
@if (profile()) { <router-outlet /> }
```

The own profile has the same shape with its longer tab row (Overview · Katas · Inbox · Attempts ·
Questionnaires · Workspaces · Settings), which scrolls sideways inside the band on a phone as before. The
Settings tab's second, smaller tab row stays in the tab's content, under the band.

### Decision 6: `/katas` puts its tabs into the band and shows the neutral kata tile; media in a 4rem box

The Katas layout (`/katas`, `/katas/mine`, `/katas/attempts`) moves its `kt-subnav` into `[tabs]` and gets
`router-outlet { display: none }` (the outlet element would otherwise be an empty first item of the body and
add a 1.5rem gap above the list, which the subnav used to cover).

The `h1` must stand at the same x on the kata page (4rem tile), the profile (3.5rem avatar) and `/katas` (no
picture until now). `kt-page` now wraps `[media]` in a box of fixed width (`.media { width: 4rem }`, hidden
when empty), so tile and avatar put the title at the same place; and the Katas layout shows
`<kt-tech-tile media size="lg" />` without a value, which is the kata glyph on the neutral tone, the same tile
a kata without a technology shows.

*Rejected:*
- **Reserving the media box on every page, empty where there is no picture.** Admin and legal pages would get a
  4rem hole before their title.
- **Making the avatar 4rem.** It would fix kata ↔ profile but not `/katas`, and change the avatar component's
  sizes for one page.

### Decision 7: with a display name, the handle stands beside the name

The profile's sub-line held two lines when the user had a display name (`@alice`, then
`I like trains | Joined Dec 2019`). Two lines under the title make the head taller than 4rem
(2.03 + 0.25 + 1.31 + 0.25 + 1.31 = 5.15rem) and push the tab row down by about 1.2rem compared with the kata
page. The handle now goes into the `[badges]` place beside the name, muted:

```
before:  Alice Example                    after:  Alice Example  @alice
         @alice                                   I like trains | Joined Dec 2019
         I like trains | Joined Dec 2019
```

The spec's wording ("the avatar, the display name, the handle and, below them, a line with the tagline")
holds for both.

### Decision 8: on a phone the kata head may be taller; the test says where

At 390 px the kata head has more to hold than the others: its title usually wraps (`E2E worker pool 1a2b3c`
does in 246px of text width), and the version control and "Start attempt" take a row of their own under the
title (`.actions { width: 100% }` below 40rem). Measured signed out: kata tab row top 258.5 px, profile and
profile Katas tab 196 px; breadcrumb row (88 px) and `h1` (x 113, y 120) are the same on all of them.

The e2e test therefore compares, at 390 px, the breadcrumb row and the `h1` across all five pages, the tab row's
left edge across all, and the tab row's top across the four pages other than the kata page. At 1440 px it
compares all of it across all five.

*Rejected:*
- **Reserving an actions row on every page at phone width.** Every phone page without actions (profile, lists,
  admin pages) would get an empty 2rem strip in its band, and a wrapped kata title still moves the tabs.
- **A fixed head height with the title clipped.** Losing words of a title to keep a tab row in place is the wrong
  trade.

### Decision 9: what the e2e test measures

`e2e/tests/page-header-band.spec.ts` uses the worker's author and published kata
(`e2e/lib/fixtures.ts`): signed in as the author it opens `/katas/<author>/<kata>`, `/<author>`,
`/<author>/katas`, `/katas` and `/<author>/settings`, waits for the `h1` and the tab row, and reads the
bounding boxes of `kt-page .crumbs`, `kt-page h1` and `kt-page .tabs`. Tolerance ±0.5 px. A second test checks
the kata breadcrumb (`Katas`, `<kata>`), the sub-line text and that `@<author>` leads to the profile, whose
breadcrumb is `Profiles`, `@<author>` without a link and whose `kt-page` is not tinted.
`e2e/tests/kata-settings.spec.ts` compared the dashboard's `h1` x with the kata band's edge ("the column lines
up"); with a band on the dashboard too, it now compares the two bands' edges.

## Risks / Trade-offs

- **[`:has()`]** The closed head uses `:has(+ .tabs:empty)`; every browser the app supports has it. Without
  it the head would stay open at the bottom on a tab-less page (a missing bottom border), nothing worse.
- **[Long sub-lines]** A sub-line that wraps (a kata with a long commit line on a narrow laptop, a profile with a
  long tagline) makes that head taller than 4rem and moves its tab row; accepted, as for wrapped titles.
- **[Admin pages look different]** Every admin page gets a framed head; there is no colour, and the content
  below is unchanged.
