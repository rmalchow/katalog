## Why

Every kata names the technologies it teaches in its manifest (`kata.yaml`): `languages` and `tools`
are lists of lowercase slugs, for example `examples/go-worker-pool/kata.yaml` has
`languages: [go]`. A **slug** here is the manifest's identifier form: lowercase letters and digits
with single hyphens between them (`go`, `github-actions`), so `C++` or `C#` can never be a manifest
value; authors write `cpp` or `csharp`.

Today the web app shows those values only as plain words. The catalogue row at `/katas` reads

```
Go worker pool
alice · v1.2.0 · go · concurrency · beginner · MIT                                   45 min
```

with the same generic dumbbell ("kata") icon in front of every row, the kata page header shows
`go` as a grey pill, the tools are not shown on the kata page at all, and the rows on `/attempts`
and the dashboard show only the kata's title. A visitor scanning twenty rows for "the Rust ones"
reads every line.

The owner's request:

> language icons

After this change every place that shows a kata's languages or tools shows the technology's
**logo** (Go's slanted "GO" mark, the Rust gear, the Docker whale) next to a
readable name (`Go`, `Rust`, `Docker`), and the catalogue, own-katas, attempts and dashboard rows
lead with the logo of the kata's first language. A value the app does not know (`brainfuck`,
`elm-ui`) gets a neutral `</>` glyph and the value as written, so nothing ever disappears.

## What Changes

- **New dependency** (frontend only): the npm package `simple-icons`, pinned to the exact version
  `16.38.1`. Simple Icons is a collection of ~3,500 single-path, 24×24 brand logos, each exported as
  its own ES module constant (`siGo = {title: "Go", slug: "go", hex: "00ADD8", path: "M1.811 …",
  source, guidelines?, license?}`). The package itself is CC0 (public domain); a few logos carry
  their own licence (Rust and PHP: CC-BY-SA-4.0, Git: CC-BY-3.0, …), which design.md Decision 3
  handles. Only the icons the registry imports end up in the bundle: measured with esbuild, the 92
  imported icons are 132 kB raw / 56 kB gzip; with the registry and its components the lazy chunk
  of the production build is 142 kB / 59 kB gzip. The 16 MB package does not ship.
- **A technology registry** in the shared kit (`frontend/projects/shared/src/kit/tech/`): one table
  of ~100 entries, ~43 languages and ~56 tools, each with a canonical key (`go`), a display label
  (`Go`), aliases (`golang`), and either a Simple Icons logo or, where none is usable, a lucide glyph
  (`sql` → database glyph, `java` → `</>` because Simple Icons removed Java at Oracle's request).
  Lookup is case-insensitive and goes through one alias map (`golang`→`go`, `js`→`javascript`,
  `k8s`→`kubernetes`, `postgres`→`postgresql`, …).
- **Two kit components**: `<kt-tech-icon value="go" />` (the logo alone, with an accessible name
  "Go" and a tooltip) and `<kt-tech value="go" />` (a neutral pill with logo and label, the logo
  decorative). Unknown values render the fallback glyph with the value as label.
- **Colour rule**: a logo is drawn in its brand colour (`#00ADD8` for Go) only where that colour has
  at least 3:1 contrast against every background a logo can sit on in the current theme; otherwise
  in the surrounding text colour. Go is cyan in dark mode and text-coloured in light mode (2.0:1 on
  white); Rust's black gear is black in light mode and text-coloured in dark mode. The decision is
  made once per theme, not per icon render.
- **Theme**: the `Theme` service gains a read-only `mode` signal (`light`/`dark`, with "System"
  resolved through the operating system's preference), and the design tokens can be scoped to an
  element (`data-theme-scope="dark"`) so `/_kit` can show both themes side by side.
- **Pages**: catalogue rows, `/katas/mine` rows, `/attempts` rows and the dashboard's attempt and
  kata rows lead with the first language's logo (else the first tool's, else the kata glyph); the
  kata page header shows every language and tool as a `kt-tech` pill; the Language and Tool filters
  on `/katas` show logos in their suggestions and in front of a chosen value.
- **Logo credits page** `/legal/logos`, linked from www's footer (the shared shell gains a
  `footerLinks` input; admin is unchanged): every logo the registry ships, its
  owner's name, licence and source, plus the statement that the marks belong to their owners. This
  is what the CC-BY and MIT licences of some logos require.
- **`/_kit`**: a "Technology icons" section with the whole registry in a light and a dark panel,
  including each logo's chosen colour and contrast, the aliases, and the fallback.
- **api** (attempts capability, `backend/internal/attempts/`): each attempt in
  `GET /api/v1/attempts` (and the detail, which embeds the same item) carries the attempted
  version's `languages` and `tools` inside `kata`:
  `"kata": {"owner": "alice", "name": "go-worker-pool", "title": "Go worker pool", "languages": ["go"], "tools": []}`.
  Without it `/attempts` and the dashboard cannot know which logo to show. Additive; the CLI and MCP
  server ignore the new fields.

Not changing: values stored in manifests, search, facet values and URLs. `golang` in a manifest
stays `golang` in the database and in `/katas?language=golang`; it only *displays* as Go. Making
the search treat `golang` and `go` as the same value is recorded as a later change (design.md
Decision 5).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-app`: a new requirement for technology icons (registry, alias display, fallback, colour
  contrast, accessible names, credits page) and where they appear.
- `attempts`: listing own attempts additionally returns the kata version's languages and tools.

## Impact

- `frontend/package.json` / `package-lock.json`: `simple-icons` `16.38.1` (exact, like `lucide`).
- `frontend/projects/shared/src/kit/tech/` (new), `kit/icons.ts` (glyphs `code`, `database`),
  `kit/data/combobox.ts` (logo in options and chip), `shared/src/theme.ts` (`mode`),
  `shared/src/styles/_tokens.scss` (light mixin, scoped tokens), `shared/src/models.ts`
  (`Attempt.kata.languages/tools`), `kit/shell/shell.{ts,html}` (`footerLinks` input).
- `frontend/projects/www/src/app/pages/`: `katas`, `kata`, `my-katas`, `attempts`, `dashboard`,
  `kit`, and a new `legal-logos` page with its route.
- `backend/internal/attempts/views.go`, `handlers.go` and tests.
- Builds on the frontend as it is after the change `live-events` lands (it edits the shell,
  `/_kit`, attempts, dashboard and own-katas pages).
- No migration, no new service, no environment variable. The `admin` app does not use the registry
  and its bundle does not change.
