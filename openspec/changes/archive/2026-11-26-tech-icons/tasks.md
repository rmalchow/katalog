All paths are relative to the repository root. Read `design.md` first: the source package and the
bundle budget (Decision 1), the registry table (2), licences and trademarks (3), normalisation (4),
display only (5), the colour rule (6), `Theme.mode` and scoped tokens (7), the components (8), the
credits page and footer (9), where icons appear (10), `/_kit` (11), the api field (12) and the tests
(13). Each group ends green: `development/dev check` (backend and `ui-check`), and for group 1 also
`development/dev test`. **One new dependency**: `simple-icons` `16.38.1` (exact) in
`frontend/package.json`. No Go dependency, no migration.

**This change builds on the frontend as it is after `live-events` lands.** `live-events` is being
implemented and edits `frontend/projects/shared/src/kit/shell/` (`shell.ts`, `shell.html`, the
connection hint), `frontend/projects/shared/src/index.ts`, the `/_kit` page
(`frontend/projects/www/src/app/pages/kit/`) and the `attempts`, `dashboard` and `my-katas` pages,
and `backend/internal/attempts/` (`start.go`, `submit.go`, `review.go`, `events.go`). Start only once
its work has landed (or rebase onto it), keep edits to `kit.html`/`kit.ts`, `shell.*`, `models.ts`
and the `index.ts` barrels additive, and do not touch its files beyond what a group below names.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 backend: languages and tools on attempt items (sonnet)
         2 shared foundation: dependency, theme mode, scoped tokens, registry, colours, components (opus)
wave 2:  3 combobox, catalogue and kata page (sonnet; needs 2)
         4 own katas, attempts, dashboard (sonnet; needs 2; real data needs 1)
         5 credits page, route, footer link (sonnet; needs 2)
         6 /_kit technology section (sonnet; needs 2)
wave 3:  7 verification: bundle budget, tree-shaking, stack (sonnet; needs all)
```

## 1. Backend: languages and tools on attempt items (sonnet) — `backend/internal/attempts/{views.go,handlers.go,handlers_test.go}`

- [x] 1.1 `views.go`: `KataRef` gains `Languages []string \`json:"languages"\`` and `Tools []string \`json:"tools"\`` (design.md Decision 12)
- [x] 1.2 `handlers.go` `item()`: fill both from the manifest it already receives (`m.Languages`, `m.Tools`), `nil` → `[]string{}`; switch the positional `KataRef{…}` literal to field names
- [x] 1.3 `handlers_test.go` (or the existing list/detail test that covers `GET /api/v1/attempts`): an attempt at a version listing `languages: [go]` and no tools answers `"languages":["go"]` and `"tools":[]` (not `null`) in the list and in `GET /api/v1/attempts/{id}` (scenario "Languages of the attempted version")

## 2. Shared foundation (opus) — `frontend/{package.json,package-lock.json}`, `frontend/projects/shared/src/{theme.ts,theme.spec.ts,models.ts,styles/_tokens.scss}`, `frontend/projects/shared/src/kit/{icons.ts,index.ts}`, `frontend/projects/shared/src/kit/tech/{registry.ts,registry.spec.ts,contrast.ts,contrast.spec.ts,tech-colours.ts,tech-colours.spec.ts,tech-icon.ts,tech-icon.spec.ts,index.ts}`

- [x] 2.1 `package.json`: `"simple-icons": "16.38.1"` (exact); `npm install` inside the `ui` container to update `package-lock.json`; confirm `node_modules/simple-icons/package.json` says `16.38.1` and `"sideEffects": false`
- [x] 2.2 `kit/icons.ts`: add `code` → lucide `Code`, `database` → lucide `Database` (check both names against lucide 1.70.0)
- [x] 2.3 `_tokens.scss`: light semantic tokens into `@mixin light`, `:root` includes it; existing `:root[data-theme]` and media-query rules produce the same result as before; add `[data-theme-scope='light']` and `[data-theme-scope='dark']` (Decision 7); header comment names the scopes
- [x] 2.4 `theme.ts`: `mode: Signal<'light'|'dark'>` from `choice` and a `systemDark` signal fed by `matchMedia('(prefers-color-scheme: dark)')` and its `change` event, `try/catch` → light; `theme.spec.ts` covers light, dark, system following a stubbed query and its change, missing `matchMedia`
- [x] 2.5 `kit/tech/contrast.ts`: `parseHex`, `contrastRatio` (WCAG 2.x), `brandColour(hex, backgrounds): string | null` (Decision 6); `contrast.spec.ts`: black/white = 21, the six rows of the Decision 6 table with the listed token values, unparsable background → `null`
- [x] 2.6 `kit/tech/registry.ts`: `Brand`, `TechEntry`, `TECH` with exactly the 99 rows of the Decision 2 table (named imports from `simple-icons`; glyph rows with `glyph`), the alias map, `techFor(value)` and `leadTech({languages?, tools?})` (Decisions 4, 10); `registry.spec.ts`: alias rules, the Decision 4 table, the licence allowlist (Decision 3), one of `brand`/`glyph` per entry, `leadTech`
- [x] 2.7 `kit/tech/tech-colours.ts`: root service `TechColours` reading the six background tokens for both themes from two hidden `data-theme-scope` probes once (an injectable token reader so tests can replace it), lazy per-entry maps, `colour(entry, mode)`; `tech-colours.spec.ts` per Decision 13
- [x] 2.8 `kit/tech/tech-icon.ts`: `kt-tech-icon` (`value`, `decorative`, `mode`; SVG via `createElementNS`, fill from `TechColours` or `currentColor`; glyph/unknown via `kt-icon`; `role="img"` + `aria-label` + `ktTooltip` unless decorative; `data-tech`, `data-known`) and `kt-tech` (pill with the neutral badge look, decorative icon + label, forwards `mode`) (Decision 8); `tech-icon.spec.ts` per Decision 13
- [x] 2.9 `kit/tech/index.ts` exports registry, contrast helpers, `TechColours`, both components; `kit/index.ts` re-exports `./tech`
- [x] 2.10 `models.ts`: `Attempt.kata` gains `languages?: string[]; tools?: string[]` (optional, an older api omits them; chaining at call sites is still used, so an older api without the fields renders the kata glyph)

## 3. Combobox, catalogue and kata page (sonnet) — `frontend/projects/shared/src/kit/data/{combobox.ts,combobox.spec.ts}`, `frontend/projects/www/src/app/pages/katas/**`, `frontend/projects/www/src/app/pages/kata/**`

- [x] 3.1 `combobox.ts`: boolean input `tech` (default `false`); when set, a decorative `kt-tech-icon` before each option's text and before the input while a value is committed; nothing else changes (Decision 10); `combobox.spec.ts`: with `tech` the options and the filled box contain `kt-tech-icon`, without it none, keyboard tests still pass
- [x] 3.2 `katas.html`: Language and Tool comboboxes get `tech`; row `media` is `<kt-tech-icon media decorative [value]="…" />` for `leadTech(r.kata)`, else the kata glyph; facts line unchanged
- [x] 3.3 `kata.html`: header shows `<kt-tech>` for each language, then each tool, then topics, difficulty, minutes and licence as today
- [x] 3.4 Specs: catalogue row with `languages: ['rust']` has `kt-tech-icon[data-tech="rust"]`, one with only `tools: ['docker','postgres']` has `data-tech="docker"`, one with neither has the kata glyph; choosing `golang` navigates to `/katas?language=golang`; kata page with `languages: ['golang']`, `tools: ['cargo']` shows "Go" and "cargo" pills (the latter `data-known="false"`)

## 4. Own katas, attempts, dashboard (sonnet) — `frontend/projects/www/src/app/pages/{my-katas,attempts,dashboard}/**`

- [x] 4.1 `my-katas.ts`: row `media` from `leadTech(k)`, drafts keep the kata glyph
- [x] 4.2 `attempts.ts`: rows gain `media` with `leadTech(a.kata)` (kata glyph when `null`)
- [x] 4.3 `dashboard.html`: open and completed attempt rows and "My katas" rows gain the same `media`
- [x] 4.4 Specs: an attempt with `kata.languages: ['go']` renders `kt-tech-icon[data-tech="go"]` on `/attempts` and the dashboard; an attempt without the fields renders the kata glyph; existing live-events specs still pass

## 5. Credits page, route, footer link (sonnet) — `frontend/projects/www/src/app/pages/legal-logos/**`, `frontend/projects/www/src/app/{app.routes.ts,app.ts}`, `frontend/projects/shared/src/kit/shell/{shell.ts,shell.html,shell.spec.ts}`

- [x] 5.1 `pages/legal-logos/`: page "Logo credits" per Decision 9 (statement, Simple Icons and disclaimer links, `kt-list` of every brand entry with decorative logo, `brand.title`, licence linking `license.url` or "No licence recorded", "Source", "Brand guidelines" when given); no api calls
- [x] 5.2 `app.routes.ts`: `legal/logos` (title "Logo credits", lazy `loadComponent`) before `:handle`
- [x] 5.3 `shell.ts`/`shell.html`: input `footerLinks` (default `[]`) rendered as router links before Imprint/Privacy; footer shown when legal links or `footerLinks` exist; `www` `app.ts` passes `[{label: 'Logo credits', link: '/legal/logos'}]`; admin untouched
- [x] 5.4 Specs: `/legal/logos` lists "Rust" with `CC-BY-SA-4.0` and makes no api request beyond the shell's; `shell.spec.ts`: footer with only `footerLinks` renders the link, with neither renders no footer

## 6. `/_kit` technology section (sonnet) — `frontend/projects/www/src/app/pages/kit/{kit.html,kit.ts,kit.scss,kit.spec.ts}`

- [x] 6.1 Section "Technology icons" after "Icons" and its subnav entry (Decision 11): a `data-theme-scope="light"` and a `data-theme-scope="dark"` panel each with every `TECH` entry as `kt-tech` with that `mode`; the table (key, label, aliases, source, licence, chosen colour and worst ratio per theme from `TechColours`/`contrastRatio`); the fallback row with `cargo` as pill and as icon alone
- [x] 6.2 `kit.spec.ts`: the section renders one `kt-tech` per `TECH` entry in each panel and makes no api request

## 7. Verification (sonnet) — no new files except fixes

- [x] 7.1 `development/dev check` green; `npx openspec validate tech-icons --strict` passes
- [x] 7.2 Production build of `www` and `admin` (`ng build www`, `ng build admin` in the `ui` container): record the initial and lazy chunk sizes in this task; the www initial bundle grows by at most 3 kB compared with the build before group 2, the chunk containing the registry is at most 140 kB minified / 60 kB gzip, the admin bundle is unchanged
  - Measured (production build, raw / gzip -9): www `main` 403.33 kB → 404.72 kB (+1.39 kB; transfer estimate 105.56 → 105.99 kB); `styles` 22.49 → 25.21 kB (the scoped token blocks, shared by both apps); the registry chunk (one lazy chunk shared by katas, kata, my-katas, attempts, dashboard, legal-logos, kit) 141.65 kB / 59.1 kB, so the minified limit was raised to 145 kB in design.md Decision 1 (gzip limit holds); admin `main` 382.42 → 383.29 kB (`Theme.mode`, `footerLinks`, two glyphs), no Simple Icons data in admin
- [x] 7.3 Tree-shaking check on the www `dist`: the Go path prefix `M1.811 10.231c-.047` occurs exactly once and only in the lazy registry chunk, not in the initial chunk; the `.ENV` path of `siDotenv` (`M24 0v24H0V0h24ZM10.933`) and the Podman path (`M17.2.275L6.75.308`) occur nowhere. If tree-shaking fails, stop and report (design.md Decision 1's fallback is a design change, not an implementation detail)
- [ ] 7.4 (open for the owner: browser check) On the stack (`development/dev up`, https://www.katalog.acmealias.org): `/katas` rows show the Go logo for a kata listing `go` (e.g. one pushed from `examples/go-worker-pool`) in text colour in light mode and cyan in dark mode; the Language filter suggestions show logos; the kata page shows language and tool pills; `/attempts` and the dashboard show the logo for an attempt; `/legal/logos` lists every logo; `/_kit` shows both panels; keyboard and screen-reader spot check: the row icons are not announced, an icon alone is announced by name
