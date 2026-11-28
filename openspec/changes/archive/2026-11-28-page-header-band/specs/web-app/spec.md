## ADDED Requirements

### Requirement: Page header band
Every page of the applications that shows a page heading, except the home page and the sign-in, sign-up and email link pages, SHALL head its content with a band: a breadcrumb row of one line, shown also when the page has no breadcrumb, then the heading with its picture, the line under it and the page's controls, then the page's row of tabs where it has one. Head and tabs SHALL form one band, closed below the tabs, or below the head on a page without tabs. The band's paddings and borders and the positions of the breadcrumb row, the heading and the row of tabs SHALL be the same on every page, so that none of them moves when navigating between pages whose heading and line under it each fit one line and whose controls fit beside the heading; every picture beside a heading SHALL take the same width, so that the heading starts at the same place on every page that has one. The band SHALL be neutral, without an accent colour or tint, except where the Kata page layout requirement tints it.

#### Scenario: Kata to profile
- **WHEN** `bob` at a viewport 1440 px wide opens `/katas/smoke/python-lemonade-stand`, then `/smoke`, `/smoke/katas`, `/katas` and `/bob/settings`
- **THEN** the breadcrumb row, the heading and the row of tabs start at the same position on each page, and only the kata page's band is tinted

#### Scenario: Phone
- **WHEN** `bob` at a viewport 390 px wide opens the same pages
- **THEN** the breadcrumb row and the heading start at the same position on each page, and the rows of tabs of the four pages other than the kata page at the same height

#### Scenario: Page without tabs
- **WHEN** a visitor opens `/katas` signed out
- **THEN** the head is a closed band with an empty breadcrumb row of the same height as on the kata page

## MODIFIED Requirements

### Requirement: Kata page layout
The kata page SHALL show below its header one row of tabs and a sidebar of cards, for drafts and published katas alike. The header, the tab row and the tab's content SHALL have the width of the application's regular content column. The header and the tab row SHALL form the page header band, tinted in the kata's lead technology (first language, else first tool), with that technology's tile, a strip in its colour, and the current tab underlined in its ink; a kata without a recognised lead technology SHALL get the neutral band. The breadcrumb SHALL read `Katas` linking to `/katas`, then the kata's name; the line under the title SHALL begin with `by` and the owner's handle with `@`, linking to the owner's profile, followed, when a version is selected, by the version, its publication date and its commit. The control starting an attempt SHALL use the warm accent. Where the viewport leaves room for that column and the sidebar beside it, the sidebar SHALL stand to the right of the column, top-aligned with the tab's content; otherwise it SHALL follow the tab's content, its cards in the same order. The column SHALL NOT be narrowed to make room for the sidebar. Each tab SHALL be a link with its own address and SHALL be either versioned, showing content of the version selected in the header, or not versioned. The header SHALL keep the same controls on every tab: the version control SHALL stay in place and SHALL be disabled, with a text saying the tab covers every version, on a tab that is not versioned; the control starting an attempt SHALL stay enabled. The sidebar SHALL be the same on every tab and SHALL show the latest version's data whatever version is selected.

#### Scenario: Tabs of a published kata
- **WHEN** signed-in `bob` opens `/katas/alice/go-worker-pool`
- **THEN** the page shows the tabs Overview, Files and Reviews in one row, with Overview current, and the sidebar

#### Scenario: Wide viewport
- **WHEN** a signed-in user opens the Files tab of `/katas/alice/go-worker-pool` at a viewport 1920 px wide
- **THEN** the tab's content is as wide as the tab row, which has the width of the regular content column, and the Stats and About cards stand to the right of the tab row's end, their top level with the tab's content

#### Scenario: Laptop viewport
- **WHEN** a signed-in user opens the kata page at a viewport 1440 px wide, too narrow for the content column and the sidebar side by side
- **THEN** the tab's content is as wide as the tab row and the sidebar follows it

#### Scenario: Header unchanged between tabs
- **WHEN** a signed-in user switches from Overview to Files
- **THEN** the version control and "Start attempt" keep their place and stay enabled

#### Scenario: Sidebar of a draft
- **WHEN** `alice` opens her draft `alice/rust-lifetimes`, which has no attempts
- **THEN** the sidebar shows the Stats card with zero attempts and the About card with `@alice` and the short URL

#### Scenario: Phone width
- **WHEN** a visitor opens the kata page at a viewport 390 px wide
- **THEN** the tab's content comes first, followed by the Stats card and then the About card, and the page does not scroll horizontally

#### Scenario: Tinted header
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`, whose first language is `go`
- **THEN** the header band is tinted in Go's tint with the Go tile, Overview is underlined in Go's ink and "Start attempt" is in the warm accent

#### Scenario: Breadcrumb and author
- **WHEN** a visitor opens `/katas/smoke/python-lemonade-stand`, whose `v1.0.0` was published 2026-11-28 at commit `152b67b`
- **THEN** the breadcrumb reads `Katas / python-lemonade-stand` with `Katas` linking to `/katas`, and the line under the title reads `by @smoke · v1.0.0 · published 2026-11-28 · commit 152b67b` with `@smoke` linking to `/smoke`

### Requirement: Profile page
`/<handle>` SHALL show the profile the api returns for that handle as one page with a header and a row of link tabs forming the page header band, the header kept in place when switching tabs. The breadcrumb SHALL read `Profiles`, as plain text, then `@` and the handle, on every profile address including the user's own. The header SHALL show the avatar, the display name, the handle and, below them, a line with the tagline as plain text, never interpreted as Markdown or HTML, followed by `|` and `Joined` with the join date as abbreviated month and year; without a tagline the line SHALL show only `Joined` and the date. Everyone who may see the profile SHALL be offered the tabs Overview at `/<handle>` and Katas at `/<handle>/katas`. Overview SHALL show the profile's stats, its owner's three newest katas the api lists, and a link to the Katas tab. Katas SHALL list, inside a section card, the katas the api lists for that owner as kata rows without the owner, marking drafts and private katas, paged as the List paging requirement defines. It SHALL offer the query text, filters and orders of the Own katas page, with suggestions requested from `GET /api/v1/katas/facets` with that owner and the tab's other active filters including the query text, kept in the tab's address with the default order omitted; with active query text or filters and no katas it SHALL say that no katas match and offer to clear them. A handle the api does not return, or that is not a valid handle, and any address below `/<handle>` that is not one of its tabs, SHALL show the not-found page. A handle written with other letter case than the profile's handle SHALL be replaced in the address by the profile's handle without a history entry. Fixed application paths SHALL take precedence over handles.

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
