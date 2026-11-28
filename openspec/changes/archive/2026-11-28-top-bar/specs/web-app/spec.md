## MODIFIED Requirements

### Requirement: Application layout
Pages of `www` SHALL show a top bar and SHALL NOT show a side navigation. For signed-in users the top bar SHALL hold only, in this order, the instance's logo and name linking to `/dashboard`, the search box, an inbox link and the user menu; for signed-out visitors only the logo and name linking to `/`, the search box and sign-in. The inbox link SHALL link to `/<handle>/inbox` and carry a counter bubble that is gray with 0 when nothing is unread and red with the number otherwise, the link's accessible name stating the count ("Inbox, 3 unread", "Inbox, no unread"); the count SHALL refresh on `notification.created` and `notification.read`. The user menu's button SHALL show the user's avatar and handle, and the menu SHALL offer exactly, in this order, Profile linking to `/<handle>`, Account linking to `/<handle>/settings`, the theme choice, and Sign out. For signed-out visitors the top bar SHALL also hold the theme control. Nothing of a side navigation SHALL be rendered: no side column, no navigation button and no drawer. Sign-up SHALL be offered on the sign-in page while sign-up is open. The sign-in, sign-up and email link pages SHALL show their form centred. On narrow viewports only the search box SHALL be collapsed, the handle beside the avatar SHALL be hidden from view but kept in the button's accessible name, and the page SHALL NOT scroll horizontally.

#### Scenario: Signed in
- **WHEN** `bob` opens `/dashboard`
- **THEN** the top bar shows the logo linking to `/dashboard`, the search box, the inbox link and his avatar menu, and the page has no side navigation and no navigation button

#### Scenario: User menu
- **WHEN** `bob`, an admin, opens the user menu
- **THEN** it offers exactly Profile linking to `/bob`, Account linking to `/bob/settings`, the theme choices System, Light and Dark, and Sign out

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** the top bar shows the logo linking to `/`, the search box, Sign in and the theme control, and nothing else

#### Scenario: Sign-up from sign-in
- **WHEN** a signed-out visitor opens `/signin` on an instance with sign-up open
- **THEN** the page links to `/signup`

#### Scenario: Phone
- **WHEN** `bob` opens `/dashboard` at a viewport 390 px wide
- **THEN** the top bar shows the logo, a Search button, the inbox link and his avatar without the handle, and the page does not scroll horizontally

#### Scenario: Count follows
- **WHEN** `alice` has 3 unread notifications and marks one read in another tab
- **THEN** her inbox link shows 2 and is named "Inbox, 2 unread" without a reload

#### Scenario: Inbox link
- **WHEN** `alice` has no unread notifications and then `bob` starts an attempt at her kata
- **THEN** the inbox link leads to `/alice/inbox`, shows a gray 0 and is named "Inbox, no unread", and without a reload shows a red 1 and is named "Inbox, 1 unread"

### Requirement: Theme and accessibility
The applications SHALL follow the system colour scheme by default and SHALL offer a choice of system, light or dark that is remembered in the browser when storage is available and applied before the first render. Signed in, the choice SHALL be offered in the user menu as a group of three radio menu items that marks the current choice; signed out, by one control in the top bar that names the current choice and switches from system to light, light to dark and dark to system. Each visitor SHALL see exactly one theme control. Every interactive element SHALL be reachable and operable by keyboard with a visible focus indicator, every form control SHALL have a label, and after each navigation focus SHALL move to the new page's main heading. Animations SHALL be reduced to the minimum when the system requests reduced motion.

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

### Requirement: Dashboard
`/dashboard` SHALL show the signed-in user's own activity from `GET /api/v1/me/activity`, requested for the browser's time zone: a heatmap with one cell per day of the activity window in week columns starting on Monday, shaded in five levels by the day's total activity, whose cells reveal the day and its count per kind on pointer hover and on keyboard focus, and which is operable with a single tab stop and the arrow keys; headline numbers for katas passed, open attempts, submissions, the current and longest streak and the estimated practice time, plus kata versions published and reviews posted when either is non-zero; a graph of the last 12 weeks with one bar per week stacked by kind; and the languages and tools of passed katas with their technology icons and counts, their topics and the mix of difficulties. Each chart SHALL have a text alternative. The page SHALL show, above its other sections, a link to the catalogue `/katas`. The page SHALL also show the three most recently active open attempts as attempt rows, linking to the attempt and to `/katas/attempts`. The activity and the open attempts SHALL load and fail independently and SHALL offer a next action when empty, and both SHALL refresh on `attempt.updated`, `submission.created`, `review.posted` and `kata.version.published`. Nothing of the dashboard SHALL appear on the public profile.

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
