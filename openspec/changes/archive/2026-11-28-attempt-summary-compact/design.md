## Context

`kt-attempt-summary` (`frontend/projects/www/src/app/pages/attempt/attempt-summary.ts`) is the card under the
attempt page's heading. Since `attempt-summary` it was a CSS grid of two rows:

```
┌─▌──────────────────────────────────────────────────────────────────────────────┐
│ ▌ [ 4rem  ]  Rust ownership picklist            ┌────────────────────────────┐ │
│ ▌ [ tile  ]  alice/rust-ownership-picklist v1.0 │ ( 1/2 )  1 of 2 objectives │ │  ← tinted gradient
│ ▌                                               │  4.5rem   met              │ │
│ ▌                                               └────────────────────────────┘ │
│ ▌ ───────────────────────────────────────────────────────────────────────────  │
│ ▌ (⎇ Submissions 1) (◷ Started 3 minutes ago) (⟳ Last activity 2 minutes ago)  │  ← pill chips
└─▌──────────────────────────────────────────────────────────────────────────────┘
```

The kata page head (`kt-page` band, `frontend/projects/shared/src/kit/core/page.ts`) is a tinted band with the
same large tile and a large title. Seen one after the other, the attempt page looked like a second kata page.

## Goals / Non-Goals

**Goals:** the card is about half as tall, visually unrelated to the kata page head, still says which kata,
which version, how far, and when; same accessibility as before.

**Non-goals:** moving facts elsewhere on the page, changing the page heading, changing the passed panel.

## Decisions

### 1. Neutral surface, a thin strip as the only colour

```
┌▌─────────────────────────────────────────────────────────────────────────────────────────────────┐
│▌ [tile] Rust ownership picklist        (1/2) 1 of 2 objectives met    ⎇ Submissions 1  ◷ Started 3 minutes ago │
│▌        alice/rust-ownership-picklist v1.0.0 ›   submit to get a review   ⟳ Last activity 2 minutes ago        │
└▌─────────────────────────────────────────────────────────────────────────────────────────────────┘
```

`background: var(--color-surface)`, `border: 1px solid var(--color-border)`, `border-left: 3px solid
var(--tech-hue, var(--color-border-strong))`, no shadow. The 3px strip is the same device attempt rows in lists
use (`web-app` "Every list of attempts… Each row SHALL carry a strip in its lead technology's colour"), so the
card reads as "this attempt", while the tint stays the kata page's signature. The slug link now uses the plain
link colour instead of `--tech-ink`: `--tech-ink` was derived for contrast on the tint, and the card no longer
has one; `--color-link` on `--color-surface` is the site's audited pair.

*Rejected:* keeping a faint tint (e.g. 30% of `--tech-tint`). The owner's complaint is the resemblance; any
wash keeps it. *Rejected:* no technology colour at all — the tile already carries it, but the strip ties the
card to the list rows the learner came from.

### 2. One flex row that wraps, instead of a two-row grid

The card is `display: flex; flex-wrap: wrap` with three children: `.ident` (tile + names, `flex: 1 1 16rem`),
`.progress` (rosette + ring, `flex: none`) and `.facts` (`margin-left: auto`). On a wide content column all
three sit on one line; as the column narrows the facts drop to a second line first, still small. The facts are
`--font-size-xs` muted labels with a semibold value, separated by gap, not by borders: chips were what made
them look like a second toolbar.

Below 36rem of card width (a container query, `container: attempt-summary / inline-size`, so it reacts to the
card's own width rather than the viewport) the card becomes a column — tile and title, then ring, then facts —
and the facts keep wrapping inline. The old design turned each fact into a full-width row on phones, which
added three rows of height for three short facts.

*Rejected:* putting the facts on the title's second line. With a long kata title and a private-kata note the
second line would overflow, and the facts would compete with the link for the eye.

### 3. `kt-objectives-progress size="lg"` shrinks in place

The ring goes from 4.5rem to 2.5rem — the height of the default tech tile, so tile and ring line up — with the
count in `--font-size-xs` (`1/2`, the `/2` in 11px muted, `aria-hidden`: the progressbar's `aria-label` "1 of 2
objectives met" and the visible label carry the meaning) and a stroke of 5 in the 40-unit viewBox so the arc
stays visible at the small size. The label beside it is `--font-size-s` semibold; the hint under it
`--font-size-xs`.

*Rejected:* a new `size="sm"` and leaving `lg` as it was. The card is the only consumer of `lg` (besides the
`/_kit` gallery, which just shows the variant), so a second ring size would be dead weight.
*Rejected:* the plain bar (`size="m"`). The ring with the count in it is the one element that distinguishes
"how far" at a glance; it now costs no more height than the tile.

### 4. Passed attempts: small rosette, badge as first fact

The `pass` illustration shrinks from 5.5rem to 2.25rem and sits before the ring; the "Passed · 1 hour ago"
badge stays the first `<dl>` entry (with a visually hidden `<dt>` "Status") in the facts' small type; the ring is
full in the success colour (`tone="ok"`). The learner's own open attempt keeps the ember ring.

### Accessibility kept

- The facts stay a `<dl>`, each fact a `<div>` holding `<dt>` (icon + label) and `<dd>` (value); times are
  `kt-time` (relative text, `<time datetime>`, exact time as tooltip).
- Muted text (`--color-text-muted`) on `--color-surface` meets 4.5:1 in both themes; values use
  `--color-text`.
- The ring keeps `role="progressbar"` with `aria-valuenow`, `aria-valuemax` and `aria-label`.
- The title stays the card's `h2`, naming the section via `aria-labelledby`.

## Risks / Trade-offs

- 13px facts are small. They are secondary by design (the reviews below carry the detail), and they keep the
  contrast requirement.
- Unit tests assert structure, not sizes; the size change is only checked by `data-size` on the tile.
