## MODIFIED Requirements

### Requirement: List paging
Every list in `www` that pages its entries SHALL show one page at a time, requested with `offset` and `limit`, under a footer stating the range shown and the total ("Showing 11–20 of 189"), 10 entries per page, and page controls: previous page and next page, and between them three positions holding the page before the current one, the current page and the page after it, a position without such a page staying empty, so that the controls do not depend on the page or the number of pages. The current page SHALL be marked as current to assistive technology; previous SHALL be disabled on the first page and next on the last. Every page control SHALL have an accessible name, and the controls SHALL form a navigation region named "Pagination". A list with a filter bar SHALL repeat the page controls, without the range text, at the right end of the filter bar, on the filters' last row while it has room and otherwise at the right end of a row of their own, set apart from the filters by a gap and a divider, as a navigation region named "Pagination, top". The page SHALL be kept in the page URL as `page`, the first page omitted; a `size` of 5, 10 or 20 in the URL SHALL set the entries per page, so that reloading, returning to or linking to the page shows the same entries; an invalid `page` or `size` SHALL mean the default and a `page` beyond the last page SHALL show the last page. Changing the query text, a filter, a choice or the order SHALL show the first page. Moving to another page SHALL add a history entry, bring the top of the list into view, move focus to the list and announce the page and the number of pages to assistive technology. Neither the page controls nor the range text SHALL change their width or position when the page or the counts change, as long as each has at most three digits. In a list too narrow for them the page controls SHALL shrink to previous page, the page out of the number of pages, and next page, without horizontal scrolling. A live refresh SHALL refetch the page shown. Previews of a few entries that link to a full list SHALL NOT page.

#### Scenario: The pages next to the current one
- **WHEN** a list of 189 entries shows page 10 at 10 per page
- **THEN** the footer reads "Showing 91–100 of 189" and the page controls show 9, 10 marked current and 11 between previous and next

#### Scenario: First and last page keep their width
- **WHEN** a list of 2 pages shows page 1, then page 2
- **THEN** the page controls show an empty position, 1 marked current and 2, then 1, 2 marked current and an empty position, as wide as on page 10 of 19

#### Scenario: Stable width
- **WHEN** a visitor moves from page 1 to 2, 9, 10, 99 and 100 of a list of 1500 entries at 10 per page
- **THEN** the previous and next controls and each page position stay in place

#### Scenario: Page controls in the filter bar
- **WHEN** `bob` opens `/katas/attempts` with 23 attempts
- **THEN** the filter bar ends, after a divider, with previous, an empty position, 1 marked current, 2 and next, and the footer shows the same controls after "Showing 1–10 of 23"; there is no choice of entries per page

#### Scenario: Page controls on a row of their own
- **WHEN** the filters of a list fill the filter bar's last row
- **THEN** the page controls wrap to a row of their own and end at its right edge

#### Scenario: Page beyond the last
- **WHEN** `bob` has 23 attempts and opens `/katas/attempts?page=9`
- **THEN** the page shows attempts 21 to 23 and the address becomes `/katas/attempts?page=3`

#### Scenario: Focus after a page change
- **WHEN** a keyboard user activates "Page 3" in the footer of a list of 19 pages
- **THEN** the top of the list is scrolled into view, focus moves to the list and "Page 3 of 19" is announced

#### Scenario: Narrow list
- **WHEN** a list on page 3 of 19 is shown at a viewport 390 px wide
- **THEN** the footer shows "Previous page", "3 / 19", "Next page" and the page size choice, and the page does not scroll horizontally

#### Scenario: Old address
- **WHEN** a visitor opens `/katas?n=40`
- **THEN** the first page is shown
