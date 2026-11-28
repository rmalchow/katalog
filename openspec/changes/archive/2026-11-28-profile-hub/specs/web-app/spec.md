## RENAMED Requirements

- FROM: `### Requirement: Public profile page`
- TO: `### Requirement: Profile page`

- FROM: `### Requirement: Account pages`
- TO: `### Requirement: Profile settings`

- FROM: `### Requirement: Account inbox`
- TO: `### Requirement: Profile inbox`

- FROM: `### Requirement: Notification settings page`
- TO: `### Requirement: Notification settings`

## ADDED Requirements

### Requirement: Own profile tabs
A user's own profile SHALL offer, after Overview and Katas, the tabs Inbox at `/<handle>/inbox`, labelled with the number of unread inbox notifications when there are any, Attempts at `/<handle>/attempts`, Workspaces at `/<handle>/workspaces` and Settings at `/<handle>/settings`. The Attempts tab SHALL show the list of the Katas page's My attempts tab, with its filter and paging kept in the tab's own address. These tabs and every address below them SHALL be offered only to the profile's user: to any other signed-in user they SHALL show the not-found page without the profile's header, exactly as for a handle that does not exist, and a signed-out visitor SHALL be sent to sign-in with the address as `returnTo` whatever the handle.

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

### Requirement: Handle-free addresses
`www` SHALL redirect a signed-in user, keeping the query parameters and without adding a history entry, from `/account` and `/account/profile` to `/<handle>/settings#profile`; from `/account/security`, `/account/tokens`, `/account/applications` and `/account/notifications` to `/<handle>/settings` with the anchor `#security`, `#tokens`, `#applications` or `#notifications`; from `/account/inbox` and `/account/inbox/<id>` to `/<handle>/inbox` and `/<handle>/inbox/<id>`; and from `/workspaces`, `/workspaces/new` and `/workspaces/<id>` to the same path below `/<handle>`, where `<handle>` is the user's own handle. A signed-out visitor SHALL be sent to sign-in with the old address as `returnTo`.

#### Scenario: Email link
- **WHEN** `alice` follows the link `https://www.katalog.acmealias.org/account/notifications` from a notification email
- **THEN** the browser shows `/alice/settings#notifications` with the Notifications section in view

#### Scenario: Query kept
- **WHEN** `bob` opens `/workspaces/new?persona=katalog/socratic-questioner`
- **THEN** the address becomes `/bob/workspaces/new?persona=katalog/socratic-questioner` and the persona is selected

#### Scenario: Inbox item
- **WHEN** `alice` opens `/account/inbox/0193d1?state=unread`
- **THEN** the address becomes `/alice/inbox/0193d1?state=unread`

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/account/tokens`
- **THEN** they are sent to `/signin?returnTo=%2Faccount%2Ftokens`, and after signing in as `bob` the browser shows `/bob/settings#tokens`

## MODIFIED Requirements

### Requirement: Profile page
`/<handle>` SHALL show the profile the api returns for that handle as one page with a header and a row of link tabs, the header kept in place when switching tabs. The header SHALL show the avatar, the display name, the handle and, below them, a line with the tagline as plain text, never interpreted as Markdown or HTML, followed by `|` and `Joined` with the join date as abbreviated month and year; without a tagline the line SHALL show only `Joined` and the date. Everyone who may see the profile SHALL be offered the tabs Overview at `/<handle>` and Katas at `/<handle>/katas`. Overview SHALL show the profile's stats, its owner's three newest katas the api lists, and a link to the Katas tab. Katas SHALL list the katas the api lists for that owner as kata rows without the owner, 10 at a time with further entries loaded on request and their number kept in the address as on the Katas page, marking drafts and private katas. A handle the api does not return, or that is not a valid handle, and any address below `/<handle>` that is not one of its tabs, SHALL show the not-found page. A handle written with other letter case than the profile's handle SHALL be replaced in the address by the profile's handle without a history entry. Fixed application paths SHALL take precedence over handles.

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
- **THEN** 10 kata rows without the owner are listed with a control loading more, and loading more changes the address to `/alice/katas?n=20`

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

### Requirement: Profile settings
`/<handle>/settings` SHALL be, as the Settings tab of the own profile, one page of stacked sections Profile, Security, Tokens, Applications and Notifications, in this order, preceded by links to each section; each section SHALL have the anchor `#profile`, `#security`, `#tokens`, `#applications` or `#notifications`, and opening the page with an anchor SHALL bring that section into view. In these sections signed-in users SHALL be able to change their handle, display name, tagline and profile visibility, including returning to the instance default whose current value is shown; change or set their password; link and unlink OIDC identities; create, list and delete personal access tokens; and list and disconnect connected applications. The tagline field SHALL state its 80-character limit, and a cleared field SHALL send an empty tagline. After a handle change the address SHALL become `/<new handle>/settings#profile` without a history entry. A created token's value SHALL be shown once with a copy control and SHALL NOT be kept after leaving the page. Unlinking, deleting a token and disconnecting an application SHALL ask for confirmation.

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

### Requirement: Profile inbox
`/<handle>/inbox` SHALL show, as the Inbox tab of the own profile, two separate cards of equal height side by side, about a quarter and three quarters wide: the signed-in user's inbox notifications, and the selected one. The first card SHALL hold the filter, the mark-all control and the list, newest first and scrolling inside the card when long, with unread ones marked, each showing title, a short text and age, with a filter for all or unread kept in the page URL and a control loading more; and the selected notification's title, time, text and links. Selecting a notification SHALL change the address to `/<handle>/inbox/<id>`, so that it can be linked, and SHALL mark it read. The selected notification SHALL offer marking it unread, and the list SHALL offer marking all shown notifications read. On narrow viewports the cards SHALL stack, showing either the list or the selected notification, the latter with a control returning to the list. Without notifications the page SHALL say so and link to the Notifications section of the settings. The page and the tab's unread count SHALL refresh on `notification.created` and `notification.read`.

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
- **THEN** the page says so and links to `/carol/settings#notifications`

#### Scenario: Two cards
- **WHEN** `alice` opens `/alice/inbox` at a viewport 1440 px wide
- **THEN** a card "Inbox" with the filter, "Mark all read" and the list stands left and a card for the selected notification ("Select a notification." until one is chosen) stands right, top-aligned and of equal height

#### Scenario: Phone
- **WHEN** `alice` opens `/alice/inbox/<id>` at a viewport 390 px wide
- **THEN** only the notification is shown, with a control back to the list

### Requirement: Notification settings
The Notifications section of the settings page SHALL show every notification type with its label and a description, and a switch per channel `inbox` and `email` showing the current preference, and SHALL save a changed switch at once with `PUT /api/v1/me/notification-preferences`, showing that it was saved or, on failure, the error and the switch's previous state. When the account has no verified email address, the section SHALL say that no email is sent until one is verified.

#### Scenario: Turn email off
- **WHEN** `alice` turns off email for `attempt_started`
- **THEN** the api receives a preference for `attempt_started` with `inbox` true and `email` false, and the page confirms the save

#### Scenario: No verified address
- **WHEN** `bob`, whose address is not verified, opens `/bob/settings#notifications`
- **THEN** the section says that emails are sent only to a verified address

### Requirement: Workspace pages
Signed-in users SHALL be able to list their workspaces at `/<handle>/workspaces`, as the Workspaces tab of the own profile, create one at `/<handle>/workspaces/new` by choosing a name, a persona from the listed personas and an agent from the listed agent definitions, and open a workspace page at `/<handle>/workspaces/<id>` that shows its persona, agent, generation state, whether it is outdated, how to set it up on a computer, and a control to regenerate it, optionally with another persona or agent. When the instance reports an install script, the setup SHALL be the single command `curl -fsSL <installScript> | sh -s -- <owner>/<name>` with a disclosure explaining what it does and how to read the script first, and a disclosure with the individual commands to install the CLI, log in, configure git and clone the workspace; otherwise the page SHALL show those individual commands. No setup instruction SHALL require a Go toolchain. A persona or agent named in the creation page's query SHALL be preselected when listed. The list SHALL refresh on `workspace.updated` and a workspace page on `workspace.updated` for its workspace.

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

### Requirement: Kata page
`/katas/<owner>/<name>` SHALL show the kata's public metadata, its versions and the objectives' titles and descriptions to everyone. The Overview tab SHALL show the kata's summary as a section of its own headed "Summary" above the instructions, and the header SHALL NOT repeat it. For signed-in users it SHALL also show the selected version's instructions, teacher instructions, objectives' checks, the user's own attempts at the kata, and a control that starts an attempt at the selected version and opens it. Signed-out visitors SHALL be offered sign-in in place of the content, and no content SHALL be requested for them. A suggested persona SHALL be shown as a hint, linking, when the persona exists, to the signed-in user's workspace creation page `/<handle>/workspaces/new` with that persona preselected. For a draft, the page SHALL be marked as a draft, SHALL have the tabs and the sidebar of a published kata, SHALL show on the Overview tab, in place of version content, how to clone the kata and publish the first version, and SHALL open on the Files tab at `main`.

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas/alice/go-worker-pool`
- **THEN** the page shows title, licence and objective titles, offers sign-in for the instructions, and makes no request for version content

#### Scenario: Signed in, latest version
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`
- **THEN** the page shows the latest version's rendered instructions and the checks of each objective

#### Scenario: Summary on the Overview
- **WHEN** anyone opens `/katas/alice/go-worker-pool`
- **THEN** the Overview tab shows a section headed "Summary" holding the summary from the kata's manifest above the instructions, and the header shows the title without the summary

#### Scenario: Older version selected
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool?version=v1.0.0`
- **THEN** the content of `v1.0.0` is shown and starting an attempt sends version `v1.0.0`

#### Scenario: Start attempt
- **WHEN** a signed-in user starts an attempt and the api answers 201 with id `0193d1`
- **THEN** the browser shows `/attempts/0193d1`

#### Scenario: Suggested persona
- **WHEN** `bob` opens a kata whose version suggests `socratic-questioner` and the persona `katalog/socratic-questioner` exists
- **THEN** the page names its title and links to `/bob/workspaces/new?persona=katalog/socratic-questioner`

#### Scenario: Unknown kata
- **WHEN** the api answers 404 for the kata
- **THEN** the not-found page is shown

#### Scenario: Owner opens a draft
- **WHEN** `alice` opens `/katas/alice/rust-lifetimes`, a draft with files on `main`
- **THEN** the page is marked as a draft, shows the tabs Overview, Files and Reviews with Files current and the sidebar beside the content, offers no attempt, and shows the files of `main`

#### Scenario: Draft overview
- **WHEN** `alice` switches to the Overview tab of her draft `alice/rust-lifetimes`
- **THEN** the tab shows the clone command and how to publish `v1.0.0` by pushing a tag, and no version content is requested

#### Scenario: Empty draft
- **WHEN** `alice` opens her draft whose repository has no commits
- **THEN** the page says that nothing has been pushed yet and shows the clone command

### Requirement: Application layout
Signed-in pages of `www` SHALL show a top bar with the instance name, the theme control and a user menu offering the profile, the inbox, the settings and sign-out, and a side navigation grouped into Learn (katas, dashboard, attempts), Build (own katas, workspaces) and Account (profile, settings and, for admins, the admin application) that marks the entry of the current page. The profile entry SHALL link to `/<handle>`, the settings entries to `/<handle>/settings`, the workspaces entry to `/<handle>/workspaces` and the inbox entries to `/<handle>/inbox`, `<handle>` being the user's own. The user menu's button SHALL show the number of unread inbox notifications when there are any, also in its accessible name, and the menu's inbox entry SHALL show it too; the number SHALL refresh on `notification.created` and `notification.read`. The top bar SHALL hold an inbox link to `/<handle>/inbox` with a counter bubble that is gray with 0 when nothing is unread and red with the number otherwise, the link's accessible name stating the count ("Inbox, 3 unread", "Inbox, no unread"); it SHALL refresh like the user menu's count. Signed-out visitors SHALL see the top bar with sign-in and, while sign-up is open, sign-up, and no side navigation. The sign-in, sign-up and email link pages SHALL show their form centred without side navigation. On narrow viewports the side navigation SHALL be hidden behind a button that states whether it is expanded.

#### Scenario: Current page marked
- **WHEN** `bob` opens `/bob/workspaces`
- **THEN** the side navigation lists Katas, Dashboard, Attempts, My katas, Workspaces, Profile and Settings, and marks Workspaces as the current page

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** the page has no side navigation and the top bar offers sign-in

#### Scenario: Narrow viewport
- **WHEN** a signed-in user on a narrow viewport activates the navigation button
- **THEN** the side navigation is shown and the button reports itself as expanded

#### Scenario: Unread count
- **WHEN** `alice` has 3 unread inbox notifications
- **THEN** the user menu's button shows 3 and its accessible name includes "3 unread notifications", and its inbox entry links to `/alice/inbox`

#### Scenario: Count follows
- **WHEN** `alice` marks a notification read in one tab
- **THEN** the count in her other open tabs drops to 2 without a reload

#### Scenario: Inbox link
- **WHEN** `alice` has no unread notifications and then `bob` starts an attempt at her kata
- **THEN** the top bar's inbox link leads to `/alice/inbox`, shows a gray 0 and is named "Inbox, no unread", and without a reload shows a red 1 and is named "Inbox, 1 unread"
