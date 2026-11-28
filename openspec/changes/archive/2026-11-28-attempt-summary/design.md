## Context

The attempt page is where a learner lands after `katalog start`, after each `katalog submit` and from the
dashboard's Continue section. Before this change its top half was:

```
┌ page head (neutral band, page-header-band) ─────────────────────────────────────────────┐
│ Attempts / rust-ownership-picklist-1                                                      │
│ Rust ownership picklist  [In progress]                                  [Kata page]       │
│ Attempt by @bob · started 3 minutes ago                                                   │
│ ▭▭▭▭▭▭ 0 of 2 objectives met · submit to get a review                                    │
└───────────────────────────────────────────────────────────────────────────────────────────┘
┌ kt-props ─────────────────────────────────────────────────────────────────────────────────┐
│ KATA  star-a/rust-ownership-picklist   VERSION  v1.0.0          PROGRESS  0 of 2 objectives met │
│ SUBMISSIONS  1                          STARTED  2026-11-28 09:40  LAST ACTIVITY  3 minutes ago  │
└───────────────────────────────────────────────────────────────────────────────────────────┘
```

Terms used below:

- **Page head / band** (`kt-page`, page-header-band, archived 2026-11-28): every page's head is a framed box
  of one geometry — a 4px strip on top, the breadcrumb row, the `h1` with its badges, an optional line under
  it (the **lede**) and a `[meta]` slot. It is **neutral** everywhere except the kata page, which is
  `tinted`. The Page header band requirement says so normatively, so the attempt page's head must stay neutral.
- **Lead technology**: `leadTech(kata)` in `shared/src/kit/tech/registry.ts`, the first language, else the
  first tool (`rust` for `languages: [rust], tools: [cargo]`).
- **Accent** (colour-accents Decision 3): from a technology's brand colour, `deriveAccent()` computes per theme
  a `hue` (decoration only), a `tint` (the wash; reduced until the theme's text *and* muted text reach 4.6:1
  on it) and an `ink` (text colour reaching 4.6:1 on both tint and surface). `techAccent()` returns them as a
  signal; `TECH_ACCENT_HOST` binds them as `--tech-hue/-tint/-ink` on a component's host.
- **Tech tile** (`kt-tech-tile`): the technology's logo on its tint in a rounded square; `size="lg"` is 4rem,
  the tile of the kata page head.
- **Passed moment** (`kt-passed`, passed-moment, archived): the celebratory panel a learner sees above the
  details once an attempt passes, with the `pass` drawing (a medal: green disc with tick, ember ribbons).
- **Ember**: the warm second accent (`--color-ember`), reserved by colour-accents for "starting / your own
  attempt / streak".

## Goals / Non-Goals

**Goals:** one tinted card that answers "what kata, how far, how active" at a glance; progress as the
dominant element; the passed state visible in the card; accessible and phone-friendly; reuse kit parts.

**Non-Goals:** the rest of the page (Continue, Objectives, Submissions sections) is unchanged; no new api
fields; no change to the neutral band.

## Decisions

### Decision 1: The kata title moves into the card; the `h1` says whose attempt it is

The owner asked for the kata title as the card's main line. The `h1` was the kata title too, so on a 1440 px
screen the same words would stand twice within 150 px. The head now reads:

| viewer | `h1` | beside it |
|---|---|---|
| `bob`, the learner | Your attempt | status badge, e.g. "In progress" |
| `alice`, the kata's author | Attempt by @bob | status badge |

The lede ("Attempt by @bob · started 3 minutes ago") is dropped — the `h1` carries the "by", the card's
Started chip the time. The "Kata page" button is dropped — the card's `owner/name v1.0.0 ›` line is that link.
The head's small progress bar (`[meta]`) is dropped — the ring is the progress. The breadcrumb stays
`Attempts / <attempt name>` and the document title stays `<attempt name> · <learner>`.

*Rejected:* keeping the `h1` as kata title and starting the card with the progress (the owner explicitly
asked for the title as the card's main line); using the attempt's name (`rust-ownership-picklist-1`) as `h1`
(a slug, and already the breadcrumb's last crumb); tinting the head itself instead of adding a card (the Page
header band requirement keeps every band but the kata page's neutral, and the kata page's tinted band is what
tells the learner "you are on the kata", not on your attempt).

### Decision 2: One card, tinted like the kata band, built from kit parts

`kt-attempt-summary` binds the lead technology's accent on its host (`TECH_ACCENT_HOST`), then draws:

```
┌▌───────────────────────────────────────────────────────────────────────────────────────┐
│▌ [Rust]  Rust ownership picklist                         ┌──────────────────────────┐ │
│▌  tile   star-a/rust-ownership-picklist (v1.0.0) ›        │ ( 1/2 )  1 of 2 objectives │ │
│▌                                                          │  ring    met               │ │
│▌                                                          └──────────────────────────┘ │
│▌ ─────────────────────────────────────────────────────────────────────────────────────  │
│▌ (⌥ Submissions 1) (◷ Started 3 minutes ago) (↻ Last activity 3 minutes ago)           │
└▌───────────────────────────────────────────────────────────────────────────────────────┘
 ▲ 4px strip in --tech-hue; background: linear-gradient(115deg, --tech-tint, surface 70%)
```

- The strip is on the **left** (the mockup `direction-ab-chosen.html`, "An attempt in progress" card, has
  `border-left: 4px solid var(--lang)`), so the card does not look like a second band under the band.
- The gradient runs from the tint into the surface. The tint's text guarantee holds for both ends, and every
  colour in between is a mix of two backgrounds that each reach 4.6:1 with the text, so text stays readable
  across it.
- Without a recognised lead technology the custom properties are unset and every rule falls back to neutral
  tokens (`--color-border-strong` strip, surface background, neutral tile with the kata glyph) — the same
  fallback the kata band has.
- The `owner/name` line is coloured `--tech-ink` (a readable text colour by construction), underlined at 35%
  and followed by a chevron, so it reads as a link also when the ink is near-black, as for Rust, whose brand
  colour is black.
- The version is a pill (`v1.0.0`) inside the same link.

*Rejected:* a page-wide grid of `kt-stat` tiles (the dashboard's style; one 2xl number per tile puts
"Submissions 1" on the same level as the progress, the very problem); reusing `kt-kata-card` (a catalogue
card with difficulty, stars and summary — wrong facts, and it is a link as a whole).

### Decision 3: The progress is a ring (`kt-objectives-progress size="lg"`)

A 4.5rem ring with the count in its centre (`1` large, `/2` small and muted) and, beside it, the label
"1 of 2 objectives met" at `--font-size-l`, the hint under it ("submit to get a review" while nothing is
submitted, "not reviewed yet" while a submission waits). It sits in a white (surface) inset panel at the
card's right so it stays the brightest, most contrasted spot of the card.

The ring is an SVG circle with `pathLength="100"` and `stroke-dasharray="<percent> 100"`, rotated to start at
12 o'clock; at 0% no fill circle is drawn at all (a round line cap would otherwise leave a dot). The ring
element carries `role="progressbar"`, `aria-valuenow/max`, `aria-valuetext="1 of 2"` and the accessible name
"1 of 2 objectives met"; the SVG and the centre number are `aria-hidden` (the visible label says the same).

Colour (`tone`): `ember` for the learner's own open attempt (colour-accents: ember marks *your* attempt, as on
kata rows), `ok` once passed, `primary` for every other viewer. The track is `--color-border-strong` at 55%
opacity, visible against both surfaces (the Objectives progress requirement asks for a track distinguishable
from the surface).

Unlike the bar, the ring stays (empty) when nothing is met: "0/2" inside an empty ring says the same as the
hint, and a card whose main element disappears looks broken. The bar keeps its rule (the hint takes the empty
bar's place) in list rows and on the dashboard.

The ring lives in the shared kit as a size of the existing component, so the label text, its test ids
(`objectives-progress-label`, `objectives-progress-hint`) and `progressHint()` stay one implementation.
`kt-progress` gains `tone="ok"` for symmetry (`kt-objectives-progress` passes its tone to the bar).

*Rejected:* a thicker bar across the card (reads as a page loader, and a 1-of-2 bar is a half-empty stripe
with little to look at); a ring *and* a bar (two progress widgets for one number).

### Decision 4: Secondary facts are a `<dl>` of chips

```html
<dl class="facts">
  <div class="fact"><dt><kt-icon name="commit" />Submissions</dt><dd>1</dd></div>
  <div class="fact"><dt><kt-icon name="clock" />Started</dt><dd><kt-time value="2026-11-28T09:40:00Z" /></dd></div>
  <div class="fact"><dt><kt-icon name="refresh" />Last activity</dt><dd><kt-time value="…" /></dd></div>
</dl>
```

`<div>` wrappers inside `<dl>` are valid HTML and keep each pair together for screen readers ("Started, 3
minutes ago"). The times use `kt-time` in its default relative mode, which renders `<time datetime>` with the
exact "2026-11-28 09:40" as its tooltip — the "relative + exact on hover" the owner asked for, with the
existing component. Icons take the tech ink (decoration), labels the muted text, values the full text colour
at weight 600. On a card narrower than 44rem the chips become full-width rows with label left and value
right, which reads like a compact table on a phone.

Passed adds a first entry whose `<dt>` "Status" is visually hidden and whose `<dd>` is the green kit badge
"✓ Passed 1 hour ago", and a last entry "Pass · Trusted (platform review)" (the pass trust, moved here from
the old props; the Platform reviews requirement still demands it).

*Rejected:* plain text with middots ("1 submission · started 3 minutes ago · …"; no semantics, and it wraps
badly at 390 px); `kt-props` with icons (still the grid the owner found boring).

### Decision 5: The passed state reuses the passed moment's look

For a passed attempt the card keeps its technology tint (it is still that kata) and adds:

- the `pass` drawing (`kt-illustration name="pass"`, 5.5rem, 4rem on a phone) next to the ring — the same
  medal with ember ribbons as the expanded passed moment, so the two read as one family;
- the ring full in `--tone-ok`, the success green the passed moment uses for "Passed.";
- the "Passed" badge with the passed time.

The passed moment itself (`kt-passed`) stays above the card unchanged, as the Attempt page requirement says
("above the attempt's details"). Collapsed (seen before) it is a one-line strip, so the card is the main
passed signal on return visits.

*Rejected:* recolouring the whole card green for a passed attempt (loses the technology identity and fights
the passed moment above it); ember for the passed ring (ember means "in progress, yours"; passed is green
throughout the site).

### Decision 6: No api change

`GET /api/v1/attempts/{id}` already returns `kata.title`, `kata.languages`, `kata.tools`, `version`,
`progress`, `submissionCount`, `startedAt`, `lastActivityAt`, `passedAt` and `passedTrust` (the `Attempt`
type in `shared/src/models.ts`), everything the card shows.

## Risks / Trade-offs

- [Brands with near-black or near-white colours (Rust, GitHub Actions) give an almost grey tint] → that is
  the kata band's behaviour as well (colour-accents Decision 3 swaps the hue for the ink when the brand colour
  would vanish); the tile's logo still names the technology.
- [The page head is now short ("Your attempt" and a badge) and its band keeps its minimum height] → by
  design of the band (page-header-band Decision 2: heads keep one geometry); the card right below carries the
  content.
- [e2e or users relying on the "Kata page" button] → no e2e test uses it; the card's link has the kata's
  `owner/name` as its accessible name, which is more specific than "Kata page".
