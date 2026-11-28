## ADDED Requirements

### Requirement: Kata star control
The Stats card of the kata page SHALL show the kata's number of stars and, to signed-in users, a toggle that stars or unstars the kata, states whether it is pressed, and updates the count from the api's answer. A failed request SHALL leave the toggle and the count as they were and show the error. Signed-out visitors SHALL see the count and a control offering sign-in. The count SHALL refresh with the kata.

#### Scenario: Star from the page
- **WHEN** signed-in `bob` activates "Star" on `/katas/alice/go-worker-pool` showing 12 stars
- **THEN** the api receives `PUT /api/v1/katas/alice/go-worker-pool/star`, the toggle is pressed and the card shows 13

#### Scenario: Unstar
- **WHEN** `bob` activates the pressed toggle
- **THEN** the api receives `DELETE` on the star and the toggle is no longer pressed

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens the kata page
- **THEN** the Stats card shows the number of stars and offers sign-in instead of the toggle

## MODIFIED Requirements

### Requirement: Catalogue paging and order
`/katas` SHALL show 20 results at first and SHALL load the next 20 on request, appending them without repeating a kata already shown. It SHALL show how many results are shown out of the search's total, and SHALL say when further results exist that cannot be loaded. Each result SHALL show its number of stars when it has any. The number of results shown and the browse order SHALL be kept in the page URL, so that reloading or returning to the page shows the same order and number of results; changing the query text, a filter or the order SHALL start again from 20 results. Without query text the page SHALL offer the orders newest, title, popular and stars as one exclusive choice; with query text it SHALL offer no order choice and SHALL request relevance order. Facet suggestions SHALL NOT depend on the order or the number of results shown.

#### Scenario: First page
- **WHEN** a visitor opens `/katas?language=go` and 61 katas list `go`
- **THEN** the page requests `/api/v1/search/katas` with `language=go` and `limit=20`, lists 20 katas and shows "Showing 20 of 61" with a control to load more

#### Scenario: Loading more
- **WHEN** the visitor asks for more on that page
- **THEN** the page requests `offset=20&limit=20`, lists 40 katas and its URL becomes `/katas?language=go&n=40`

#### Scenario: Returning to the page
- **WHEN** a visitor opens `/katas?language=go&n=120`
- **THEN** the page lists the first 120 katas, fetched in requests of at most 50

#### Scenario: Order without text
- **WHEN** a visitor on `/katas` chooses the title order
- **THEN** the page navigates to `/katas?sort=title` and requests `sort=title`

#### Scenario: Most starred
- **WHEN** a visitor on `/katas` chooses the stars order
- **THEN** the page navigates to `/katas?sort=stars`, requests `sort=stars` and shows each result's number of stars

#### Scenario: No order with text
- **WHEN** a visitor opens `/katas?q=channels&sort=title`
- **THEN** no order choice is shown and the search request carries `q=channels` without `sort`

#### Scenario: Filter change starts over
- **WHEN** a visitor on `/katas?language=go&n=60` adds the topic `concurrency`
- **THEN** the page navigates to `/katas?language=go&topic=concurrency` and lists at most 20 katas

#### Scenario: Results beyond reach
- **WHEN** a search's `nextOffset` is `null` while fewer than its `total` results are shown
- **THEN** the page offers no control to load more and asks the visitor to narrow the search

#### Scenario: Suggestions ignore paging
- **WHEN** a visitor on `/katas?sort=popular&n=40` types `g` into the language filter
- **THEN** the facet request carries neither `sort`, `n` nor `offset`
