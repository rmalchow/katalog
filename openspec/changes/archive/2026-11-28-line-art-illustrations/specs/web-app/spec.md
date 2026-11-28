## ADDED Requirements

### Requirement: Illustrations
The shared kit SHALL provide a set of line drawings, each selectable by name, drawn as inline vector graphics in one line colour per theme with a softer secondary colour, one line weight with at most a double weight for emphasis, fills only from existing tint colours and at most one accent colour per drawing, so that each drawing follows the active theme. The drawings SHALL be decorative and hidden from assistive technology, and SHALL NOT be the only carrier of a meaning. The line colour SHALL have a contrast ratio of at least 3:1 against every background a drawing is placed on and every fill colour it uses, in both themes, and the frontend checks SHALL verify these ratios. The empty state SHALL optionally show a drawing above its text. Drawings SHALL be sized so that they do not dominate the page they are on.

#### Scenario: Drawing follows the theme
- **WHEN** a page shows the `empty` drawing and the user switches from the light to the dark theme
- **THEN** the drawing's line changes from `#3b434e` to `#c6ccd5` without a reload

#### Scenario: Decorative
- **WHEN** a screen reader reads an empty list that shows a drawing
- **THEN** it reads only the list's empty text

#### Scenario: Phone width
- **WHEN** the My attempts page of a user without attempts is shown 390 px wide
- **THEN** the empty-state drawing is at most 160 px wide and centred above the text

## MODIFIED Requirements

### Requirement: Component demo page
`www` SHALL serve at `/_kit` a page that shows every shared interface component in each of its states, and every illustration in both themes with the contrast ratios of its line, without calling the api, and SHALL NOT link to it from its navigation.

#### Scenario: Demo page
- **WHEN** a visitor opens `/_kit`
- **THEN** the page shows the shared components and makes no api request beyond those of the application shell

#### Scenario: Illustrations shown
- **WHEN** a visitor opens `/_kit`
- **THEN** each illustration is shown in a light and a dark panel, with the line's contrast ratio on each backdrop of each theme

### Requirement: Dashboard
`/dashboard` SHALL show the signed-in user's own activity from `GET /api/v1/me/activity`, requested for the browser's time zone: a heatmap with one cell per day of the activity window in week columns starting on Monday, shaded in five levels by the day's total activity, whose cells reveal the day and its count per kind on pointer hover and on keyboard focus, and which is operable with a single tab stop and the arrow keys; headline numbers for katas passed, open attempts, submissions, the current and longest streak and the estimated practice time, plus kata versions published and reviews posted when either is non-zero, each headline number as a tile with an accent bar and the current streak in the warm accent with the last seven days, active days marked, named to assistive technology; a graph of the last 12 weeks with one bar per week stacked by kind; and a tag cloud of what the passed katas covered, one tag per language, tool, topic and difficulty with at least one passed kata, coloured by its category (languages and tools, topics, difficulty) with a legend, all tags the same size, showing its number of passed katas, ordered by that number descending, wrapping without scrolling, showing technology icons for languages and tools, naming its value, category and number to assistive technology, and linking to the catalogue filtered by its value. Each chart SHALL have a text alternative. The page SHALL show, above its other sections, a link to the catalogue `/katas`. The page SHALL also show the three most recently active open attempts as attempt rows, linking to the attempt and to `/katas/attempts`. The activity and the open attempts SHALL load and fail independently and SHALL offer a next action when empty, the open attempts with the empty-state illustration, and both SHALL refresh on `attempt.updated`, `submission.created`, `review.posted` and `kata.version.published`. Of the dashboard, only the heatmap and the current and longest streak SHALL appear on the profile, as its shared activity; the other headline numbers, the weekly graph, the coverage of passed katas and the open attempts SHALL NOT appear on any profile.

#### Scenario: Way to the catalogue
- **WHEN** `bob` opens `/dashboard`
- **THEN** a link "Browse katas" to `/katas` is shown before the activity sections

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
- **THEN** the dashboard shows Go 2 and TypeScript 1 with their icons, Go before TypeScript and in the same colour

#### Scenario: Tag names and links
- **WHEN** `bob` has passed three Go katas of intermediate difficulty
- **THEN** the Go tag reads "Go, language, 3 katas" to assistive technology and links to `/katas?language=go`, and the Intermediate tag links to `/katas?difficulty=intermediate` in the difficulty colour

#### Scenario: Continue strip
- **WHEN** `bob` has five open attempts
- **THEN** the dashboard lists the three with the most recent activity as attempt rows and links to `/katas/attempts`

#### Scenario: New learner
- **WHEN** `carol` has no activity and no attempts
- **THEN** the heatmap shows empty cells, the languages section and the Continue strip link to `/katas`, and the Continue strip shows the empty-state illustration

#### Scenario: Section failure
- **WHEN** the activity request fails and the attempts request succeeds
- **THEN** the open attempts are shown and only the activity sections show an error

#### Scenario: Agent submits
- **WHEN** `bob` has the dashboard open and his agent submits an attempt
- **THEN** today's cell, the submissions number and the current week's bar increase without a reload

#### Scenario: Viewer's time zone
- **WHEN** `bob`'s browser is set to `Europe/Berlin`
- **THEN** the dashboard requests `/api/v1/me/activity?tz=Europe%2FBerlin`

#### Scenario: Private parts stay private
- **WHEN** `alice` opens `/bob`, who shares his activity and has passed two Go katas with five open attempts
- **THEN** the profile shows his heatmap and streaks but not the number of katas he passed or of his open attempts, his practice time, the weekly graph, his languages or any of his attempts

#### Scenario: Streak tile
- **WHEN** `bob` was active on 3 of the last 7 days, today included
- **THEN** the streak tile is in the warm accent and its last-seven-days meter reads "Active on 3 of the last 7 days" with today marked

### Requirement: Attempts page
`/katas/attempts` SHALL list, as the My attempts tab of the Katas page, the signed-in user's attempts from `GET /api/v1/attempts` as attempt rows. The page SHALL offer query text and the filters language, tool, topic, difficulty, maximum minutes and owner as the Catalogue and search page does, except that suggestions SHALL be requested from `GET /api/v1/attempts/facets` with the page's other active filters including the query text and the chosen status. It SHALL offer a choice of all, open, needs corrections or completed attempts, and the orders last activity, started and title as one exclusive choice, also with query text, last activity by default. The query text, filters, choice and order SHALL be kept in the page URL, the defaults omitted. The list SHALL refresh on `attempt.updated`, `submission.created` and `review.posted`, keeping the query text, filters, choice, order and the attempts loaded on request. Without attempts the page SHALL say so with the empty-state illustration and link to `/katas`; with active query text, filters or choice and no attempts the page SHALL say that no attempts match.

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
- **THEN** the page shows the empty-state illustration and links to `/katas`

#### Scenario: Nothing matches
- **WHEN** `bob` opens `/katas/attempts?topic=wasm` and none of his attempts lists `wasm`
- **THEN** the page says that no attempts match and offers to clear the filters

#### Scenario: Status changes live
- **WHEN** `bob` has `/katas/attempts?state=open` open and a review marks one of the listed attempts passed
- **THEN** the page requests `/api/v1/attempts?state=open` again and the attempt leaves the list

### Requirement: Own katas page
`/katas/mine` SHALL list, as the My katas tab of the Katas page, the signed-in user's katas including drafts and private katas from `GET /api/v1/katas` with the user as owner, as kata rows that also mark drafts and private katas and show the number of open review requests when there are any, linking to the kata's reviews tab. Each row's counts SHALL come from the listing. The page SHALL offer query text and the filters language, tool, topic, difficulty and maximum minutes as the Catalogue and search page does, except that suggestions SHALL be requested from `GET /api/v1/katas/facets` with the user as owner and the page's other active filters including the query text. It SHALL offer the orders newest, title, popular and stars as one exclusive choice, also with query text, newest by default. The query text, filters and order SHALL be kept in the page URL, the default order omitted. The list SHALL refresh on `kata.version.published`, and on `attempt.updated`, `submission.created`, `review.posted`, `review.requested` and `review.request.withdrawn` at a listed kata, without dropping katas loaded on request. Without katas the page SHALL say so with the empty-state illustration and show the command that creates one; with active query text or filters and no katas it SHALL say that no katas match and offer to clear them.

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

#### Scenario: No katas yet
- **WHEN** `carol` owns no katas and opens `/katas/mine`
- **THEN** the list shows the empty-state illustration above "You have no katas yet." and the page shows `katalog kata init my-kata`

### Requirement: Catalogue and search page
`/katas` SHALL list katas from the search api, passing the query text and the filters language, tool, topic, difficulty, maximum minutes, owner and, for signed-in users only, `forMe`. The search state SHALL be kept in the page URL so that a URL reproduces the results. Every filter except `forMe` SHALL be an autocomplete control: language, tool, topic, difficulty and owner SHALL suggest facet values requested with the page's other active filters, and maximum minutes SHALL suggest fixed presets. Difficulty SHALL accept only its three values and maximum minutes only whole numbers; the other filters SHALL accept free text. An active filter SHALL show its value with a control that removes it. The page SHALL say when semantic search is unavailable. A search without results SHALL say that nothing matches, with the empty-state illustration, and offer to clear the query and filters.

#### Scenario: Linked search
- **WHEN** a visitor opens `/katas?q=channels&language=go`
- **THEN** the page requests `/api/v1/search/katas` with `q=channels` and `language=go` and lists the results

#### Scenario: For me hidden when signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** no option to exclude passed katas is offered

#### Scenario: Semantic search unavailable
- **WHEN** the search answers with `semantic` `unavailable`
- **THEN** the page states that results match words only

#### Scenario: Suggestions with the other filters
- **WHEN** a visitor on `/katas?q=pool&topic=concurrency` types `g` into the language filter
- **THEN** the page requests `/api/v1/search/katas/facets` with `field=language`, `term=g` and `topic=concurrency`, without `q`, and lists the values with their counts

#### Scenario: Choosing a suggestion
- **WHEN** the visitor chooses `go` from those suggestions
- **THEN** the page navigates to `/katas?q=pool&language=go&topic=concurrency`

#### Scenario: Removing a filter
- **WHEN** a visitor on `/katas?language=go&topic=concurrency` removes the language filter
- **THEN** the page navigates to `/katas?topic=concurrency`

#### Scenario: Unaccepted difficulty
- **WHEN** a visitor types `expert` into the difficulty filter and presses Enter
- **THEN** the page does not navigate and the filter shows its previous value

#### Scenario: Search without results
- **WHEN** a visitor opens `/katas?q=zzqx&owner=nobody` and the search returns no katas
- **THEN** the list shows the empty-state illustration above "No matches." and a control that clears the query and filters
