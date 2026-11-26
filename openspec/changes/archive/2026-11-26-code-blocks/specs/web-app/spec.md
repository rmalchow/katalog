## ADDED Requirements

### Requirement: Code blocks
Every fenced code block in rendered Markdown SHALL be shown with a header naming the block's language, with the technology icon when the technology registry recognises the language through its keys or aliases, a control that copies the code and a control that expands the block. The block SHALL show line numbers and, when its language is supported, syntax highlighting; a block without a language or with an unsupported one SHALL be shown as plain text with line numbers. Line numbers SHALL be excluded from selections, from copied text and from assistive technology, and copying SHALL yield exactly the code. Long lines SHALL scroll horizontally within the page. The expand control SHALL open the block in a dialog that fills the window, is titled with the language, and shows the code in a larger size with line numbers, highlighting, a copy control and a control that wraps long lines; Escape SHALL close it and return focus to the expand control. The dialog SHALL be usable at phone width. Highlighting code SHALL be loaded only on pages that show a code block, and each language's rules only when a block in that language is shown. Syntax colours SHALL have a contrast ratio of at least 4.5:1 against the code background in both themes. Inline code SHALL be shown unchanged. Within rendered Markdown, running text SHALL keep a reading measure while code blocks and tables, wherever they appear, SHALL be able to use the full content width, and long inline code SHALL wrap rather than widen the page.

#### Scenario: Highlighted block
- **WHEN** a kata's instructions contain a fence labelled `golang` with a Go function
- **THEN** the block's header shows the Go logo and "Go", the lines are numbered and the keyword `func` is highlighted

#### Scenario: Unsupported language
- **WHEN** a fence is labelled `brainfuck`
- **THEN** the header shows "brainfuck" without a logo and the code is shown as plain text with line numbers

#### Scenario: Copy
- **WHEN** a reader activates "Copy code" on a two-line block
- **THEN** the clipboard holds exactly the two lines of code, without line numbers

#### Scenario: Selection without line numbers
- **WHEN** a reader selects all lines of a block and copies the selection
- **THEN** the copied text is the code without line numbers

#### Scenario: Lightbox
- **WHEN** a reader activates "Expand code" on a Go block, turns on line wrapping and presses Escape
- **THEN** a dialog titled "Go code" showed the wrapped, numbered code, and after Escape focus is on the expand control

#### Scenario: No code, no highlighter
- **WHEN** a visitor opens a page whose rendered Markdown has no code block
- **THEN** no highlighting code is loaded

#### Scenario: Long inline code at phone width
- **WHEN** a paragraph contains inline code of 80 characters without spaces and the viewport is 390 px wide
- **THEN** the inline code wraps and the page does not scroll horizontally

#### Scenario: Code block in a list item
- **WHEN** a numbered list item contains a paragraph and a code block with a line longer than the reading measure
- **THEN** the paragraph keeps the reading measure and the code block spans the full content width

## MODIFIED Requirements

### Requirement: Markdown rendering
Markdown from katas SHALL be rendered to HTML and inserted only through the framework's HTML sanitisation, which SHALL NOT be bypassed. Highlighted code SHALL be produced from the code's text, never from HTML, and SHALL be inserted through the same sanitisation; a code block's language SHALL be shown as text. Headings in a kata's rendered instructions SHALL be nested below the page's own headings, so the page has a single top-level heading, and a leading heading that repeats the kata's title SHALL be omitted. Rendered links SHALL open without giving the target page access to the opener. Review summaries and comments SHALL be shown as plain text.

#### Scenario: Script in instructions
- **WHEN** a kata's instructions contain `<img src=x onerror=alert(1)>` and `<script>alert(1)</script>`
- **THEN** the rendered page has no `onerror` attribute and no `script` element and no script runs

#### Scenario: Script link
- **WHEN** instructions contain `[click](javascript:alert(1))`
- **THEN** the rendered link has no `javascript:` target

#### Scenario: Script in a code block
- **WHEN** a fence labelled `html` contains `</code><script>alert(1)</script>`
- **THEN** the block shows that text literally and the page has no `script` element

#### Scenario: Markup in a fence's language
- **WHEN** a fence's info string is `"><img src=x onerror=alert(1)>`
- **THEN** the page has no `img` element and no `onerror` attribute, and the header shows the language as text

#### Scenario: Title heading in the instructions
- **WHEN** a kata titled "Worker pool" has instructions starting with `# Worker pool` followed by `## Your task`
- **THEN** the page shows "Worker pool" once, as its only top-level heading, and "Your task" as a heading below the Instructions section heading

#### Scenario: Review text
- **WHEN** a review summary contains `<b>done</b>`
- **THEN** the text `<b>done</b>` is shown literally
