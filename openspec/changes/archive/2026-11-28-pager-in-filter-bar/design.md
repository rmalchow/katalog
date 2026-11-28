## Decisions

1. **A variant, not a second component.** `kt-pager` takes `top` (boolean attribute). The template skips the
   range and the aria-live announcer when `top` is set and names its `<nav>` "Pagination, top", so screen
   readers meet two distinguishable landmarks rather than two identical "Pagination" regions. Both copies emit
   `pageChange` to the same `PagedList.goTo`, so they can't disagree.
2. **Placement by CSS order.** `kt-filter-bar` renders its projected content and then its own "Clear"
   button. The page puts `<kt-pager top>` last in the projected content; the bar's styles give Clear `order: 1`
   and the pager `order: 2`, so the row ends `… ✕ Clear │ pager`. Clear keeps `margin-left: auto`, which pushes
   both to the right edge; the pager adds `margin-left` + `padding-left` (`--space-4` each) and a
   `--color-border` divider — the "clear gap" the owner asked for.
3. **No page size.** The choice goes; 10 is the size. `size` in the URL stays honoured (existing links, tests);
   the localStorage value `katalog.pageSize.<list>` is no longer read, so someone who picked 20 earlier gets 10
   again, as they now have no way to change it back.

## Rejected

- **Pager only in the filter bar:** long lists still need it at the bottom.
- **Keeping the size choice in the footer:** the owner asked to lose it.
