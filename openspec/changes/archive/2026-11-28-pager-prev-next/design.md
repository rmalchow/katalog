## Context

`pagerSlots(page, pages)` in `shared/src/kit/data/pager.ts` returned seven slots (see the archived
`numbered-paging` design, Decision 1). The template renders each slot as a fixed-width button, an empty
hidden placeholder, or a gap.

## Decision

`pagerSlots` returns exactly three slots: `[prev | empty, current, next | empty]`. `PAGER_SLOTS` becomes 3.
The template is unchanged; it simply never receives a `gap` slot any more (the type keeps `gap` to avoid
touching the template).

Worked example, 189 entries at 10 per page (19 pages):

| page | slots              |
|------|--------------------|
| 1    | `· [1] 2`          |
| 2    | `1 [2] 3`          |
| 10   | `9 [10] 11`        |
| 19   | `18 [19] ·`        |

Width stays constant because every slot is a fixed-width box sized for three digits, filled or empty.

## Rejected

- **Keep first/last with a gap** (`[1] … [9] [10] [11] … [19]`): what `numbered-paging` built; the owner
  found it cluttered.
- **Only arrows and "3 / 19" everywhere**: loses the clickable neighbours the owner asked to keep; that form
  stays the narrow-list fallback.
