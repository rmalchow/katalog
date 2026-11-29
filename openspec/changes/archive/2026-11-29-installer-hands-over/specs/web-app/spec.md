## MODIFIED Requirements

### Requirement: Workspace pages
Signed-in users SHALL be able to list their workspaces at `/<handle>/workspaces`, as the Workspaces tab of the own profile, inside a section card, paged as the List paging requirement defines, with query text and one exclusive choice of all, outdated or up-to-date workspaces kept in the address, the default omitted, saying with active query text or choice and no workspaces that none match and offering to clear them; create one at `/<handle>/workspaces/new` by choosing a name, optionally an objective asked as "What do you want to achieve?", a persona from the listed personas and an agent from the listed agent definitions, and open a workspace page at `/<handle>/workspaces/<id>` that shows its objective, persona, agent, generation state, whether it is outdated, how to set it up on a computer, a control to edit the objective, a control to regenerate it, optionally with another persona or agent, and a danger zone, unlocked by typing the workspace's name, with a control to delete the workspace after a confirmation, which then shows the workspaces list. Each entry of the list SHALL show the workspace's objective when it has one. When the instance reports an install script, the setup SHALL be the single command `curl -fsSL <installScript> | sh -s -- <owner>/<name>` with a disclosure explaining that it installs the CLI, logs in, asks a few questions, sets the workspace up in the learner's Katalog folder and starts their coding agent in it, and how to read the script first, and a disclosure with the individual commands to install the CLI and run `katalog setup --instance <public URL> <owner>/<name>`; otherwise the page SHALL show those individual commands. With the single command the page SHALL also show the uninstall command `curl -fsSL <public URL>/uninstall.sh | sh`. No setup instruction SHALL require a Go toolchain. A persona or agent named in the creation page's query SHALL be preselected when listed. The list SHALL refresh on `workspace.updated` and `workspace.deleted` keeping the page shown, and a workspace page SHALL refresh on `workspace.updated` for its workspace and SHALL say on `workspace.deleted` for its workspace that it was deleted, linking to the list.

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

#### Scenario: Uninstall line
- **WHEN** the instance reports `installScript` `https://www.katalog.acmealias.org/install.sh` and `bob` opens his workspace `my-go-workspace`
- **THEN** the page also shows `curl -fsSL https://www.katalog.acmealias.org/uninstall.sh | sh` with a copy control

#### Scenario: No install script
- **WHEN** the instance reports `installScript` `null` and `cliInstall` `brew install katalog`
- **THEN** the page shows the individual steps, `brew install katalog` and `katalog setup --instance <public URL> bob/my-go-workspace`, and no one-line command

#### Scenario: Setup explained
- **WHEN** `bob` opens the disclosure of the one-line setup
- **THEN** it says that the command installs the CLI, logs in, asks a few questions and starts his coding agent in the workspace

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

### Requirement: Dashboard
`/dashboard` SHALL show the signed-in user's own activity from `GET /api/v1/me/activity`, requested for the browser's time zone: a heatmap with one cell per day of the activity window in week columns starting on Monday, shaded in five levels by the day's total activity, whose cells reveal the day and its count per kind on pointer hover and on keyboard focus, and which is operable with a single tab stop and the arrow keys; headline numbers for katas passed, open attempts, submissions, the current and longest streak and the estimated practice time, plus kata versions published and reviews posted when either is non-zero, each headline number as a tile with an accent bar and the current streak in the warm accent with the last seven days, active days marked, named to assistive technology; a graph of the last 12 weeks with one bar per week stacked by kind; and a tag cloud of what the passed katas covered, one tag per language, tool, topic and difficulty with at least one passed kata, coloured by its category (languages and tools, topics, difficulty) with a legend, all tags the same size, showing its number of passed katas, ordered by that number descending, wrapping without scrolling, showing technology icons for languages and tools, naming its value, category and number to assistive technology, and linking to the catalogue filtered by its value. Each chart SHALL have a text alternative. The page SHALL show, above its other sections, a link to the catalogue `/katas`. The page SHALL also show the three most recently active open attempts as attempt rows, linking to the attempt and to `/katas/attempts`. The activity and the open attempts SHALL load and fail independently and SHALL offer a next action when empty, the open attempts with the empty-state illustration, and both SHALL refresh on `attempt.updated`, `submission.created`, `review.posted` and `kata.version.published`. The page SHALL end with an Installation section: when the instance reports an install script, the single command `curl -fsSL <installScript> | sh` with a copy control, saying that it installs the CLI, logs in, asks a few questions and starts the learner's coding agent in a workspace, followed by the uninstall command `curl -fsSL <public URL>/uninstall.sh | sh`; otherwise the individual commands to install the CLI and run `katalog setup --instance <public URL>`. Of the dashboard, only the heatmap and the current and longest streak SHALL appear on the profile, as its shared activity; the other headline numbers, the weekly graph, the coverage of passed katas and the open attempts SHALL NOT appear on any profile.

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

#### Scenario: Installation section
- **WHEN** the instance reports `installScript` `https://www.ktlg.dev/install.sh` and `bob` opens `/dashboard`
- **THEN** the last section shows `curl -fsSL https://www.ktlg.dev/install.sh | sh` and `curl -fsSL https://www.ktlg.dev/uninstall.sh | sh`, each with a copy control, and no separate login or `setup-git` step

#### Scenario: Installation without install script
- **WHEN** the instance reports `installScript` `null` and `cliInstall` `brew install katalog`
- **THEN** the last section shows `brew install katalog` and `katalog setup --instance <public URL>`
