## MODIFIED Requirements

### Requirement: Theme and accessibility
The applications SHALL follow the system colour scheme by default and SHALL offer a choice of system, light or dark that is remembered in the browser when storage is available and applied before the first render. Signed in, the choice SHALL be offered in the user menu as a group of three radio menu items that marks the current choice; signed out, by one control in the top bar that names the current choice and switches from system to light, light to dark and dark to system. Each visitor SHALL see exactly one theme control. Every interactive element SHALL be reachable and operable by keyboard with a visible focus indicator, every form control SHALL have a label, and after each navigation focus SHALL move to the new page's main heading. Animations SHALL be reduced to the minimum when the system requests reduced motion. Besides the primary colour, the applications SHALL have one warm accent colour, used for starting an attempt, for the user's own open attempts and for the streak, and three difficulty tones; all text, including text in an accent colour or tone and text on a tinted surface, SHALL have a contrast ratio of at least 4.5:1 against its background in both themes, and the frontend checks SHALL verify these ratios. Colour SHALL NOT be the only carrier of a meaning: every accent, tone and technology colour accompanies text that states it.

#### Scenario: System dark
- **WHEN** the system prefers a dark colour scheme and the user made no choice
- **THEN** the dark theme is shown

#### Scenario: Choice remembered
- **WHEN** the user chooses light and reloads
- **THEN** the light theme is shown from the first render

#### Scenario: Storage unavailable
- **WHEN** browser storage throws on access
- **THEN** the application renders with the system theme and no error

#### Scenario: Theme control
- **WHEN** the current choice is system and a signed-in user picks Light in the user menu with the keyboard
- **THEN** the light theme is chosen and the next time the menu opens Light is the checked choice

#### Scenario: Theme control signed out
- **WHEN** the current choice is system and a signed-out visitor activates the theme control in the top bar
- **THEN** the light theme is chosen and the control names light as the current choice

#### Scenario: Skip link
- **WHEN** a keyboard user presses Tab on a fresh page
- **THEN** the first focused element is a link that skips to the main content

#### Scenario: Focus after navigation
- **WHEN** a user follows a link from the dashboard to `/katas`
- **THEN** focus is on the page's main heading

#### Scenario: Accent contrast
- **WHEN** the frontend checks run
- **THEN** they fail if the warm accent, its text colour or a difficulty tone falls below 4.5:1 against its background in either theme

### Requirement: Technology icons
The web app SHALL recognise languages and tools through one registry that maps each recognised value and its aliases, compared case-insensitively, to a display name and a logo or generic glyph. Wherever it shows a kata's languages or tools, it SHALL show each value with its icon and display name; an unrecognised value SHALL be shown with a neutral fallback glyph and the value as written. Lists of katas and of attempts SHALL lead each row with a tile of the kata's first language, else its first tool, else the generic kata glyph. Each recognised technology with a brand colour SHALL have, per theme, a tint and an ink derived from that colour, where the ink and the theme's text and muted text reach 4.5:1 on the tint and the ink reaches 4.5:1 on the surface; a tile SHALL show the logo or glyph, or a two-letter monogram for an unrecognised value, on the tint, and technologies without a brand colour SHALL use the neutral colours. A tint is a background a logo can appear on. The language and tool filters of the catalogue SHALL show the icon with each suggestion and with a chosen value. Recognition SHALL affect display only: filter values, api requests and URLs SHALL carry the values unchanged. A logo SHALL be drawn in its brand colour only when that colour has a contrast ratio of at least 3:1 against every background a logo can appear on in the current theme, and otherwise in the surrounding text colour. An icon shown next to its name SHALL be hidden from assistive technology; an icon shown alone SHALL carry the name as its accessible name and tooltip. Logos SHALL be shown unmodified apart from their single fill colour; vendored multi-colour artwork SHALL be shown in its own colours and is exempt from the contrast rule. Only artwork whose licence permits use with attribution in any context SHALL be shipped. `www` SHALL serve at `/legal/logos`, linked from every page's footer, a page crediting each shipped logo and each vendored artwork with its owner, licence and source and stating that the marks belong to their owners.

#### Scenario: Alias shown with its logo
- **WHEN** a kata's manifest lists the language `golang` and a visitor opens its kata page
- **THEN** the header shows the Go gopher with the name "Go"

#### Scenario: Unknown language
- **WHEN** a kata's manifest lists the tool `cargo`, which the registry does not recognise
- **THEN** the kata page shows the neutral fallback glyph with the name "cargo"

#### Scenario: Row icon from the first tool
- **WHEN** a catalogue result lists no languages and the tools `docker` and `postgres`
- **THEN** its row leads with the Docker logo

#### Scenario: Value unchanged in the search
- **WHEN** a visitor chooses the suggestion `golang` in the language filter
- **THEN** the suggestion and the chosen value show the Go gopher and the page navigates to `/katas?language=golang`

#### Scenario: Brand colour without contrast
- **WHEN** the light theme is active and the Groovy logo, whose brand colour has less than 3:1 contrast against the light surface, is shown
- **THEN** it is drawn in the surrounding text colour, and in its brand colour after switching to the dark theme

#### Scenario: Icon alone
- **WHEN** a logo is shown without its name next to it
- **THEN** it has the role of an image with the display name as accessible name and tooltip

#### Scenario: Credits
- **WHEN** a visitor opens `/legal/logos`
- **THEN** the Rust logo is listed with its licence `CC-BY-SA-4.0` and its source, and the page makes no api request beyond those of the application shell

#### Scenario: Vendored artwork keeps its colours
- **WHEN** the Go gopher is shown in the light or the dark theme
- **THEN** it is drawn in its own colours, and `/legal/logos` credits Renée French under `CC-BY-4.0` and devicon under `MIT`

#### Scenario: Tinted tile
- **WHEN** the catalogue lists a Go kata in the light theme
- **THEN** its row leads with the Go gopher on a pale Go tint, and in the dark theme on a deep Go tint

#### Scenario: Unrecognised tile
- **WHEN** a listed kata's first language is `cargo`
- **THEN** its tile shows "Ca" in the neutral colours

### Requirement: Kata page layout
The kata page SHALL show below its header one row of tabs and a sidebar of cards, for drafts and published katas alike. The header, the tab row and the tab's content SHALL have the width of the application's regular content column. The header and the tab row SHALL form one band tinted in the kata's lead technology (first language, else first tool), with that technology's tile, a strip in its colour, and the current tab underlined in its ink; a kata without a recognised lead technology SHALL get the neutral band. The control starting an attempt SHALL use the warm accent. Where the viewport leaves room for that column and the sidebar beside it, the sidebar SHALL stand to the right of the column, top-aligned with the tab's content; otherwise it SHALL follow the tab's content, its cards in the same order. The column SHALL NOT be narrowed to make room for the sidebar. Each tab SHALL be a link with its own address and SHALL be either versioned, showing content of the version selected in the header, or not versioned. The header SHALL keep the same controls on every tab: the version control SHALL stay in place and SHALL be disabled, with a text saying the tab covers every version, on a tab that is not versioned; the control starting an attempt SHALL stay enabled. The sidebar SHALL be the same on every tab and SHALL show the latest version's data whatever version is selected.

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

### Requirement: Kata rows
Every list of katas in `www` SHALL show each kata as one row holding: the title, or the name when the title is empty, linking to the kata page; the owner's avatar and `@handle`, linking to the owner's profile except for platform katas, and omitted on a list of one owner's katas shown under that owner's name; the latest version and how long ago it was published, or a draft marker; the summary, clamped to two lines; and, each when present, the languages and tools with their technology icons, the topics, the difficulty and the estimated minutes; and, for published katas, the number of stars and of attempts started and passed. Every list of attempts in `www` SHALL show each attempt as one row holding the same parts of its kata as of the attempted version, except the version line and the counts, linking to the attempt page, together with the attempt's version, status, progress and last activity. Each row SHALL carry a strip in its lead technology's colour, neutral without one. Wherever a kata's difficulty is shown in `www`, it SHALL be shown as a badge in the level's tone with a three-dot meter filling one dot per level, a value outside the known levels as written and neutral. An attempt row of an attempt that is not passed SHALL be marked in the warm accent, its progress included. A row SHALL take everything it shows from the list's answer, without a request per row. A count shown with a symbol SHALL have a text alternative naming it. On narrow viewports a row SHALL wrap its parts onto further lines and the page SHALL NOT scroll horizontally.

#### Scenario: Catalogue row
- **WHEN** the catalogue lists `alice/go-worker-pool` titled `Worker pool with channels`, version `v1.2.0` published three days ago, language `go`, topic `concurrency`, difficulty `intermediate`, 45 minutes, 12 stars, 47 attempts started and 19 passed
- **THEN** its row shows the title linking to `/katas/alice/go-worker-pool`, `@alice` with her avatar linking to `/alice`, "v1.2.0 · published 3 days ago", the summary, Go with its icon, `#concurrency`, Intermediate as a toned badge with two of three dots, 45 min, and 12 stars, 47 started and 19 passed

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

#### Scenario: Open attempt row
- **WHEN** `bob` lists his attempts, one in progress and one passed
- **THEN** the attempt in progress is marked in the warm accent with its progress bar in it, and the passed one is not

### Requirement: Dashboard
`/dashboard` SHALL show the signed-in user's own activity from `GET /api/v1/me/activity`, requested for the browser's time zone: a heatmap with one cell per day of the activity window in week columns starting on Monday, shaded in five levels by the day's total activity, whose cells reveal the day and its count per kind on pointer hover and on keyboard focus, and which is operable with a single tab stop and the arrow keys; headline numbers for katas passed, open attempts, submissions, the current and longest streak and the estimated practice time, plus kata versions published and reviews posted when either is non-zero, each headline number as a tile with an accent bar and the current streak in the warm accent with the last seven days, active days marked, named to assistive technology; a graph of the last 12 weeks with one bar per week stacked by kind; and a tag cloud of what the passed katas covered, one tag per language, tool, topic and difficulty with at least one passed kata, coloured by its category (languages and tools, topics, difficulty) with a legend, all tags the same size, showing its number of passed katas, ordered by that number descending, wrapping without scrolling, showing technology icons for languages and tools, naming its value, category and number to assistive technology, and linking to the catalogue filtered by its value. Each chart SHALL have a text alternative. The page SHALL show, above its other sections, a link to the catalogue `/katas`. The page SHALL also show the three most recently active open attempts as attempt rows, linking to the attempt and to `/katas/attempts`. The activity and the open attempts SHALL load and fail independently and SHALL offer a next action when empty, and both SHALL refresh on `attempt.updated`, `submission.created`, `review.posted` and `kata.version.published`. Of the dashboard, only the heatmap and the current and longest streak SHALL appear on the profile, as its shared activity; the other headline numbers, the weekly graph, the coverage of passed katas and the open attempts SHALL NOT appear on any profile.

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

#### Scenario: Private parts stay private
- **WHEN** `alice` opens `/bob`, who shares his activity and has passed two Go katas with five open attempts
- **THEN** the profile shows his heatmap and streaks but not the number of katas he passed or of his open attempts, his practice time, the weekly graph, his languages or any of his attempts

#### Scenario: Streak tile
- **WHEN** `bob` was active on 3 of the last 7 days, today included
- **THEN** the streak tile is in the warm accent and its last-seven-days meter reads "Active on 3 of the last 7 days" with today marked

### Requirement: Own profile tabs
A user's own profile SHALL offer, after Overview and Katas, the tabs Inbox at `/<handle>/inbox`, labelled with the number of unread inbox notifications when there are any, Attempts at `/<handle>/attempts`, Questionnaires at `/<handle>/questionnaires`, Workspaces at `/<handle>/workspaces` and Settings at `/<handle>/settings`. The Attempts tab SHALL show the list of the Katas page's My attempts tab, with its filter and paging kept in the tab's own address. Where the tab row is wider than the viewport it SHALL scroll sideways within itself and SHALL bring the current tab wholly into view whenever a tab becomes current, on load and after a navigation, without scrolling the page. These tabs and every address below them SHALL be offered only to the profile's user: to any other signed-in user they SHALL show the not-found page without the profile's header, exactly as for a handle that does not exist, and a signed-out visitor SHALL be sent to sign-in with the address as `returnTo` whatever the handle.

#### Scenario: Own tabs
- **WHEN** `bob` with 3 unread notifications opens `/bob`
- **THEN** the tabs Overview, Katas, Inbox (3), Attempts, Questionnaires, Workspaces and Settings are shown in one row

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
