## Why

The owner's feedback on 2026-11-28: Katalog looks "very functional without a lot of color or excitement". The
shaping proposal `docs/proposals/visual-identity/` measured why, against
`frontend/projects/shared/src/styles/_tokens.scss` and the `www` pages:

- **One hue.** `--blue-600` (`#0b5cad`) is the only colour that carries meaning. Everything else is the gray ramp
  `--gray-25 … --gray-900`; green, amber and red exist only as status tones (`--tone-ok`, `--tone-warn`, `--tone-bad`).
- **Technology colours are there and hardly used.** `frontend/projects/shared/src/kit/tech/` knows a brand colour
  and a logo for 70+ languages and tools, and already checks the colours' contrast (the `TechColours` service: a
  logo is drawn in its brand colour only when that colour reaches 3:1 against every background it can sit on). Yet
  a kata row shows the logo as a bare 1.5rem icon, and the kata page header does not use it at all.
- **Difficulty is gray.** `beginner` / `intermediate` / `advanced` is plain muted text in a row and a neutral
  `kt-badge` in the kata sidebar, although it is one of the two things a learner scans a list for (the other is the
  language).
- **Flat surfaces.** Every tile and card is white with a 1px border; the dashboard's headline numbers (`kt-stat`)
  are five identical boxes, the streak a number among numbers.

The owner chose direction **A ("calm, with colour")** plus line drawings from direction B (mockup
`docs/proposals/visual-identity/direction-ab-chosen.html`). The proposal was split into four changes
(`changes.html`); this is the first, **V1 colour-accents**: the palette and where it is used. The line drawings
(V2), the landing page (V3) and the passed moment (V4) build on its tokens.

The same change carries one phone fix the owner reported: on the own profile, the row of seven tabs (Overview,
Katas, Inbox, Attempts, Questionnaires, Workspaces, Settings) scrolls sideways at 390 px and the current tab can be
cut off or wholly out of view.

## What Changes

- **New tokens** in `_tokens.scss`, each with a dark value:
  - a warm second accent, **"ember"**: `--color-ember` (`#b93d0b` light / `#ff9a5c` dark), `--color-ember-hover`,
    `--color-ember-subtle` (a pale or deep wash) and `--color-on-ember` (text on ember). It marks *starting*, *your own
    open attempts* and *the streak*. Blue stays the primary colour for everything else.
  - three **difficulty tones**: `--tone-beginner` (green), `--tone-intermediate` (amber-brown), `--tone-advanced`
    (violet), each with a `-bg`.
  - per technology a **hue, tint and ink**, not as static tokens but derived at runtime per theme from the brand
    colour (70+ entries × 2 themes would be 400+ hand-kept tokens) and contrast-checked like `TechColours`.
- **New kit components:** `kt-tech-tile` (a technology as a tinted tile: logo, glyph or monogram) and
  `kt-difficulty` (the toned badge with a three-dot meter). `kt-action` gains `tone="ember"`, `kt-progress` gains
  `tone="ember"`, `kt-stat` gains an accent bar, an ember tone, an icon and a slot, `kt-page` gains `tinted`,
  `kt-subnav` takes its underline colour from a custom property.
- **Kata rows** (catalogue, My katas, profile lists, attempt lists, the dashboard's Continue strip): a 4px strip in the
  lead technology's colour down the left edge, the tile instead of the bare logo, difficulty as `kt-difficulty`. In
  attempt lists (always the user's own), an attempt that is not passed gets an ember wash and its progress in ember.
- **Kata page:** header and tab row form one band tinted in the lead technology, with its large tile and a strip on
  top; the current tab is underlined in the technology's ink. **"Start attempt" is ember** (owner decision
  2026-11-28). The sidebar's difficulty becomes `kt-difficulty`.
- **Dashboard:** every headline tile gets an accent bar in the colour of its series in the weekly graph; the streak
  tile is ember with a flame and a meter of the last seven days.
- **Contrast probes:** unit tests (run by `development/dev ui-check`) for every new text token pair and for the
  derived accents of every registered technology in both themes; `/_kit` shows the new tokens, tiles, badges, the
  ember button and a live table of derived accents with their ratios.
- **Own profile tabs:** the tab row scrolls only itself to bring the current tab wholly into view whenever a tab
  becomes current, on load and after any navigation (also Back), not only once on first render.
- **admin** only inherits the tokens; none of its pages change.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-app`: Theme and accessibility (accent and tone contrast, colour never alone), Technology icons (tiles,
  derived tint and ink), Kata rows (strip, toned difficulty, open attempt in ember), Kata page layout (tinted band,
  ember start), Dashboard (accent bars, ember streak with seven days), Own profile tabs (current tab in view).

## Impact

- `frontend/projects/shared/src/styles/_tokens.scss`; `frontend/projects/shared/src/kit/` (tech, core, data, icons);
  `frontend/projects/www/src/app/lists/`, `pages/kata/`, `pages/dashboard/`, `pages/kit/`.
- Tests: new unit specs next to the code; `e2e/tests/colour-accents.spec.ts`.
- No api, CLI, MCP or backend change. No new fonts, no new dependencies (the flame icon is from lucide, already in).
