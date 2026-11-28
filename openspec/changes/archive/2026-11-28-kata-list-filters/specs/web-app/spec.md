## MODIFIED Requirements

### Requirement: Katas page
`/katas`, `/katas/mine` and `/katas/attempts` SHALL be the tabs All, My katas and My attempts of one page headed "Katas". `/attempts` SHALL redirect to `/katas/attempts` keeping its query parameters. Signed-in users SHALL see the tabs as one row of links with the current tab marked; signed-out visitors SHALL see `/katas` without tabs. Switching tabs SHALL keep the heading and the tabs in place. Each tab's link SHALL lead to the tab's address with the query parameters, except `n`, that the tab last had while the page stayed loaded; no tab SHALL take over another tab's query parameters. Every tab SHALL request its entries in pages of 10 with an explicit `limit`, SHALL show 10 entries at first and append the next 10 on request without repeating an entry, and SHALL show how many entries are shown and, when the api reports a total, out of how many. Every tab SHALL keep the number of entries shown beyond the first 10 in the page URL as `n`, a multiple of 10 from 20, and SHALL show that many entries when opened with it and 10 for any other value; changing the tab's query text, filters or order SHALL start again from 10 entries. Every tab SHALL refresh the entries it shows as the Live updates requirement defines, keeping entries loaded on request; the All tab SHALL refresh on `kata.version.published`, `attempt.updated` and `review.posted` that concern a shown kata.

#### Scenario: Tabs
- **WHEN** `bob` opens `/katas/mine`
- **THEN** the page is headed "Katas", shows the links All to `/katas`, My katas to `/katas/mine` and My attempts to `/katas/attempts` in one row, and marks My katas as current

#### Scenario: Switching tabs
- **WHEN** `bob` on `/katas` activates the My attempts tab
- **THEN** the address becomes `/katas/attempts` and the heading and tabs stay in place while the list changes

#### Scenario: Each tab keeps its query
- **WHEN** `bob` on `/katas/attempts?state=needs_corrections&language=go&n=20` activates All, then My attempts
- **THEN** the address becomes `/katas`, then `/katas/attempts?state=needs_corrections&language=go`

#### Scenario: No query taken over
- **WHEN** `bob` on `/katas?language=go` activates My katas for the first time since loading the page
- **THEN** the address becomes `/katas/mine`

#### Scenario: Old attempts address
- **WHEN** `bob` opens `/attempts?state=open`
- **THEN** the address becomes `/katas/attempts?state=open` and his open attempts are listed

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** the catalogue is shown without tabs

#### Scenario: Ten at a time
- **WHEN** `bob` has 23 attempts and opens `/katas/attempts`
- **THEN** the page requests `/api/v1/attempts` with `limit=10`, lists 10 attempts and shows "Showing 10 of 23" with "Load more"

#### Scenario: Load more
- **WHEN** `bob` activates "Load more" on that page
- **THEN** the page requests `offset=10&limit=10`, lists 20 attempts and its address becomes `/katas/attempts?n=20`

#### Scenario: Restored count
- **WHEN** `bob` opens `/katas/attempts?n=20`
- **THEN** the page lists 20 attempts

#### Scenario: Live without losing loaded rows
- **WHEN** `bob` has `/katas/attempts?n=20` open and his agent submits the 15th listed attempt
- **THEN** the page still lists 20 attempts and shows the attempt's new state without a reload

#### Scenario: Catalogue refresh for a shown kata
- **WHEN** `alice` has `/katas` open showing her kata `go-worker-pool` and `bob` starts an attempt at it
- **THEN** the kata's row shows one more attempt started without a reload

### Requirement: Own katas page
`/katas/mine` SHALL list, as the My katas tab of the Katas page, the signed-in user's katas including drafts and private katas from `GET /api/v1/katas` with the user as owner, as kata rows that also mark drafts and private katas and show the number of open review requests when there are any, linking to the kata's reviews tab. Each row's counts SHALL come from the listing. The page SHALL offer query text and the filters language, tool, topic, difficulty and maximum minutes as the Catalogue and search page does, except that suggestions SHALL be requested from `GET /api/v1/katas/facets` with the user as owner and the page's other active filters including the query text. It SHALL offer the orders newest, title, popular and stars as one exclusive choice, also with query text, newest by default. The query text, filters and order SHALL be kept in the page URL, the default order omitted. The list SHALL refresh on `kata.version.published`, and on `attempt.updated`, `submission.created`, `review.posted`, `review.requested` and `review.request.withdrawn` at a listed kata, without dropping katas loaded on request. Without katas the page SHALL say so and show the command that creates one; with active query text or filters and no katas it SHALL say that no katas match and offer to clear them.

#### Scenario: Draft listed
- **WHEN** `alice` owns the published kata `go-worker-pool` and the draft `rust-lifetimes`
- **THEN** `/katas/mine` lists both, marks `rust-lifetimes` as a draft and links each to its kata page

#### Scenario: Private kata marked
- **WHEN** `alice` made `go-worker-pool` private
- **THEN** its row on `/katas/mine` is marked private and still shows its version line and counts

#### Scenario: Open review requests
- **WHEN** `alice/go-worker-pool` has three open review requests
- **THEN** its row shows "3 review requests" linking to `/katas/alice/go-worker-pool/reviews`

#### Scenario: Draft published live
- **WHEN** `alice` has `/katas/mine` open and pushes the tag `v1.0.0` of `rust-lifetimes`
- **THEN** `rust-lifetimes` is shown as published with version `v1.0.0` without a reload

#### Scenario: First page
- **WHEN** `alice` owns 12 katas and opens `/katas/mine`
- **THEN** the page requests `/api/v1/katas` with `owner=alice`, `offset=0` and `limit=10`, lists 10 katas and shows "Showing 10 of 12" with "Load more"

#### Scenario: Linked filters
- **WHEN** `alice` opens `/katas/mine?q=pool&language=go&sort=title`
- **THEN** the page requests `/api/v1/katas` with `owner=alice`, `q=pool`, `language=go` and `sort=title`, shows the search box with `pool`, the Language chip `go` and the title order chosen

#### Scenario: Own suggestions
- **WHEN** `alice` on `/katas/mine?q=pool` types `r` into the language filter
- **THEN** the page requests `/api/v1/katas/facets` with `field=language`, `term=r`, `owner=alice` and `q=pool`, and lists the values with their counts

#### Scenario: Order with text
- **WHEN** `alice` on `/katas/mine?q=pool` chooses the stars order
- **THEN** the page navigates to `/katas/mine?q=pool&sort=stars`

#### Scenario: Nothing matches
- **WHEN** `alice` opens `/katas/mine?language=cobol` and none of her katas lists `cobol`
- **THEN** the page says that no katas match and offers to clear the filters, which navigates to `/katas/mine`

### Requirement: Attempts page
`/katas/attempts` SHALL list, as the My attempts tab of the Katas page, the signed-in user's attempts from `GET /api/v1/attempts` as attempt rows. The page SHALL offer query text and the filters language, tool, topic, difficulty, maximum minutes and owner as the Catalogue and search page does, except that suggestions SHALL be requested from `GET /api/v1/attempts/facets` with the page's other active filters including the query text and the chosen status. It SHALL offer a choice of all, open, needs corrections or completed attempts, and the orders last activity, started and title as one exclusive choice, also with query text, last activity by default. The query text, filters, choice and order SHALL be kept in the page URL, the defaults omitted. The list SHALL refresh on `attempt.updated`, `submission.created` and `review.posted`, keeping the query text, filters, choice, order and the attempts loaded on request. With active query text, filters or choice and no attempts the page SHALL say that no attempts match.

#### Scenario: Completed filter
- **WHEN** `bob` opens `/katas/attempts?state=completed`
- **THEN** the page requests `/api/v1/attempts?state=completed&limit=10` and lists the returned attempts

#### Scenario: Needs corrections
- **WHEN** `bob` opens `/katas/attempts?state=needs_corrections&language=go`
- **THEN** the page requests `/api/v1/attempts` with `status=needs_corrections`, `language=go` and `limit=10`, and marks Needs corrections as chosen

#### Scenario: Filter starts over
- **WHEN** `bob` on `/katas/attempts?n=30` chooses the open filter
- **THEN** the address becomes `/katas/attempts?state=open` and at most 10 attempts are listed

#### Scenario: Order
- **WHEN** `bob` on `/katas/attempts?q=pool` chooses the title order
- **THEN** the page navigates to `/katas/attempts?q=pool&sort=title` and requests `q=pool` and `sort=title`

#### Scenario: Suggestions from own attempts
- **WHEN** `bob` on `/katas/attempts?state=open` types `a` into the owner filter
- **THEN** the page requests `/api/v1/attempts/facets` with `field=owner`, `term=a` and `state=open`, and lists the owners of his open attempts' katas with their counts

#### Scenario: No attempts
- **WHEN** the user has no attempts
- **THEN** the page links to `/katas`

#### Scenario: Nothing matches
- **WHEN** `bob` opens `/katas/attempts?topic=wasm` and none of his attempts lists `wasm`
- **THEN** the page says that no attempts match and offers to clear the filters

#### Scenario: Status changes live
- **WHEN** `bob` has `/katas/attempts?state=open` open and a review marks one of the listed attempts passed
- **THEN** the page requests `/api/v1/attempts?state=open` again and the attempt leaves the list
