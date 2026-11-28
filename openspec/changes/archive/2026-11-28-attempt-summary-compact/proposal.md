## Why

The attempt page (`/attempts/<id>`, `frontend/projects/www/src/app/pages/attempt/`) got a **summary card** in
the change `attempt-summary` (archived 2026-11-28, commit 0f7ea36): `kt-attempt-summary`, a page-local
component in `attempt-summary.ts` that sits right under the page heading ("Your attempt" / "Attempt by @bob")
and says which kata this attempt is of and how far it got.

That card was built as a big, tinted band:

- a **tinted gradient** background — the kata's lead technology's **tint** (colour-accents: every technology
  has a **hue**, its brand colour; a **tint**, a pale wash of the hue over the page surface; and an **ink**, the
  hue adjusted until it reads as text; bound as the CSS custom properties `--tech-hue`, `--tech-tint`,
  `--tech-ink`), washing into the surface;
- a **4rem tech tile** (`kt-tech-tile size="lg"`, the language's logo on its tint);
- the kata title in `--font-size-xl`;
- the objectives progress as a **4.5rem ring** in its own bordered box at the right, the label beside it in
  `--font-size-l`;
- below a divider, a row of **pill chips**: Submissions, Started, Last activity.

That is almost exactly what the **kata page head** looks like (`/katas/alice/go-worker-pool`: a band tinted in
the lead technology, the large tile, the title large). The owner, 2026-11-29, on the attempt page: "still big —
too close to the normal kata page". An attempt page is about the attempt — its submissions and reviews further
down — and the card should only remind the reader which kata and how far, then get out of the way.

## What Changes

- **The card turns neutral.** Normal surface (`--color-surface`), no gradient, no shadow; the only colour is a
  thin **3px strip** on its left edge in `--tech-hue` (neutral border colour without a recognised lead
  technology). That strip is what attempt rows in lists already carry, so the card now reads as "an attempt",
  not as "a kata head".
- **One compact row** instead of a two-row grid:
  `[tile 2.5rem] Rust ownership picklist / alice/rust-ownership-picklist v1.0.0 › · (1/2) 1 of 2 objectives met · ⎇ Submissions 1  ◷ Started 3 minutes ago  ⟳ Last activity 2 minutes ago`
  - the tech tile at its default size (2.5rem instead of 4rem);
  - the title at body size (`--font-size-m`, semibold), the `owner/name` link and the version chip on a small
    second line;
  - the progress as a **small ring** (2.5rem instead of 4.5rem) with "1 of 2 objectives met" beside it, the
    hint ("submit to get a review") under the label — no separate bordered box;
  - the facts as **small muted inline text** with icons (`--font-size-xs`, label muted, value in the text
    colour, semibold), no pill chips; pushed to the right edge and wrapping when the row is too narrow.
- **Phone**: below 36rem of card width the parts stack — tile and title, ring, facts — and the facts wrap
  inline instead of becoming one full-width row each.
- **Passed attempts** keep the pass rosette, the "Passed · 1 hour ago" badge (now the first fact, in the small
  type) and the ring in the success colour; the rosette shrinks from 5.5rem to 2.25rem and sits just before the
  ring. The learner's own open attempt keeps its **ember** ring (the warm accent colour-accents reserves for
  "your own attempt").
- **`kt-objectives-progress size="lg"`** (shared kit, `frontend/projects/shared/src/kit/core/objectives-progress.ts`)
  shrinks: the ring becomes 2.5rem with the count in `--font-size-xs`, the label `--font-size-s` semibold. The
  card is its only user outside the `/_kit` gallery, so the variant follows the card rather than getting a new
  size name.

Total height on a desktop goes from about 11rem to about 4rem.

No api change.

## Capabilities

### New Capabilities

_None._

### Modified Capabilities

- `web-app`: **Attempt page** — the summary card is untinted with a thin strip, compact, in one wrapping row,
  title at body size, small ring, facts as small muted labelled text, small pass drawing; scenarios for the
  card, desktop and phone adjusted. **Objectives progress** — the summary card's ring is small, not larger.

## Impact

- `frontend/projects/www/src/app/pages/attempt/attempt-summary.ts` (template and styles).
- `frontend/projects/shared/src/kit/core/objectives-progress.ts` (`lg` sizes).
- `frontend/projects/www/src/app/pages/attempt/attempt.spec.ts` (tile size, test name).
