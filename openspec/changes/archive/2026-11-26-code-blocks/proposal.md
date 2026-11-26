## Why

Kata instructions are Markdown, and most of them contain code: the function signature a learner must
implement, the commands to run, a YAML manifest to apply. Today `examples/katas/go-worker-pool/README.md`
has two **fenced code blocks** (Markdown's triple-backtick blocks, rendered as `<pre><code>`):

````markdown
```go
func Run(ctx context.Context, workers int, jobs []Job,
	process func(context.Context, Job) (Result, error)) ([]Result, error)
```
````

and an unlabelled one with `go run .` / `go test -race ./...`. On `/katas/alice/go-worker-pool` both
render as a grey box in one colour, with no line numbers and no way to copy them except selecting
the text by hand. A long line is cut off at the box's right edge and needs horizontal scrolling inside
a box that is often narrower than the screen. Worse, a block inside a list item is narrower still: the
reading measure (the 68-character line length that keeps running text readable, set in
`frontend/projects/shared/src/styles/_base.scss`) is applied to whole lists, so a setup guide written as
a numbered list squeezes its code into 68 characters and shows

```
# kind: kind load docker-image postgres:17.6-alpine --na…
FAIL bestand-db is a StatefulSet (found: deployment.app…
```

with half the page empty to the right (the owner's screenshot).

The owner's request:

> all code blocks must be "zoomable" — lightbox with line numbers and ideally syntax highlighting.

A **lightbox** here is a modal layer over the page that shows one thing (the code block) as large as
the window allows, closed with Escape or a close button, returning the reader to where they were.

## What Changes

- Every fenced code block in rendered Markdown (learner instructions, teacher instructions, the
  `/_kit` prose sample; any page that renders Markdown later) becomes a **code block component**
  `kt-code-block`:
  - a **header bar** with the language's name and logo (from the technology registry of the
    `tech-icons` change, so `golang` shows the Go gopher and "Go"), a **Copy code** button and an
    **Expand code** button;
  - **line numbers** in a gutter that is never part of the selection or the copied text;
  - **syntax highlighting** with highlight.js for the languages the registry knows (plus a few
    fence-only names such as `diff`, `xml`, `ini`), plain text with line numbers for anything else;
  - long lines scroll horizontally inside the block, as today.
- The **lightbox** (the kit dialog, `kt-dialog`, in a new near-full-screen size) shows the same block
  in a larger font, with line numbers, highlighting, copy and a **wrap toggle** that wraps long lines
  instead of scrolling. It opens from the expand button, by clicking the header, or by pressing Enter
  on the focused code; Escape closes it and focus returns to the expand button. It works at phone
  width.
- Highlighting code is loaded **lazily**: the highlighter (highlight.js core, 21 kB minified) loads
  the first time a page has a code block, and each language's grammar (1–8 kB) loads only when a
  block in that language is shown. Pages without code blocks load none of it.
- Syntax colours are **kit tokens** (`--color-code-keyword`, `--color-code-string`, …) for the light and
  the dark theme, each at least 4.5:1 against the code background; no highlight.js theme stylesheet is
  imported.
- Rendered Markdown is inserted by a new directive, `[ktProse]`, instead of `[innerHTML]`: it runs the
  same Angular sanitiser, then upgrades each `pre > code` into `kt-code-block`. Highlighting works on
  the code's text, never on HTML, and its output passes the sanitiser again.
- The reading measure applies to text (paragraphs, headings, plain list items), no longer to whole
  lists and blockquotes, so code blocks and tables anywhere in the prose, including nested in lists,
  use the full content width.
- `/_kit` gains a "Code blocks" section: Go, Java, YAML, an unknown language, a very long line, a
  200-line block, a setup guide written as a numbered list with paragraphs, code blocks and a table,
  both themes side by side, and the syntax-token contrast table.

- Three acceptance-test findings on the kata page are fixed along the way (design.md Decision 12):
  long inline code (`%USERPROFILE%\.m2\repository\…`) wraps instead of making the page scroll
  sideways at phone width (UAT-4); the instructions' headings are nested under the page's own, and a
  leading `# <kata title>` is dropped, so the page has one `h1` (UAT-7); prerequisites are a list
  instead of one run-together line (UAT-6).
- Copying a selection across lines keeps empty lines (a `copy` handler; browsers drop them otherwise).

Unchanged: inline code (`` `x` ``) keeps its look; `kt-copy-command` (the one-line `$ command` box with
a copy button on the attempt and workspace pages) stays as it is; review summaries stay plain text.

One new dependency: `highlight.js` `11.12.0`, exact.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-app`: new requirement "Code blocks"; "Markdown rendering" also covers highlighted code (made
  from text, sanitised like the rest) and a code block's language label.

## Impact

- `frontend/package.json`, `frontend/package-lock.json`: `highlight.js` `11.12.0`.
- `frontend/projects/shared/src/`: new `code/` folder (language resolution, highlighter, line
  splitting, `kt-code-block`, `[ktProse]`); `kit/data/dialog.ts` gains a `size` input;
  `kit/icons.ts` gains `expand` and `wrap`; `styles/_tokens.scss` gains syntax tokens for both themes;
  `styles/_base.scss` gains the code-line styles and the corrected reading measure;
  `markdown.spec.ts` gains XSS cases.
- `frontend/projects/www/src/app/pages/kata/`, `pages/kit/`: `[ktProse]` in place of `[innerHTML]`;
  the `/_kit` section.
- No backend, api, CLI or MCP change. The admin app renders no Markdown and is unaffected beyond the
  dialog's new optional input.
