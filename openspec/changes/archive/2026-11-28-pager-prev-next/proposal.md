## Why

`numbered-paging` gave every paged list a pager with seven positions between the arrows: the first page,
the last page, the current page with its neighbours and "…" for gaps, e.g. on page 3 of 19:

```
[<] [1] [2] [3] [4] [5] … [19] [>]
```

Looking at it on the dev stack (2026-11-28), the owner found that too busy: "only previous (or empty on page
one), current (marked as such) and next (empty on last) pages need to be shown". The same list now reads:

```
[<] [2] [3] [4] [>]          page 3 of 19
[<] [ ] [1] [2] [>]          page 1 (no previous page: the position stays empty)
[<] [18] [19] [ ] [>]        page 19 (no next page)
```

Jumping to the first or last page directly is given up on purpose: the lists are 10–20 entries per page and
filtered, so long jumps are rare, and the address (`?page=19`) still links to any page.

## What Changes

- The pager shows three positions between the arrows: previous page, current page (marked current), next
  page. A missing previous or next page leaves its position empty, so the control keeps one width on every
  page — the rule of `numbered-paging` that the controls never move (up to three digits) still holds.
- No gap markers ("…"), no first/last page buttons.
- Spec: `web-app` "List paging" modified (page controls sentence and two scenarios).

## Impact

- `frontend/projects/shared/src/kit/data/pager.ts` (`pagerSlots`, `PAGER_SLOTS = 3`) and its spec.
- No api, CLI or MCP change.
