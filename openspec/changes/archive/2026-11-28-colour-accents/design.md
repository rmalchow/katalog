## Context

The kit's colours live in one file, `frontend/projects/shared/src/styles/_tokens.scss`. It has two layers:

- **palette tokens** (`--gray-600`, `--blue-600`, …), raw colours used only inside that file;
- **semantic tokens** (`--color-text`, `--color-primary`, `--tone-ok`, …), which components read. Two Sass mixins,
  `light` and `dark`, assign them; the dark one applies when the system prefers dark (and the user did not choose
  light) or when `<html data-theme="dark">`. An element with `data-theme-scope="light|dark"` shows its subtree in
  that theme whatever the page shows: `/_kit` and the `TechColours` probes use it.

Technology colours live in TypeScript, not in the stylesheet: `kit/tech/registry.ts` lists each recognised
language or tool with a Simple Icons logo (one SVG path plus a brand hex, e.g. TypeScript `#3178C6`), vendored
artwork in its own colours (the Go gopher, Java's Duke), or a lucide glyph (C#, SQL, Shell). `TechColours`
(`kit/tech/tech-colours.ts`) decides per theme whether a logo is drawn in its brand colour: it reads the six
background tokens of a theme from a hidden probe element (`<div data-theme-scope="dark" hidden>` +
`getComputedStyle`) and keeps the brand colour only when it reaches 3:1 against all six; otherwise the logo takes
the surrounding text colour (`currentColor`). In unit tests (jsdom, no stylesheet) the probe reads empty strings and
every logo falls back to `currentColor`: the service **fails safe**.

The chosen mockup (`docs/proposals/visual-identity/direction-ab-chosen.html`, sections 2–4) shows what this
change ports: a 4px language strip and a 44px tinted tile per kata row, difficulty in three tones with a dot meter,
your own attempt with an orange wash and an orange progress bar, the kata header washed in the language's tint with
the active tab underlined in the language colour, an orange "Start attempt", and stat tiles with a 3px coloured foot,
the streak tile orange with seven little bars.

## Goals / Non-Goals

**Goals**
- Colour that carries meaning: language (strip, tile, tinted header), difficulty (tone + dots), *yours* (ember).
- Every text pair ≥ 4.5:1 in both themes, checked by tests that `development/dev ui-check` runs.
- Calm stays calm: admin, forms, tables and prose are untouched; colour sits on edges, tiles and badges.
- Fix the own-profile tab row on phones.

**Non-Goals**
- Illustrations, empty states (V2 `line-art-illustrations`), the landing page and `kt-kata-card` (V3
  `landing-story`), the passed moment (V4 `passed-moment`).
- Tinted technology *pills* (`kt-tech`, the mockup's `chip`): they stay neutral (Decision 4).
- The dashboard's tag cloud: its difficulty tags keep the category colour of the cloud (Decision 2).

## Decisions

### 1. Ember: one warm accent, three uses, darkened by a notch

A second accent colour is only useful if it means one thing. Ember means **"you, now"**: the control that starts
an attempt, your own open attempts in lists, and your streak. Everything else stays blue (links, primary buttons,
focus rings, selected states).

Tokens (semantic, in both mixins):

```
                         light      dark
--color-ember            #b93d0b    #ff9a5c
--color-ember-hover      #9a3412    #ffb27f
--color-ember-subtle     #fff1e8    #33200f     a wash: tile gradient, open attempt row
--color-on-ember         #ffffff    #1a0d03     text on an ember button
```

The mockup's light ember was `#c2410c`. Checked against every background ember text can sit on, it reaches 5.2
on white but only **4.46 on `--color-surface-hover` (`#eceef2`)**, the colour a list row turns on hover, and an open
attempt row shows its "2/5" count in ember. `#b93d0b` is the nearest darker step that clears it (4.84), and is
indistinguishable at a glance. Ratios (also recorded in the header comment of `_tokens.scss`):

```
light  ember/surface 5.6   ember/bg 5.2   ember/surface-hover 4.8   ember/ember-subtle 5.1
       on-ember/ember 5.6  on-ember/ember-hover 7.3   text/ember-subtle 15.8   muted/ember-subtle 6.2
dark   ember/surface 8.3   ember/bg 9.0   ember/surface-hover 7.0   ember/ember-subtle 7.4
       on-ember/ember 9.1  on-ember/ember-hover 10.8  text/ember-subtle 12.7   muted/ember-subtle 6.1
```

Rejected: **reusing `--tone-warn`** (amber, `#985a00`) as the accent. Warn means "attention, something is off" in
statuses ("Waiting for review"); a streak is not a warning. **An orange primary** for everything: loses the calm
blue the kit was built around and that admin keeps.

### 2. Difficulty: three tones and a dot meter, as `kt-difficulty`

```
                          light text / bg         dark text / bg        ratio light / dark
--tone-beginner(-bg)      #1e7d3a / #e6f4ea       #6fd08c / #15301f     4.6 / 7.5
--tone-intermediate(-bg)  #8a5200 / #fdf3dc       #f0b45a / #33270f     5.8 / 7.9
--tone-advanced(-bg)      #6d3fc0 / #f1ebfc       #c3a3ff / #271c3d     5.8 / 7.6
```

`<kt-difficulty value="intermediate" />` renders a pill like `kt-badge`: three 5px dots (`aria-hidden`), one per
level filled (beginner ●○○, intermediate ●●○, advanced ●●●), then the capitalised word, "Intermediate". The word
carries the meaning; tone and dots are redundancy for scanning. A value outside the three levels (the manifest
schema allows only these three, but old data or a typo should not break the row) is shown as written, neutral and
without dots.

It replaces the plain word in kata rows (`www/src/app/lists/kata-head.ts`, used by catalogue, My katas, profile
lists, attempt lists, the dashboard's Continue strip) and the neutral `kt-badge` in the kata sidebar's About card.
That is every place a kata's difficulty is *shown*. Not changed: the Difficulty **filter** comboboxes (an input, not
a display) and the dashboard's **Covered** tag cloud, where "Intermediate 2" is a tag coloured by its category
(languages, topics, difficulty) next to a legend; recolouring one category by level would break the cloud's colour
key, and the spec's "Tag names and links" scenario fixes its colour to the difficulty category.

Rejected: a new `tone` on `kt-badge` (`tone="intermediate"`): the dots and the capitalisation would then be
repeated at every call site.

### 3. Technology accents: derived at runtime, checked like `TechColours`

Each technology gets three colours per theme:

- **hue**: the brand colour, for decoration only (row strip, tile ring, header strip);
- **tint**: a pale (light) or deep (dark) wash of the hue over the surface, for tiles and the header band;
- **ink**: the hue pushed towards the theme's text colour until it reads as text.

Why derived, not tokens: the registry has 90 entries; two themes × three colours would be 540 hand-kept values that
drift whenever an entry is added. The mockup hand-picked six (`--go-tint: #e3f6fb; --go-ink: #00718d` …); the
algorithm reproduces those closely and covers the rest.

The algorithm, `deriveAccent(hue, base, mode)` in `kit/tech/tech-accent.ts`, with `base` = the theme's
`--color-surface`, `--color-text`, `--color-text-muted`:

1. `tint = mix(hue, surface, share)`, `share` 12 % light / 16 % dark, lowered in 2 % steps until the theme's text
   *and* muted text reach 4.6 on it (the header band puts crumbs and the version line, both muted, on the tint).
2. `ink` starts at the hue and moves towards the theme's text colour in 2 % steps until it reaches 4.6 against both
   the tint and the surface (text colour is the guaranteed end point, because step 1 made text readable on the tint).
3. `hue` stays the brand colour unless it is nearly invisible on the surface (< 1.3:1: black logos like Rust in the
   dark theme); then the strip uses the ink.

4.6, not 4.5, leaves a margin for rounding. Worked examples (light / dark), from `/_kit`'s accent table:

```
            hue       tint light  ink light   tint dark   ink dark    ink/tint L/D
Go          #00add8   #e0f5fa     #087592     #12323d     #00add8     4.7 / 5.1
TypeScript  #3178c6   #e6eff8     #2d6baf     #1a293b     #6095d0     4.7 / 4.7
Java        #e76f00   #fceee0     #a8550a     #37281b     #e7740a     4.7 / 4.7
JavaScript  #f7df1e   #fefbe4     #79711f     #363620     #f7df1e     4.8 / 9.1
Rust        #000000   #e0e0e0     #000000     #12161b     #85878a     15.9 / 5.0   (dark strip: the ink)
```

The hue comes from `brand.hex`, or for vendored artwork from a new `Art.hue` (Go `#00ADD8`, Java `#E76F00`: the
gopher and Duke have no single hex). Glyph entries (C#, SQL, Vue, Shell, …) and unrecognised values have no hue: the
consumers fall back to the neutral tokens (`--tone-neutral-bg`, `--tone-neutral`, `--color-border-strong`).

Where it runs: `TechColours.accent(entry, mode)` reads the three base tokens through the same probe mechanism
(`readThemeTokens(mode, TECH_ACCENT_TOKENS)`), caches per entry and theme, and returns `null` when tokens do not
parse (jsdom) — fail safe, like the logo colour. `techAccent(() => value)` wraps it in a signal that follows the
theme; components bind the result as `--tech-hue`, `--tech-tint`, `--tech-ink` on their host (`TECH_ACCENT_HOST`).

A tint is a new background a logo sits on, so the logo rule ("brand colour only at 3:1 against every background")
gets one more background: `kt-tech-icon` takes a `backdrop` input and `TechColours.colour(entry, mode, backdrop)`
also checks 3:1 against it. Python's `#3776AB` keeps its colour on its tint; a light brand colour on its own pale
tint falls back to `currentColor`, which inside a tile is the ink.

Rejected: **CSS `color-mix()` in the stylesheet** (`color-mix(in srgb, var(--tech) 12%, var(--color-surface))`).
It would tint, but CSS cannot *check* contrast and adjust: an ink would have to be fixed per entry or per theme, and
light brand colours (JavaScript yellow) would produce unreadable inks.

### 4. `kt-tech-tile` and the row strip

`<kt-tech-tile [value]="'go'" size="lg" />`: a 2.5rem (rows) or 4rem (kata header) rounded square, background the
tint, a 1px inset ring in the hue at 25 %, content:

- a recognised entry with a logo or artwork: the logo, decorative, on the tint (Decision 3's backdrop check);
- a recognised glyph entry: its lucide glyph in the neutral colours;
- an unrecognised value: a two-letter monogram in JetBrains Mono, `cargo` → "Ca";
- no value: the kata glyph (dumbbell).

It is decorative (`aria-hidden`) by default, because every place that shows it also writes the technology's name
(the row's tags, the sidebar's About card); `labelled` makes it an image named "Go" with a tooltip (used on `/_kit`).

Kata rows and attempt rows (`www/src/app/lists/kata-row.ts`, `attempt-row.ts`) replace the bare 1.5rem icon in the
media column with the tile and set the accent on the row host, whose shared styles (`ROW_STYLES`) draw
`border-left: 4px solid var(--tech-hue, var(--color-border))`. The media column was already 2.5rem wide, so nothing
else moves; the row's vertical padding grows from `--space-2` to `--space-3` to give the 40px tile air, as in the
mockup.

Rejected: **tinted technology pills** in the tag line ("Go" on a cyan pill). With the strip, the tile and the
tinted header, a fourth use of the same colour in a dense row tips from "carries meaning" into noise, and the tags
line mixes technologies with topics that have no colour. Can come later if the owner wants it.

### 5. "Start attempt" is ember (owner decision 2026-11-28)

The open question of the shaping proposal ("Does 'Start attempt' use ember or stay blue?") was settled by the
owner on 2026-11-28: **ember** ("the warm color is good"). `kt-action` gains `tone="ember"` (background
`--color-ember`, text `--color-on-ember`, hover `--color-ember-hover`, focus ring in ember at 35 %), and the kata
page's Start attempt button uses it. It is the only ember button: one warm button per page, on the page where the
product's central action happens. `/_kit` shows the tone in its Buttons row.

### 6. The tinted kata header

`kt-page` gains a boolean `tinted`. With it, the head (crumbs, title, meta, actions) and the tab row read as one
band:

```
┌─────────────────────────────────────────────────────────── 4px strip, --tech-hue
│ Katas / alice / go-worker-pool                                         (muted, on the tint)
│ [gopher]  Worker pool with channels             [v1.0.0 (latest) ▾] [◎ Start attempt]  ← ember
│  tile lg  v1.0.0 · published 2026-11-28 · commit 3f9c2a1
│                                            (gradient: --tech-tint → --color-surface at 92 %)
│  Overview   Files   Reviews   Settings
│  ═══════                                                     underline: --tech-ink
└──────────────────────────────────────────────────────────
```

The kata page binds `--tech-hue/-tint/-ink` of its lead technology (first language, else first tool: the same
`leadTech()` the rows use) on `kt-page` and puts the large tile in the head's `[media]` slot. The underline uses the
**ink**, not the brand hue the mockup used: the current tab's underline is the only visual marker of the current tab
besides a text colour shift, so it should reach 3:1 as a UI indicator (WCAG 1.4.11); Go's hue `#00add8` has only
2.3:1 on white, its ink 5.3. `kt-subnav` reads its underline from `--subnav-accent` (default `--color-primary`) and
its bottom rule from `--subnav-border`; the tinted page sets both. A kata without a recognised lead technology gets
the same band in neutral gray (`--color-surface-sunken` to surface, `--color-border-strong` strip).

The muted text on the tint (crumbs, version line, the version lock note) is covered by Decision 3 step 1.

Rejected: **a full-bleed band** across the viewport as in the mockup. The kata page layout requirement keeps
header, tabs and content at the width of the content column (with the sidebar hanging in the right margin at very
wide viewports); a band wider than the column would break that alignment.

### 7. Dashboard tiles: accent bars and the ember streak

`kt-stat` gains:
- `accent` (any CSS colour): a 3px bar along the tile's foot;
- `tone="ember"`: a wash from `--color-ember-subtle` into the surface and the number in ember;
- `icon`: a decorative icon before the number (the streak's new `flame` icon, lucide `Flame`);
- a content slot after the secondary line.

The bars take the colour of the matching series in the "Last 12 weeks" graph, so tile and graph share a key:
Katas passed `--chart-3` (passed), Open attempts `--chart-1` (started), Submissions `--chart-2` (submitted),
Versions published `--chart-4`, Reviews posted `--chart-5`; Practice (estimated), which has no series, takes
`--color-primary`. The mockup used technology colours for some tiles (Go, Terraform); a tile that is not about a
technology should not borrow one.

The streak tile: `tone="ember" icon="flame"` and a meter of **the last seven days** ending with the activity's `to`
date. The data exists: `GET /api/v1/me/activity` already returns every active day (`days`, only days with activity
are listed), so `lastSevenDays()` in `pages/dashboard/dashboard.ts` marks a day active when any kind's count is
non-zero. The meter is seven 18×6px bars, ember when active, `--color-surface-hover` otherwise, as one image named
"Active on 5 of the last 7 days" (each bar's date in its `title`). The profile's streak tiles (shared activity) stay
plain: the spec keeps the profile's activity to the heatmap and streak numbers, and the warm accent marks *your*
dashboard.

### 8. Own profile tabs: reveal the current tab whenever it becomes current

Before: `kt-subnav` called `scrollIntoView({ inline: 'center' })` on the current tab **once**, in
`afterNextRender`. Two gaps:
- the "current" class is set by `RouterLinkActive` in a microtask *after* the first render, and the own tabs arrive
  late (they depend on the session and the unread count, "Inbox (3)"), so on load the call often found no current
  tab or measured before the final layout;
- switching tabs, or going Back, re-used the component: nothing ran again. At 390 px the seven tabs are about 570px
  wide; open `/bob/settings`, the row shows Overview … Questionnaires and Settings is cut off.

After: each link listens to `RouterLinkActive`'s `isActiveChange`; when a link becomes active the subnav waits one
animation frame (final layout, late labels) and, if the tab is not wholly inside the row, sets the **row's**
`scrollLeft` so the tab is centred. It never calls `scrollIntoView`, which also scrolls the page and would fight the
app's focus-to-heading after navigation. The jump is instant, so reduced motion needs nothing extra. The change is
in the shared `kt-subnav`, so the kata tabs, the Katas tabs and the settings tabs get it too.

Rejected: **wrapping the tabs onto two lines** on phones (seven labels make an uneven second row and push the
content down on every profile tab), **a "More" overflow menu** (hides Settings, the most-used own tab, behind a
click), **fading edges** as a scroll hint (worth having, but it does not by itself fix the cut-off current tab; left
for later).

### 9. Contrast probes

"Contrast probes in ui-check" means tests that `development/dev ui-check` (build + unit tests) runs:

- `shared/src/styles/tokens-contrast.spec.ts`: every new text pair from Decisions 1 and 2, both themes, ≥ 4.5. The
  values are copied from `_tokens.scss` (Vitest under the Angular builder runs bundled specs without file access to
  the SCSS); the file says so, and `_tokens.scss`'s header lists the same ratios.
- `shared/src/kit/tech/tech-accent.spec.ts`: for **every registry entry with a hue, in both themes**, ink/tint,
  ink/surface, text/tint and muted/tint ≥ 4.6, and the hue ≥ 1.3 on the surface; plus the Go values of the mockup.
- `/_kit` (live, from the running stylesheet through the same probes): the new tokens in the Tokens grid, tiles for
  every entry in both themes, and a table of each entry's derived hue/tint/ink with ink/tint and muted/tint ratios.

## Risks / Trade-offs

- **Colour fatigue in long lists.** Every row now has a strip and a tinted tile. Mitigation: tags stay neutral; the
  strip is 4px; the ember wash appears only on open attempts in your own lists.
- **A derived ink can look off-brand** (JavaScript's light ink is olive `#79711f`, because yellow cannot be text on
  white). Acceptable: the brand colour stays on strip and logo; the ink is only text and the tab underline.
- **Copied token values in a spec can drift.** The SCSS header and `/_kit`'s live table make a drift visible; the e2e
  suite checks the rendered underline colour equals the computed ink.

## Migration Plan

Frontend only; ships with the next deploy. No data, api or config change. Rollback is a revert.

## Open Questions

None. Settled here: "Start attempt" is ember (owner, 2026-11-28).

## Deviations

- **Ember light value** `#b93d0b` instead of the mockup's `#c2410c` (Decision 1: contrast on row hover).
- **Your own open attempt on catalogue rows:** not shown. The catalogue's answer (`KataSummary`) carries no
  per-viewer attempt, and the spec forbids a request per row; adding it is api work outside this change. The marking
  is applied where the data is in the row: attempt lists (always the user's own), including the dashboard's Continue
  strip.
- **Tab underline in the ink, not the hue** (Decision 6), **tiles not pills** for tags (Decision 4), **chart colours
  for non-technology tiles** (Decision 7).
