## MODIFIED Requirements

### Requirement: Profile settings
`/<handle>/settings` SHALL be, as the Settings tab of the own profile, a second row of tabs Profile, Security, Tokens, Applications and Notifications, in this order, using the profile's tab component and drawn smaller than the profile's tab row, each tab at `/<handle>/settings/<tab>` with `<tab>` one of `profile`, `security`, `tokens`, `applications` and `notifications` and showing only its section. `/<handle>/settings` SHALL redirect to `/<handle>/settings/profile`, and, opened with one of the anchors `#profile`, `#security`, `#tokens`, `#applications`, `#notifications` or `#administration`, to the tab of that name without the anchor; any other address below `/<handle>/settings` SHALL redirect to `/<handle>/settings/profile`. Redirects SHALL keep the query parameters and add no history entry. The settings SHALL have no heading of their own: the profile's heading is the page's first-level heading, and the shown section carries its section heading. Each section SHALL save on its own. In these sections signed-in users SHALL be able to change their handle, display name, tagline and profile visibility, including returning to the instance default whose current value is shown, and switch the sharing of their activity on their profile; change or set their password; link and unlink OIDC identities; create, list and delete personal access tokens; and list and disconnect connected applications. The tagline field SHALL state its 80-character limit, and a cleared field SHALL send an empty tagline. The activity switch SHALL be labelled "Show my activity on my profile" and SHALL state that it shares days and counts but no kata names. After a handle change the address SHALL become `/<new handle>/settings/profile` without a history entry. A created token's value SHALL be shown once with a copy control and SHALL NOT be kept after leaving the tab. Unlinking, deleting a token and disconnecting an application SHALL ask for confirmation.

#### Scenario: Tabs
- **WHEN** `bob` opens `/bob/settings`
- **THEN** the address becomes `/bob/settings/profile`, below the profile's tab row a smaller row of tabs Profile, Security, Tokens, Applications and Notifications is shown with Profile current, only the Profile section is shown, and no heading "Settings" is shown

#### Scenario: Old anchor
- **WHEN** `bob` opens `/bob/settings#tokens`
- **THEN** the address becomes `/bob/settings/tokens` and only the Tokens section is shown

#### Scenario: Unknown tab
- **WHEN** `bob` opens `/bob/settings/colours`
- **THEN** the address becomes `/bob/settings/profile`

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
- **THEN** the address becomes `/bobby/settings/profile`

#### Scenario: Token shown once
- **WHEN** a user creates a token named `laptop git` with scope `git:write`
- **THEN** the page shows the `katalog_pat_` value once, and after switching to another tab and back the list shows the token without its value

#### Scenario: Link a provider
- **WHEN** `bob`, without a `dex` identity, opens `/bob/settings/security`
- **THEN** the Security section links to `/api/v1/auth/oidc/dex/start?mode=link&returnTo=%2Fbob%2Fsettings%2Fsecurity`

#### Scenario: Last sign-in method
- **WHEN** unlinking answers 409 with code `last_identity`
- **THEN** the page explains that a password or another provider is needed first

### Requirement: Profile inbox
`/<handle>/inbox` SHALL show, as the Inbox tab of the own profile, two separate cards of equal height side by side, about a quarter and three quarters wide: the signed-in user's inbox notifications, and the selected one. The first card SHALL hold the filter, the mark-all control and the list, newest first and scrolling inside the card when long, with unread ones marked, each showing title, a short text and age, with a filter for all or unread kept in the page URL and a control loading more; and the selected notification's title, time, text and links. Selecting a notification SHALL change the address to `/<handle>/inbox/<id>`, so that it can be linked, and SHALL mark it read. The selected notification SHALL offer marking it unread, and the list SHALL offer marking all shown notifications read. On narrow viewports the cards SHALL stack, showing either the list or the selected notification, the latter with a control returning to the list. Without notifications the page SHALL say so and link to the Notifications tab of the settings. The page and the tab's unread count SHALL refresh on `notification.created` and `notification.read`.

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

### Requirement: Notification settings
The Notifications tab of the settings SHALL show every notification type with its label and a description, and a switch per channel `inbox` and `email` showing the current preference, and SHALL save a changed switch at once with `PUT /api/v1/me/notification-preferences`, showing that it was saved or, on failure, the error and the switch's previous state. When the account has no verified email address, the section SHALL say that no email is sent until one is verified.

#### Scenario: Turn email off
- **WHEN** `alice` turns off email for `attempt_started`
- **THEN** the api receives a preference for `attempt_started` with `inbox` true and `email` false, and the page confirms the save

#### Scenario: No verified address
- **WHEN** `bob`, whose address is not verified, opens `/bob/settings/notifications`
- **THEN** the section says that emails are sent only to a verified address

### Requirement: Handle-free addresses
`www` SHALL redirect a signed-in user, keeping the query parameters and without adding a history entry, from `/account` and `/account/profile` to `/<handle>/settings/profile`; from `/account/security`, `/account/tokens`, `/account/applications` and `/account/notifications` to `/<handle>/settings/security`, `/<handle>/settings/tokens`, `/<handle>/settings/applications` and `/<handle>/settings/notifications`; from `/account/inbox` and `/account/inbox/<id>` to `/<handle>/inbox` and `/<handle>/inbox/<id>`; and from `/workspaces`, `/workspaces/new` and `/workspaces/<id>` to the same path below `/<handle>`, where `<handle>` is the user's own handle. A signed-out visitor SHALL be sent to sign-in with the old address as `returnTo`.

#### Scenario: Email link
- **WHEN** `alice` follows the link `https://www.katalog.acmealias.org/account/notifications` from a notification email
- **THEN** the browser shows `/alice/settings/notifications` with the Notifications tab current

#### Scenario: Query kept
- **WHEN** `bob` opens `/workspaces/new?persona=katalog/socratic-questioner`
- **THEN** the address becomes `/bob/workspaces/new?persona=katalog/socratic-questioner` and the persona is selected

#### Scenario: Inbox item
- **WHEN** `alice` opens `/account/inbox/0193d1?state=unread`
- **THEN** the address becomes `/alice/inbox/0193d1?state=unread`

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/account/tokens`
- **THEN** they are sent to `/signin?returnTo=%2Faccount%2Ftokens`, and after signing in as `bob` the browser shows `/bob/settings/tokens`

### Requirement: Profile activity
The Overview tab of `/<handle>` SHALL show, below the profile's stats and above its newest katas, a section "Activity" with the user's shared activity from `GET /api/v1/users/{handle}/activity`, requested for the viewer's browser time zone: the heatmap of the Dashboard, whose cells reveal the day and its count per kind on pointer hover and on keyboard focus, and the current and longest streak. When the api answers 404 for the activity, the section SHALL be absent and the rest of the profile SHALL be shown as usual; any other failure SHALL show an error with a retry in the section only. On the viewer's own profile, when they do not share their activity, the section SHALL still be shown, with a muted note "Only you can see this" linking to the Profile tab of their settings.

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
- **THEN** the section "Activity" shows his heatmap and streaks with the note "Only you can see this" linking to `/bob/settings/profile`

#### Scenario: Activity fails
- **WHEN** the api answers 500 for the activity of `/alice`
- **THEN** the section "Activity" shows an error with a retry and the stats and newest katas are shown
