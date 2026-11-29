## ADDED Requirements

### Requirement: Breadcrumbs of personal pages
A page that shows something a user owns below their profile SHALL carry a breadcrumb that starts with `@` and the user's handle, linking to the profile, and follows what contains what: profile, workspace, attempt, questionnaire. A workspace SHALL appear as `Workspaces` followed by its name; an attempt as the kata's name followed by the attempt page's heading, below its workspace when it has one and the viewer is its learner, otherwise below `Attempts`; a questionnaire as its title, below its attempt or its workspace, otherwise below `Questionnaires`. A crumb SHALL link to its page only when the viewer may open that page, and the last crumb, the page itself, SHALL NOT be a link. The breadcrumb row SHALL stay one line, shortening crumbs rather than scrolling the page sideways.

#### Scenario: Attempt in a workspace
- **WHEN** `bob` opens his attempt at `katalog/go-worker-pool` that is linked to his workspace `go-practice`
- **THEN** the breadcrumb reads `@bob / Workspaces / go-practice / go-worker-pool / Your attempt`, linking to `/bob`, `/bob/workspaces`, `/bob/workspaces/<id>` and `/katas/katalog/go-worker-pool`

#### Scenario: Attempt without a workspace
- **WHEN** `bob` opens his attempt at `katalog/go-worker-pool` that has no workspace
- **THEN** the breadcrumb reads `@bob / Attempts / go-worker-pool / Your attempt`, with `Attempts` linking to `/bob/attempts`

#### Scenario: Someone else's attempt
- **WHEN** `alice`, the kata's owner, opens that attempt of `bob`'s, linked to his workspace or not
- **THEN** the breadcrumb reads `@bob / Attempts / go-worker-pool / Attempt by @bob`, with `Attempts` not a link and no workspace named

#### Scenario: Private kata
- **WHEN** `bob` opens his attempt at a kata its author has made private
- **THEN** the kata's crumb is not a link

#### Scenario: Questionnaire of an attempt
- **WHEN** `bob` opens the kata quiz `Prediction` of that attempt in `go-practice`
- **THEN** the breadcrumb reads `@bob / Workspaces / go-practice / go-worker-pool / Your attempt / Prediction`, with `Your attempt` linking to the attempt page

#### Scenario: Questionnaire of a workspace
- **WHEN** `bob` opens the questionnaire `Go maps: where am I?` linked to his workspace `go-practice`
- **THEN** the breadcrumb reads `@bob / Workspaces / go-practice / Go maps: where am I?`

#### Scenario: Questionnaire of a kata or of nothing
- **WHEN** `bob` opens a questionnaire `Reflection` linked to a kata, or to nothing
- **THEN** the breadcrumb reads `@bob / Questionnaires / Reflection`, with `Questionnaires` linking to `/bob/questionnaires`

#### Scenario: Workspace pages
- **WHEN** `bob` opens `/bob/workspaces/<id>` of `go-practice`, then `/bob/workspaces/new`
- **THEN** the breadcrumb reads `@bob / Workspaces / go-practice`, then `@bob / Workspaces / New workspace`

#### Scenario: Long trail on a phone
- **WHEN** `bob` opens that kata quiz at a viewport 390 px wide
- **THEN** the breadcrumb is one line and the page does not scroll horizontally

## MODIFIED Requirements

### Requirement: Profile page
`/<handle>` SHALL show the profile the api returns for that handle as one page with a header and a row of link tabs forming the page header band, the header kept in place when switching tabs. The breadcrumb SHALL read `Profiles`, as plain text, then `@` and the handle, on every tab's address including the user's own; a page below a tab SHALL carry the breadcrumb the Breadcrumbs of personal pages requirement defines. The header SHALL show the avatar, the display name, the handle and, below them, a line with the tagline as plain text, never interpreted as Markdown or HTML, followed by `|` and `Joined` with the join date as abbreviated month and year; without a tagline the line SHALL show only `Joined` and the date. Everyone who may see the profile SHALL be offered the tabs Overview at `/<handle>` and Katas at `/<handle>/katas`. Overview SHALL show the profile's stats, its owner's three newest katas the api lists, and a link to the Katas tab. Katas SHALL list, inside a section card, the katas the api lists for that owner as kata rows without the owner, marking drafts and private katas, paged as the List paging requirement defines. It SHALL offer the query text, filters and orders of the Own katas page, with suggestions requested from `GET /api/v1/katas/facets` with that owner and the tab's other active filters including the query text, kept in the tab's address with the default order omitted; with active query text or filters and no katas it SHALL say that no katas match and offer to clear them. A handle the api does not return, or that is not a valid handle, and any address below `/<handle>` that is not one of its tabs, SHALL show the not-found page. A handle written with other letter case than the profile's handle SHALL be replaced in the address by the profile's handle without a history entry. Fixed application paths SHALL take precedence over handles.

#### Scenario: Visible profile
- **WHEN** a visitor opens `/alice` and the api returns her profile
- **THEN** the page shows her avatar, display name, handle and tagline line, the tabs Overview and Katas with Overview current, her stats and her three newest katas

#### Scenario: Tagline and join date
- **WHEN** the api returns tagline `I like trains` and join date 2019-12-03 for `/alice`
- **THEN** the line under her name reads `I like trains | Joined Dec 2019`

#### Scenario: No tagline
- **WHEN** the api returns an empty tagline for `/bob`
- **THEN** the line under his name reads `Joined` and the month and year only, without `|`

#### Scenario: Markup in tagline
- **WHEN** the tagline is `<b>hi</b> **x**`
- **THEN** the page shows that text literally

#### Scenario: Stats
- **WHEN** the api returns `alice`'s profile with stats `katas` 3, `stars` 41 and `attemptsStarted` 120
- **THEN** the Overview shows 3 katas, 41 stars and 120 attempts

#### Scenario: Katas tab
- **WHEN** a visitor opens `/alice/katas` and `alice` has 12 published katas
- **THEN** the page requests `/api/v1/katas` with `owner=alice`, `offset=0` and `limit=10`, lists 10 kata rows without the owner inside a section card with "Showing 1–10 of 12" and the pages 1 and 2, and activating page 2 changes the address to `/alice/katas?page=2`

#### Scenario: Filtered Katas tab
- **WHEN** `bob` opens `/alice/katas?q=pool&language=go&sort=title` and types `r` into the language filter
- **THEN** the page requests `/api/v1/katas` with `owner=alice`, `q=pool`, `language=go` and `sort=title`, shows the search box with `pool`, the Language chip `go` and the title order chosen, and requests `/api/v1/katas/facets` with `field=language`, `term=r`, `owner=alice` and `q=pool`

#### Scenario: Own drafts filtered
- **WHEN** `alice` owns the draft `rust-lifetimes` and opens `/alice/katas?q=lifetimes`
- **THEN** `rust-lifetimes` is listed and marked as a draft

#### Scenario: No katas match on the profile
- **WHEN** a visitor opens `/alice/katas?language=cobol` and none of her katas lists `cobol`
- **THEN** the tab says that no katas match and offers to clear the filters, which navigates to `/alice/katas`

#### Scenario: Another user's profile
- **WHEN** `bob` opens `/alice`
- **THEN** only the tabs Overview and Katas are shown

#### Scenario: Letter case
- **WHEN** a visitor opens `/Alice/katas`
- **THEN** the address becomes `/alice/katas`

#### Scenario: Hidden profile
- **WHEN** the api answers 404 for `/carol`
- **THEN** the not-found page is shown, also for `/carol/katas`

#### Scenario: Unknown tab
- **WHEN** a visitor opens `/alice/stars`
- **THEN** the not-found page is shown

#### Scenario: Fixed path
- **WHEN** a visitor opens `/katas`
- **THEN** the catalogue is shown, not a profile

#### Scenario: Profile breadcrumb
- **WHEN** `bob` opens `/alice/katas`, and then `/bob/settings`
- **THEN** the breadcrumb reads `Profiles / @alice`, and then `Profiles / @bob`, and `Profiles` is not a link

### Requirement: Questionnaires tab
The Questionnaires tab of the own profile, at `/<handle>/questionnaires`, SHALL list the user's questionnaires inside a section card, newest first, each with title, status, creating client (or "you"), number of questions, creation date or time left while open, and linked attempt, kata or workspace, linking to its page; with a choice of open, submitted or all questionnaires kept in the tab's address, all by default; paged as the List paging requirement defines; and refreshing on `questionnaire.*` events, keeping the choice and the page. Without questionnaires the tab SHALL say that the user's agent creates them when it asks several questions at once.

#### Scenario: Submitted filter
- **WHEN** `bob` opens `/bob/questionnaires?status=submitted`
- **THEN** the page requests `/api/v1/questionnaires` with `status=submitted` and `limit=10` and lists the returned questionnaires with Submitted chosen

#### Scenario: Arrives live
- **WHEN** `bob` has `/bob/questionnaires` open and his agent creates a questionnaire
- **THEN** it appears at the top of the list as open without a reload

#### Scenario: None yet
- **WHEN** `carol` has never had a questionnaire and opens `/carol/questionnaires`
- **THEN** the tab says that her agent creates questionnaires when it asks several questions at once
