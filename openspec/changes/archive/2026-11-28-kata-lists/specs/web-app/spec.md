## ADDED Requirements

### Requirement: Katas page
`/katas`, `/katas/mine` and `/katas/attempts` SHALL be the tabs All, My katas and My attempts of one page headed "Katas". `/attempts` SHALL redirect to `/katas/attempts` keeping its query parameters. Signed-in users SHALL see the tabs as one row of links with the current tab marked; signed-out visitors SHALL see `/katas` without tabs. Switching tabs SHALL keep the heading and the tabs in place. Every tab SHALL request its entries in pages of 10 with an explicit `limit`, SHALL show 10 entries at first and append the next 10 on request without repeating an entry, and SHALL show how many entries are shown and, when the api reports a total, out of how many. Every tab SHALL keep the number of entries shown beyond the first 10 in the page URL as `n`, a multiple of 10 from 20, and SHALL show that many entries when opened with it and 10 for any other value; changing the tab's filter or order SHALL start again from 10 entries. Every tab SHALL refresh the entries it shows as the Live updates requirement defines, keeping entries loaded on request; the All tab SHALL refresh on `kata.version.published`, `attempt.updated` and `review.posted` that concern a shown kata.

#### Scenario: Tabs
- **WHEN** `bob` opens `/katas/mine`
- **THEN** the page is headed "Katas", shows the links All to `/katas`, My katas to `/katas/mine` and My attempts to `/katas/attempts` in one row, and marks My katas as current

#### Scenario: Switching tabs
- **WHEN** `bob` on `/katas` activates the My attempts tab
- **THEN** the address becomes `/katas/attempts` and the heading and tabs stay in place while the list changes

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

### Requirement: Kata rows
Every list of katas in `www` SHALL show each kata as one row holding: the title, or the name when the title is empty, linking to the kata page; the owner's avatar and `@handle`, linking to the owner's profile except for platform katas, and omitted on a list of one owner's katas shown under that owner's name; the latest version and how long ago it was published, or a draft marker; the summary, clamped to two lines; and, each when present, the languages and tools with their technology icons, the topics, the difficulty and the estimated minutes; and, for published katas, the number of stars and of attempts started and passed. Every list of attempts in `www` SHALL show each attempt as one row holding the same parts of its kata as of the attempted version, except the version line and the counts, linking to the attempt page, together with the attempt's version, status, progress and last activity. A row SHALL take everything it shows from the list's answer, without a request per row. A count shown with a symbol SHALL have a text alternative naming it. On narrow viewports a row SHALL wrap its parts onto further lines and the page SHALL NOT scroll horizontally.

#### Scenario: Catalogue row
- **WHEN** the catalogue lists `alice/go-worker-pool` titled `Worker pool with channels`, version `v1.2.0` published three days ago, language `go`, topic `concurrency`, difficulty `intermediate`, 45 minutes, 12 stars, 47 attempts started and 19 passed
- **THEN** its row shows the title linking to `/katas/alice/go-worker-pool`, `@alice` with her avatar linking to `/alice`, "v1.2.0 · published 3 days ago", the summary, Go with its icon, `#concurrency`, intermediate, 45 min, and 12 stars, 47 started and 19 passed

#### Scenario: Untitled kata
- **WHEN** a listed kata has the name `rust-lifetimes` and an empty title
- **THEN** its row is titled `rust-lifetimes`

#### Scenario: Platform kata
- **WHEN** the catalogue lists `katalog/go-worker-pool`
- **THEN** its row shows `@katalog` without a link

#### Scenario: Attempt row
- **WHEN** `bob` lists his open attempt at `v1.1.0` of `alice/go-worker-pool` with 2 of 5 objectives met
- **THEN** its row shows the kata's title, `@alice`, summary, Go, `#concurrency` and intermediate, links to the attempt page, and shows `v1.1.0`, its status, a progress of 2 of 5 and its last activity

#### Scenario: Profile list
- **WHEN** a visitor opens `/alice`
- **THEN** her katas are listed as kata rows without the owner

#### Scenario: No request per row
- **WHEN** `alice` opens `/katas/mine` listing 10 published katas
- **THEN** the page makes no request to `/api/v1/katas/{owner}/{name}/attempts` and shows each kata's counts

#### Scenario: Phone width
- **WHEN** `bob` opens `/katas` at a viewport 390 px wide
- **THEN** each row shows its title, owner, version line, summary, badges and counts on successive lines and the page does not scroll horizontally

## MODIFIED Requirements

### Requirement: Catalogue paging and order
`/katas` SHALL show 10 results at first and SHALL load the next 10 on request, appending them without repeating a kata already shown. It SHALL show how many results are shown out of the search's total, and SHALL say when further results exist that cannot be loaded. The number of results shown and the browse order SHALL be kept in the page URL, so that reloading or returning to the page shows the same order and number of results; changing the query text, a filter or the order SHALL start again from 10 results. Without query text the page SHALL offer the orders newest, title, popular and stars as one exclusive choice; with query text it SHALL offer no order choice and SHALL request relevance order. Facet suggestions SHALL NOT depend on the order or the number of results shown.

#### Scenario: First page
- **WHEN** a visitor opens `/katas?language=go` and 61 katas list `go`
- **THEN** the page requests `/api/v1/search/katas` with `language=go` and `limit=10`, lists 10 katas and shows "Showing 10 of 61" with a control to load more

#### Scenario: Loading more
- **WHEN** the visitor asks for more on that page
- **THEN** the page requests `offset=10&limit=10`, lists 20 katas and its URL becomes `/katas?language=go&n=20`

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
- **THEN** the page navigates to `/katas?language=go&topic=concurrency` and lists at most 10 katas

#### Scenario: Results beyond reach
- **WHEN** a search's `nextOffset` is `null` while fewer than its `total` results are shown
- **THEN** the page offers no control to load more and asks the visitor to narrow the search

#### Scenario: Suggestions ignore paging
- **WHEN** a visitor on `/katas?sort=popular&n=40` types `g` into the language filter
- **THEN** the facet request carries neither `sort`, `n` nor `offset`

### Requirement: Attempts page
`/katas/attempts` SHALL list, as the My attempts tab of the Katas page, the signed-in user's attempts from `GET /api/v1/attempts`, most recent activity first, as attempt rows, and SHALL offer a filter for all, open or completed attempts that is kept in the page URL. The list SHALL refresh on `attempt.updated`, `submission.created` and `review.posted`, keeping the filter and the attempts loaded on request.

#### Scenario: Completed filter
- **WHEN** `bob` opens `/katas/attempts?state=completed`
- **THEN** the page requests `/api/v1/attempts?state=completed&limit=10` and lists the returned attempts

#### Scenario: Filter starts over
- **WHEN** `bob` on `/katas/attempts?n=30` chooses the open filter
- **THEN** the address becomes `/katas/attempts?state=open` and at most 10 attempts are listed

#### Scenario: No attempts
- **WHEN** the user has no attempts
- **THEN** the page links to `/katas`

#### Scenario: Status changes live
- **WHEN** `bob` has `/katas/attempts?state=open` open and a review marks one of the listed attempts passed
- **THEN** the page requests `/api/v1/attempts?state=open` again and the attempt leaves the list

### Requirement: Own katas page
`/katas/mine` SHALL list, as the My katas tab of the Katas page, the signed-in user's katas including drafts and private katas from `GET /api/v1/katas` with the user as owner, newest first, as kata rows that also mark drafts and private katas and show the number of open review requests when there are any, linking to the kata's reviews tab. Each row's counts SHALL come from the listing. The list SHALL refresh on `kata.version.published`, and on `attempt.updated`, `submission.created`, `review.posted`, `review.requested` and `review.request.withdrawn` at a listed kata, without dropping katas loaded on request. Without katas the page SHALL say so and show the command that creates one.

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
- **THEN** the page requests `/api/v1/katas` with `owner=alice` and `limit=10`, lists 10 katas and offers "Load more"

### Requirement: Dashboard
`/dashboard` SHALL show the signed-in user's own activity from `GET /api/v1/me/activity`, requested for the browser's time zone: a heatmap with one cell per day of the activity window in week columns starting on Monday, shaded in five levels by the day's total activity, whose cells reveal the day and its count per kind on pointer hover and on keyboard focus, and which is operable with a single tab stop and the arrow keys; headline numbers for katas passed, open attempts, submissions, the current and longest streak and the estimated practice time, plus kata versions published and reviews posted when either is non-zero; a graph of the last 12 weeks with one bar per week stacked by kind; and the languages and tools of passed katas with their technology icons and counts, their topics and the mix of difficulties. Each chart SHALL have a text alternative. The page SHALL also show the three most recently active open attempts as attempt rows, linking to the attempt and to `/katas/attempts`. The activity and the open attempts SHALL load and fail independently and SHALL offer a next action when empty, and both SHALL refresh on `attempt.updated`, `submission.created`, `review.posted` and `kata.version.published`. Nothing of the dashboard SHALL appear on the public profile.

#### Scenario: Busy day
- **WHEN** `bob` submitted twice and passed one kata on 2026-11-25 and hovers or focuses that day's cell
- **THEN** it shows "2026-11-25", "2 submitted" and "1 passed" and is shaded darker than a day with one activity

#### Scenario: Keyboard through the heatmap
- **WHEN** the heatmap's focused cell is 2026-11-18 and the user presses the right arrow key
- **THEN** focus moves to 2026-11-25, the same weekday one week later, without a second tab stop

#### Scenario: Weekly graph
- **WHEN** `alice` published two versions and started one attempt in the current week
- **THEN** the current week's bar stacks 1 started and 2 published, and its text alternative says so

#### Scenario: Languages covered
- **WHEN** `bob` has passed two Go katas and one TypeScript kata
- **THEN** the dashboard shows Go 2 and TypeScript 1 with their icons

#### Scenario: Continue strip
- **WHEN** `bob` has five open attempts
- **THEN** the dashboard lists the three with the most recent activity as attempt rows and links to `/katas/attempts`

#### Scenario: New learner
- **WHEN** `carol` has no activity and no attempts
- **THEN** the heatmap shows empty cells, the languages section and the Continue strip link to `/katas`

#### Scenario: Section failure
- **WHEN** the activity request fails and the attempts request succeeds
- **THEN** the open attempts are shown and only the activity sections show an error

#### Scenario: Agent submits
- **WHEN** `bob` has the dashboard open and his agent submits an attempt
- **THEN** today's cell, the submissions number and the current week's bar increase without a reload

#### Scenario: Viewer's time zone
- **WHEN** `bob`'s browser is set to `Europe/Berlin`
- **THEN** the dashboard requests `/api/v1/me/activity?tz=Europe%2FBerlin`
