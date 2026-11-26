## Context

### What exists today

- **Manifest values.** A kata's `kata.yaml` lists `languages` and `tools` as lowercase slugs
  (kata-manifest spec, "Classification"): lowercase letters and digits with single hyphens between
  them, so `go`, `github-actions`, `cpp` are possible and `C++`, `C#`, `Node.js` are not. Nothing
  restricts *which* slugs an author writes: one kata may say `go`, another `golang`.
- **Where the web app shows them** (`frontend/projects/www/src/app/pages/`):
  - `katas/katas.html` (the catalogue, `/katas`): each result is an `li[ktRow]` with
    `<kt-icon media name="kata" />` (the same dumbbell for every row) and a "facts" line built by
    `facts()` in `katas.ts`: `go · concurrency · beginner · MIT`.
  - `kata/kata.html` (`/katas/alice/go-worker-pool`): `@for (x of m.languages) { <kt-badge>{{ x }}</kt-badge> }`,
    then topics, difficulty, minutes, licence. **Tools are not shown at all.**
  - `my-katas/my-katas.ts` (`/katas/mine`): rows with the kata glyph in `media`.
  - `attempts/attempts.ts` (`/attempts`) and `dashboard/dashboard.html`: attempt rows show the kata
    title and `alice/go-worker-pool · v1.2.0`; the dashboard's "My katas" rows have no media.
  - The Language and Tool filters on `/katas` are `kt-combobox` controls
    (`frontend/projects/shared/src/kit/data/combobox.ts`) whose suggestions come from
    `GET /api/v1/search/katas/facets?field=language` and look like `go  3`.
- **The attempt list api** (`backend/internal/attempts/views.go`) returns per attempt
  `"kata": {"owner", "name", "title"}`; the handler already has the attempted version's parsed
  manifest in hand (`handlers.go`, `item(row, m)` reads `m.Title` and `m.Objectives`), but not its
  languages. The frontend type is `Attempt.kata` in `frontend/projects/shared/src/models.ts`.
- **Icons in the kit** (`frontend/projects/shared/src/kit/icons.ts`, `icon.ts`; ui-kit design.md
  Decision 3): `lucide` 1.70.0, an explicit registry `ICONS` of named imports, `<kt-icon name="…">`
  drawing a stroked SVG in `currentColor`, decorative unless given a `label`. Lucide draws generic
  symbols only; by policy it has no brand logos.
- **Theme** (`frontend/projects/shared/src/theme.ts`; ui-kit Decision 2): `Theme.choice` is
  `system | light | dark`; `light`/`dark` set `data-theme` on `<html>`, `system` removes it and the
  dark tokens then apply through `@media (prefers-color-scheme: dark)`. Nothing in TypeScript knows
  whether the page is currently light or dark when the choice is `system`.
- **Tokens** (`frontend/projects/shared/src/styles/_tokens.scss`): the light semantic tokens sit
  directly in `:root`, the dark ones in `@mixin dark`, applied only at `:root`. The file's header
  lists the contrast ratios the tokens were chosen for (WCAG 2.x: 4.5:1 for text, 3:1 for "non-text"
  boundaries and graphics, success criterion 1.4.11).

### Terms used below

- **Logo** / **brand icon**: a technology's mark, here always as a single SVG `path` on a 24×24
  canvas, drawn in one colour. Simple Icons calls the suggested colour the icon's `hex`.
- **Glyph**: a generic lucide symbol (`</>`, a database cylinder, a terminal prompt) used where no
  usable logo exists.
- **Registry**: the one TypeScript table that says which values the app recognises, how each is
  labelled, which aliases lead to it, and which logo or glyph it shows.
- **Canonical key**: the registry's own slug for an entry, `go` for Go. **Alias**: another spelling
  that leads to the same entry (`golang`).
- **Contrast ratio**: WCAG's relative-luminance ratio between two colours, from 1:1 (identical) to
  21:1 (black on white). 3:1 is the floor for graphics that carry meaning.
- **Nominative use**: using a trademark to refer to the thing it names ("this kata is about Go"),
  as opposed to suggesting endorsement or passing off one's own product under it.

### The worked example used below

Three published katas and one attempt:

| kata | `languages` | `tools` |
|---|---|---|
| `alice/go-worker-pool` | `[go]` | `[]` |
| `bob/rust-lifetimes` | `[rust]` | `[cargo]` |
| `carol/compose-stack` | `[]` | `[docker, postgres]` |

`bob` has an open attempt at `alice/go-worker-pool` `v1.2.0`.

Before, `/katas` (light theme) shows three dumbbells. After:

```
[GO]   Go worker pool                                                          45 min
       alice · v1.2.0 · go · concurrency · beginner · MIT
[gear] Rust lifetimes                                                          30 min
       bob · v1.0.0 · rust · ownership · intermediate · MIT
[whale] Compose stack                                                          40 min
       carol · v0.3.0 · docker · postgres · beginner · CC-BY-4.0
```

- Go's logo is drawn in the text colour in light mode (its cyan `#00ADD8` reaches only 2.0:1 on
  white) and in cyan in dark mode (4.7:1 on the dark surface).
- Rust's logo is black (`#000000`, 16.2:1) in light mode and text-coloured in dark mode (1.1:1).
- `compose-stack` has no language, so its row leads with its first tool, Docker, in Docker blue in
  dark mode (3.9:1) and text-coloured in light mode (2.4:1).
- The facts line is unchanged: it still says `go`, `docker · postgres`.

The kata page `/katas/carol/compose-stack` shows two pills in its header, `[whale] Docker` and
`[elephant] PostgreSQL` (the manifest value `postgres` is an alias of `postgresql`), followed by the
topic, difficulty, minutes and licence badges as today. `/katas/bob/rust-lifetimes` shows
`[gear] Rust` and `[</>] cargo`: `cargo` is not in the registry, so it gets the fallback glyph and is
labelled exactly as written.

`/attempts` for `bob` shows `[GO] Go worker pool · alice/go-worker-pool · v1.2.0`; the api now
answers the attempt with `"kata": {"owner": "alice", "name": "go-worker-pool", "title": "Go worker pool", "languages": ["go"], "tools": []}`.

## Goals / Non-Goals

**Goals:**

- A recognisable logo for the ~100 languages and tools katas are most likely to name, with a
  readable label, and a neutral fallback for everything else.
- One registry and one alias map, shared by every page; adding a technology is one row.
- Logos never invisible and never below 3:1 against their background, in either theme.
- Accessible: the logo is decorative when its name is printed next to it, named when it stands alone.
- Bundle: only the registry's logos ship, in a lazy chunk; the initial bundle barely moves.
- Licences of individual logos honoured; no logo modified beyond Simple Icons' monochrome form.

**Non-Goals:**

- Treating aliases as equal in search or facets (`language=golang` finding `go` katas). Recorded in
  Decision 5 as a later search change.
- Validating or normalising manifest values at sync time (an author may still write `golang`).
- Topic icons, difficulty icons, or logos in the admin app, CLI or MCP server.
- Linking a pill to the catalogue filtered by it (a sensible follow-up, not requested).
- Multi-colour logos.

## Decisions

### 1. Source: Simple Icons, `simple-icons@16.38.1`, imported per icon

`frontend/package.json` gains `"simple-icons": "16.38.1"`, exact like `lucide` (`"lucide": "1.70.0"`),
because a minor release can remove or redraw a logo, and a removal must surface as a failing build,
not as a silently different page. 16.38.1 (2026-11-22) is the current release; the package's own
licence is CC0-1.0, it declares `"sideEffects": false`, and its ESM entry `index.mjs` exports one
constant per icon:

```ts
import { siGo } from 'simple-icons';
// siGo = { title: 'Go', slug: 'go', hex: '00ADD8', path: 'M1.811 10.231c-.047 0-.058…',
//          source: 'https://blog.golang.org/go-brand', guidelines: 'https://blog.golang.org/go-brand',
//          get svg() { … } }
```

**Tree-shaking was measured**, not assumed, with esbuild (the bundler under `@angular/build`) on the
unpacked 16.38.1 tarball:

| entry imports | minified | gzip |
|---|---|---|
| `siGo` only | 1.9 kB | – |
| `siGo`, `siPostgresql` | 7.2 kB | – |
| the 92 logos of Decision 2 | 132 kB | 56 kB |
| (the whole package, for scale) | ~16 MB unpacked | – |

The two-icon bundle contained exactly the titles "Go" and "PostgreSQL" and none of the other 3,470
icons (`siDotenv`, the first export, was absent). The kept objects include each icon's `source`,
`guidelines` and `license` strings; that is ~10 % of the size and is what the credits page
(Decision 9) displays, so it is not stripped.

**Budget**: the www initial bundle grows by at most 3 kB (the `Theme.mode` signal and footer link;
nothing in the shell imports the registry); the registry lands in one lazy chunk shared by the pages
that use it and that chunk stays at or below 145 kB minified / 60 kB gzip; the `admin` JavaScript
grows only by the shared pieces every app gets (`Theme.mode`, the shell's `footerLinks`, the two
lucide glyphs in `ICONS`, about 1 kB) and contains no Simple Icons data. Task 7 checks all three on
a production build.

The budget was first written as 140 kB and "admin unchanged". The production build measured
(task 7.2) a 141.6 kB / 59.1 kB gzip registry chunk: the 132 kB above counts the logos alone, the
registry's own keys, labels and aliases add ~5 kB and the components ~4 kB. Stripping fields from
the logo objects is not possible without copying them (a bundler cannot drop unused properties of an
object literal), so the minified limit was raised to 145 kB; the gzip limit, which is what is
transferred, holds. The admin app shares `Theme`, `kt-shell` and `ICONS` with www, so it cannot stay
byte-identical; what matters is that no logo reaches it.

Rejected:

- **devicon** (MIT): language logos in colour, but distributed as an icon font plus CSS or as
  separate SVG files, with multi-colour variants and no per-icon ES exports; tree-shaking would mean
  copying SVG files into the repo by hand.
- **Iconify** (`@iconify-json/simple-icons`, `@iconify/json`): the same Simple Icons data behind a
  JSON collection and a runtime renderer; one more layer for the same logos.
- **Loading logos from a CDN at runtime** (`cdn.simpleicons.org/go`): a third-party request on
  every catalogue view (privacy, availability, content security policy) for something that never
  changes between releases.
- **A generated, trimmed data file in the repo** (a script extracting `path`/`hex` for the registry's
  slugs): saves ~10 % but adds a build step and a second source of truth. Kept as the fallback if a
  future Angular/esbuild version stops tree-shaking the package (Task 7 would catch it).
- **`import * as icons from 'simple-icons'`**: bundles all ~3,500 logos.

### 2. The registry: ~43 languages, ~56 tools, every entry checked against 16.38.1

`frontend/projects/shared/src/kit/tech/registry.ts`:

```ts
import { siGo, siRust, siDocker, siPostgresql /* … */ } from 'simple-icons';
import type { IconName } from '../icons';

export interface Brand { title: string; hex: string; path: string; source: string;
                         guidelines?: string; license?: { type?: string; url: string } }
export interface TechEntry {
  key: string;            // canonical slug, e.g. 'postgresql'
  label: string;          // display name, e.g. 'PostgreSQL'
  kind: 'language' | 'tool';  // only for ordering in /_kit and the credits page
  brand?: Brand;          // a Simple Icons logo, or
  glyph?: IconName;       // a lucide glyph when no usable logo exists
  aliases?: readonly string[];
}
export const TECH: readonly TechEntry[] = [
  { key: 'go', label: 'Go', kind: 'language', brand: siGo, aliases: ['golang'] },
  { key: 'java', label: 'Java', kind: 'language', glyph: 'code' },
  { key: 'postgresql', label: 'PostgreSQL', kind: 'tool', brand: siPostgresql, aliases: ['postgres', 'psql'] },
  // …
];
```

`kind` does not affect lookup: a manifest that lists `docker` under `languages` still shows Docker.

**The full registry** (99 entries: 43 languages, 56 tools; 92 Simple Icons logos, 7 glyphs). The
last two columns are the colour Decision 6 picks, with the lowest contrast ratio against that
theme's backgrounds; "text" means `currentColor`. "licence" is the logo's own licence from Simple
Icons' data where one is recorded (empty: none recorded, see Decision 3).

| kind | key | label | logo | aliases | licence | light | dark |
|---|---|---|---|---|---|---|---|
| language | `go` | Go | `siGo` `#00ADD8` | `golang` |  | text (2.0) | brand 4.7 |
| language | `python` | Python | `siPython` `#3776AB` | `py` `python3` |  | brand 3.7 | text (2.6) |
| language | `javascript` | JavaScript | `siJavascript` `#F7DF1E` | `js` `ecmascript` | MIT | text (1.0) | brand 9.2 |
| language | `typescript` | TypeScript | `siTypescript` `#3178C6` | `ts` |  | brand 3.5 | text (2.7) |
| language | `java` | Java | lucide `code` |  |  | text | text |
| language | `kotlin` | Kotlin | `siKotlin` `#7F52FF` | `kt` |  | brand 3.6 | text (2.7) |
| language | `scala` | Scala | `siScala` `#DC322F` |  |  | brand 3.6 | text (2.7) |
| language | `groovy` | Groovy | `siApachegroovy` `#4298B8` | `apache-groovy` | Apache-2.0 | text (2.5) | brand 3.8 |
| language | `clojure` | Clojure | `siClojure` `#5881D8` | `clj` |  | text (2.9) | brand 3.3 |
| language | `rust` | Rust | `siRust` `#000000` | `rs` | CC-BY-SA-4.0 | brand 16.2 | text (1.1) |
| language | `c` | C | `siC` `#A8B9CC` |  |  | text (1.5) | brand 6.2 |
| language | `cpp` | C++ | `siCplusplus` `#00599C` | `c++` `cplusplus` `c-plus-plus` `cxx` |  | brand 5.6 | text (1.7) |
| language | `csharp` | C# | lucide `code` | `c#` `c-sharp` |  | text | text |
| language | `fsharp` | F# | `siFsharp` `#378BBA` | `f#` `f-sharp` |  | text (2.9) | brand 3.3 |
| language | `ruby` | Ruby | `siRuby` `#CC342D` | `rb` | CC-BY-SA-2.5 | brand 4.0 | text (2.4) |
| language | `php` | PHP | `siPhp` `#777BB4` |  | CC-BY-SA-4.0 | brand 3.1 | brand 3.1 |
| language | `perl` | Perl | `siPerl` `#0073A1` |  |  | brand 4.1 | text (2.3) |
| language | `swift` | Swift | `siSwift` `#F05138` |  |  | text (2.7) | brand 3.5 |
| language | `dart` | Dart | `siDart` `#0175C2` |  |  | brand 3.7 | text (2.6) |
| language | `haskell` | Haskell | `siHaskell` `#5D4F85` | `hs` |  | brand 5.5 | text (1.7) |
| language | `ocaml` | OCaml | `siOcaml` `#EC6813` |  | Unlicense | text (2.5) | brand 3.9 |
| language | `elm` | Elm | `siElm` `#1293D8` |  |  | text (2.6) | brand 3.7 |
| language | `elixir` | Elixir | `siElixir` `#8847B9` |  |  | brand 4.4 | text (2.2) |
| language | `erlang` | Erlang | `siErlang` `#A90533` |  |  | brand 5.9 | text (1.6) |
| language | `gleam` | Gleam | `siGleam` `#FFAFF3` |  | Apache-2.0 | text (1.3) | brand 7.5 |
| language | `lua` | Lua | `siLua` `#000080` |  |  | brand 12.4 | text (1.0) |
| language | `r` | R | `siR` `#276DC3` | `rlang` | CC-BY-SA-4.0 | brand 4.0 | text (2.4) |
| language | `julia` | Julia | `siJulia` `#9558B2` |  |  | brand 3.8 | text (2.5) |
| language | `zig` | Zig | `siZig` `#F7A41D` |  | CC-BY-SA-4.0 | text (1.6) | brand 6.1 |
| language | `nim` | Nim | `siNim` `#FFE953` |  |  | text (1.1) | brand 10.0 |
| language | `crystal` | Crystal | `siCrystal` `#000000` |  |  | brand 16.2 | text (1.1) |
| language | `d` | D | `siD` `#B03931` | `dlang` |  | brand 4.7 | text (2.0) |
| language | `fortran` | Fortran | `siFortran` `#734F96` |  |  | brand 4.9 | text (1.9) |
| language | `commonlisp` | Common Lisp | `siCommonlisp` `#000000` | `common-lisp` |  | brand 16.2 | text (1.1) |
| language | `racket` | Racket | `siRacket` `#9F1D20` |  |  | brand 6.1 | text (1.6) |
| language | `solidity` | Solidity | `siSolidity` `#363636` |  | CC-BY-4.0 | brand 9.3 | text (1.0) |
| language | `webassembly` | WebAssembly | `siWebassembly` `#654FF0` | `wasm` |  | brand 4.1 | text (2.3) |
| language | `bash` | Bash | `siGnubash` `#4EAA25` |  | MIT | text (2.3) | brand 4.2 |
| language | `shell` | Shell | lucide `terminal` | `sh` `posix-shell` |  | text | text |
| language | `powershell` | PowerShell | lucide `terminal` | `pwsh` |  | text | text |
| language | `sql` | SQL | lucide `database` |  |  | text | text |
| language | `html` | HTML | `siHtml5` `#E34F26` | `html5` |  | text (3.0) | brand 3.2 |
| language | `css` | CSS | `siCss` `#663399` | `css3` |  | brand 6.5 | text (1.5) |
| tool | `docker` | Docker | `siDocker` `#2496ED` | `docker-compose` `dockerfile` |  | text (2.4) | brand 3.9 |
| tool | `kubernetes` | Kubernetes | `siKubernetes` `#326CE5` | `k8s` |  | brand 3.7 | text (2.6) |
| tool | `helm` | Helm | `siHelm` `#0F1689` |  |  | brand 10.8 | text (1.0) |
| tool | `terraform` | Terraform | `siTerraform` `#844FBA` |  |  | brand 4.3 | text (2.2) |
| tool | `opentofu` | OpenTofu | `siOpentofu` `#FFDA18` | `tofu` |  | text (1.1) | brand 9.0 |
| tool | `ansible` | Ansible | `siAnsible` `#EE0000` |  |  | brand 3.5 | text (2.7) |
| tool | `git` | Git | `siGit` `#F03C2E` |  | CC-BY-3.0 | brand 3.0 | brand 3.2 |
| tool | `github` | GitHub | `siGithub` `#181717` |  |  | brand 13.8 | text (1.0) |
| tool | `gitlab` | GitLab | `siGitlab` `#FC6D26` |  |  | text (2.2) | brand 4.3 |
| tool | `github-actions` | GitHub Actions | `siGithubactions` `#2088FF` | `githubactions` |  | text (2.7) | brand 3.6 |
| tool | `postgresql` | PostgreSQL | `siPostgresql` `#4169E1` | `postgres` `psql` |  | brand 3.7 | text (2.6) |
| tool | `mysql` | MySQL | `siMysql` `#4479A1` |  |  | brand 3.6 | text (2.7) |
| tool | `mariadb` | MariaDB | `siMariadb` `#003545` |  |  | brand 10.2 | text (1.1) |
| tool | `sqlite` | SQLite | `siSqlite` `#003B57` | `sqlite3` |  | brand 9.2 | text (1.0) |
| tool | `redis` | Redis | `siRedis` `#FF4438` |  |  | text (2.6) | brand 3.6 |
| tool | `mongodb` | MongoDB | `siMongodb` `#47A248` | `mongo` |  | text (2.5) | brand 3.9 |
| tool | `kafka` | Kafka | `siApachekafka` `#231F20` | `apache-kafka` | Apache-2.0 | brand 12.6 | text (1.0) |
| tool | `rabbitmq` | RabbitMQ | `siRabbitmq` `#FF6600` |  |  | text (2.3) | brand 4.2 |
| tool | `nginx` | NGINX | `siNginx` `#009639` |  |  | text (3.0) | brand 3.2 |
| tool | `linux` | Linux | `siLinux` `#FCC624` |  |  | text (1.2) | brand 7.8 |
| tool | `nodejs` | Node.js | `siNodedotjs` `#5FA04E` | `node` `node-js` |  | text (2.4) | brand 3.9 |
| tool | `deno` | Deno | `siDeno` `#000000` |  | MIT | brand 16.2 | text (1.1) |
| tool | `bun` | Bun | `siBun` `#000000` |  |  | brand 16.2 | text (1.1) |
| tool | `npm` | npm | `siNpm` `#CB3837` |  |  | brand 3.9 | text (2.5) |
| tool | `react` | React | `siReact` `#61DAFB` | `reactjs` `react-js` |  | text (1.3) | brand 7.6 |
| tool | `angular` | Angular | `siAngular` `#0F0F11` |  | CC-BY-4.0 | brand 14.8 | text (1.0) |
| tool | `vue` | Vue | lucide `code` | `vuejs` `vue-js` |  | text | text |
| tool | `svelte` | Svelte | `siSvelte` `#FF3E00` | `sveltekit` |  | text (2.7) | brand 3.5 |
| tool | `nextjs` | Next.js | `siNextdotjs` `#000000` | `next-js` |  | brand 16.2 | text (1.1) |
| tool | `django` | Django | `siDjango` `#092E20` |  |  | brand 11.4 | text (1.0) |
| tool | `flask` | Flask | `siFlask` `#3BABC3` |  |  | text (2.1) | brand 4.6 |
| tool | `fastapi` | FastAPI | `siFastapi` `#009688` |  |  | text (2.8) | brand 3.4 |
| tool | `spring` | Spring | `siSpring` `#6DB33F` | `spring-boot` `springboot` |  | text (2.0) | brand 4.8 |
| tool | `rails` | Rails | `siRubyonrails` `#D30001` | `ruby-on-rails` `rubyonrails` |  | brand 4.3 | text (2.2) |
| tool | `laravel` | Laravel | `siLaravel` `#FF2D20` |  |  | text (2.9) | brand 3.3 |
| tool | `dotnet` | .NET | `siDotnet` `#512BD4` |  | CC0-1.0 | brand 6.1 | text (1.6) |
| tool | `gradle` | Gradle | `siGradle` `#02303A` |  |  | brand 10.9 | text (1.0) |
| tool | `maven` | Maven | `siApachemaven` `#C71A36` | `apache-maven` | Apache-2.0 | brand 4.5 | text (2.1) |
| tool | `cmake` | CMake | `siCmake` `#064F8C` |  |  | brand 6.5 | text (1.5) |
| tool | `make` | Make | lucide `terminal` | `gnu-make` `makefile` |  | text | text |
| tool | `graphql` | GraphQL | `siGraphql` `#E10098` |  |  | brand 3.5 | text (2.7) |
| tool | `prometheus` | Prometheus | `siPrometheus` `#E6522C` |  |  | text (2.9) | brand 3.3 |
| tool | `grafana` | Grafana | `siGrafana` `#F46800` |  |  | text (2.4) | brand 4.0 |
| tool | `pytest` | pytest | `siPytest` `#0A9EDC` |  |  | text (2.3) | brand 4.1 |
| tool | `jest` | Jest | `siJest` `#C21325` |  |  | brand 4.7 | text (2.0) |
| tool | `vitest` | Vitest | `siVitest` `#00FF74` |  |  | text (1.0) | brand 9.2 |
| tool | `junit` | JUnit | `siJunit5` `#25A162` | `junit5` |  | text (2.6) | brand 3.7 |
| tool | `cypress` | Cypress | `siCypress` `#69D3A7` |  |  | text (1.4) | brand 6.8 |
| tool | `jupyter` | Jupyter | `siJupyter` `#F37626` | `jupyter-notebook` |  | text (2.2) | brand 4.4 |
| tool | `pytorch` | PyTorch | `siPytorch` `#EE4C2C` | `torch` |  | text (2.8) | brand 3.4 |
| tool | `vim` | Vim | `siVim` `#019733` |  |  | text (3.0) | brand 3.2 |
| tool | `neovim` | Neovim | `siNeovim` `#57A143` | `nvim` | CC-BY-SA-3.0 | text (2.5) | brand 3.9 |
| tool | `tailwindcss` | Tailwind CSS | `siTailwindcss` `#06B6D4` | `tailwind` |  | text (1.9) | brand 5.1 |
| tool | `htmx` | htmx | `siHtmx` `#3366CC` |  |  | brand 4.1 | text (2.3) |
| tool | `curl` | curl | `siCurl` `#073551` |  |  | brand 9.9 | text (1.0) |
| tool | `openapi` | OpenAPI | `siOpenapiinitiative` `#6BA539` | `swagger` |  | text (2.3) | brand 4.2 |

Ratios are rounded to one decimal; `text (3.0)` (HTML, NGINX, Vim in light mode) is just below
3:1 before rounding, on `--color-primary-selected`.

How the list was chosen and checked:

- Languages: the coordinator's list (go … css, plus bash/shell) extended with languages that have a
  clear, current logo in Simple Icons and plausible kata audiences (groovy, perl, ocaml, elm, gleam,
  nim, crystal, d, fortran, common lisp, racket, solidity, webassembly). Tools: containers and
  orchestration, IaC, git hosting and CI, databases and brokers, runtimes and package managers,
  frameworks the katas are likely to be about, build tools, test runners, notebooks, editors.
- Every Simple Icons slug in the table was looked up in the 16.38.1 export list. The import list in
  `registry.ts` is itself the check: a removed icon fails `ng build`.
- **Not in Simple Icons 16.38.1, so a glyph entry:** `java` (Simple Icons removed Java and OpenJDK's
  "Duke" is not Java's mark; the `siOpenjdk` logo would label OpenJDK, not Java), `csharp` (removed;
  `siDotnet` is .NET, a platform, not the language), `powershell` (removed), `sql` (no logo exists:
  SQL is a standard, so the database glyph). `shell` gets the terminal glyph, being a family, not a
  product.
- **In Simple Icons but excluded, so a glyph entry or nothing:**
  - `vue`: the Vue logo is licensed CC-BY-NC-SA-4.0 (non-commercial); Katalog is open to anyone
    running an instance, so a non-commercial licence is not acceptable (Decision 3). Glyph `code`.
  - `make`: Simple Icons' `make` (`siMake`, `#6D00CC`) is **Make.com**, an automation SaaS, not GNU
    Make. Showing it for a Makefile kata would be wrong. Glyph `terminal`.
  - GNU Emacs (`siGnuemacs`): GPL-2.0-or-later. Bundling GPL artwork into the app's JavaScript is a
    licence question not worth opening for an editor few katas will name. Not in the registry, so it
    falls back like any unknown value.
  - `podman` (`siPodman`): available and fine, but its path alone is 9.8 kB, the largest by far, for
    a rare value. Left out; a later row can add it.
- **Not found and not added:** gRPC, Protocol Buffers, Playwright, Prolog, Scheme, MATLAB, Visual
  Basic, Tcl, NATS. They fall back.

The 7 glyph entries still matter: they give `java`/`csharp`/`vue` a proper label ("Java", "C#",
"Vue") and aliases, where an unknown value would be labelled as written.

Two lucide glyphs are added to `kit/icons.ts` (ui-kit Decision 3's registry): `code` → `Code`
(the `</>` chevrons) and `database` → `Database`. `terminal` (`SquareTerminal`) exists.

Rejected: **all ~3,500 Simple Icons, looked up by slug at runtime**: 16 MB, most of them consumer
brands no kata will name, and Simple Icons' slugs (`nodedotjs`, `cplusplus`) are not what authors
write anyway. **Separate language and tool registries**: the manifest's split is not reliable
(`docker` appears under both in the wild) and nothing gains from two lookups.

### 3. Licences, trademarks, and what "unmodified" means here

Simple Icons' [legal disclaimer](https://github.com/simple-icons/simple-icons/blob/develop/DISCLAIMER.md)
(also `DISCLAIMER.md` in the npm package) says: the project is CC0, but individual icons may carry
their own licence (recorded in the icon's `license` field where known), brand guidelines may apply
(the `guidelines` field), and users must seek the permissions their use needs. Three consequences:

- **Licence allowlist, enforced by a test.** A logo may be in the registry only if its recorded
  licence is absent or one of `CC0-1.0`, `MIT`, `Apache-2.0`, `Unlicense`, `CC-BY-3.0`, `CC-BY-4.0`,
  `CC-BY-SA-2.5`, `CC-BY-SA-3.0`, `CC-BY-SA-4.0`. Non-commercial (`*-NC-*`) and GPL-family licences
  are refused. `registry.spec.ts` iterates `TECH` and fails on any other value, so a version bump
  that changes a logo's licence fails `ui-check` instead of shipping. In the current table: MIT
  (JavaScript, Bash, Deno), Apache-2.0 (Groovy, Gleam, Kafka, Maven), Unlicense (OCaml), CC0 (.NET),
  CC-BY (Solidity, Angular, Git), CC-BY-SA (Rust, Ruby, PHP, R, Zig, Neovim).
  Share-alike applies to the logo artwork, which ships unchanged as its own path string; it does
  not reach Katalog's code.
- **Attribution**: CC-BY, CC-BY-SA, MIT and Apache-2.0 all require crediting the work and naming the
  licence. The credits page (Decision 9) lists every logo with its owner's name (`brand.title`),
  licence (linking `license.url`), source (`brand.source`) and brand guidelines where given. It is
  generated from the registry, so it cannot drift.
- **Trademarks**: logos are used nominatively, to say which technology a kata is about, never as
  Katalog's own branding and never suggesting endorsement. The credits page states that the marks
  belong to their owners and that their use does not imply endorsement. "Absent licence" in Simple
  Icons' data means no licence was recorded, not that the logo is free of trademark rights;
  nominative use is the basis for those.
- **Unmodified**: the `path` is drawn exactly as distributed, at a uniform scale, never cropped,
  rotated, combined or redrawn. Simple Icons publishes every logo as a single-colour path meant to be
  filled with either its `hex` or any other single colour; drawing it in the text colour
  (Decision 6) is that intended use and not an alteration of the mark. The brand `hex` is used as
  given, never lightened or darkened.

### 4. Normalisation: one alias map, case-insensitive, display only

`registry.ts` builds one `Map<string, TechEntry>` at module load from every entry's `key` and
`aliases`, and exposes:

```ts
export interface Tech { key: string; label: string; known: boolean; entry?: TechEntry }
export function techFor(value: string): Tech;
```

`techFor` trims and lowercases the value and looks it up. Found: `{key: entry.key, label: entry.label,
known: true, entry}`. Not found: `{key: lowered, label: value.trim(), known: false}`. The value is
otherwise left alone: no slugifying (the kit's `slug` normaliser would turn `c++` into `c`, which
is C, not C++).

| value | entry | label shown | notes |
|---|---|---|---|
| `go` | `go` | Go | canonical key |
| `golang` | `go` | Go | alias |
| `Go` | `go` | Go | case-insensitive |
| `postgres` | `postgresql` | PostgreSQL | alias |
| `k8s` | `kubernetes` | Kubernetes | alias |
| `c++` | `cpp` | C++ | alias; not a valid manifest slug, but the map accepts any string |
| `cargo` | – | cargo | unknown: fallback glyph, value as written |
| `Elm-UI` | – | Elm-UI | unknown, original case kept |

The map is built once and checked by `registry.spec.ts`: no alias equals another entry's key, no
alias appears twice, every key and alias is lowercase. Ambiguous short aliases were left out on
purpose (`cs`, `net`, `next`, `pg`, `tf`, `lisp`): `tf` could be Terraform or TensorFlow, `cs`
CoffeeScript or C#.

Rejected: **a second map in the backend** for the same purpose: the backend does not display
anything; see Decision 5 for search.

### 5. Aliases do not touch data, search or URLs

The registry changes what the user *sees*, never what is sent or stored:

- `/katas?language=golang` still sends `language=golang` to the search api, which still matches
  only katas whose manifest lists `golang`. The Language filter's chip shows the Go logo in front of
  the text `golang` (the committed value stays visible as typed; Decision 8).
- Facet suggestions keep their values: if one kata lists `go` and another `golang`, the Language
  suggestions show two rows, `[GO] go 1` and `[GO] golang 1`. That duplication is the honest picture
  of the data and the reason the later change exists.
- The facts line in catalogue rows keeps the raw values (`go · concurrency · …`).

**Recorded for later (a `search` change):** synonyms in search and facets: canonicalise
`languages`/`tools` values through a shared alias table when indexing (or when syncing manifests),
so `language=golang` and `language=go` find the same katas and facets merge them. That change needs
the alias table in Go, a decision on whether manifests are rewritten or only the index, and a
backfill; it is a data change with its own review, which is why it is not folded in here.

Rejected: **mapping the typed filter value in the frontend** (`golang` → `go` on commit): it would
hide katas whose author actually wrote `golang`, the opposite of helping.

### 6. Colour: brand hex only at 3:1 against every background, per theme

A logo sits on one of these backgrounds: the page (`--color-bg`), a card or list (`--color-surface`),
a sunken area (`--color-surface-sunken`), a hovered row or neutral pill (`--color-surface-hover`,
`--tone-neutral-bg`; same value today) and the combobox's filled state or active option
(`--color-primary-selected`). The rule, for each theme separately:

> brand colour if its contrast ratio is at least 3:1 against **every** one of those backgrounds,
> else `currentColor`.

`currentColor` is the text colour of whatever contains the icon (`--tone-neutral` in a pill,
`--color-text-muted` in row media), which the tokens already guarantee at 4.5:1. So a logo is either
in its brand colour with ≥3:1 or in a colour that already passes, and a black logo (`#000000`: Rust,
Deno, Bun, Next.js, Crystal, Common Lisp) or a white one can never vanish into a dark or light
background. Testing against all backgrounds instead of the one under each icon keeps the decision
per theme, not per placement: a logo does not change colour when its row is hovered.

Values with today's tokens (light: `#f6f7f9 #ffffff #fbfcfd #eceef2 #d3e4f7`; dark:
`#0e1116 #161a20 #1b2027 #232932 #1d3556`), worst ratio:

| logo | hex | light | dark |
|---|---|---|---|
| Go | `#00ADD8` | 2.0 → text | 4.7 → brand |
| Python | `#3776AB` | 3.7 → brand | 2.6 → text |
| JavaScript | `#F7DF1E` | 1.0 → text | 9.2 → brand |
| Rust | `#000000` | 16.2 → brand | 1.1 → text |
| PHP | `#777BB4` | 3.1 → brand | 3.1 → brand |
| Docker | `#2496ED` | 2.4 → text | 3.9 → brand |

Across the 92 logos, 42 are text-coloured in light mode and 48 in dark mode; only PHP and Git keep
their brand colour in both (HTML, NGINX and Vim miss 3:1 in light mode by a hair, on
`--color-primary-selected`). The full table is in Decision 2.

**How it is computed.** `kit/tech/contrast.ts` holds pure functions: `parseHex('#00add8')`,
`contrastRatio(a, b)` (WCAG 2.x relative luminance) and
`brandColour(hex, backgrounds): string | null` (`'#00ADD8'` or `null` for `currentColor`; `null`
also when any background is not a parsable `#rgb`/`#rrggbb`, so an unexpected token value fails
safe). `kit/tech/tech-colours.ts` is a root service `TechColours`:

- On first use it reads the six background tokens for **both** themes from two probe elements,
  `<div data-theme-scope="light">` and `<div data-theme-scope="dark">` (Decision 7), appended
  hidden to `document.body`, read with `getComputedStyle(probe).getPropertyValue('--color-bg')` etc.,
  and removed. The result is two `Map<string, string | null>` (entry key → colour), filled lazily
  per entry.
- `colour(entry, mode)` returns from the map of `mode`. Components pass `theme.mode()`, so a theme
  switch re-renders icons with the other map; nothing is recomputed. In effect the computation runs
  once per page load per entry and theme, which is cheaper than "once per theme switch" and gives
  `/_kit` both themes at once.
- Tokens come from the stylesheet, so the rule follows any future token change without editing a
  table. In unit tests (jsdom, no global stylesheet) the probes return empty strings and every logo
  is `currentColor`; tests of the rule use `brandColour` directly with the hex values above.

Rejected:

- **Always brand colour**: JavaScript's yellow on white is 1.0:1, Rust's black on the dark surface
  1.1:1: invisible.
- **Always monochrome**: safe, but loses the recognisability the owner asked for; brand colour is
  the main cue at a glance.
- **Lightening/darkening the brand hex until it reaches 3:1**: alters the brand's colour, which
  many guidelines forbid (Go's and Docker's included), and produces colours that look "almost
  right".
- **The logo on a brand-coloured tile** (white JavaScript on yellow): invents a treatment the brands
  did not publish and makes rows loud.
- **Checking only `--color-surface`**: a logo in a neutral pill or in the combobox's selected state
  sits on another colour; JavaScript passes on `--color-surface` dark but the rule must hold on
  `--color-primary-selected` too.
- **A hand-maintained light/dark colour per entry**: a second table to keep in sync with tokens and
  with Simple Icons' hex updates.

### 7. `Theme.mode` and element-scoped tokens

`Theme` (`frontend/projects/shared/src/theme.ts`) gains:

```ts
readonly mode: Signal<'light' | 'dark'>;   // choice, with 'system' resolved
```

computed from `choice()` and a private `systemDark` signal that is initialised from
`matchMedia('(prefers-color-scheme: dark)').matches` and updated by that query's `change` event.
`matchMedia` is wrapped in `try/catch` and treated as "light" when missing (jsdom). Nothing writes
`data-theme` differently: ui-kit Decision 2 rejected resolving "system" in TypeScript to *apply*
the theme; here it is only read, and CSS keeps applying it.

`_tokens.scss` moves the light semantic tokens (today inline in `:root`) into `@mixin light`, keeps
`:root` and the existing selectors producing the same result, and adds element scopes:

```scss
:root { color-scheme: light dark; /* palette */ @include light; }
// …existing :root[data-theme] and media-query rules unchanged…
[data-theme-scope='light'] { color-scheme: light; @include light; color: var(--color-text); background: var(--color-bg); }
[data-theme-scope='dark']  { color-scheme: dark;  @include dark;  color: var(--color-text); background: var(--color-bg); }
```

Custom properties inherit, so everything inside a scoped element uses that theme's tokens. The
palette variables (`--white`, `--gray-…`) stay on `:root` and resolve inside the scope. Only the
probes (Decision 6) and `/_kit` use the scopes.

Rejected: **reading tokens from `:root` on each theme switch**: works for the page but cannot show
the other theme in `/_kit`, and needs an effect that waits for the style change. **Duplicating the
token values in TypeScript**: drifts from `_tokens.scss`.

### 8. Components: `kt-tech-icon` and `kt-tech`

Both live in `frontend/projects/shared/src/kit/tech/tech-icon.ts`, exported through
`kit/tech/index.ts` and `kit/index.ts`.

**`<kt-tech-icon [value]="'go'" />`**: the logo alone.

- Inputs: `value` (required, the manifest value), `decorative` (default `false`), `mode` (optional
  `'light' | 'dark'`, overriding `theme.mode()`; only `/_kit` sets it).
- Brand entry: the host gets one `<svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">`
  with one `<path d="…">`, built with `document.createElementNS` in an `effect` (the same pattern as
  `kt-icon`, no `innerHTML`, no sanitiser bypass). `fill` is the colour from `TechColours` or
  `currentColor`. Glyph entries and unknown values render `<kt-icon [name]="glyph ?? 'code'" />`
  inside the host, so they look like every other kit glyph.
- Size: like `kt-icon` (`1.1em`, `vertical-align: -0.15em`), so it matches the text it sits in,
  also in a row's `media` slot (which, like for `kt-icon`, sets no size of its own). Simple Icons' paths fill the 24×24 box;
  lucide glyphs have 2px padding, so glyphs and logos look the same size within 1px.
- Accessibility: not decorative → host `role="img"`, `aria-label` = the label ("Go", or "cargo" for
  the unknown value) and `[ktTooltip]` with the same label (ui-kit Decision 10: the tooltip is
  skipped as a description when it equals the accessible name). Decorative → `aria-hidden="true"`,
  no tooltip.
- `data-tech="<key>"` on the host for tests, `data-known="false"` for the fallback.

**`<kt-tech [value]="'postgres'" />`**: pill with logo and label.

- Renders `<kt-tech-icon [value] decorative />` followed by the label, with the visual style of
  `kt-badge` tone `neutral` (same font size, height, radius, `--tone-neutral` / `--tone-neutral-bg`).
  The label carries the meaning; the icon is `aria-hidden`.
- Implemented as its own small component with the badge's styles rather than as `kt-badge` with an
  icon slot: `kt-badge`'s `icon` input takes an `IconName` from lucide, and widening it to "lucide
  name or tech value" would blur a typed API for one caller.

Rejected: **one component with a `showLabel` input**: the two have different accessibility rules
and different hosts (a bare inline icon vs a pill); two names make the call sites read correctly.
**A directive on `kt-icon`** (`<kt-icon tech="go">`): `kt-icon` is stroked with `currentColor` by
design, logos are filled; mixing both in one component complicates the simplest kit piece.

### 9. Logo credits page `/legal/logos`

A public page in www, `pages/legal-logos/`, route `legal/logos` (title "Logo credits"), declared
before `:handle` like every fixed path. `legal` is already a reserved handle in
`backend/internal/identity/handle.go`, and the route has two segments, so it cannot shadow a user.

- Content: one paragraph ("Technology logos are from Simple Icons … The marks belong to their
  respective owners; their use here identifies the technology a kata is about and does not imply
  endorsement."), a link to Simple Icons and its disclaimer, then a `kt-list` of every brand entry:
  logo (decorative), `brand.title`, licence (`license.type` linking `license.url`, or "No licence
  recorded"), links "Source" (`brand.source`) and "Brand guidelines" (`brand.guidelines`, when given).
  No api calls.
- The footer is part of the shared `kt-shell` (`frontend/projects/shared/src/kit/shell/shell.html`),
  used by `admin` too, where `/legal/logos` does not exist. So the shell gains an input
  `footerLinks: {label: string; link: string}[]` (default `[]`), rendered as router links before the
  instance's Imprint/Privacy links, and the footer renders when either is non-empty (today only when
  legal links are configured). `www`'s `app.ts` passes
  `[{label: 'Logo credits', link: '/legal/logos'}]`; `admin` passes nothing and is unchanged.

Rejected: **attribution only in the repository** (a NOTICE file): CC-BY asks for attribution where
the work is presented, which is the web page. **Credits in each icon's tooltip**: unreadable and
noisy.

### 10. Where the icons appear

| page | file | before | after |
|---|---|---|---|
| `/katas` rows | `www/…/pages/katas/katas.html` | `<kt-icon media name="kata" />` | `<kt-tech-icon media decorative [value]="lead" />`, or the kata glyph when `lead` is empty |
| `/katas/mine` rows | `www/…/pages/my-katas/my-katas.ts` | `<kt-icon media name="kata" />` | same rule; drafts (no version, no languages) keep the kata glyph |
| `/attempts` rows | `www/…/pages/attempts/attempts.ts` | no media | `media` with the lead logo of `a.kata` |
| dashboard attempt and kata rows | `www/…/pages/dashboard/dashboard.html` | no media | `media` with the lead logo |
| kata page header | `www/…/pages/kata/kata.html` | `<kt-badge>go</kt-badge>` per language, no tools | `<kt-tech>` per language, then per tool, then topics etc. as today |
| Language/Tool filters | `www/…/pages/katas/katas.html` + `kit/data/combobox.ts` | text | logo before each suggestion and before the chosen value |
| `/_kit` | `www/…/pages/kit/` | – | "Technology icons" section (Decision 11) |
| `/legal/logos` | `www/…/pages/legal-logos/` | – | Decision 9 |

**Lead technology**: `leadTech(k)` in `kit/tech/registry.ts` returns `k.languages?.[0] ??
k.tools?.[0] ?? null` — the first language in manifest order, else the first tool. It takes any
object with optional `languages`/`tools`, so it fits `KataSummary` and `Attempt['kata']`.

**Why the row icon is decorative**: in catalogue and own-katas rows the facts or secondary line
names the language anyway, and a screen reader hearing "Go, Go worker pool, go · concurrency …" gains
nothing. On `/attempts` and the dashboard the text does not name the language; the icon is still
decorative there because the row's subject is the attempt, and the kata title is what identifies it.
A sighted user gets the logo as a scanning aid; no information is lost for anyone else.

**Combobox**: `kt-combobox` gains one boolean input `tech` (default `false`). When `true`, each
option renders `<kt-tech-icon decorative [value]="opt.value" />` before its highlighted text, and
the box renders the same before the input while a value is committed. The option text, its
highlighting and the counts are unchanged; only the Language and Tool filters on `/katas` set
`tech`. The option's accessible name stays the value text, so the WAI-ARIA behaviour of the
autocomplete requirement is untouched.

Rejected for the combobox: **an `ng-template` slot for option content**: a general mechanism for
one use; easy to add if a second kind of decorated option appears. Rejected for rows: **an icon per
language** (a strip of logos): crowds the media slot, and multi-language katas are rare.

### 11. `/_kit`: the whole registry in both themes

A new section "Technology icons" (section icon `code`) in
`www/src/app/pages/kit/kit.html`, after "Icons":

- Two panels side by side (stacked on narrow screens): `<div data-theme-scope="light">` and
  `<div data-theme-scope="dark">`, each a grid of every `TECH` entry as
  `<kt-tech [value]="e.key" [mode]="'light'|'dark'" />` (`kt-tech` forwards `mode` to its icon).
- Below, a table: key, label, aliases, logo source (Simple Icons title or glyph name), licence, and
  for each theme the chosen colour and the worst ratio as computed live by `TechColours` (so the
  page shows what the running tokens give, not what this document says).
- A row "Fallback": `<kt-tech value="cargo" />` and `<kt-tech-icon value="cargo" />` (icon only,
  with tooltip).
- Static data, no api (web-app "Component demo page").

### 12. API: languages and tools on attempt items

`backend/internal/attempts/views.go`:

```go
type KataRef struct {
	Owner     string   `json:"owner"`
	Name      string   `json:"name"`
	Title     string   `json:"title"`
	Languages []string `json:"languages"`
	Tools     []string `json:"tools"`
}
```

`handlers.go` `item()` fills them from the manifest it already has (`m.Languages`, `m.Tools`),
replacing `nil` with `[]string{}` (the views' rule: lists never `null`). Every response that embeds
`Item` gets them: `GET /api/v1/attempts`, `GET /api/v1/attempts/{id}` (`Detail` embeds `Item`) and
the attempts lists of `handlers.go` that build `[]Item`. The values are the **attempted version's**, like the
title already is. `models.ts` `Attempt.kata` gains `languages?: string[]; tools?: string[]`: optional,
because an api older than this change omits them (and existing fixtures build `kata` without them);
`leadTech` treats a missing list like an empty one.

No other consumer breaks: the CLI and MCP server decode with Go's default `encoding/json`, which
ignores unknown fields (`DisallowUnknownFields` is used only for request bodies in `httpx` and for
review files in the CLI).

Rejected: **the frontend fetching each kata** to learn its languages: one request per row.
**Putting languages on the attempt itself** (a column): duplicates manifest data that the join
already reaches.

### 13. Tests

- `kit/tech/contrast.spec.ts`: `contrastRatio('#000000', '#ffffff')` is 21; the six rows of the
  Decision 6 table with the token values give the listed choice; an unparsable background yields
  `null`.
- `kit/tech/registry.spec.ts`: alias table rules (Decision 4: no alias equals another key, no
  duplicates, lowercase); `techFor` rows of the Decision 4 table; the licence allowlist (Decision 3);
  every entry has exactly one of `brand`/`glyph`; `leadTech` (language first, tool second, `null`).
- `kit/tech/tech-icon.spec.ts`: `value="golang"` renders one `svg` with one `path` whose `d` equals
  `siGo.path` and `data-tech="go"`; not decorative → `role="img"`, `aria-label="Go"`; decorative →
  `aria-hidden="true"`; `value="cargo"` renders the `code` glyph with `aria-label="cargo"` and
  `data-known="false"`; with a stubbed `TechColours` returning `#00ADD8` the path's `fill` is that,
  with `null` it is `currentColor`; switching the stubbed `Theme.mode` re-renders the fill.
- `kit/tech/tech-colours.spec.ts`: with an injected token reader returning the Decision 6 values,
  Go is `null` in light and `#00ADD8` in dark, and the reader is called once per theme however many
  `colour()` calls follow.
- `theme.spec.ts`: `mode` is `light`/`dark` for those choices; for `system` it follows a stubbed
  `matchMedia` and its `change` event; missing `matchMedia` → `light`.
- `combobox.spec.ts`: with `tech`, options and the committed box contain `kt-tech-icon`; without, none.
- Pages: catalogue row for a kata with `languages: ['rust']` has `kt-tech-icon[data-tech="rust"]` in
  media, one with neither has the kata glyph; kata page shows `kt-tech` for each language and tool;
  `/attempts` row uses `a.kata.languages`; `/legal/logos` lists `Rust` with `CC-BY-SA-4.0`; shell
  footer has the "Logo credits" link.
- Backend: `handlers_test.go` (or the existing list test) asserts `kata.languages == ["go"]` and
  `kata.tools == []` (not `null`) for an attempt at the worked-example kata.

## Risks / Trade-offs

- **[Simple Icons removes a logo in a later release]** → exact pin; the named import fails the
  build on a bump; the fix is turning that entry into a glyph entry.
- **[A logo's licence changes on a bump]** → the allowlist test fails `ui-check`.
- **[A brand objects to its logo]** → remove the row; the value falls back to the glyph. Nominative
  use and the credits page keep the risk low.
- **[Bundle growth]** → 59 kB gzip, lazy, measured, with a budget checked in Task 7; the trimmed
  data file of Decision 1 is the escape hatch.
- **[Duplicate-looking facet rows]** (`go` and `golang` both with the Go logo) → visible on purpose;
  resolved by the later search synonyms change (Decision 5).
- **[Many logos lose their colour in one theme]** (42 light, 48 dark) → accepted: recognisability
  comes mostly from the shape; colour where it is safe.
- **[jsdom cannot read tokens]** → the colour logic is a pure function tested directly; components
  are tested with a stubbed colour service.

## Migration Plan

No data migration. Deploy backend and frontend together; the frontend tolerates a backend without
`kata.languages` on attempts (`leadTech` of `undefined` lists is `null` → kata glyph), so the order
does not matter. Rollback: revert; nothing persisted.

## Open Questions

None.
