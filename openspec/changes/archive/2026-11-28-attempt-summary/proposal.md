## Why

The attempt page (`/attempts/<id>`, `frontend/projects/www/src/app/pages/attempt/`) shows, right below its
page head, an **info block**: the shared `kt-props` component, a plain grid of label/value pairs. For a learner
who has just started an attempt it read, before this change:

```
Kata           star-a/rust-ownership-picklist     Version        v1.0.0          Progress   0 of 2 objectives met
Submissions    1                                   Started        2026-11-28 09:40  Last activity  3 minutes ago
```

Every fact has the same weight: the one thing a learner comes back for (how far am I?) looks exactly like the
start timestamp. The block carries none of the **colour-accents** language the rest of the site now speaks
(colour-accents, archived 2026-11-28: every technology has a **hue** — its brand colour —, a **tint** — a pale
wash of that hue over the page surface — and an **ink** — the hue darkened or lightened until it reads as text,
bound as the CSS custom properties `--tech-hue`, `--tech-tint`, `--tech-ink`; the kata page tints its head in
the kata's lead technology and shows a **tech tile**, `kt-tech-tile`, the language's logo on its tint). The
owner, 2026-11-28: the block "needs a bit of je-ne-sais-quoi — right now it just looks boring".

The page head said much of the same again: the `h1` was the kata title, a line under it "Attempt by @bob ·
started 3 minutes ago", a "Kata page" button and a small progress bar as its `[meta]` line.

## What Changes

- **A summary card replaces the info block** (`kt-attempt-summary`, new, page-local in
  `frontend/projects/www/src/app/pages/attempt/attempt-summary.ts`). One card, tinted in the kata's lead
  technology (first language, else first tool) exactly like the kata page band: a 4px strip in `--tech-hue`
  on its left edge, a wash from `--tech-tint` into the surface, the large tech tile. In it:
  - the **kata title** as the main line (an `h2`),
  - under it `owner/name` and the **version chip** as one link to the kata page (named without a link, as
    before, when the author made the kata private),
  - the **objectives progress as the prominent element**: a ring with the count in it ("1/2") and beside it
    "1 of 2 objectives met" in a larger type, with the hint ("submit to get a review") under the label,
  - the secondary facts as **small chips with icons**: Submissions, Started, Last activity (each time shown
    relative, "3 minutes ago", with the exact date and time as tooltip), and for a passed attempt the pass
    trust.
- **Passed attempts** show the pass **rosette** (the `pass` line drawing of `kt-illustration`, the medal with
  ember ribbons that the passed moment also uses), a green "Passed · 1 hour ago" badge as the first chip, and
  the ring full in the success colour. The learner's own open attempt draws its ring in **ember**, the warm
  second accent colour-accents reserves for "your own attempt"; anybody else sees it in the primary blue.
- **The page head shrinks to who and what state**: `h1` "Your attempt" for the learner, "Attempt by @bob" for
  anyone else, with the status badge beside it. The kata title, the "Kata page" button, the lede line and the
  head's progress bar move into the card (they would otherwise appear twice on one screen).
- **`kt-objectives-progress` gets `size="lg"`** (shared kit): the ring variant used by the card; and a `tone`
  `ok` (success colour) next to `primary` and `ember`, which `kt-progress` (the bar) gets as well.
- Accessible: the facts are a `<dl>` (each chip a `<dt>`/`<dd>` pair), the ring is a `progressbar` named
  "1 of 2 objectives met", all text reaches 4.5:1 on the tint in light and dark (the tint is derived so that
  it does, colour-accents Decision 3). Responsive: below 44rem of card width tile+title, ring and facts stack,
  the chips becoming full-width rows.

No api change: the attempt view (`GET /api/v1/attempts/{id}`) already carries the kata's title, languages
and tools.

## Capabilities

### New Capabilities

_None._

### Modified Capabilities

- `web-app`: **Attempt page** (the page heading, the summary card and its passed state) and **Objectives
  progress** (the ring on the summary card replaces the header's bar).

## Impact

- `frontend/projects/www/src/app/pages/attempt/`: `attempt-summary.ts` (new), `attempt.html`, `attempt.ts`,
  `attempt.spec.ts`.
- `frontend/projects/shared/src/kit/core/objectives-progress.ts` (`size`, `tone="ok"`),
  `frontend/projects/shared/src/kit/core/progress.ts` (`tone="ok"`); `/_kit` shows the ring.
- No backend, api, CLI or MCP change.
