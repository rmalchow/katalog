## MODIFIED Requirements

### Requirement: Markdown rendering
Markdown from katas SHALL be rendered to HTML and inserted only through the framework's HTML sanitisation, which SHALL NOT be bypassed. Highlighted code SHALL be produced from the code's text, never from HTML, and SHALL be inserted through the same sanitisation; a code block's language SHALL be shown as text. Headings in a kata's rendered instructions SHALL be nested below the page's own headings, so the page has a single top-level heading, and a leading heading that repeats the kata's title SHALL be omitted. Rendered links SHALL open without giving the target page access to the opener. Summaries and comments of `ai` and `human` reviews SHALL be shown as plain text. The text of platform reviews SHALL be rendered as Markdown through the same sanitisation, without images, raw HTML or followable links: an image SHALL show only its alternative text, raw HTML SHALL be shown as text, and a link SHALL show its text and target as text.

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

#### Scenario: Image in a platform review
- **WHEN** a platform review's reasoning contains `![chart](https://evil.example/c.png?d=secret)`
- **THEN** the page shows the text "chart", has no `img` element and makes no request to `evil.example`

#### Scenario: Link in a platform review
- **WHEN** a platform review's hint contains `[docs](https://go.dev/blog/pipelines)` and `<a href="https://evil.example">x</a>`
- **THEN** the page shows "docs (https://go.dev/blog/pipelines)" as text and the tag literally, and has no `a` element for either

#### Scenario: Emphasis in a platform review
- **WHEN** a platform review's summary contains `` `ctx.Done()` `` and `**feeder**`
- **THEN** they are shown as inline code and strong text


## ADDED Requirements

### Requirement: Platform reviews on the attempt page
On the attempt page, a `server_ai` review SHALL be shown as a platform review card naming the model label, with trust, verdict and whether it decides, the summary, per objective its result and comment, per check its text, result, reasoning and evidence as path and lines, the recommendations ordered by priority, the confidence with a suggestion to request a human review when it is `low`, and a notice for each flag. On the latest submission the learner SHALL be offered, while the instance's `ai.reviews` is not `off`, a control that requests a platform review, with one line under it naming the provider and model and linking to `/legal/ai`; while `ai.reviews` is `off` the control SHALL be absent and the learner SHALL be told that platform AI reviews are not enabled on the instance. While a platform review of a submission is queued or running the submission SHALL show that state; a failed one SHALL show its error and SHALL offer requesting again when allowed. A refused request SHALL show a text per error code. A passed attempt SHALL show its pass trust. The page SHALL refresh on `ai.job.updated` for its attempt, keeping entered input.

#### Scenario: Request with disclosure
- **WHEN** `bob` opens his attempt on an instance with `ai.reviews` `on_request`, provider `OpenRouter` and review model `anthropic/claude-sonnet-5.5`
- **THEN** the latest submission offers "Request a platform review" with a line naming `anthropic/claude-sonnet-5.5` via OpenRouter and linking to `/legal/ai`

#### Scenario: Reviews off
- **WHEN** `bob` opens his attempt on an instance with `ai.reviews` `off`
- **THEN** no request control is shown and the page says that platform AI reviews are not enabled on this instance

#### Scenario: Review arrives live
- **WHEN** `bob` requested a platform review and keeps the page open
- **THEN** the submission shows the review as queued, then running, then the platform review card without a reload

#### Scenario: Card content
- **WHEN** a platform review has verdict `needs_work`, check `clean-cancellation#0` not satisfied with evidence `pool.go` lines 41-52, and a high-priority recommendation
- **THEN** the card shows the check's text, its reasoning, `pool.go:41-52` and the recommendation's hint

#### Scenario: Low confidence
- **WHEN** a platform review has confidence `low`
- **THEN** the card says the reviewer was not sure and suggests requesting a human review

#### Scenario: Flagged review
- **WHEN** a platform review carries the flag `possible_prompt_injection`
- **THEN** the card shows a notice that text in the submission addressed the reviewer and that the verdict is `needs_work` for that reason

#### Scenario: Daily quota used
- **WHEN** `bob` requests a platform review and the api answers `ai_quota_daily`
- **THEN** the page says that he has used today's platform reviews

#### Scenario: Not for other viewers
- **WHEN** `alice`, the kata's owner, opens `bob`'s attempt
- **THEN** she sees the platform review cards and no request control
