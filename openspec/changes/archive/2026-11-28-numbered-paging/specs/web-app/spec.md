## ADDED Requirements

### Requirement: List paging
Every list in `www` that pages its entries SHALL show one page at a time, requested with `offset` and `limit`, under a footer stating the range shown and the total ("Showing 11–20 of 189"), offering 5, 10 or 20 entries per page, 10 by default, and page controls: previous page, next page, the first and the last page, the pages next to the current one and a gap marker for each run of pages left out, in a number of positions that does not depend on the page or the number of pages. The current page SHALL be marked as current to assistive technology; previous SHALL be disabled on the first page and next on the last. Every page control SHALL have an accessible name, and the controls SHALL form a navigation region named "Pagination". The page and the page size SHALL be kept in the page URL as `page` and `size`, the defaults omitted, so that reloading, returning to or linking to the page shows the same entries; an invalid `page` or `size` SHALL mean the default and a `page` beyond the last page SHALL show the last page. A page size chosen SHALL be remembered per list in the browser and used when the URL names none. Changing the page size, the query text, a filter, a choice or the order SHALL show the first page. Moving to another page SHALL add a history entry, bring the top of the list into view, move focus to the list and announce the page and the number of pages to assistive technology. Neither the page controls nor the range text SHALL change their width or position when the page or the counts change, as long as each has at most three digits. In a list too narrow for them the page controls SHALL shrink to previous page, the page out of the number of pages, and next page, without horizontal scrolling. A live refresh SHALL refetch the page shown. Previews of a few entries that link to a full list SHALL NOT page.

#### Scenario: Pages around the current one
- **WHEN** a list of 189 entries shows page 10 at 10 per page
- **THEN** the footer reads "Showing 91–100 of 189" and the page controls show 1, a gap, 9, 10 marked current, 11, a gap and 19

#### Scenario: Few pages keep their width
- **WHEN** a list has 2 pages
- **THEN** the page controls show 1 and 2 and keep the positions of the missing pages empty, so they are as wide as with 19 pages

#### Scenario: Stable width
- **WHEN** a visitor moves from page 1 to 2, 9, 10, 99 and 100 of a list of 1500 entries at 10 per page
- **THEN** the previous and next controls and each page position stay in place

#### Scenario: Page size
- **WHEN** `bob` on `/katas/attempts?page=2` chooses 20 per page
- **THEN** the address becomes `/katas/attempts?size=20`, the page requests `limit=20` without `offset` and lists the first 20 attempts, and opening `/katas/attempts` later in the same browser shows 20 per page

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

## MODIFIED Requirements

### Requirement: Catalogue paging and order
`/katas` SHALL page its results as the List paging requirement defines, offering no page beyond the reach of the search's offset, and SHALL say on its last reachable page when further results exist that cannot be reached. The browse order SHALL be kept in the page URL, so that reloading or returning to the page shows the same order and page; changing the order SHALL show the first page. Without query text the page SHALL offer the orders newest, title, popular and stars as one exclusive choice; with query text it SHALL offer no order choice and SHALL request relevance order. Facet suggestions SHALL NOT depend on the order, the page or the page size.

#### Scenario: First page
- **WHEN** a visitor opens `/katas?language=go` and 61 katas list `go`
- **THEN** the page requests `/api/v1/search/katas` with `language=go` and `limit=10`, lists 10 katas and shows "Showing 1–10 of 61" with the pages 1 to 7, page 1 current

#### Scenario: Next page
- **WHEN** the visitor activates "Next page" on that page
- **THEN** the page requests `offset=10&limit=10`, lists katas 11 to 20 and its URL becomes `/katas?language=go&page=2`

#### Scenario: Returning to the page
- **WHEN** a visitor opens `/katas?language=go&page=3&size=20`
- **THEN** the page requests `offset=40&limit=20` and lists katas 41 to 60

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
- **WHEN** a visitor on `/katas?language=go&page=6` adds the topic `concurrency`
- **THEN** the page navigates to `/katas?language=go&topic=concurrency` and shows the first page

#### Scenario: Results beyond reach
- **WHEN** a search has a `total` of 1234 and the page size is 10
- **THEN** the last page offered is 51, at offset 500, and that page asks the visitor to narrow the search

#### Scenario: Suggestions ignore paging
- **WHEN** a visitor on `/katas?sort=popular&page=4` types `g` into the language filter
- **THEN** the facet request carries neither `sort`, `page`, `size` nor `offset`

### Requirement: Katas page
`/katas`, `/katas/mine` and `/katas/attempts` SHALL be the tabs All, My katas and My attempts of one page headed "Katas". `/attempts` SHALL redirect to `/katas/attempts` keeping its query parameters. Signed-in users SHALL see the tabs as one row of links with the current tab marked; signed-out visitors SHALL see `/katas` without tabs. Switching tabs SHALL keep the heading and the tabs in place. Each tab's link SHALL lead to the tab's address with the query parameters, except `page`, that the tab last had while the page stayed loaded; no tab SHALL take over another tab's query parameters. Every tab SHALL page its entries as the List paging requirement defines, requesting them with an explicit `limit`. Every tab SHALL refresh the entries it shows as the Live updates requirement defines, keeping the page shown; the All tab SHALL refresh on `kata.version.published`, `attempt.updated` and `review.posted` that concern a shown kata.

#### Scenario: Tabs
- **WHEN** `bob` opens `/katas/mine`
- **THEN** the page is headed "Katas", shows the links All to `/katas`, My katas to `/katas/mine` and My attempts to `/katas/attempts` in one row, and marks My katas as current

#### Scenario: Switching tabs
- **WHEN** `bob` on `/katas` activates the My attempts tab
- **THEN** the address becomes `/katas/attempts` and the heading and tabs stay in place while the list changes

#### Scenario: Each tab keeps its query
- **WHEN** `bob` on `/katas/attempts?state=needs_corrections&language=go&page=2` activates All, then My attempts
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
- **THEN** the page requests `/api/v1/attempts` with `limit=10`, lists 10 attempts and shows "Showing 1–10 of 23" with the pages 1, 2 and 3

#### Scenario: Next page
- **WHEN** `bob` activates "Next page" on that page
- **THEN** the page requests `offset=10&limit=10`, lists attempts 11 to 20 and its address becomes `/katas/attempts?page=2`

#### Scenario: Restored page
- **WHEN** `bob` opens `/katas/attempts?page=2`
- **THEN** the page lists attempts 11 to 20 with page 2 current

#### Scenario: Live on a later page
- **WHEN** `bob` has `/katas/attempts?page=2` open and his agent submits the 15th attempt
- **THEN** the page still lists attempts 11 to 20 and shows the attempt's new state without a reload

#### Scenario: Catalogue refresh for a shown kata
- **WHEN** `alice` has `/katas` open showing her kata `go-worker-pool` and `bob` starts an attempt at it
- **THEN** the kata's row shows one more attempt started without a reload

### Requirement: Own katas page
`/katas/mine` SHALL list, as the My katas tab of the Katas page, the signed-in user's katas including drafts and private katas from `GET /api/v1/katas` with the user as owner, as kata rows that also mark drafts and private katas and show the number of open review requests when there are any, linking to the kata's reviews tab. Each row's counts SHALL come from the listing. The page SHALL offer query text and the filters language, tool, topic, difficulty and maximum minutes as the Catalogue and search page does, except that suggestions SHALL be requested from `GET /api/v1/katas/facets` with the user as owner and the page's other active filters including the query text. It SHALL offer the orders newest, title, popular and stars as one exclusive choice, also with query text, newest by default. The query text, filters and order SHALL be kept in the page URL, the default order omitted. The list SHALL refresh on `kata.version.published`, and on `attempt.updated`, `submission.created`, `review.posted`, `review.requested` and `review.request.withdrawn` at a listed kata, keeping the page shown. Without katas the page SHALL say so with the empty-state illustration and show the command that creates one; with active query text or filters and no katas it SHALL say that no katas match and offer to clear them.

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
- **THEN** the page requests `/api/v1/katas` with `owner=alice`, `offset=0` and `limit=10`, lists 10 katas and shows "Showing 1–10 of 12" with the pages 1 and 2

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

### Requirement: Attempts page
`/katas/attempts` SHALL list, as the My attempts tab of the Katas page, the signed-in user's attempts from `GET /api/v1/attempts` as attempt rows. The page SHALL offer query text and the filters language, tool, topic, difficulty, maximum minutes and owner as the Catalogue and search page does, except that suggestions SHALL be requested from `GET /api/v1/attempts/facets` with the page's other active filters including the query text and the chosen status. It SHALL offer a choice of all, open, needs corrections or completed attempts, and the orders last activity, started and title as one exclusive choice, also with query text, last activity by default. The query text, filters, choice and order SHALL be kept in the page URL, the defaults omitted. The list SHALL refresh on `attempt.updated`, `submission.created` and `review.posted`, keeping the query text, filters, choice, order and page. Without attempts the page SHALL say so with the empty-state illustration and link to `/katas`; with active query text, filters or choice and no attempts the page SHALL say that no attempts match.

#### Scenario: Completed filter
- **WHEN** `bob` opens `/katas/attempts?state=completed`
- **THEN** the page requests `/api/v1/attempts?state=completed&limit=10` and lists the returned attempts

#### Scenario: Needs corrections
- **WHEN** `bob` opens `/katas/attempts?state=needs_corrections&language=go`
- **THEN** the page requests `/api/v1/attempts` with `status=needs_corrections`, `language=go` and `limit=10`, and marks Needs corrections as chosen

#### Scenario: Filter starts over
- **WHEN** `bob` on `/katas/attempts?page=3` chooses the open filter
- **THEN** the address becomes `/katas/attempts?state=open` and the first page is shown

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

### Requirement: Workspace pages
Signed-in users SHALL be able to list their workspaces at `/<handle>/workspaces`, as the Workspaces tab of the own profile, inside a section card, paged as the List paging requirement defines, with query text and one exclusive choice of all, outdated or up-to-date workspaces kept in the address, the default omitted, saying with active query text or choice and no workspaces that none match and offering to clear them; create one at `/<handle>/workspaces/new` by choosing a name, optionally an objective asked as "What do you want to achieve?", a persona from the listed personas and an agent from the listed agent definitions, and open a workspace page at `/<handle>/workspaces/<id>` that shows its objective, persona, agent, generation state, whether it is outdated, how to set it up on a computer, a control to edit the objective, a control to regenerate it, optionally with another persona or agent, and a danger zone, unlocked by typing the workspace's name, with a control to delete the workspace after a confirmation, which then shows the workspaces list. Each entry of the list SHALL show the workspace's objective when it has one. When the instance reports an install script, the setup SHALL be the single command `curl -fsSL <installScript> | sh -s -- <owner>/<name>` with a disclosure explaining what it does and how to read the script first, and a disclosure with the individual commands to install the CLI, log in, configure git and clone the workspace; otherwise the page SHALL show those individual commands. No setup instruction SHALL require a Go toolchain. A persona or agent named in the creation page's query SHALL be preselected when listed. The list SHALL refresh on `workspace.updated` and `workspace.deleted` keeping the page shown, and a workspace page SHALL refresh on `workspace.updated` for its workspace and SHALL say on `workspace.deleted` for its workspace that it was deleted, linking to the list.

#### Scenario: Create
- **WHEN** `bob` creates `my-go-workspace` with persona `katalog/socratic-questioner` and agent `katalog/claude-code`
- **THEN** the browser shows `/bob/workspaces/<id>` with the new workspace's setup command

#### Scenario: Create with an objective
- **WHEN** `bob` enters "I want to learn Python" under "What do you want to achieve?" and creates the workspace
- **THEN** the api receives `objective` `I want to learn Python` and the workspace page shows it

#### Scenario: Edit the objective
- **WHEN** `bob` changes the objective on his up-to-date workspace page and saves it
- **THEN** the page shows the new objective and marks the workspace outdated, offering regeneration

#### Scenario: Objective in the list
- **WHEN** `bob` opens `/bob/workspaces` and his workspace `py-start` has the objective `I want to learn Python`
- **THEN** its entry shows `I want to learn Python`

#### Scenario: Delete
- **WHEN** `bob` types `py-start` into the danger zone of that workspace's page, presses Delete workspace and confirms
- **THEN** the api receives `DELETE /api/v1/workspaces/<id>` and the browser shows `/bob/workspaces` without `py-start`

#### Scenario: Deleted elsewhere
- **WHEN** `bob` has `/bob/workspaces/<id>` open and deletes that workspace with the CLI
- **THEN** the page says that the workspace was deleted and links to `/bob/workspaces`, without a reload

#### Scenario: One-line setup
- **WHEN** the instance reports `installScript` `https://www.katalog.acmealias.org/install.sh` and `bob` opens his workspace `my-go-workspace`
- **THEN** the page shows `curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- bob/my-go-workspace` with a copy control

#### Scenario: No install script
- **WHEN** the instance reports `installScript` `null` and `cliInstall` `brew install katalog`
- **THEN** the page shows the individual steps, the first being `brew install katalog`, and no one-line command

#### Scenario: Preselected persona
- **WHEN** `bob` opens `/bob/workspaces/new?persona=katalog/socratic-questioner`
- **THEN** that persona is selected

#### Scenario: Regenerate without change
- **WHEN** regeneration answers with `changed` false
- **THEN** the page states that the workspace is already up to date

#### Scenario: Outdated
- **WHEN** a workspace is reported `outdated`
- **THEN** the list and the workspace page mark it and offer regeneration

#### Scenario: Regenerated by the agent
- **WHEN** `bob` has `/bob/workspaces/<id>` open and his agent regenerates that workspace with another persona
- **THEN** the page shows the new persona and generation time without a reload

#### Scenario: Workspaces paged
- **WHEN** `bob` has 12 workspaces and opens `/bob/workspaces`
- **THEN** the page requests `/api/v1/workspaces` with `offset=0` and `limit=10`, lists 10 inside a section card with "Showing 1–10 of 12" and the pages 1 and 2, and activating page 2 changes the address to `/bob/workspaces?page=2`

#### Scenario: Workspaces filtered
- **WHEN** `bob` opens `/bob/workspaces?q=coach&outdated=true`
- **THEN** the page requests `/api/v1/workspaces` with `q=coach` and `outdated=true`, shows the search box with `coach` and the outdated choice selected

#### Scenario: No workspaces match
- **WHEN** `bob` opens `/bob/workspaces?q=cobol` and no workspace matches
- **THEN** the tab says that no workspaces match and offers to clear the filter, which navigates to `/bob/workspaces`

### Requirement: Profile page
`/<handle>` SHALL show the profile the api returns for that handle as one page with a header and a row of link tabs, the header kept in place when switching tabs. The header SHALL show the avatar, the display name, the handle and, below them, a line with the tagline as plain text, never interpreted as Markdown or HTML, followed by `|` and `Joined` with the join date as abbreviated month and year; without a tagline the line SHALL show only `Joined` and the date. Everyone who may see the profile SHALL be offered the tabs Overview at `/<handle>` and Katas at `/<handle>/katas`. Overview SHALL show the profile's stats, its owner's three newest katas the api lists, and a link to the Katas tab. Katas SHALL list, inside a section card, the katas the api lists for that owner as kata rows without the owner, marking drafts and private katas, paged as the List paging requirement defines. It SHALL offer the query text, filters and orders of the Own katas page, with suggestions requested from `GET /api/v1/katas/facets` with that owner and the tab's other active filters including the query text, kept in the tab's address with the default order omitted; with active query text or filters and no katas it SHALL say that no katas match and offer to clear them. A handle the api does not return, or that is not a valid handle, and any address below `/<handle>` that is not one of its tabs, SHALL show the not-found page. A handle written with other letter case than the profile's handle SHALL be replaced in the address by the profile's handle without a history entry. Fixed application paths SHALL take precedence over handles.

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

### Requirement: Profile inbox
`/<handle>/inbox` SHALL show, as the Inbox tab of the own profile, two separate cards of equal height side by side, about a quarter and three quarters wide: the signed-in user's inbox notifications, and the selected one. The first card SHALL hold the filter, the mark-all control and the list, newest first and scrolling inside the card when long, with unread ones marked, each showing title, a short text and age, with a filter for all or unread kept in the page URL, paged as the List paging requirement defines; and the selected notification's title, time, text and links. Selecting a notification SHALL change the address to `/<handle>/inbox/<id>`, so that it can be linked, and SHALL mark it read. The selected notification SHALL offer marking it unread, and the list SHALL offer marking read all notifications up to the newest one shown. On narrow viewports the cards SHALL stack, showing either the list or the selected notification, the latter with a control returning to the list. Without notifications the page SHALL say so and link to the Notifications tab of the settings. The page and the tab's unread count SHALL refresh on `notification.created` and `notification.read`.

#### Scenario: Open a notification
- **WHEN** `alice` opens `/alice/inbox` with 3 unread notifications and selects the newest
- **THEN** the address becomes `/alice/inbox/<id>`, its text and its link are shown beside the list, the api receives `PATCH /api/v1/me/notifications/<id>` with `{"read":true}`, it is no longer marked unread and the tab reads "Inbox (2)"

#### Scenario: Unread filter
- **WHEN** `alice` chooses the unread filter
- **THEN** the address becomes `/alice/inbox?state=unread` and only unread notifications are listed

#### Scenario: Mark all read
- **WHEN** `alice` activates "Mark all read"
- **THEN** the api receives `PATCH /api/v1/me/notifications` with `read` true and `until` the creation time of the newest listed notification

#### Scenario: Arrives live
- **WHEN** `alice` has the inbox open and `bob` starts an attempt at her kata
- **THEN** the new notification appears at the top of the list, marked unread, without a reload

#### Scenario: Empty
- **WHEN** `carol` has no notifications and opens `/carol/inbox`
- **THEN** the page says so and links to `/carol/settings/notifications`

#### Scenario: Two cards
- **WHEN** `alice` opens `/alice/inbox` at a viewport 1440 px wide
- **THEN** a card "Inbox" with the filter, "Mark all read" and the list stands left and a card for the selected notification ("Select a notification." until one is chosen) stands right, top-aligned and of equal height

#### Scenario: Phone
- **WHEN** `alice` opens `/alice/inbox/<id>` at a viewport 390 px wide
- **THEN** only the notification is shown, with a control back to the list

#### Scenario: Inbox paged
- **WHEN** `alice` has 23 notifications and activates page 2 on `/alice/inbox?state=unread`
- **THEN** the page requests `/api/v1/me/notifications` with `state=unread`, `offset=10` and `limit=10`, and the address becomes `/alice/inbox?state=unread&page=2`

### Requirement: Questionnaires tab
The Questionnaires tab of the own profile, at `/<handle>/questionnaires`, SHALL list the user's questionnaires inside a section card, newest first, each with title, status, creating client (or "you"), number of questions, creation date or time left while open, and linked attempt or kata, linking to its page; with a choice of open, submitted or all questionnaires kept in the tab's address, all by default; paged as the List paging requirement defines; and refreshing on `questionnaire.*` events, keeping the choice and the page. Without questionnaires the tab SHALL say that the user's agent creates them when it asks several questions at once.

#### Scenario: Submitted filter
- **WHEN** `bob` opens `/bob/questionnaires?status=submitted`
- **THEN** the page requests `/api/v1/questionnaires` with `status=submitted` and `limit=10` and lists the returned questionnaires with Submitted chosen

#### Scenario: Arrives live
- **WHEN** `bob` has `/bob/questionnaires` open and his agent creates a questionnaire
- **THEN** it appears at the top of the list as open without a reload

#### Scenario: None yet
- **WHEN** `carol` has never had a questionnaire and opens `/carol/questionnaires`
- **THEN** the tab says that her agent creates questionnaires when it asks several questions at once
