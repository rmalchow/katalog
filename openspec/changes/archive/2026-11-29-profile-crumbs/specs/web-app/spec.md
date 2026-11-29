## MODIFIED Requirements

### Requirement: Kata page layout
The kata page SHALL show below its header one row of tabs and a sidebar of cards, for drafts and published katas alike. The header, the tab row and the tab's content SHALL have the width of the application's regular content column. The header and the tab row SHALL form the page header band, tinted in the kata's lead technology (first language, else first tool), with that technology's tile, a strip in its colour, and the current tab underlined in its ink; a kata without a recognised lead technology SHALL get the neutral band. The breadcrumb SHALL read `Katas` linking to `/katas`, then the kata's name linking to its Overview tab, then the current tab's name; the line under the title SHALL begin with `by` and the owner's handle with `@`, linking to the owner's profile, followed, when a version is selected, by the version, its publication date and its commit. The control starting an attempt SHALL use the warm accent. Where the viewport leaves room for that column and the sidebar beside it, the sidebar SHALL stand to the right of the column, top-aligned with the tab's content; otherwise it SHALL follow the tab's content, its cards in the same order. The column SHALL NOT be narrowed to make room for the sidebar. Each tab SHALL be a link with its own address and SHALL be either versioned, showing content of the version selected in the header, or not versioned. The header SHALL keep the same controls on every tab: the version control SHALL stay in place and SHALL be disabled, with a text saying the tab covers every version, on a tab that is not versioned; the control starting an attempt SHALL stay enabled. The sidebar SHALL be the same on every tab and SHALL show the latest version's data whatever version is selected.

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
- **THEN** the breadcrumb reads `Katas / python-lemonade-stand / Overview` with `Katas` linking to `/katas` and `python-lemonade-stand` to `/katas/smoke/python-lemonade-stand`, and the line under the title reads `by @smoke · v1.0.0 · published 2026-11-28 · commit 152b67b` with `@smoke` linking to `/smoke`

#### Scenario: Breadcrumb of another tab
- **WHEN** a visitor opens `/katas/smoke/python-lemonade-stand/files/main.py`
- **THEN** the breadcrumb reads `Katas / python-lemonade-stand / Files`

### Requirement: Profile page
`/<handle>` SHALL show the profile the api returns for that handle as one page with a header and a row of link tabs forming the page header band, the header kept in place when switching tabs. Every tab and every page below a tab SHALL carry the breadcrumb the Breadcrumbs of personal pages requirement defines. The header SHALL show the avatar, the display name, the handle and, below them, a line with the tagline as plain text, never interpreted as Markdown or HTML, followed by `|` and `Joined` with the join date as abbreviated month and year; without a tagline the line SHALL show only `Joined` and the date. Everyone who may see the profile SHALL be offered the tabs Overview at `/<handle>` and Katas at `/<handle>/katas`. Overview SHALL show the profile's stats, its owner's three newest katas the api lists, and a link to the Katas tab, and on the user's own profile the questionnaires the Questionnaire lists requirement places there. Katas SHALL list, inside a section card, the katas the api lists for that owner as kata rows without the owner, marking drafts and private katas, paged as the List paging requirement defines. It SHALL offer the query text, filters and orders of the Own katas page, with suggestions requested from `GET /api/v1/katas/facets` with that owner and the tab's other active filters including the query text, kept in the tab's address with the default order omitted; with active query text or filters and no katas it SHALL say that no katas match and offer to clear them. A handle the api does not return, or that is not a valid handle, and any address below `/<handle>` that is not one of its tabs, SHALL show the not-found page. A handle written with other letter case than the profile's handle SHALL be replaced in the address by the profile's handle without a history entry. Fixed application paths SHALL take precedence over handles.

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
- **WHEN** `bob` opens `/alice/katas`, and then `/bob`
- **THEN** the breadcrumb reads `@alice / Katas`, and then `@bob / Overview`, with `@alice` and `@bob` linking to their profiles

### Requirement: Own profile tabs
A user's own profile SHALL offer, after Overview and Katas, the tabs Inbox at `/<handle>/inbox`, labelled with the number of unread inbox notifications when there are any, Attempts at `/<handle>/attempts`, Workspaces at `/<handle>/workspaces` and Settings at `/<handle>/settings`. The Attempts tab SHALL show the list of the Katas page's My attempts tab, with its filter and paging kept in the tab's own address. Where the tab row is wider than the viewport it SHALL scroll sideways within itself and SHALL bring the current tab wholly into view whenever a tab becomes current, on load and after a navigation, without scrolling the page. These tabs and every address below them SHALL be offered only to the profile's user: to any other signed-in user they SHALL show the not-found page without the profile's header, exactly as for a handle that does not exist, and a signed-out visitor SHALL be sent to sign-in with the address as `returnTo` whatever the handle.

#### Scenario: Own tabs
- **WHEN** `bob` with 3 unread notifications opens `/bob`
- **THEN** the tabs Overview, Katas, Inbox (3), Attempts, Workspaces and Settings are shown in one row

#### Scenario: Attempts tab
- **WHEN** `bob` opens `/bob/attempts?state=open`
- **THEN** his open attempts are listed as on `/katas/attempts?state=open`, and choosing the completed filter changes the address to `/bob/attempts?state=completed`

#### Scenario: Another user's inbox
- **WHEN** `bob` opens `/alice/inbox`
- **THEN** the not-found page is shown, as for `/nobody/inbox`, and no notifications are requested

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/alice/settings`
- **THEN** they are sent to `/signin?returnTo=%2Falice%2Fsettings`

#### Scenario: Current tab on a phone
- **WHEN** `bob` opens `/bob/settings` at a viewport 390 px wide, then goes back to `/bob`
- **THEN** the Settings tab is wholly visible in the tab row, and after going back the Overview tab is

### Requirement: Questionnaire page
`/q/<id>` SHALL be a signed-in page showing the questionnaire's title as its only top-level heading, the creating client (or "you" when created in the browser), for a kata quiz the quiz id with the kata's `<owner>/<name>` and version, the time left, the number of answered questions and the draft saving state, and its intro. It SHALL show one question per step with a step navigation listing every question by label (or number) with its answered and required state and a final review step, presented as a menu on narrow viewports; the current step SHALL be kept in the page URL and moving to a step SHALL move focus to its heading. Prompts and the intro SHALL be rendered under the Markdown and code block rules, with prompt headings nested below the step heading; titles and every label SHALL be shown as plain text. Choice questions SHALL be answered with a radio or checkbox list that prevents more than `max` choices, scales with a radio group showing its end labels, and text questions with a text field or, when multiline, a text area; no input SHALL be of password type or offer stored credentials. Each answer SHALL be saved as a draft about 500 ms after the last change and when leaving its step, with a retry when saving fails. The review step SHALL list every question and its answer with a control to change it, mark missing required answers and too few choices, and offer submitting only when nothing is missing. After submitting, the page SHALL say that the answers were sent to the agent and show them read-only; for a kata quiz it SHALL add that the agent writes them into `answers/<quiz>.yaml` of the attempt. A "Not now" control SHALL decline after confirmation. Every step SHALL show a fixed notice that the questions were written by the agent, or for a kata quiz by the kata's author, and that passwords, tokens and other secrets must never be entered, and a notice on what happens to the answers: for a kata quiz, that the agent commits them to `answers/<quiz>.yaml` of the attempt, which every signed-in user and every reviewer can read; otherwise, that the agent receives them and may keep them in the learner's private workspace; in both cases, that Katalog deletes its own copy 7 days after the agent fetched it. A final questionnaire SHALL be shown read-only with its state and SHALL offer deleting it after confirmation, after which the browser SHALL show the page its breadcrumb names last before its title. The page SHALL refresh on `questionnaire.*` events for its questionnaire, keeping answers being edited or not yet saved.

#### Scenario: Step in the URL
- **WHEN** `bob` moves from question 2 to question 3 and presses the browser's Back button
- **THEN** the page shows question 2 with focus on its heading

#### Scenario: Code in a prompt
- **WHEN** a prompt contains a fenced Go block
- **THEN** the step shows it as a code block with line numbers, highlighting and copy control

#### Scenario: Draft saved
- **WHEN** `bob` picks 2 on a scale and waits
- **THEN** about 500 ms later the api receives `PUT /api/v1/questionnaires/<id>/answers/goroutines` with `{"value":2}` and the header shows the answer as saved

#### Scenario: Draft from another device
- **WHEN** `bob` has the page open on his laptop and answers question `notes` on his phone
- **THEN** the laptop shows the answer to `notes` without a reload, and the answer he is typing on the laptop stays

#### Scenario: Submit blocked
- **WHEN** `bob` opens the review step without having answered a required question
- **THEN** the step marks that question as missing and submitting is not offered

#### Scenario: Submitted
- **WHEN** `bob` submits on the review step
- **THEN** the page says the answers were sent to his agent and shows them read-only

#### Scenario: Withdrawn by the agent
- **WHEN** `bob` has the page open and his agent cancels the questionnaire
- **THEN** the page shows without a reload that the questions were withdrawn, read-only

#### Scenario: Secrets notice
- **WHEN** any step of a questionnaire is shown
- **THEN** the notice "Never enter passwords, tokens or other secrets here." is visible

#### Scenario: Delete a submitted questionnaire
- **WHEN** `bob` deletes his submitted questionnaire linked to his workspace `go-practice` on its page and confirms
- **THEN** the api receives `DELETE /api/v1/questionnaires/<id>` and the browser shows `/bob/workspaces/<id of go-practice>`

#### Scenario: Other user's questionnaire
- **WHEN** `alice` opens `/q/<id>` of `bob`'s questionnaire
- **THEN** she sees the not-found state

#### Scenario: Kata quiz notice
- **WHEN** `bob` opens the questionnaire his agent created for the quiz `prediction` of his attempt at `katalog/go-dejava-zero-values` v1.1.0
- **THEN** the page names `prediction`, `katalog/go-dejava-zero-values` and `v1.1.0`, and every step says that the answers are committed to `answers/prediction.yaml`, readable by signed-in users and reviewers, and that Katalog deletes its copy 7 days after the agent fetched it

#### Scenario: Ad-hoc notice
- **WHEN** `bob` opens a self-assessment his agent created
- **THEN** every step says that the agent may keep the answers in his private workspace and that Katalog deletes its copy 7 days after the agent fetched it

### Requirement: Breadcrumbs of personal pages
A profile tab, and a page that shows something a user owns below their profile, SHALL carry a breadcrumb that starts with `@` and the user's handle, linking to the profile, then names the profile tab the page belongs to, also on the tab itself, and follows what contains what: profile, workspace, attempt, questionnaire. A page below a tab that shows one of the tab's own tabs or items SHALL add its name. A workspace SHALL appear below `Workspaces` by its name; an attempt as one crumb with its kata's name, below its workspace when it has one and the viewer is its learner, otherwise below `Attempts`; a questionnaire as its title, below its attempt or its workspace, otherwise below `Overview`. A crumb SHALL link to its page only when the viewer may open that page, and the last crumb, the page itself, SHALL NOT be a link. The breadcrumb row SHALL stay one line, shortening crumbs rather than scrolling the page sideways.

#### Scenario: Profile tabs
- **WHEN** `bob` opens `/bob`, then `/bob/attempts`, then `/alice/katas`
- **THEN** the breadcrumb reads `@bob / Overview`, then `@bob / Attempts`, then `@alice / Katas`, with `@bob` and `@alice` linking to `/bob` and `/alice` and the tab not a link

#### Scenario: Settings and inbox
- **WHEN** `bob` opens `/bob/settings/tokens`, then the notification `Claude Code has 4 questions for you` at `/bob/inbox/<id>`
- **THEN** the breadcrumb reads `@bob / Settings / Tokens`, then `@bob / Inbox / Claude Code has 4 questions for you`, with `Settings` linking to `/bob/settings` and `Inbox` to `/bob/inbox`

#### Scenario: Attempt in a workspace
- **WHEN** `bob` opens his attempt at `katalog/go-worker-pool` that is linked to his workspace `go-practice`
- **THEN** the breadcrumb reads `@bob / Workspaces / go-practice / go-worker-pool`, linking to `/bob`, `/bob/workspaces` and `/bob/workspaces/<id>`

#### Scenario: Attempt without a workspace
- **WHEN** `bob` opens his attempt at `katalog/go-worker-pool` that has no workspace
- **THEN** the breadcrumb reads `@bob / Attempts / go-worker-pool`, with `Attempts` linking to `/bob/attempts`

#### Scenario: Someone else's attempt
- **WHEN** `alice`, the kata's owner, opens that attempt of `bob`'s, linked to his workspace or not
- **THEN** the breadcrumb reads `@bob / Attempts / go-worker-pool`, with `Attempts` not a link and no workspace named

#### Scenario: Questionnaire of an attempt
- **WHEN** `bob` opens the kata quiz `Prediction` of that attempt in `go-practice`
- **THEN** the breadcrumb reads `@bob / Workspaces / go-practice / go-worker-pool / Prediction`, with `go-worker-pool` linking to the attempt page

#### Scenario: Questionnaire of a workspace
- **WHEN** `bob` opens the questionnaire `Go maps: where am I?` linked to his workspace `go-practice`
- **THEN** the breadcrumb reads `@bob / Workspaces / go-practice / Go maps: where am I?`

#### Scenario: Questionnaire of a kata or of nothing
- **WHEN** `bob` opens a questionnaire `Reflection` linked to a kata, or to nothing
- **THEN** the breadcrumb reads `@bob / Overview / Reflection`, with `Overview` linking to `/bob`

#### Scenario: Workspace pages
- **WHEN** `bob` opens `/bob/workspaces/<id>` of `go-practice`, then `/bob/workspaces/new`
- **THEN** the breadcrumb reads `@bob / Workspaces / go-practice`, then `@bob / Workspaces / New workspace`

#### Scenario: Long trail on a phone
- **WHEN** `bob` opens that kata quiz at a viewport 390 px wide
- **THEN** the breadcrumb is one line and the page does not scroll horizontally

## ADDED Requirements

### Requirement: Questionnaire lists
The own questionnaires SHALL be listed where they belong, newest first, each with title, status, and creation date or time left while open, linking to its page: those linked to an attempt on the attempt page as the Questionnaires on the attempt page requirement defines, those linked to a workspace in a section of the workspace page, and those linked to neither, a kata link included, in a section of the Overview tab of the own profile, naming the linked kata. These sections SHALL be shown only when they list a questionnaire, SHALL refresh on `questionnaire.*` events, and SHALL NOT be requested on another user's profile. `/<handle>/questionnaires` SHALL redirect to `/<handle>`.

#### Scenario: Workspace questionnaires
- **WHEN** `bob` opens `/bob/workspaces/<id>` of `go-practice`, to which his open questionnaire `Go maps: where am I?` is linked
- **THEN** the page requests `/api/v1/questionnaires` with `workspace=<id>` and lists it as open with the time left, linking to `/q/<id>`

#### Scenario: Questionnaires on the Overview
- **WHEN** `bob` opens `/bob` and has a submitted questionnaire `Reflection` linked to the kata `alice/go-worker-pool`
- **THEN** the Overview requests `/api/v1/questionnaires` with `attempt=none` and `workspace=none` and lists `Reflection` as submitted, naming `alice/go-worker-pool`

#### Scenario: Another user's Overview
- **WHEN** `bob` opens `/alice`
- **THEN** no questionnaires are requested or shown

#### Scenario: None to show
- **WHEN** `carol` opens `/carol` and each of her questionnaires is linked to an attempt or a workspace
- **THEN** the Overview shows no questionnaire section

#### Scenario: Old address
- **WHEN** `bob` opens `/bob/questionnaires?status=open`
- **THEN** the browser shows `/bob`

## REMOVED Requirements

### Requirement: Questionnaires tab
**Reason**: The profile no longer has a Questionnaires tab: a questionnaire is listed with what holds it, its attempt, its workspace or, for the rest, the own profile's Overview.
**Migration**: See "Questionnaire lists"; `/<handle>/questionnaires` redirects to `/<handle>`.
