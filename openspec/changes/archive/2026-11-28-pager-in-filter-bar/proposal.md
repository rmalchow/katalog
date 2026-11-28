## Why

After `numbered-paging` and `pager-prev-next`, every paged list has its page controls only in the footer,
next to a "Per page 5 / 10 / 20" choice. Looking at it on the dev stack (2026-11-28) the owner asked to
"repeat the pagination on the right side of the filter bar, and lose the page size; make sure there is a
clear gap between the filters and the pagination". On a long page the footer is far away; the filter bar is
where people already are when they look for something.

Before, `/katas`:

```
[ search ……………………………………………………………… ]
[Language] [Tool] [Topic] [Difficulty] [Max minutes] [Owner]
[Newest|Title|Popular|Most starred]
… rows …
Showing 1–10 of 189                 Per page [5|10|20]  [<] [ ] [1] [2] [>]
```

After:

```
[ search ……………………………………………………………… ]
[Language] [Tool] [Topic] [Difficulty] [Max minutes] [Owner]
[Newest|Title|Popular|Most starred]          ✕ Clear  │  [<] [ ] [1] [2] [>]
… rows …
Showing 1–10 of 189                                     [<] [ ] [1] [2] [>]
```

## What Changes

- The pager gets a `top` variant (`<kt-pager top …>`): only the page controls, no range text, no live
  announcement (the footer copy announces), its own landmark name "Pagination, top".
- Every list with a filter bar places that copy at the end of the bar; `kt-filter-bar` orders it after
  "Clear" and sets it apart with a left margin, padding and a 1px divider. On phones it is the compact
  `[<] 1 / 19 [>]`.
- The page-size choice is removed from the pager. Lists show 10 per page; a `size` of 5/10/20 in the URL
  still works (links keep working), but a size remembered in the browser is no longer reapplied.
- Spec: `web-app` "List paging" modified.

## Impact

- `shared/src/kit/data/pager.ts`, `filter-bar.ts`, `shared/src/paging.ts`, `pager.spec.ts`.
- The list pages with a filter bar: `/katas` (All, My katas, My attempts), profile Katas, Workspaces,
  Questionnaires; admin Users and Repositories. Inbox has no filter bar and keeps the footer only.
