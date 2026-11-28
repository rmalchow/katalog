## Why

Katalog's empty states are a sentence and a link: a new learner opens `/dashboard` and the Continue section
says "No open attempts. Find a kata" in muted gray, `/katas/attempts` says "No attempts yet.", a search with no hits
says "No matches. Clear filters". Nothing on the site is drawn, so the product has no voice of its own beyond the
colour that V1 added.

The shaping proposal `docs/proposals/visual-identity/` settled on direction **A ("calm, with colour") plus line-art
illustrations from direction B**, used sparingly: the landing hero, the three "how it works" steps, the passed
moment and empty states (owner decision 2026-11-28, mockup `direction-ab-chosen.html`). The proposal was split into
four changes (`changes.html`). V1 `colour-accents` (archived as `2026-11-28-colour-accents`) brought the palette:
the warm "ember" accent, the difficulty tones and per-technology tints. This is **V2 line-art-illustrations**: the
drawings themselves, the kit component that shows them, and their first use, the empty lists. V3 (landing page)
and V4 (passed moment) will reuse the same drawings.

## What Changes

- **Two line tokens** in `frontend/projects/shared/src/styles/_tokens.scss`, each with a dark value:
  `--la-line` (the stroke of every drawing: `#3b434e` light, `#c6ccd5` dark) and `--la-soft` (secondary detail such
  as text lines on a drawn card: `#9aa3b0` light, `#626c79` dark). "la" stands for line art.
- **A style rule** for every drawing: one line weight, fills only from tint tokens that already exist (the surfaces,
  `--color-primary-subtle`, `--color-ember-subtle`, `--tone-ok-bg`, `--tone-advanced-bg`), at most one accent colour
  per drawing, always decorative (`aria-hidden`: the text next to it carries the meaning).
- **A new kit component**, `<kt-illustration name="…">`, with five drawings ported from the mockup as inline SVG:
  `desk` (the hero's laptop on a desk with a speech bubble and a cup), `pick` (cards with a magnifier), `work` (a
  laptop with the agent's bubble), `pass` (a rosette with a tick) and `empty` (a dashed card, a magnifier and a
  plant). Adding a drawing is one more case in the component. `/_kit` shows each drawing in both themes with the
  line's contrast ratios read live from the running stylesheet.
- **`kt-state kind="empty"` gains `illustration`**: a drawing above the empty text, both centred. **`kt-list` gains
  `illustration`** and passes it to its empty and no-match states.
- **Four empty lists use the `empty` drawing:** the dashboard's Continue strip, the My attempts page
  (`/katas/attempts`, also `/<me>/attempts`), the My katas page (`/katas/mine`) and the catalogue (`/katas`) when a
  search finds nothing.
- **Contrast probe:** the line must reach 3:1 (the WCAG minimum for graphics) on every backdrop and every fill
  tint in both themes; a unit test that `development/dev ui-check` runs checks it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-app`: new requirement **Illustrations**; **Component demo page** (shows each drawing in both themes),
  **Dashboard**, **Attempts page**, **Own katas page** and **Catalogue and search page** (their empty lists carry the
  drawing).

## Impact

- `frontend/projects/shared/src/styles/_tokens.scss` and `tokens-contrast.spec.ts`;
  `frontend/projects/shared/src/kit/core/illustration.ts` (new), `state.ts`, `kit/data/list.ts`.
- `frontend/projects/www/src/app/pages/`: `dashboard/`, `attempts/`, `my-katas/`, `katas/`, `kit/`.
- Tests: unit specs next to the code; `e2e/tests/line-art-illustrations.spec.ts`.
- No api, CLI, MCP or backend change; no new dependency, no new font, no image files (the drawings are inline SVG
  in the component, drawn for Katalog, nothing to license). admin only inherits the two tokens.
