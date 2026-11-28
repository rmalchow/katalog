All paths are relative to the repository root. Read `design.md` first (Decision numbers refer to it). Each group
ends green with `development/dev ui-check`.

## 1. Tokens and accents (shared kit)

- [x] 1.1 `frontend/projects/shared/src/styles/_tokens.scss`: ember (`--color-ember`, `-hover`, `-subtle`, `--color-on-ember`) and difficulty tones (`--tone-beginner|intermediate|advanced` + `-bg`) in both mixins; ratios in the header comment (Decisions 1, 2)
- [x] 1.2 `kit/tech/tech-accent.ts`: `mix`, `techHue`, `deriveAccent`; `registry.ts`: `Art.hue` for Go and Java (Decision 3)
- [x] 1.3 `kit/tech/tech-colours.ts`: `TECH_ACCENT_TOKENS`, reader takes a token list, `accent(entry, mode)`, `colour(…, backdrop)`; `tech-icon.ts`: `backdrop` input
- [x] 1.4 Contrast probes: `styles/tokens-contrast.spec.ts`, `kit/tech/tech-accent.spec.ts` (Decision 9)

## 2. Kit components

- [x] 2.1 `kit/tech/tech-tile.ts`: `kt-tech-tile`, `techAccent()`, `TECH_ACCENT_HOST` (Decision 4) + spec
- [x] 2.2 `kit/core/difficulty.ts`: `kt-difficulty` (Decision 2) + spec
- [x] 2.3 `kit/core/action.ts` `tone="ember"`; `kit/core/progress.ts` `tone`; `kit/data/stat.ts` `accent`, `tone`, `icon`, slot; `kit/icons.ts` `flame`
- [x] 2.4 `kit/core/page.ts` `tinted`; `kit/data/subnav.ts` `--subnav-accent`, `--subnav-border`, reveal the current tab on every activation (Decisions 6, 8) + `subnav.spec.ts`

## 3. www

- [x] 3.1 `lists/kata-head.ts` (strip in `ROW_STYLES`, `kt-difficulty`), `lists/kata-row.ts` and `lists/attempt-row.ts` (tile, accent, open attempt in ember) + `rows.spec.ts`
- [x] 3.2 `pages/kata/`: tinted header with the lead tile, ember Start attempt, sidebar difficulty + specs
- [x] 3.3 `pages/dashboard/`: accent bars, ember streak tile with `lastSevenDays()` + spec
- [x] 3.4 `pages/kit/`: new tokens, tiles, accent table, difficulty, ember button and progress, stat tiles

## 4. End-to-end and screenshots

- [x] 4.1 `e2e/tests/colour-accents.spec.ts`: kata page band, tile, underline = ink, ember start; catalogue row strip/tile/difficulty; open attempt in ember; dashboard streak and bars; own profile at 390 px: current tab in view on load, after navigation and after Back; screenshots light/dark at 1440/390 to `KATALOG_E2E_SHOTS`
- [x] 4.2 `development/dev check` exits 0
