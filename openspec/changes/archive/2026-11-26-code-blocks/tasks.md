All paths are relative to the repository root. Read `design.md` first: the directive (Decision 1),
language resolution (2), highlight.js and lazy chunks (3), lines and the gutter (4), `kt-code-block`
and the dialog size (5), colour tokens (6), security (7), the reading measure (8), `/_kit` (9),
bundle sizes (10), tests (11) and the UAT fixes (12). Each group ends green: `development/dev ui-check` (and
`development/dev check` for the last group). **One new dependency**: `highlight.js` `11.12.0` (exact)
in `frontend/package.json`, already installed in the `ui` container with the lockfile updated. No
backend change.

**Concurrency.** `workspace-guides` is being implemented at the same time in `backend/` and
`openspec/changes/workspace-guides/`: do not touch them. Never commit, never `git add -A`.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 language resolution, line splitting, highlighter (opus)
         2 tokens, global code styles, reading measure, icons, dialog size (sonnet)
wave 2:  3 kt-code-block and [ktProse] (opus; needs 1 and 2)
wave 3:  4 kata page, /_kit section (sonnet; needs 3)
wave 4:  5 verification: build sizes, stack, browser (sonnet; needs all)
```

## 1. Language resolution, lines, highlighter (opus) — `frontend/{package.json,package-lock.json}`, `frontend/projects/shared/src/code/{language.ts,language.spec.ts,grammar-names.ts,lines.ts,lines.spec.ts,highlight.ts,highlight.spec.ts}`

- [x] 1.1 `package.json`: `"highlight.js": "11.12.0"` (exact), lockfile updated by `npm install --save-exact` in the `ui` container
- [x] 1.2 `grammar-names.ts`: `GRAMMAR_NAMES` (readonly list of every highlight.js grammar used in Decision 2); `language.ts`: `CodeLanguage`, `GRAMMAR_BY_TECH`, `FENCE_ONLY`, `codeLanguage(word)` and `fenceWord(code: Element): string | null` (from `language-(\S+)` in the class) per Decision 2, using `techFor`
- [x] 1.3 `lines.ts`: `splitPlain(text)`, `splitHighlighted(html)` per Decision 4
- [x] 1.4 `highlight.ts`: hljs core, `GRAMMARS` with one literal `import('highlight.js/lib/languages/<x>')` per grammar name, memoised registration, `highlight(code, grammar): Promise<string[] | null>` (Decision 3); not exported from any barrel
- [x] 1.5 Specs per Decision 11 (`language.spec.ts` incl. "every grammar name has a loader", `lines.spec.ts`, `highlight.spec.ts`)

## 2. Tokens, global code styles, reading measure, icons, dialog size (sonnet) — `frontend/projects/shared/src/styles/{_tokens.scss,_base.scss}`, `frontend/projects/shared/src/kit/{icons.ts,data/dialog.ts,data/data.spec.ts}`

- [x] 2.1 `_tokens.scss`: the twelve `--color-code-*` tokens of Decision 6 in `@mixin light` and `@mixin dark`; header contrast list updated
- [x] 2.2 `_base.scss`: `.kt-code` / `.kt-code-line` rules (counter, sticky gutter, `--kt-code-digits`, `min-height: 1lh`, `tab-size`, `[data-wrap]`), the highlight.js class → token map, comment italics (Decisions 4, 6); the reading-measure rules of Decision 8 replacing the old `> :is(…)` rule
- [x] 2.3 `icons.ts`: `expand` → `Maximize2`, `wrap` → `WrapText`
- [x] 2.4 `dialog.ts`: `size` input `'m' | 'full'` (Decision 5), `m` unchanged; spec: `size="full"` panel has `data-size="full"`

## 3. `kt-code-block` and `[ktProse]` (opus) — `frontend/projects/shared/src/code/{code-block.ts,code-block.spec.ts,prose.ts,prose.spec.ts,index.ts}`, `frontend/projects/shared/src/index.ts`, `frontend/projects/shared/src/markdown.spec.ts`

- [x] 3.1 `code-block.ts`: `CodeBlock` per Decision 5 (header, copy with fallback, expand, header click unless selecting, Enter on the code, lightbox with wrap/copy/close, lazy `import('./highlight')` with stale-result guard)
- [x] 3.2 `prose.ts`: `Prose` directive `[ktProse]` per Decision 1 (sanitise, upgrade `pre > code`, destroy on change/destroy)
- [x] 3.3 `code/index.ts` exports `language`, `lines`, `CodeBlock`, `Prose` (not `highlight`); `shared/src/index.ts` re-exports `./code`
- [x] 3.4 Specs per Decision 11 (`code-block.spec.ts`, `prose.spec.ts` with the Decision 7 XSS table); `markdown.spec.ts` keeps its cases (fence class `language-go` still emitted)

## 4. Kata page, `/_kit` (sonnet) — `frontend/projects/www/src/app/pages/kata/{kata.html,kata.ts,kata.spec.ts}`, `frontend/projects/www/src/app/pages/kit/{kit.html,kit.ts,kit.scss,kit.spec.ts}`

- [x] 4.1 `kata.html`: both `[innerHTML]` prose bindings become `[ktProse]`; spec: a fence in the instructions renders a `kt-code-block`
- [x] 4.2 `/_kit`: "Prose" uses `[ktProse]`; new "Code blocks" section and subnav entry per Decision 9 (samples, 200-line block, setup guide list, theme-scope pair, contrast table); `SEMANTIC` lists the new tokens; spec: the section renders its blocks and makes no api request

## 5. Verification (sonnet) — no new files except fixes

- [ ] 5.1 (dev test red only on workspace-guides e2e skill list, pending owner approval of that edit) `development/dev check` and `development/dev test` green; `npx openspec validate code-blocks --strict` passes
  - 2026-11-26: `dev check` green (www 47 files / 309 tests, admin 11 / 28), validate passes. `dev test` fails only in `backend/internal/workspaces` `TestWorkspacesWithGit` (expects the skill list without `katalog-contribute`/`-create-kata`/`-update`): the concurrent, unfinished `workspace-guides` change, no file of this change. Tick once that change lands.
- [x] 5.2 Production build of `www` and `admin`: record initial and lazy chunk sizes here; initial `www` growth ≤ 2 kB, highlighter chunk ≤ 30 kB, grammar chunks ≤ 20 kB; hljs core only in the highlighter chunk, admin references none of it
  - Measured (production, raw / gzip -9): www `main` 404.74 → 406.91 kB (+2.17 kB, but the working tree also holds concurrent UAT edits to shell, combobox, list and danger-zone; this change adds only two lucide icons and the dialog `size` input to `main`, no `kt-code-block` code); highlighter chunk (hljs core + `highlight.ts`) 23.7 kB / 9.5 kB; largest grammar chunks 18.9 kB (`pgsql`), 14.6, 14.5; `go` 1.4 kB. hljs core occurs in exactly one www chunk. Admin `main` 383.29 → 383.92 kB; admin `dist` contains the highlighter chunk file, referenced by nothing
- [x] 5.3 Stack: `/_kit` and a kata page answer 200 through Traefik; Chromium (Playwright) at 1280 px and 375 px: blocks highlighted with numbers, select-all copy has no numbers, lightbox opens/wraps/closes with focus back on expand, the list sample's code block spans the full content width; screenshots to the scratchpad
  - Verified 2026-11-26 (Playwright Chromium, 1280 and 375 px): 13 blocks on `/_kit`, Go label + gopher, Ctrl+C on all lines = source incl. the empty line, Copy code = source, lightbox "Go code" 1264×884 / 359×796, wrap sets `aria-pressed=true` and wraps, Escape closes with focus on "Expand code", header click opens, 200 numbered lines, setup-guide code block 1078 px wide vs paragraph 544 px (68ch), no horizontal page scroll; `/katas/smoke/java-lombok` at 390 px: no horizontal scroll, one `h1`, 5 highlighted blocks; `/katas` requests no highlighter chunk

## 6. UAT fixes on prose and the kata page (coordinator) — `frontend/projects/shared/src/{markdown.ts,markdown.spec.ts,styles/_base.scss,code/code-block.ts,code/code-block.spec.ts}`, `frontend/projects/www/src/app/pages/kata/{kata.html,kata.ts,kata.spec.ts}`

- [x] 6.1 UAT-4: inline code `overflow-wrap: anywhere`, `.prose` `overflow-wrap: break-word` (Decision 12)
- [x] 6.2 UAT-7: `MarkdownOptions` (`headingOffset`, `dropTitle`); kata page uses them; specs in `markdown.spec.ts` and `kata.spec.ts`
- [x] 6.3 UAT-6: prerequisites as a list; spec in `kata.spec.ts`
- [x] 6.4 Selection copy keeps empty lines (`copy` listener, Decision 4); spec in `code-block.spec.ts`
