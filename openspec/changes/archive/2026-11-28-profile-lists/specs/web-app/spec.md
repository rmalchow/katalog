## MODIFIED Requirements

### Requirement: Profile page
`/<handle>` SHALL show the profile the api returns for that handle as one page with a header and a row of link tabs, the header kept in place when switching tabs. The header SHALL show the avatar, the display name, the handle and, below them, a line with the tagline as plain text, never interpreted as Markdown or HTML, followed by `|` and `Joined` with the join date as abbreviated month and year; without a tagline the line SHALL show only `Joined` and the date. Everyone who may see the profile SHALL be offered the tabs Overview at `/<handle>` and Katas at `/<handle>/katas`. Overview SHALL show the profile's stats, its owner's three newest katas the api lists, and a link to the Katas tab. Katas SHALL list, inside a section card, the katas the api lists for that owner as kata rows without the owner, marking drafts and private katas, 10 at a time with further entries loaded on request and their number kept in the address as on the Katas page. It SHALL offer the query text, filters and orders of the Own katas page, with suggestions requested from `GET /api/v1/katas/facets` with that owner and the tab's other active filters including the query text, kept in the tab's address with the default order omitted; with active query text or filters and no katas it SHALL say that no katas match and offer to clear them. A handle the api does not return, or that is not a valid handle, and any address below `/<handle>` that is not one of its tabs, SHALL show the not-found page. A handle written with other letter case than the profile's handle SHALL be replaced in the address by the profile's handle without a history entry. Fixed application paths SHALL take precedence over handles.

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
- **THEN** the page requests `/api/v1/katas` with `owner=alice`, `offset=0` and `limit=10`, lists 10 kata rows without the owner inside a section card with "Showing 10 of 12" and a control loading more, and loading more changes the address to `/alice/katas?n=20`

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

### Requirement: Workspace pages
Signed-in users SHALL be able to list their workspaces at `/<handle>/workspaces`, as the Workspaces tab of the own profile, inside a section card, 10 at a time with further entries loaded on request and their number kept in the address as on the Katas page, with query text and one exclusive choice of all, outdated or up-to-date workspaces kept in the address, the default omitted, saying with active query text or choice and no workspaces that none match and offering to clear them; create one at `/<handle>/workspaces/new` by choosing a name, a persona from the listed personas and an agent from the listed agent definitions, and open a workspace page at `/<handle>/workspaces/<id>` that shows its persona, agent, generation state, whether it is outdated, how to set it up on a computer, and a control to regenerate it, optionally with another persona or agent. When the instance reports an install script, the setup SHALL be the single command `curl -fsSL <installScript> | sh -s -- <owner>/<name>` with a disclosure explaining what it does and how to read the script first, and a disclosure with the individual commands to install the CLI, log in, configure git and clone the workspace; otherwise the page SHALL show those individual commands. No setup instruction SHALL require a Go toolchain. A persona or agent named in the creation page's query SHALL be preselected when listed. The list SHALL refresh on `workspace.updated` without dropping workspaces loaded on request and a workspace page on `workspace.updated` for its workspace.

#### Scenario: Create
- **WHEN** `bob` creates `my-go-workspace` with persona `katalog/socratic-questioner` and agent `katalog/claude-code`
- **THEN** the browser shows `/bob/workspaces/<id>` with the new workspace's setup command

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
- **THEN** the page requests `/api/v1/workspaces` with `offset=0` and `limit=10`, lists 10 inside a section card with "Showing 10 of 12" and a control loading more, and loading more changes the address to `/bob/workspaces?n=20`

#### Scenario: Workspaces filtered
- **WHEN** `bob` opens `/bob/workspaces?q=coach&outdated=true`
- **THEN** the page requests `/api/v1/workspaces` with `q=coach` and `outdated=true`, shows the search box with `coach` and the outdated choice selected

#### Scenario: No workspaces match
- **WHEN** `bob` opens `/bob/workspaces?q=cobol` and no workspace matches
- **THEN** the tab says that no workspaces match and offers to clear the filter, which navigates to `/bob/workspaces`
