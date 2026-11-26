## Context

### What exists today

- **Markdown to HTML.** `frontend/projects/shared/src/markdown.ts` exports `renderMarkdown(md)`, a
  `marked` 18 instance (`gfm: true`, synchronous) whose only custom renderer adds
  `target="_blank" rel="noopener noreferrer"` to links. It is imported as `@katalog/shared/markdown`,
  never from the `@katalog/shared` barrel, so `marked` stays out of the initial bundle.
- **Insertion.** Three templates bind its output with `[innerHTML]`:
  `pages/kata/kata.html` (learner instructions, and teacher instructions inside a `<details>`) and
  `pages/kit/kit.html` (the "Prose" sample on `/_kit`). Angular sanitises an `[innerHTML]` binding:
  `script`, `on*` attributes, `javascript:` URLs are removed; `class`, `span`, `pre`, `code`, tables
  are kept. The spec ("Markdown rendering") forbids bypassing that sanitiser.
- **What marked emits for a fence.** For

  ````markdown
  ```go
  func Run(ctx context.Context, workers int, jobs []Job,
  	process func(context.Context, Job) (Result, error)) ([]Result, error)
  ```
  ````

  marked writes `<pre><code class="language-go">func Run(ctx context.Context, …)&#x60;…\n</code></pre>`:
  the code text HTML-escaped, a trailing newline, and the first word of the **info string** (the text
  after the opening backticks, here `go`) as `language-go` in the class. An unlabelled fence gives
  `<pre><code>` with no class. Inline code is `<code>` inside a `<p>`, `<li>` or `<td>`, never inside
  `<pre>`.
- **Styling.** `.prose` in `frontend/projects/shared/src/styles/_base.scss` gives `pre` a sunken
  background, a border and `overflow-x: auto`, and caps
  `.prose > :is(p, ul, ol, dl, blockquote, h1, h2, h3, h4, h5, h6)` at `max-width: 68ch` (the
  **reading measure**: about 68 characters per line, the width at which running text is comfortable to
  read). Because whole `ul`/`ol` are capped, a `pre` or `table` inside a list item is capped too.
- **Tokens.** `_tokens.scss` already has four code colours in the light theme only
  (`--color-code-keyword` blue-700, `-string` green-700, `-number` amber-600, `-comment` gray-500),
  unused by any component ("only the monochrome block is built now"). The dark theme has none.
  Tokens live in `@mixin light` / `@mixin dark`, applied at `:root` and at
  `[data-theme-scope='light'|'dark']` (an element whose subtree shows one theme whatever the page's
  theme is; tech-icons design.md Decision 7).
- **Kit pieces reused here.** `kt-dialog` (`kit/data/dialog.ts`): the kit's only modal, a CDK Dialog
  with a fixed width of `min(32rem, 100vw - 2rem)`, Escape and backdrop close it, focus goes to the
  first field or button and back to the opener (`restoreFocus: true`). `ktAction kind="icon"`
  (`kit/core/action.ts`): an icon button whose `aria-label` is also its tooltip.
  `kt-tech-icon` (`kit/tech/tech-icon.ts`) with `techFor(value)` (`kit/tech/registry.ts`): the
  technology registry, 99 languages and tools with aliases (`golang` → `go`, `yml` → `yaml`,
  `dockerfile` → `docker`), matched case-insensitively. `kt-copy-command`
  (`ui/copy-command.ts`): the `$ command` box with a copy button, which selects the text when the
  clipboard API is unavailable.

### Terms used below

- **Fence** / **fenced code block**: a Markdown block opened and closed by three backticks (or
  tildes). **Info string**: what follows the opening fence; by convention its first word is the
  language (`go`, `yaml`, `console`). **Fence word**: that first word as written.
- **Highlighting**: colouring the parts of code (keywords, strings, comments) by wrapping them in
  `<span class="hljs-keyword">` etc. A **grammar** is the per-language rule set that decides what is
  a keyword; highlight.js ships one ES module per grammar (`highlight.js/lib/languages/go`).
- **Gutter**: the column of line numbers left of the code.
- **Lightbox**: here, the kit dialog in a near-full-window size showing one code block.
- **Lazy chunk**: a JavaScript file the Angular build splits off and the browser fetches only when
  code calls `import('…')`; the **initial bundle** is what every page loads first.

### The worked example used below

The learner instructions of `alice/go-worker-pool` (from `examples/katas/go-worker-pool/README.md`)
plus a setup step of the kind the owner's screenshot showed:

````markdown
`pool.go` contains the types `Job` and `Result` and a function that currently panics:

```go
func Run(ctx context.Context, workers int, jobs []Job,
	process func(context.Context, Job) (Result, error)) ([]Result, error)
```

1. Load the database image into the cluster:

   ```console
   # kind: kind load docker-image postgres:17.6-alpine --name katalog-dev
   ```

2. Run the checks:

   ```
   go run .
   go test -race ./...
   ```
````

After this change the Go block renders as (light theme; `[gopher]` is the Go logo, `[⧉]` copy,
`[⤢]` expand):

```
┌──────────────────────────────────────────────────────────── full content width ─┐
│ [gopher] Go                                                           [⧉] [⤢]  │
├─────────────────────────────────────────────────────────────────────────────────┤
│ 1  func Run(ctx context.Context, workers int, jobs []Job,                       │
│ 2      process func(context.Context, Job) (Result, error)) ([]Result, error)    │
└─────────────────────────────────────────────────────────────────────────────────┘
```

with `func` in the keyword colour, `Run` in the title colour, `int`/`error` in the type colour. The
numbers `1`, `2` are drawn by CSS: selecting both lines and pressing Ctrl+C gives exactly the two
source lines, and "Copy code" puts the same text on the clipboard.

The `console` block sits inside list item 1, yet spans the full content width (the list is no longer
capped at 68ch; only the item's own text is). Its header says "Console" (a fence-only name, Decision
2) with no logo, and the line is highlighted by highlight.js's `shell` grammar. The unlabelled block
has an empty label, no logo, line numbers and no colours.

Clicking `[⤢]` on the Go block opens a dialog titled "Go code" covering the window minus a 0.5 rem
margin, the same two lines in the large font size with line numbers and colours, and the buttons
"Wrap lines", "Copy code" and "Close". Escape closes it; focus is back on `[⤢]`.

Network: the kata page fetches the highlighter chunk (highlight.js core and our resolver, about
22 kB minified) and two grammar chunks, `go` (1.4 kB) and `shell`. `/katas` (no Markdown) and a
kata whose instructions have no fence fetch none of them.

## Goals / Non-Goals

**Goals:**

- Every fenced block in rendered Markdown readable at any size: line numbers, colours, copy, a
  lightbox with wrap.
- The language label and logo come from the same registry as the rest of the app.
- No new XSS surface: the sanitiser stays the only path into the DOM.
- No cost for pages without code: highlighting is lazy, per grammar.
- Colours are kit tokens with AA contrast in both themes.
- Code blocks and tables use the full content width wherever they appear.

**Non-Goals:**

- Inline code, `kt-copy-command`, review summaries (plain text) — unchanged.
- Highlighting code outside Markdown (e.g. a file viewer); line links or anchors (`#L12`); diff
  views; editing.
- Highlighting in the admin app (it renders no Markdown).
- Grammars beyond highlight.js's own package (no Zig, Gleam, Solidity, HCL: plain with line numbers).
- Server-side rendering (the app has none; the approach must not need it).

## Decisions

### 1. Upgrade sanitised HTML in a directive, `[ktProse]`, not in a marked renderer

The rendered Markdown is inserted by a new attribute directive instead of `[innerHTML]`:

```html
<!-- before -->
<div class="prose" [innerHTML]="learnerHtml()"></div>
<!-- after -->
<div class="prose" [ktProse]="learnerHtml()"></div>
```

`Prose` (`frontend/projects/shared/src/code/prose.ts`) on every change of its input:

1. destroys the code-block components it created last time;
2. sets the host's `innerHTML` to `DomSanitizer.sanitize(SecurityContext.HTML, html)`: exactly what
   Angular does for an `[innerHTML]` binding, so the spec's "only through the framework's HTML
   sanitisation" still holds;
3. for each `pre > code` in the host, reads the fence word from the class (`language-(\S+)`) and the
   code from `textContent` (the browser has already unescaped it; one trailing newline is dropped),
   replaces the `pre` with a new `<kt-code-block>` element and creates `CodeBlock` on it with
   `createComponent(CodeBlock, { hostElement, environmentInjector, elementInjector })`, sets the inputs
   `code` and `language`, and attaches its view to `ApplicationRef` so it is change-detected;
4. on destroy, destroys them.

Rejected:

- **A custom marked `code` renderer emitting highlighted HTML.** It would make `renderMarkdown`
  depend on highlight.js synchronously: either highlight.js and every grammar in the same chunk as
  marked (~150 kB more on every kata page, loaded even when there is no fence), or an async
  `renderMarkdown` with a two-pass render. And the result is still a string for `[innerHTML]`: no
  Angular components inside, so the header's `kt-tech-icon`, the `ktAction` buttons with their
  tooltips, and the dialog would have to be imitated in raw HTML with delegated click handlers that
  the sanitiser strips anyway (`on*` attributes). Sanitising stays simple only if the Markdown HTML is
  sanitised once, as a whole, as today.
- **Parsing Markdown to tokens and rendering them with Angular templates** (`@for (t of tokens)`):
  a full renderer rewrite for one element type; raw HTML in Markdown would need its own path.
- **`bypassSecurityTrustHtml` and building the block in the string**: forbidden by the spec.

The directive does no string manipulation of HTML: it only sanitises (Angular) and then moves
existing DOM nodes. Nothing it inserts comes from string concatenation.

### 2. One language resolution, through the technology registry

`codeLanguage(fenceWord: string | null): CodeLanguage` in `shared/src/code/language.ts`:

```ts
export interface CodeLanguage {
  word: string | null;    // the fence word as written, null for an unlabelled fence
  label: string;          // header label; '' when unlabelled
  tech: string | null;    // registry key for kt-tech-icon, null when the registry does not know it
  grammar: string | null; // highlight.js grammar name, null = plain text
}
```

1. No word → `{ word: null, label: '', tech: null, grammar: null }`.
2. `techFor(word)` (the registry's case-insensitive key/alias lookup). Known → `label` is the
   entry's label, `tech` its key, `grammar` from `GRAMMAR_BY_TECH[key]` (may be null).
3. Else `FENCE_ONLY[word.toLowerCase()]`: names common in fences that are not technologies of the
   registry. Gives `label` and `grammar`; `tech` null.
4. Else unknown: `label` is the word as written, `tech` and `grammar` null.

`GRAMMAR_BY_TECH` (registry key → highlight.js grammar, checked against `highlight.js@11.12.0/es/languages/`):

| registry keys | grammar |
|---|---|
| go, python, javascript, typescript, java, kotlin, scala, groovy, clojure, rust, c, cpp, csharp, fsharp, ruby, php, perl, swift, dart, haskell, ocaml, elm, elixir, erlang, lua, r, julia, nim, crystal, d, fortran, bash, powershell, sql, css, yaml, json, nginx, cmake, gradle, graphql, vim, django | the same name |
| commonlisp | `lisp` |
| racket | `scheme` |
| webassembly | `wasm` |
| shell | `bash` (code written in `sh`; a session with prompts is `console`) |
| html, vue, svelte, maven | `xml` |
| toml | `ini` |
| docker | `dockerfile` |
| kubernetes, helm, ansible, github-actions | `yaml` (their files are YAML) |
| postgresql | `pgsql` |
| mysql, mariadb, sqlite | `sql` |
| make | `makefile` |
| nodejs, react | `javascript` |
| deno, bun, angular | `typescript` |
| every other key (zig, gleam, solidity, hcl, terraform, opentofu, git, redis, …) | none: plain |

`FENCE_ONLY`:

| fence words | label | grammar |
|---|---|---|
| `diff`, `patch` | Diff | `diff` |
| `xml`, `svg` | XML | `xml` |
| `ini`, `cfg`, `conf` | INI | `ini` |
| `properties` | Properties | `properties` |
| `proto`, `protobuf` | Protocol Buffers | `protobuf` |
| `console`, `shell-session`, `terminal` | Console | `shell` |
| `zsh` | Zsh | `bash` |
| `markdown`, `md` | Markdown | `markdown` |
| `jsx` | JSX | `javascript` |
| `tsx` | TSX | `typescript` |
| `http` | HTTP | `http` |
| `scss` | SCSS | `scss` |
| `less` | Less | `less` |
| `nix` | Nix | `nix` |
| `text`, `txt`, `plain`, `plaintext` | Text | none |

So `golang` → Go, gopher, `go` grammar; `yml` → YAML, YAML logo, `yaml`; `Dockerfile` → Docker,
whale, `dockerfile`; `tf` → Terraform, logo, plain; `brainfuck` → label "brainfuck", no logo, plain.

Rejected: highlight.js's own alias list (`hljs.getLanguage('golang')`). It would be a second alias
table that disagrees with the registry (highlight.js knows `golang` but not `c-sharp`, and calls
`html` `xml`); and it is only available after the highlighter has loaded, while the label must be
right on first render.

### 3. highlight.js 11.12.0, core plus one lazy chunk per grammar

`frontend/package.json` gains `"highlight.js": "11.12.0"` (exact, like `lucide` and `simple-icons`:
a grammar change must be a deliberate upgrade). 11.12.0 was released 2026-08-12; BSD-3-Clause.

`shared/src/code/highlight.ts` is imported **only** through `import('./highlight')` from `CodeBlock`
(never from a barrel), so it and everything it imports form the **highlighter chunk**:

```ts
import hljs from 'highlight.js/lib/core';
const GRAMMARS: Record<string, () => Promise<{ default: LanguageFn }>> = {
  go: () => import('highlight.js/lib/languages/go'),
  // … one entry per grammar named in Decision 2, written out (no template string: esbuild only
  // splits literal import paths)
};
export async function highlight(code: string, grammar: string): Promise<string[] | null>
```

`highlight` loads and registers the grammar once (memoised promise), calls
`hljs.highlight(code, { language: grammar, ignoreIllegals: true }).value` and returns
`splitHighlighted(value)` (Decision 4); unknown grammar or any error → `null` (the block stays
plain). A few grammars hand most of their text to another grammar (highlight.js `subLanguage`) and
colour almost nothing without it, so `highlight.ts` loads those together: `shell` (the `console`
fence) with `bash`, `dockerfile` with `bash`, `django` with `xml`. Optional embeds (CSS or JavaScript
inside HTML, fences inside Markdown) are not loaded and stay plain. Each grammar is its own chunk, fetched only when a block in that language is shown.

Measured with esbuild `--minify` on 11.12.0 (raw / gzip): core 21.3 kB / 8.6 kB; `go` 1.4 / 0.7;
`yaml` 1.9 / 0.8; `xml` 1.9 / 0.8; `java` 2.7 / 1.2; `bash` 3.2 / 1.6; `cpp` 6.0 / 2.5;
`javascript` 6.5 / 2.6; `typescript` 7.8 / 3.1.

Budgets (Decision 10): initial bundle of `www` grows ≤ 2 kB; highlighter chunk ≤ 30 kB minified; no
grammar chunk above 20 kB minified (the largest are `pgsql` 18.9 kB, `scss` 14.6, `less` 14.5, `css`
13.5: keyword lists).

Rejected:

- **Shiki.** Uses VS Code's TextMate grammars, which need a regex engine: Oniguruma compiled to
  WebAssembly (~600 kB) or its JavaScript engine, plus grammar JSON of 20–200 kB per language
  (TypeScript's is ~180 kB). Its themes write colours as inline `style="color:#…"`, which bypasses our
  tokens and is a per-theme render (two passes or CSS-variable themes to configure). Higher quality
  than highlight.js for edge cases, an order of magnitude more bytes.
- **Prism.** 1.x is effectively frozen (the 2.0 rewrite has been unreleased for years), it works
  through a global `Prism` object and side-effect imports for languages and plugins (which fights
  tree-shaking and our "named imports only" rule), and its line-numbers plugin manipulates the DOM
  after render, which we do ourselves anyway.
- **All highlight.js grammars in one chunk** (`highlight.js/lib/common` or a hand-picked import list):
  ~150 kB minified for the ~50 grammars of Decision 2 on every page with one Go block. Per-grammar
  chunks cost one extra small request per language, typically one or two per kata.
- **A highlight.js theme stylesheet** (`highlight.js/styles/github.css`): fixed colours, no dark/light
  switch through our tokens, no contrast guarantee. Not imported (Decision 6).

### 4. Lines: split highlighted HTML, number with a CSS counter

Highlighted output can have spans that cross lines (a block comment, a multi-line string):

```html
<span class="hljs-comment">/* one
two */</span> x
```

`splitHighlighted(html): string[]` (`shared/src/code/lines.ts`) walks the string with one regex over
three token kinds, `<span class="…">`, `</span>`, and text; on each `\n` inside text it closes the open
spans, ends the line, and reopens the same spans on the next line:

```html
<span class="hljs-comment">/* one</span>
<span class="hljs-comment">two */</span> x
```

It never parses anything but highlight.js's own output (which only ever contains those two tags and
escaped text) and its result still goes through the sanitiser (Decision 7). A trailing empty line is
dropped. `splitPlain(text): string[]` splits on `\n` after dropping one trailing newline.

DOM (both in the page and in the lightbox; class names are global, Decision 6):

```html
<pre tabindex="0" aria-label="Go code">
  <code class="kt-code" style="--kt-code-digits: 1">
    <span class="kt-code-line"><span class="kt-code-text"><span class="hljs-keyword">func</span> <span class="hljs-title …">Run</span>(…</span></span>
    <span class="kt-code-line"><span class="kt-code-text">	process func(…</span></span>
  </code>
</pre>
```

- Each `.kt-code-line` is a two-column grid: the gutter and one `.kt-code-text` element holding the
  line's text or highlighted HTML (one wrapper, because every child of a grid is its own grid item: the
  spans of a highlighted line would otherwise be placed cell by cell). The number is
  `::before { content: counter(kt-line) / ""; counter-increment: kt-line }`. Generated content is not
  part of the DOM: it is never selected or copied, and the `/ ""` alternative text hides it from
  assistive technology (where unsupported, the plain `content: counter(kt-line)` declaration before it
  applies; numbers are then read, which is harmless).
- The lines contain no `\n`: block boundaries become line breaks when a selection is copied, so
  selecting lines yields the source text, with one exception found in Chromium: an **empty** line
  contributes no break of its own (two block boundaries collapse into one), so `a`, empty, `b` would
  copy as `a\nb`. Therefore `kt-code-block` handles the `copy` event on its `<code>` elements: when the
  selection lies inside that `<code>` and spans at least two lines, it clones the selected range,
  joins the `textContent` of the cloned `.kt-code-line` elements (partial at both ends) with `\n`, and
  writes that as `text/plain`. Within one line the browser's default is kept. Verified in Chromium:
  Ctrl+C on all lines of the 7-line `/_kit` Go sample gives exactly its source, empty line included.
- The gutter is `position: sticky; left: 0` with the code background, so the numbers stay visible
  while a long line is scrolled horizontally. Its width is `calc(var(--kt-code-digits) * 1ch + gap)`,
  digits = number of digits of the line count (`200` lines → 3).
- An empty line keeps its height (`min-height: 1lh`).
- In-page: `white-space: pre`, `<code>` `min-width: max-content` so line backgrounds span the scroll
  width; the `pre` scrolls horizontally and is focusable (`tabindex="0"`, a scroll region must be
  keyboard-scrollable) with the aria-label "<label> code" or "Code".
- Wrapped (lightbox toggle): `.kt-code[data-wrap]` sets `white-space: pre-wrap; overflow-wrap:
  anywhere; min-width: 0`: a wrapped line continues under its own code column, the number stays on
  its first row.
- `tab-size: 4`.

Rejected:

- **Numbers as text in the code** (`1  func …`): copied along with the code.
- **A separate gutter column** (`<div>1<br>2</div>` beside the `<pre>`): selection-safe, but cannot
  follow wrapped lines in the lightbox (a wrapped line is two rows tall, its number column is not).
- **A `<table>` with a row per line**: copying a selection yields tab-separated cells.
- **highlight.js's `highlightElement` on the live DOM**: operates on HTML, warns on HTML in code, and
  would bypass the sanitiser for its output.

### 5. `kt-code-block`

`shared/src/code/code-block.ts`, selector `kt-code-block`, inputs `code: string` (required) and
`language: string | null` (the fence word). Signals: `lang = computed(() => codeLanguage(language))`,
`plain = computed(() => splitPlain(code))`, `html = signal<string[] | null>(null)`, `wrap`,
`lightbox`, `copied`.

```html
<div class="head" (click)="headClick($event)">
  @if (lang().tech) { <kt-tech-icon decorative [value]="lang().tech" /> }
  <span class="label">{{ lang().label }}</span>
  <button ktAction type="button" kind="icon" [icon]="copied() ? 'check' : 'copy'" [aria-label]="copied() ? 'Copied' : 'Copy code'" (click)="copy()">…live region…</button>
  <button #expand ktAction type="button" kind="icon" icon="expand" aria-label="Expand code" (click)="lightbox.set(true)"></button>
</div>
<pre tabindex="0" [attr.aria-label]="heading()" (keydown.enter)="openFromKeyboard()"><code class="kt-code" …>lines</code></pre>
<kt-dialog size="full" [(open)]="lightbox" [heading]="heading()">
  <pre tabindex="0" class="lightbox-code"><code class="kt-code" [attr.data-wrap]="wrap() ? '' : null" …>lines</code></pre>
  <div actions>
    <button ktAction type="button" icon="wrap" [attr.aria-pressed]="wrap()" (click)="wrap.set(!wrap())">Wrap lines</button>
    <button ktAction type="button" icon="copy" (click)="copy()">Copy code</button>
    <button ktAction type="button" (click)="lightbox.set(false)">Close</button>
  </div>
</kt-dialog>
```

Lines are rendered as `@for (l of plain())` with `{{ l }}` until `html()` is set, then
`@for (l of html())` with `[innerHTML]="l"`. `heading()` is "<label> code", or "Code" when unlabelled.

- **Highlighting.** An effect: when `lang().grammar` is set, `import('./highlight')` then
  `highlight(code, grammar)`; the result is applied only if `code`/`language` have not changed since
  (a sequence counter). `null` keeps the plain lines. No grammar → no import at all.
- **Copy.** `navigator.clipboard.writeText(code without its trailing newline)`; on success the icon
  turns into a check and "Copied" is announced (polite live region) for 2 s, as in
  `kt-copy-command`. Without a clipboard (insecure context, denied), it selects the code element's
  contents (in the lightbox when it is open) so the user can press Ctrl+C.
- **Opening the lightbox.** The expand button; a click on the header outside the buttons, unless
  the selection is non-empty (`getSelection()?.isCollapsed === false`: the user dragged to select the
  label or the click ends a selection); Enter while the in-page `pre` has focus. Header click and
  Enter first move focus to the expand button, so the dialog's `restoreFocus` returns focus there on
  close. The header is not itself focusable: the expand button is its keyboard equivalent, and a
  focusable header would be a second tab stop doing the same thing.
- **Dialog content.** The lightbox's code uses `--font-size-l` and fills the dialog body, which
  scrolls in both directions (or only vertically when wrapping). The dialog's auto-focus lands on
  "Wrap lines" (first button in document order; the `pre` is not in its focus selector).
- **Styles.** Host `display: block; margin: 0 0 1em`, border and radius as `.prose pre` today; the head
  is a thin bar in `--color-surface-sunken` with a bottom border, `--font-size-s`
  label, the buttons in the icon size; the head's `cursor: zoom-in`. Component-scoped; line and
  token styles are global (Decision 6) because the lightbox renders in the CDK overlay container and
  the lines' inner spans come from `[innerHTML]`.
- **Reduced motion.** The block adds no animation or transition; the dialog has none either. The
  global `prefers-reduced-motion` rule in `_base.scss` covers anything inherited.

`kt-dialog` gains `size = input<'m' | 'full'>('m')`: `full` opens with
`width: 'calc(100vw - 1rem)', maxWidth: '120rem', height: 'calc(100dvh - 1rem)'` and marks the panel
`data-size="full"`, whose CSS makes the panel fill that height (`max-height: none`) with the body
`flex: 1; min-height: 0; overflow: auto`. `m` is exactly today's behaviour. On a 375 px phone the
lightbox is 359 px wide, the code in the large size shows ~30 characters per row; the wrap toggle is
what makes it readable there.

`kit/icons.ts` gains `expand` → lucide `Maximize2` and `wrap` → lucide `WrapText` (both present in
lucide 1.70.0).

### 6. Syntax colours as kit tokens

highlight.js classes are mapped onto twelve semantic tokens. The existing four are kept by name
(light `--color-code-comment` moves from gray-500, 4.6:1, to gray-600, for margin); the rest are new,
and all twelve get dark values. Ratios against the code background `--color-surface-sunken`
(light `#fbfcfd`, dark `#1b2027`), then against `--color-surface` (`#ffffff` / `#161a20`), WCAG 2.x:

| token | highlight.js classes | light | ratio | dark | ratio |
|---|---|---|---|---|---|
| `--color-code-keyword` | keyword, selector-tag, doctag, template-tag, name, meta keyword | blue-700 `#094a8c` | 8.6 / 8.9 | `#ff8fa8` | 7.6 / 8.1 |
| `--color-code-string` | string, char.escape_ | green-700 `#17652f` | 7.0 / 7.2 | `#8fd694` | 9.5 / 10.2 |
| `--color-code-number` | number, literal | amber-600 `#985a00` | 5.4 / 5.5 | `#f2b36b` | 8.9 / 9.5 |
| `--color-code-comment` | comment, quote (also italic) | gray-600 `#525b68` | 6.7 / 6.9 | `#9aa3b0` | 6.4 / 6.9 |
| `--color-code-title` | title, title.function_, section | `#6639ba` | 7.2 / 7.3 | `#c9a8ff` | 8.2 / 8.8 |
| `--color-code-type` | type, built_in, title.class_ | `#8a4600` | 6.9 / 7.1 | `#ffcf70` | 11.2 / 12.0 |
| `--color-code-attr` | attr, attribute, property, selector-attr/-class/-id/-pseudo | `#00626e` | 6.9 / 7.1 | `#6fd3e0` | 9.4 / 10.0 |
| `--color-code-meta` | meta | `#7a3e9d` | 6.8 / 7.0 | `#d6a8f0` | 8.4 / 8.9 |
| `--color-code-regexp` | regexp, link, symbol, bullet | `#a3245c` | 6.9 / 7.1 | `#ff9e80` | 8.2 / 8.7 |
| `--color-code-variable` | variable, template-variable | red-700 `#9e2424` | 7.5 / 7.7 | `#ff9e80` | 8.2 / 8.7 |
| `--color-code-addition` | addition | green-700 `#17652f` | 7.0 / 7.2 | `#8fd694` | 9.5 / 10.2 |
| `--color-code-deletion` | deletion | red-700 `#9e2424` | 7.5 / 7.7 | `#f59a9a` | 7.8 / 8.3 |

Everything else (punctuation, params, operators, plain identifiers) is `--color-text` (17.0 / 13.5).
The gutter is `--color-text-muted` (6.7 / 6.4): the numbers are decoration but stay legible. Addition
and deletion also differ by their leading `+`/`-`, comments by italics: colour is never the only cue
for anything the reader must know.

Light values that are palette colours use the palette variable; the new ones are written as hex in
`@mixin light` (as `--color-nav-text` already is). The `_tokens.scss` header's contrast list gains
these ratios. The rules live in `_base.scss` under `.kt-code` (`.kt-code .hljs-keyword { color:
var(--color-code-keyword) }` …), global so they reach the `[innerHTML]` spans and the overlay.
Theme scopes work unchanged: a block inside `[data-theme-scope='dark']` gets the dark tokens.

Rejected: importing a highlight.js theme (Decision 3); one colour per highlight.js class (40+
classes, most never seen, every one a contrast obligation).

### 7. Security

- The only HTML string that reaches the DOM unsanitised is none: the Markdown HTML goes through
  `DomSanitizer.sanitize(SecurityContext.HTML, …)` in `[ktProse]`; each highlighted line goes through
  Angular's `[innerHTML]` sanitisation in `kt-code-block`.
- highlight.js is given the code's **text** (`textContent`), never HTML, and escapes `<`, `>`, `&`,
  `"`, `'` in its output; `splitHighlighted` only re-emits the `<span class="…">` tags it was given.
- The label and the `aria-label`/heading are bound as text (`{{ }}`, `[attr.aria-label]`), never as HTML.
- The class attribute that carries the fence word was written by marked (escaped) and passed the
  sanitiser before `[ktProse]` reads it.

Worked XSS examples (each a spec in `shared/src/code/prose.spec.ts` or `markdown.spec.ts`):

| Markdown | result |
|---|---|
| ```` ```html ```` + `</code><script>alert(1)</script>` + ```` ``` ```` | one `kt-code-block`, no `script` element anywhere, the line's text is `</code><script>alert(1)</script>` |
| ```` ```"><img src=x onerror=alert(1)> ```` + `x` | no `img`, no `onerror`; label is the fence word `"><img` as text |
| ```` ```go ```` + `` `<b>` `` + ```` ``` ```` | text `` `<b>` `` shown literally, no `b` element |

### 8. The reading measure caps text, not containers

`_base.scss` `.prose`:

```scss
// before
> :is(p, ul, ol, dl, blockquote, h1, h2, h3, h4, h5, h6) { max-width: 68ch; }
// after
:is(p, h1, h2, h3, h4, h5, h6, dt, dd) { max-width: 68ch; }
li:not(:has(pre, table, kt-code-block)) { max-width: 68ch; }
```

- Running text is capped wherever it is (also inside list items and blockquotes, which the old rule
  reached only through their container).
- A list item whose content includes a code block or table (at any depth) is uncapped; its paragraphs
  are still capped by the first rule. Lists, blockquotes and `dl` themselves are never capped.
- `kt-code-block` and `table` therefore get the full content width anywhere: in the worked example
  the `console` block in list item 1 spans the whole column.
- `.prose pre` styles (the old block look) stay for any `pre` that is not upgraded (Markdown rendered
  with plain `[innerHTML]` somewhere, or before the directive runs).

Rejected: capping only `> p` and leaving nested text uncapped (a long list item would run to the full
width), and `max-width` on `li > :not(pre, table)` (misses text directly in a tight `li`, which marked
emits without a `<p>`).

### 9. `/_kit` "Code blocks" section

After the existing "Prose" section, with a subnav entry. Static Markdown rendered with
`renderMarkdown` and shown through `[ktProse]`:

- `go` (the worker-pool `Run` signature and a short function with a comment and a string),
  `java` (a class with an annotation), `yaml` (a Kubernetes Deployment), an unknown fence
  (`brainfuck`), an unlabelled fence, a `diff`;
- a single very long line (a `curl` command with a 300-character URL) to show horizontal scroll and
  the wrap toggle;
- a 200-line block (generated in `kit.ts`, a Go file of numbered `fmt.Println` lines), for the
  three-digit gutter and the lightbox's scrolling;
- a setup guide: a numbered list whose items have paragraphs, a `console` block and a table, as in
  the owner's screenshot;
- a pair of `data-theme-scope="light"` / `"dark"` panels with the same Go block;
- a contrast table: per token, its value and ratio against `--color-surface-sunken` in each theme,
  read at runtime from the scoped probes the way the "Technology icons" section does
  (`readThemeTokens`-style `getComputedStyle` on two hidden scoped elements; `contrastRatio` from
  `kit/tech/contrast.ts`). A ratio below 4.5 is shown as a `bad` badge.

The existing "Prose" sample keeps its small Go fence (now upgraded).

### 10. Bundle budgets and measurement

- No new `angular.json` budget. The Angular builder's budget types cannot address an unnamed lazy
  chunk (`bundle` needs a chunk name, which esbuild gives only to route chunks), and `anyScript`
  applies to every script including `main` (404.74 kB in www's production build of 2026-11-26), so a
  per-chunk bound below `main` is not expressible. The existing `initial` budget (warning 500 kB)
  still guards the initial bundle. The limits of Decision 3 (initial +2 kB, highlighter ≤ 30 kB,
  grammars ≤ 20 kB) are verified by group 5 from the build output and recorded in `tasks.md`.
  Rejected: an `anyScript` budget above `main` (≥ 450 kB): it would never fire for a lazy chunk.
- Verified from the `dist`: `hljs` core code (the string `"Language definition for '"`) occurs only in
  the highlighter chunk, not in `main` or any other chunk. The admin build also writes the highlighter
  and grammar chunk files (the shared barrel exports `CodeBlock`, whose `import('./highlight')` esbuild
  follows), but nothing in admin references them, so admin never loads them. Rejected: a separate
  `@katalog/shared/code` entry point just to keep unreferenced files out of `dist/admin`.

### 11. Tests

- `language.spec.ts`: unlabelled; `golang`/`GO` → Go with `go`; `yml`; `Dockerfile`; `tf` → Terraform,
  no grammar; `console`, `text`, `jsx` (fence-only); `brainfuck` unknown; every grammar named in
  `GRAMMAR_BY_TECH`/`FENCE_ONLY` is a key of the highlighter's `GRAMMARS` (export the key list from a
  small non-lazy module, `grammar-names.ts`, that `highlight.ts` also checks against).
- `lines.spec.ts`: plain split and trailing newline; a span across two lines is closed and reopened;
  nested spans; empty lines kept; escaped text untouched.
- `highlight.spec.ts`: `go` code gives `hljs-keyword` for `func`; HTML input `</code><script>` comes
  back escaped; unknown grammar → `null`; a grammar is loaded once for two calls.
- `code-block.spec.ts`: label and `kt-tech-icon[data-tech="go"]` for `golang`; no icon for
  `brainfuck`; line count and `--kt-code-digits`; highlighted spans appear after the lazy import
  resolves; copy writes the code without the trailing newline (stubbed clipboard) and falls back to a
  selection when it throws; expand opens a dialog titled "Go code" with the size `full`; Escape closes
  it and focus is on the expand button; header click opens, header click with a non-empty selection
  does not; wrap toggle sets `data-wrap` and `aria-pressed`.
- `prose.spec.ts`: two fences become two `kt-code-block`; inline code untouched; the XSS table of
  Decision 7; a new input destroys the old blocks.
- `dialog` spec (in `data.spec.ts` or its own): `size="full"` sets `data-size`.
- Page specs: kata page's instructions contain `kt-code-block` for a fence; `/_kit` renders the section
  and makes no api request.

### 12. Kata page fixes found in acceptance testing

Three findings of the acceptance run (UAT) touch the prose and the kata page and are fixed here:

- **UAT-4: long inline code widened the page.** At 390 px `/katas/smoke/java-lombok` was 617 px wide:
  inline code such as `%USERPROFILE%\.m2\repository\…` or `Delivery.builder().number("LS-1")…` has
  no break opportunity. `.prose code:not(.kt-code)` gains `overflow-wrap: anywhere` (the box keeps
  `box-decoration-break: clone`, so each wrapped piece has its own box), and `.prose` gets
  `overflow-wrap: break-word` for long URLs in running text. Code blocks keep their own horizontal
  scroll. Verified: no horizontal page scroll at 390 px.
- **UAT-7: three top-level headings.** The page's `h1` is the kata title; the instructions usually
  start with `# <title>` again, and teacher notes with `# Teacher notes: …`. `renderMarkdown(md, opts)`
  gains `MarkdownOptions`: `headingOffset` (added to every heading level through `marked.walkTokens`,
  capped at 6) and `dropTitle` (a first non-blank token that is a heading whose text equals the title,
  trimmed and case-insensitive, is removed before parsing). The kata page renders learner
  instructions with `{ headingOffset: 2, dropTitle: title }` and teacher instructions with
  `{ headingOffset: 2 }`: they sit under the page `h1` and a section `h2`, so a Markdown `#` becomes
  `h3`. For `smoke/java-lombok` the page now has one `h1`, and the instructions start with `h4
  Scenario`, `h4 Setup`, `h5 1. Install and check the tools`. `.prose` styles `h5, h6` at the body
  size. Marked emits no heading ids, so there are no anchors to keep stable. Rejected: hiding the
  duplicate with CSS (still announced by screen readers and in the outline), and changing what
  `kata.yaml` authors write (existing katas would keep the problem).
- **UAT-6: prerequisites ran together.** "About" showed `prerequisites.join(' ')` as one prop value.
  The prop is gone; below the props a muted "Prerequisites" label and a bulleted list
  (`<ul aria-labelledby>`) show one item per prerequisite.

## Risks / Trade-offs

- **highlight.js accuracy** is heuristic (regexes, no real parser): an odd construct may be coloured
  wrongly. Acceptable for teaching snippets; the text is never altered.
- **Directive vs. Angular's own `[innerHTML]` timing**: `[ktProse]` sets the DOM itself; Angular does
  not know about the host's children, so nothing else may bind content into the same element.
- **One extra request per language** on first view: a few hundred bytes each; cached afterwards.
- **Selection copying relies on block boundaries** becoming line breaks (Decision 4); verified in
  Chromium, with a known fallback.
- **`:has()`** in the measure rule is supported by all current evergreen browsers; where unsupported
  the `li` rule is dropped, and list items are simply uncapped (text inside `<p>` still capped).

## Migration Plan

Frontend only. `npm ci` in the `ui` container picks up the lockfile; no data, api or config change.
Rollback is reverting the change.

## Open Questions

- Should the language label link to the catalogue filtered by that language? Not requested; left
  out (tech-icons made the same call for pills).
- Should the wrap choice be remembered across blocks or visits? Not now: each lightbox opens unwrapped.
