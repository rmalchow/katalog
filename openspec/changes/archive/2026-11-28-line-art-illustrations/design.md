## Context

Where things are before this change:

- **Tokens.** All colours live in `frontend/projects/shared/src/styles/_tokens.scss`: raw **palette tokens**
  (`--gray-700: #3b434e`, …) used only inside that file, and **semantic tokens** (`--color-surface`,
  `--tone-ok-bg`, …) that components read. Two Sass mixins, `light` and `dark`, assign the semantic tokens; an
  element with `data-theme-scope="light|dark"` shows its subtree in that theme whatever the page shows (`/_kit` uses
  this to show both themes side by side).
- **V1 `colour-accents`** (`openspec/changes/archive/2026-11-28-colour-accents/design.md`) added the warm accent
  `--color-ember` with its pale/deep wash `--color-ember-subtle`, the difficulty tones `--tone-beginner|intermediate|
  advanced` each with a `-bg`, and per-technology hue/tint/ink. The technology colours are **derived at runtime in
  TypeScript** (`kit/tech/tech-accent.ts`), not stored as CSS tokens.
- **Empty states.** `<kt-state kind="empty">` renders a muted paragraph. Lists never use it directly: `<kt-list>`
  (`kit/data/list.ts`) shows its own empty block when `count` is 0 — the page's `[empty]` slot content (or
  `emptyText`), or, when `filtered` is true, "No matches. Clear filters".
- **The mockup** `docs/proposals/visual-identity/direction-ab-chosen.html` draws six inline SVGs in the classes
  `.ln` (stroke `--la-line`, width 2.5, round caps and joins), `.ln.soft` (stroke `--la-soft`), fill classes
  (`.f-surface`, `.f-go`, `.f-ember`, …) and accent strokes (`.s-primary`, `.s-ok`, `.s-go`, …): the hero desk,
  the three "how it works" steps (pick, work, pass), the passed-moment rosette (the same drawing as pass) and an empty
  state (dashed card, magnifier, plant in a pot) at 200×134px above "No open attempts".

## Goals / Non-Goals

**Goals**
- A small, consistent set of drawings that follow the theme with no extra work by the page using them.
- A rule that keeps future drawings in the same voice.
- The first use: the empty lists named in the proposal's split, modest in size so dense pages stay calm.

**Non-Goals**
- The landing page and its hero (V3 `landing-story`) and the passed moment (V4 `passed-moment`): they will place
  `desk`, `pick`, `work` and `pass`; this change only provides them and shows them on `/_kit`.
- Other empty states (the dashboard's Covered section, profile lists, inbox, files): they keep the plain sentence.
  The proposal's split names the four lists; drawing every empty state would make the drawings wallpaper.
- New copy for the empty states (the mockup's heading "No open attempts", the language chips and a primary button):
  see Deviations.

## Decisions

### 1. One component, inline SVG, one case per drawing

`<kt-illustration name="empty" />` (`kit/core/illustration.ts`) holds every drawing in an `@switch` on `name`, each
an inline `<svg viewBox="…">`. `ILLUSTRATION_NAMES = ['desk', 'pick', 'work', 'pass', 'empty']` and the type
`IllustrationName` are exported, so `/_kit` iterates them and a typo in a template is a build error. Adding a
drawing is one more `@case` and one more name.

The host is `display: block; width: 12rem` by default and the SVG fills it (`width: 100%; height: auto`), so a
consumer sizes a drawing with one `width` and the height follows the drawing's proportions. The host and the SVG
carry `aria-hidden="true"` and the SVG `focusable="false"`: a drawing is always decorative, and the text beside it
says what it means.

Why inline SVG in a component, and not files:
- **Rejected: SVG files under `assets/` used through `<img src>`.** An `<img>` is a separate document: CSS custom
  properties of the page do not reach into it, so the drawing could not follow the theme; we would need two files
  per drawing and a `<picture>` with `prefers-color-scheme`, which also ignores the in-app theme choice
  (`data-theme`).
- **Rejected: an SVG sprite with `<use href="#…">`** (the mockup's icon technique). `<use>` content lives in a
  shadow tree that the component's styles cannot address by class, so fills and accents would have to be
  hard-coded or passed through inherited custom properties per shape.
- **Rejected: SVG strings bound with `[innerHTML]`.** Angular's sanitizer strips SVG markup from `innerHTML`, and
  bypassing it for markup that never changes buys nothing over a template.

The mockup's hero viewBox was `0 0 440 300`, with empty space below the desk where the mockup placed the attempt
card. The kit drawing is cropped to `0 0 440 244` (the lowest stroke is at y 236) so it has no dead band in other
places; V3 positions its card on its own.

### 2. Line tokens and their contrast

```
                 light                    dark
--la-line        #3b434e (--gray-700)     #c6ccd5 (--gray-300)      the stroke of every drawing
--la-soft        #9aa3b0 (--gray-400)     #626c79                   secondary detail (text lines, a floor line, rays)
```

The values are the mockup's. The host sets `color: var(--la-line)`, and the strokes and dots use `currentColor`:
a consumer could recolour a drawing with one `color`, and the theme switch needs nothing from the page. `--la-soft`
is read directly by the `.soft` class.

The line is a graphical object that has to be seen, so it is held to WCAG 1.4.11's **3:1** against everything a
drawing sits on and every tint it fills with. Measured (also in the header comment of `_tokens.scss`):

```
light  line/surface 10.0  line/bg 9.3  line/sunken 9.7  line/band 8.6   line on fills (primary-subtle, ok-bg,
       ember-subtle, advanced-bg) 8.6–9.1                               soft/surface 2.5
dark   line/surface 10.8  line/bg 11.7 line/sunken 10.1 line/band 9.1   line on fills 8.8–9.9   soft/surface 3.3
```

The soft line stays below 3:1 in light **on purpose**: it draws what would be a gray text line on a real card, and
nothing depends on seeing it (the drawing reads from its main lines alone). The ratio is recorded, not enforced.

Where it is checked:
- `shared/src/styles/tokens-contrast.spec.ts` ("line art contrast"): the line on surface, bg, sunken, band and the
  four fill tints, both themes, ≥ 3. The values are copied from `_tokens.scss` like the existing text probes
  (Vitest runs bundled specs without access to the SCSS).
- `/_kit`, Illustrations section: the same ratios computed live from the running tokens (line on surface, band,
  sunken, bg; soft on surface), so a drift between the stylesheet and the copied values is visible.

Rejected: **`--color-line-art` as the name**, matching `--color-*`. The proposal and the mockup name them
`--la-line` / `--la-soft`, and they are used by one component only; the short prefix keeps the drawing markup
readable.

### 3. The style rule, and how the mockup's drawings were brought under it

The rule, written in the component's doc comment so the next drawing follows it:

1. **One line weight**: `.ln`, 2.5 units of the drawing's viewBox, round caps and joins. A magnifier handle, the
   title bar on a card and the pass tick may take the double weight (`.heavy`, 5), as in the mockup (it had 5 for the
   handles and title bar and 4.5 for the tick; 4.5 became 5 so there are exactly two weights). Strokes scale with
   the drawing: at the empty state's ~160px width the 2.5 line renders about 2.2px, at `/_kit`'s widths about 2.5px.
   Rejected: `vector-effect: non-scaling-stroke` for an exact 2.5px everywhere — small drawings would look heavier
   than the mockup and the hero lighter.
2. **Fills only from existing tints**: `.f-surface` (`--color-surface`), `.f-sunken` (`--color-surface-sunken`),
   `.f-primary` (`--color-primary-subtle`), `.f-ember` (`--color-ember-subtle`), `.f-ok` (`--tone-ok-bg`),
   `.f-advanced` (`--tone-advanced-bg`). All have dark values already, so the drawings follow the theme.
3. **At most one accent colour per drawing**: `.a-primary` (`--color-primary`) or `.a-ok` (`--tone-ok`).
4. **Decorative**: `aria-hidden`, never the only carrier of a meaning.

The mockup broke rules 2 and 3 in places; the port changes these shapes (everything else is copied coordinate for
coordinate):

```
drawing  mockup                                   kit
desk     cup fill --go-tint                       .f-primary   (Go's tint is derived at runtime, not a token)
         sparkles in Go cyan, HCL violet, ember   .soft        (the terminal prompt keeps .a-primary as the one accent)
pick     left card --hcl-tint                     .f-advanced  (the same violet family)
         title bar in Go cyan                     .a-primary
pass     rays in ember next to the green tick     .soft        (.a-ok on tick and dashed ring is the accent)
empty    pot --go-tint                            .f-primary
```

Rejected: **filling with the per-technology tints** (`--tech-tint`). They exist only where a component binds them
for a known technology; a drawing of "a kata" is not about Go, and borrowing a technology's colour would suggest it
is. Rejected: **keeping several accent colours** as the mockup's hero did. The sparkles in three colours compete with
the coloured tiles and strips V1 put on every row; one accent keeps the drawings calm next to them. V4 can add its
moving sparks as its own element around the rosette.

The unit spec `kit/core/illustration.spec.ts` checks the rule mechanically for every drawing: aria-hidden on host
and SVG, no literal colour in the markup (no `#hex`, no `rgb(`, no `fill=`/`stroke=` other than `none`), every shape
a `.ln` or `.dot`, and at most one `a-*` class.

### 4. `kt-state kind="empty"` with a drawing, and `kt-list` passing it on

`kt-state` gains `illustration: IllustrationName | null` (default null). With it, the empty state is a centred
column: the drawing at `clamp(7rem, 28vw, 10rem)` wide (112px on a 390px phone, 160px from 572px up), then the
text, at most 40 characters wide. Without it nothing changes visually (the paragraph became a `div`, so a page's
`<p empty>` can be projected into it without nesting a `p` in a `p`).

`kt-list` gains the same input and now renders its empty block **as** a `kt-state kind="empty"` (keeping the
`kt-list-pad kt-list-empty` classes), passing `illustration` through. The drawing shows in both the empty state
(the page's `[empty]` content) and the no-match state ("No matches. Clear filters"), because the catalogue's "search
without results" *is* the no-match state: any query text makes the catalogue's `filtered` true.

Size, compared with the mockup: the mockup's empty card drew 200×134px in a card of its own. Inside a list frame
under a filter band, that was the tallest thing on the attempts page at 390px; 160px (desktop) / 112px (phone) keeps
the empty list about as tall as two rows on desktop and below the fold-pushing height of the filter band on a phone
(see the screenshots in the e2e spec).

Example, `/katas/attempts` for a user with no attempts:

```
before                                      after
┌ filter band ──────────────────────┐       ┌ filter band ──────────────────────┐
│ No attempts yet. Find a kata      │       │          ┌ ─ ─ ─ ┐                │
└───────────────────────────────────┘       │          │ ═══   ○╲   ⚘           │
                                            │          └ ─ ─ ─ ┘  ╲  ▽          │
                                            │      No attempts yet. Find a kata │
                                            └───────────────────────────────────┘
```

Rejected: **the drawing as default for every `kt-state kind="empty"`**. It would also draw on the dashboard's
Covered section, profile lists, inbox and file views; see Non-Goals. Rejected: **a separate `kt-empty` component**:
two components for one state.

### 5. Which lists, which drawing

`illustration="empty"` on the `kt-list` of: the dashboard's Continue strip (`pages/dashboard/dashboard.html`), My
attempts (`pages/attempts/attempts.ts`, mounted at `/katas/attempts` and `/<me>/attempts`), My katas
(`pages/my-katas/my-katas.ts`) and the catalogue (`pages/katas/katas.html`). All four use `empty`: it is the drawing
made for "nothing here yet / nothing found" (a magnifier over a blank card), and one drawing for one meaning keeps
the set legible. Rejected: `pick` for the empty attempt lists ("go pick one"): it is the landing page's step one,
and reusing it for an empty list would blur both.

The copy is unchanged ("No open attempts. Find a kata", "No attempts yet. Find a kata", "You have no katas yet.
Write one with the command below.", "No matches. Clear filters").

### 6. `/_kit`

A new **Illustrations** section: every drawing with its name, in a light and a dark panel
(`data-theme-scope`), the live line ratios per theme (Decision 2), and the illustrated empty state in both themes.
`--la-line` and `--la-soft` join the Tokens grid.

## Risks / Trade-offs

- **The drawings live in TypeScript templates**, so a designer cannot open them in an SVG editor directly. Accepted:
  they are a few dozen lines, the coordinates are the mockup's, and `/_kit` shows them.
- **Copied token values in the contrast spec can drift**; `/_kit`'s live ratios and the `_tokens.scss` header make a
  drift visible, as for V1's probes.
- **Strokes scale with size** (Decision 3.1): a drawing used much smaller than ~7rem would get hairline strokes.
  None is used below 7rem.

## Migration Plan

Frontend only; ships with the next deploy. No data, api or config change. Rollback is a revert.

## Open Questions

None. (`changes.html` lists no question for V2.)

## Deviations

- **Five names, not six drawings.** The mockup has six SVGs, but its passed-moment rosette is the same drawing as
  the "Submit, get reviewed" step; both are `pass`.
- **Accents and fills reduced to the style rule** (Decision 3): sparkles and rays are soft gray, Go/HCL tints became
  `--color-primary-subtle` / `--tone-advanced-bg`, the pick card's title bar is primary.
- **Two line weights** (2.5 and 5) instead of the mockup's three (2.5, 4.5, 5).
- **Empty state smaller and with the existing copy**: 160px/112px instead of 200px; no heading, language chips or
  primary button as in the mockup's "No open attempts" card. The chips would need the user's or the catalogue's
  languages (a request the empty list does not make today) and the button would duplicate the inline "Find a
  kata" link; the split scoped V2 to adding the drawing. A richer empty Continue strip can come with V3 if the owner
  wants it.
- **The hero viewBox is cropped** to `0 0 440 244` (Decision 1).
