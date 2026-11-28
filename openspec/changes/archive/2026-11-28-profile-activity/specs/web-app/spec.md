## ADDED Requirements

### Requirement: Profile activity
The Overview tab of `/<handle>` SHALL show, below the profile's stats and above its newest katas, a section "Activity" with the user's shared activity from `GET /api/v1/users/{handle}/activity`, requested for the viewer's browser time zone: the heatmap of the Dashboard, whose cells reveal the day and its count per kind on pointer hover and on keyboard focus, and the current and longest streak. When the api answers 404 for the activity, the section SHALL be absent and the rest of the profile SHALL be shown as usual; any other failure SHALL show an error with a retry in the section only. On the viewer's own profile, when they do not share their activity, the section SHALL still be shown, with a muted note "Only you can see this" linking to the Profile section of their settings.

#### Scenario: Another user's activity
- **WHEN** `bob` opens `/alice` and the api returns her activity with the day 2026-11-25 at `submitted` 2 and `passed` 1, current streak 4 and longest streak 9
- **THEN** the Overview shows the section "Activity" whose 2026-11-25 cell, hovered or focused, shows "2026-11-25", "2 submitted" and "1 passed", and the streaks 4 and 9 days

#### Scenario: Viewer's time zone
- **WHEN** a visitor whose browser is set to `America/New_York` opens `/alice`
- **THEN** the page requests `/api/v1/users/alice/activity?tz=America%2FNew_York`

#### Scenario: Anonymous visitor
- **WHEN** a signed-out visitor opens `/alice`, whose profile is `public` and who shares her activity
- **THEN** the section "Activity" is shown

#### Scenario: Not shared
- **WHEN** `bob` opens `/alice` and the api answers 404 for her activity and 200 for her profile
- **THEN** the Overview shows her stats and newest katas and no section "Activity", and not the not-found page

#### Scenario: Own activity not shared
- **WHEN** `bob`, who does not share his activity, opens `/bob`
- **THEN** the section "Activity" shows his heatmap and streaks with the note "Only you can see this" linking to `/bob/settings#profile`

#### Scenario: Activity fails
- **WHEN** the api answers 500 for the activity of `/alice`
- **THEN** the section "Activity" shows an error with a retry and the stats and newest katas are shown

## MODIFIED Requirements

### Requirement: Profile settings
`/<handle>/settings` SHALL be, as the Settings tab of the own profile, one page of stacked sections Profile, Security, Tokens, Applications and Notifications, in this order, preceded by links to each section; each section SHALL have the anchor `#profile`, `#security`, `#tokens`, `#applications` or `#notifications`, and opening the page with an anchor SHALL bring that section into view. In these sections signed-in users SHALL be able to change their handle, display name, tagline and profile visibility, including returning to the instance default whose current value is shown, and switch the sharing of their activity on their profile; change or set their password; link and unlink OIDC identities; create, list and delete personal access tokens; and list and disconnect connected applications. The tagline field SHALL state its 80-character limit, and a cleared field SHALL send an empty tagline. The activity switch SHALL be labelled "Show my activity on my profile" and SHALL state that it shares days and counts but no kata names. After a handle change the address SHALL become `/<new handle>/settings#profile` without a history entry. A created token's value SHALL be shown once with a copy control and SHALL NOT be kept after leaving the page. Unlinking, deleting a token and disconnecting an application SHALL ask for confirmation.

#### Scenario: Sections
- **WHEN** `bob` opens `/bob/settings`
- **THEN** the page shows the sections Profile, Security, Tokens, Applications and Notifications one below the other, without sub-tabs

#### Scenario: Anchor
- **WHEN** `bob` opens `/bob/settings#tokens`
- **THEN** the Tokens section is in view

#### Scenario: Visibility back to default
- **WHEN** a user selects the instance default visibility and saves
- **THEN** the api receives `profileVisibility` `null`

#### Scenario: Set and clear tagline
- **WHEN** a user types `I like trains` into the tagline field and saves, then empties it and saves
- **THEN** the api receives tagline `I like trains`, then an empty tagline

#### Scenario: Hide activity
- **WHEN** `bob`, whose account has `showActivity` `true`, turns off "Show my activity on my profile" and saves
- **THEN** the api receives `showActivity` `false`, and the switch is off when the page is opened again

#### Scenario: Handle changed
- **WHEN** `bob` changes his handle to `bobby` and saves
- **THEN** the address becomes `/bobby/settings#profile`

#### Scenario: Token shown once
- **WHEN** a user creates a token named `laptop git` with scope `git:write`
- **THEN** the page shows the `katalog_pat_` value once, and after navigating away and back the list shows the token without its value

#### Scenario: Link a provider
- **WHEN** `bob`, without a `dex` identity, opens `/bob/settings`
- **THEN** the Security section links to `/api/v1/auth/oidc/dex/start?mode=link&returnTo=%2Fbob%2Fsettings%23security`

#### Scenario: Last sign-in method
- **WHEN** unlinking answers 409 with code `last_identity`
- **THEN** the page explains that a password or another provider is needed first

### Requirement: Dashboard
`/dashboard` SHALL show the signed-in user's own activity from `GET /api/v1/me/activity`, requested for the browser's time zone: a heatmap with one cell per day of the activity window in week columns starting on Monday, shaded in five levels by the day's total activity, whose cells reveal the day and its count per kind on pointer hover and on keyboard focus, and which is operable with a single tab stop and the arrow keys; headline numbers for katas passed, open attempts, submissions, the current and longest streak and the estimated practice time, plus kata versions published and reviews posted when either is non-zero; a graph of the last 12 weeks with one bar per week stacked by kind; and the languages and tools of passed katas with their technology icons and counts, their topics and the mix of difficulties. Each chart SHALL have a text alternative. The page SHALL show, above its other sections, a link to the catalogue `/katas`. The page SHALL also show the three most recently active open attempts as attempt rows, linking to the attempt and to `/katas/attempts`. The activity and the open attempts SHALL load and fail independently and SHALL offer a next action when empty, and both SHALL refresh on `attempt.updated`, `submission.created`, `review.posted` and `kata.version.published`. Of the dashboard, only the heatmap and the current and longest streak SHALL appear on the profile, as its shared activity; the other headline numbers, the weekly graph, the coverage of passed katas and the open attempts SHALL NOT appear on any profile.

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

#### Scenario: Private parts stay private
- **WHEN** `alice` opens `/bob`, who shares his activity and has passed two Go katas with five open attempts
- **THEN** the profile shows his heatmap and streaks but not the number of katas he passed or of his open attempts, his practice time, the weekly graph, his languages or any of his attempts
