## Context

Where things are before this change:

- **The page.** `frontend/projects/www/src/app/pages/legal-ai/legal-ai.ts` renders `/legal/ai` from the `ai` block
  that `InstanceInfo` already holds (loaded once by the shell from `GET /api/v1/instance`); the page makes no api
  call of its own. Its body is four `h2` headings ("Who", "What is sent", "Retention", "What this instance
  stores") with paragraphs and bullet lists, then a privacy link. Off (no block, or `reviews: "off"` and
  `kataChecks: "off"`) it is one sentence.
- **The band.** `kt-page` (`frontend/projects/shared/src/kit/core/page.ts`) draws the *page header band*: a framed
  box with a 4 px strip on top, a breadcrumb row that is always one line high (empty on pages without crumbs), the
  `h1`, an optional *lede* (a muted line under the title, input `lede`), a `[media]` slot left of the title (a
  4 rem box for a kata tile or an avatar) and an `[actions]` slot at the right end for buttons. The "Page header
  band" requirement fixes where the breadcrumb row and the title sit, so that they never jump between pages.
- **Cards.** `kt-card` (a bordered surface with an `h2` heading and an optional icon) laid out in an element with
  class `kit-cards` (a grid whose cards stretch to one height); `kt-section` with `empty` is the kit's muted,
  dashed "nothing here" surface; `kt-props` is a label/value grid (`dl`).
- **Drawings.** `kt-illustration` (`kit/core/illustration.ts`) has five line drawings, `desk`, `pick`, `work`,
  `pass`, `empty`, under one style rule (line-art-illustrations design.md): one stroke weight of 2.5 viewBox units
  (`.ln`), a double weight (`.heavy`) for a handle or a tick, fills only from tint tokens (`.f-*`), at most one
  accent stroke class (`.a-primary` or `.a-ok`) per drawing, secondary detail `.soft`. Strokes use
  `currentColor`, which the host sets to `--la-line`, so a drawing follows the light and dark theme by itself.
- **Legal pages carry no breadcrumb.** `/legal/logos` and `/legal/ai` are reached from the footer and belong to
  no hierarchy; the "Breadcrumbs of personal pages" requirement does not cover them. Their band shows the empty
  breadcrumb row. This change keeps that.

## Goals / Non-Goals

**Goals**
- The page reads like the rest of `www`: a band with a picture and a lead sentence, then cards, one topic each.
- Every fact on the page today stays on it, in every configuration.
- Phone width (390 px): nothing overflows, the title starts where it does on every other page.

**Non-Goals**
- New facts or new wording of the facts (the api does not say *when* a kata check runs, so the page does not
  either).
- The other legal page (`/legal/logos`): it is a list of credits, already sectioned; not asked for.
- Drawings on other page bands: the `[art]` slot is available, but no other page uses it in this change.

## Decisions

### 1. The drawing goes into a new `[art]` slot at the band's right end

`kt-page` gets `<div class="art"><ng-content select="[art]" /></div>` after the actions; it is hidden while empty,
so no other page changes. The page projects `<kt-illustration art name="read" />`.

```
┌──────────────────────────────────────────────────────────────┐   strip
│                                                    (crumbs)  │   empty breadcrumb row, one line
│ AI on this instance                              ╭─┬────╮    │
│ A language model reads submissions to review     │◉│ </ │🔍  │   art: 9rem wide, vertically centred
│ them and katas to check them. It only reads: …   ╰─┴────╯    │
└──────────────────────────────────────────────────────────────┘
```

Sizing: `width: clamp(5rem, 22vw, 9rem)`. At 1440 px the drawing is 9 rem (144 px) wide and, at the drawing's
5:3 proportions, 86 px high; the band grows by about 1.4 rem below its usual height, which moves nothing above or
beside the title. At 390 px it is 22 vw ≈ 86 px wide and 52 px high, below the band's 4 rem minimum row height, so
the band is no taller than on any other page; the title wraps beside it into two lines ("AI on this / instance").
The text column has `min-width: 0` and the `h1` `overflow-wrap: anywhere`, so nothing can push the band wider than
the viewport.

Rejected:
- **The `[media]` slot.** It is a fixed 4 rem box, so every page's title starts at the same x (the band
  requirement says every picture beside a heading takes the same width). A line drawing at 64 px loses its detail,
  and a wider media box would move this page's title.
- **The `[actions]` slot.** Below 40 rem the actions row breaks onto its own full-width line; the drawing would
  sit alone under the lede, left-aligned, doubling the band's height on a phone. And actions are controls: a
  reader of the template would look there for buttons.
- **A watermark behind the title** ("behind" was one of the owner's options). Text over line art lowers the
  contrast of both; the line colour is held to 3:1 against what it sits on, and the title's 4.5:1 would have to be
  re-measured against a stroke crossing it.
- **Moving the drawing above the title on a phone.** It would push the title down, while the "Page header band"
  requirement's phone scenario keeps the title at the same place on every page.

### 2. A new drawing, `read`: a code sheet under a magnifier, with the model's chip beside it

What the page says in one picture: a model *reads* code and runs none of it. The existing drawings each already
mean something on the site:

| Drawing | What it shows | Where it is used |
|---|---|---|
| `desk` | a screen with a prompt, a speech bubble, a mug | home page hero |
| `pick` | three kata cards and a magnifier | home "How it works", step 1: pick a kata |
| `work` | a laptop with a prompt and a speech bubble | step 2: work with your agent |
| `pass` | a rosette with a tick | step 3, the passed moment |
| `empty` | a dashed card, a magnifier, a plant | empty lists |

`pick` comes closest (a magnifier), but it is a stack of cards being chosen from; reusing it here would say
"browse the catalogue". So one new drawing, viewBox `0 0 200 120` like the step drawings:

- a sheet (`.f-surface`) with a code prompt `>_` in the one accent (`.a-primary`, as in `desk` and `work`) and four
  `.soft` code lines;
- a magnifier (`.f-surface` lens, `.heavy` handle, the only double-weight stroke) over the lower lines;
- left of the sheet, a chip with pins (`.f-primary` fill, `.soft` pins) and a spark in it: the model;
- a short `.soft` dashed link from the chip to the sheet.

It passes the same unit spec every drawing passes (`illustration.spec.ts` iterates `ILLUSTRATION_NAMES`):
`aria-hidden`, a `0 0 w h` viewBox, no literal colours, every shape a `.ln` or `.dot`, at most one accent class.
Its fills (`--color-surface`, `--color-primary-subtle`) are already in the line contrast check
(`tokens-contrast.spec.ts`), so no new contrast pair arises. `/_kit` lists it automatically.

"Never run" is not left to the drawing: the lede and every feature card say it in words (the Illustrations
requirement: a drawing is never the only carrier of a meaning).

### 3. Cards, one topic each, the same facts

Remote provider with both features on (`provider: "OpenRouter"`, `reviews: "on_request"`, `kataChecks: "on"`,
`dataPolicy: "zdr"`, privacy page set):

```
┌ Provider and models ─────────────┐ ┌ Platform reviews ────────────────┐
│ Requests go to OpenRouter.       │ │ When   When a learner asks for one│
│ Platform reviews                 │ │ Sent   The submission's files, …  │
│   anthropic/claude-sonnet-5.5    │ │ Run    Nothing: … never run.      │
│ Kata checks                      │ │ Kept   The provider keeps no copy │
│   anthropic/claude-haiku-5       │ │        after answering.           │
└──────────────────────────────────┘ └───────────────────────────────────┘
┌ Kata checks ─────────────────────┐ ┌ What this instance stores ───────┐
│ Sent   The kata's text and files,│ │ The parsed result, the token     │
│        private katas included.   │ │ usage and a fingerprint …        │
│ Run    Nothing: … never run.     │ │ The prompt itself is never stored│
│ Kept   The provider keeps no copy│ │ …raw answer … at most 7 days …   │
└──────────────────────────────────┘ └───────────────────────────────────┘
More in the instance's privacy policy.
```

The cards per configuration:

| Configuration | Cards (each an `h2`) | Below |
|---|---|---|
| off, or no `ai` block | "No AI on this instance" (empty style) | privacy line if set |
| `local: true`, reviews on | "Runs on this instance", "Platform reviews", "What this instance stores" | privacy line if set |
| remote, both features | "Provider and models", "Platform reviews", "Kata checks", "What this instance stores" | privacy line if set |

Details:
- **Labels in the feature cards** are a `kt-props` list (one column): "When" (reviews only: "On every
  submission" or "When a learner asks for one", the old parenthesis), "What is sent", "Executed" ("Nothing that is
  sent is executed: … only read, never run", the old one-off sentence now said per feature) and "Retention" (the data policy
  sentence). The old page had the retention once; it is a property of the provider and applies to each feature,
  so each card states it. Repeating it twice on a page with both features was preferred over a separate
  "Retention" card that a reader of the Kata checks card might miss.
- **Provider card**: the sentence "Requests go to **OpenRouter**." (or the local sentence) and the models per task
  as a `kt-props` list in monospace; a task without a model is not listed (as before).
- **Grid**: the kit's `kit-cards` grid with a wider minimum column (30 rem instead of 16 rem), so at the 80 rem
  content column there are at most two cards per row: these cards are prose, and four narrow columns of prose
  read badly. Below about 62 rem the cards stack.
- **Off**: one `kt-section` with `empty` (muted, dashed, sunken: the kit's "nothing here" surface) headed "No AI on
  this instance", saying "No AI provider is configured on this instance. Nothing is sent to a language model."
  The band keeps its drawing, so the page does not show a second one. Rejected: `kt-state` with an illustration
  inside the card: two drawings on one short page, which the Illustrations requirement's "do not dominate" warns
  against.
- **Privacy link**: a line under the cards, as before. Rejected: a card of its own: a card with one link in it is
  an empty-looking box, and the link is a pointer onwards, not a topic.

Headings: `h1` in the band, then one `h2` per card, nothing deeper; the labels are `dt`, not headings.

### 4. The lede says, in plain words, what AI does here

Computed from the same block:

| `ai` | Lede |
|---|---|
| off | "This instance does not use a language model." |
| reviews on, checks off | "A language model reads submissions to review them. It only reads: nothing is ever run." |
| reviews off, checks on | "A language model reads katas to check them. It only reads: nothing is ever run." |
| both | "A language model reads submissions to review them and katas to check them. It only reads: nothing is ever run." |

### 5. The e2e test stays as it is

`e2e/tests/ai-provider.spec.ts` asserts the `h1`, and by text "Nothing is sent to a language model.", "The
language model runs on this instance's own infrastructure" and "Requests go to <provider>.". All three sentences
are kept verbatim in the cards, so the test needs no change.

## Risks / Trade-offs

- **[A kit slot used by one page]** → It is three lines of template and styles, hidden while empty; it gives
  later pages a sanctioned place for a band drawing instead of misusing `[actions]`.
- **[Retention repeated]** → Accepted; see Decision 3.
