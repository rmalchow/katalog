## Context

The dashboard's **Covered** section (`frontend/projects/www/src/app/pages/dashboard/dashboard.html`) draws `coverage` from `GET /api/v1/me/activity` as four lists. The api already orders each list by count descending, then by slug, counts each passed kata once at its most recently passed version, and always sends all three difficulty counts, zeros included (spec `activity`, "Coverage of passed katas"). This change is presentation only.

Terms used below:

- **Tag**: one small labelled box in the cloud, standing for one value, such as the language `go` or the topic `concurrency`.
- **Category**: which kind of value a tag is. There are three: *languages and tools* (one category, because both are technologies with an icon), *topics*, *difficulty*.
- **Count**: the number of passed katas behind a tag, `katas` in the api response.

## Goals / Non-Goals

**Goals:** a shared component `kt-tag-cloud` that turns a list of `{category, label, count}` into a coloured, ordered, linked, accessible cloud with a legend; the dashboard uses it for coverage.

**Non-Goals:** the profile does not show coverage (spec "Dashboard": coverage SHALL NOT appear on any profile); the component is only ready for a later change to put something else there. No api change.

## Decisions

### 1. One mixed cloud, ordered by count descending

Tags of all three categories are mixed and sorted by count descending. Equal counts keep category order (languages and tools, topics, difficulty) and, within a category, the order the caller gave (for coverage: the api's order, count then slug; difficulty beginner, intermediate, advanced). With the coverage from the proposal:

```
count 3:  Go · #concurrency · Intermediate      (category order breaks the tie)
count 2:  #channels
count 1:  TypeScript · Docker · Beginner
```

The biggest tags come first, so the first line of the cloud is the answer to "what do I do most". The cloud is a wrapping flex row (`flex-wrap: wrap`); it never scrolls.

Rejected:
- **Grouped by category** (three small clouds, or one cloud with the categories one after the other): this is the old four lists again with bigger type; the largest topic can sit below the smallest language.
- **Alphabetical**, the classic tag-cloud order: finding the biggest means scanning the whole cloud.
- **Arranged layouts** (spiral, word-cloud packing): the reading order a screen reader and the Tab key follow would no longer match what the eye sees, and it needs a layout library.

### 2. Every tag the same size (sizing by count was built and dropped)

All tags use one font size (`--font-size-s`) and show their count inline (Decision 4). The order (Decision 1) already puts the biggest first, and the number says exactly how big.

The owner's first request sized each tag by its count, and that was built first: five font sizes from the kit's type scale (`--font-size-xs`, `-m`, `-l`, `-xl`, `-2xl`: 13, 15, 17, 21, 26px), the step picked on a logarithmic scale between the smallest and largest count shown,

```
step = round(4 × ln(count / min) / ln(max / min))       min, max: smallest and largest count shown
```

because on a plain linear scale a learner's skewed counts `1, 1, 2, 3, 20` give steps `0, 0, 0, 0, 4` (the 2 and 3 vanish into the 1s), while the log scale gives `0, 0, 1, 1, 4`; and mapping the count straight to pixels (`count × 4px`) makes one kata a 4px tag and twenty an 80px one. On review the same day the owner decided that colour alone, with every tag the same size, already reads well ("even just colors, with all the same size is already pretty good"), and the sizing was dropped at the owner's request. What that leaves out is small: a 20 next to a 1 no longer *looks* twenty times bigger, but it comes first and says 20. What it gains: a calm, even row whose line height does not jump, no tiny 13px tags on phones, and no scale to explain.

Rejected (besides the sizing above): **ranking** (size by position in the order), which would show `3, 3, 3, 1` in three different sizes for equal counts.

### 3. Colour by category: `--chart-1`, `--chart-2`, `--chart-3`, never on text

The categories take the first three categorical chart colours in their fixed order, `--chart-1` (blue) for languages and tools, `--chart-2` (orange) for topics, `--chart-3` (green) for difficulty, the same tokens the weekly graph uses for its first three kinds, each with its own light and dark step. The dataviz skill's validator, run on exactly these three (light against `#ffffff`, dark against `#161a20`, all pairs), passes every check: worst colour-blind separation ΔE 12.6 (light) and 12.8 (dark), normal-vision ΔE ≥ 19.4. It warns that orange (2.88:1) and green (2.54:1) are below 3:1 on the white surface; the relief it requires is visible labels, and every tag carries its name and count as text.

A tag is a box tinted with its category colour (the colour mixed 14% into the surface) with a 3px bar of the full colour on its left edge. The **text stays in `--color-text`**: orange or green text on white would be unreadable, and the colour belongs to the mark, not the words (dataviz rule "text wears text tokens").

Colour never carries the category alone: languages and tools have their technology icon, topics their `#`, difficulty words (Beginner, Intermediate, Advanced) are their own vocabulary, the accessible text names the category, and a legend under the cloud names the three colours (`■ Languages and tools ■ Topics ■ Difficulty`, only categories that have tags).

Rejected: **coloured text**, contrast (above); **solid fills with white text**, white on the light orange and green fails contrast as well; **a colour per value** (Go blue, Rust orange …): far more than the five validated categorical colours, and the colours would mean nothing.

### 4. The count is shown inline, small and muted

Each tag reads `Go 3`, the `3` in `--font-size-xs` and `--color-text-muted`. With every tag the same size, the count is the only visible measure, so it must always be there. Rejected: **count only on hover or focus**: touch screens have no hover, and the number is the point of the section.

### 5. Accessible text: "Go, language, 3 katas"

The visible content (icon, `#`, label, count) is `aria-hidden`, and a visually hidden span next to it reads `<label>, <kind>, <count> kata(s)`: "Go, language, 3 katas", "Docker, tool, 1 kata", "concurrency, topic, 2 katas", "Intermediate, difficulty, 3 katas". A tag may name its own kind (`tool`) when it differs from the category's (`language`); that is why the component lets a tag override it. The link's accessible name is that text.

Rejected: **`aria-label` on the tag**: fine on a link, but a tag without a link is a plain `<span>`, where `aria-label` is not allowed and screen readers ignore it; one mechanism for both is simpler. **The raw visible text** ("Go 3", "# concurrency 2"): it neither names the category nor says what 3 counts, and "#" is read out as "number sign".

### 6. Tags link to the filtered catalogue

Each tag links to `/katas` with the filter of its value: `?language=go`, `?tool=docker`, `?topic=concurrency`, `?difficulty=intermediate`, the query parameters the catalogue already reads (`frontend/projects/www/src/app/pages/katas/katas.ts`). The natural next step after "I did a lot of Go" is "show me more Go". The component takes a router link and query parameters per tag and renders a `<span>` when a tag has none.

Rejected: **no links**, it would leave the cloud a dead end for no gain.

### 7. Difficulties with zero katas are left out

The api always sends three difficulty counts; a tag "Advanced 0" would take a place in the cloud to say nothing was done. Only non-zero difficulties become tags. The empty state now asks whether there is any tag at all, instead of only languages, tools and topics: a passed kata without languages and topics still shows its difficulty.

### 8. A shared kit component

`kt-tag-cloud` lives in `frontend/projects/shared/src/kit/data/tag-cloud.ts` next to `kt-stacked-bars` and `kt-heatmap`, and follows their input style: categories like `kt-stacked-bars`'s series (`{ key, label, kind?, color? }`, colour defaulting to `var(--chart-N)` by position), tags as `{ category, label, count, tech?, prefix?, kind?, link?, query? }`, and a `unit` noun (`kata`) for the accessible text. `/_kit` shows an example with static data. Rejected: building it inside the dashboard page, the profile is expected to reuse it.

## Risks / Trade-offs

- **Dark mode, green next to blue for tritanopia** (validator, all pairs: ΔE 3.9, they are not neighbours in the categorical order): mitigated by the icon, `#` and difficulty words described in Decision 3.
- **Many values**: a learner with fifty topics gets a long cloud. It wraps and the section grows; no truncation now. A later change can cap it ("and 30 more") if real data shows the need.
