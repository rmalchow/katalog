## MODIFIED Requirements

### Requirement: Public profile page
`/<handle>` SHALL show the profile the api returns for that handle together with the katas the api lists for that owner. A line directly under the display name SHALL show the tagline as plain text, never interpreted as Markdown or HTML, followed by `|` and `Joined` with the join date as abbreviated month and year; without a tagline it SHALL show only `Joined` and the date. A handle the api does not return, or that is not a valid handle, SHALL show the not-found page. Fixed application paths SHALL take precedence over handles.

#### Scenario: Visible profile
- **WHEN** a visitor opens `/alice` and the api returns her profile
- **THEN** the page shows her handle, display name, tagline line and her listed katas

#### Scenario: Tagline and join date
- **WHEN** the api returns tagline `I like trains` and join date 2019-12-03 for `/alice`
- **THEN** the line under her name reads `I like trains | Joined Dec 2019`

#### Scenario: No tagline
- **WHEN** the api returns an empty tagline for `/bob`
- **THEN** the line under his name reads `Joined` and the month and year only, without `|`

#### Scenario: Markup in tagline
- **WHEN** the tagline is `<b>hi</b> **x**`
- **THEN** the page shows that text literally

#### Scenario: Hidden profile
- **WHEN** the api answers 404 for `/carol`
- **THEN** the not-found page is shown

#### Scenario: Fixed path
- **WHEN** a visitor opens `/katas`
- **THEN** the catalogue is shown, not a profile

### Requirement: Account pages
Signed-in users SHALL be able to change their handle, display name, tagline and profile visibility, including returning to the instance default whose current value is shown; change or set their password; link and unlink OIDC identities; create, list and delete personal access tokens; and list and disconnect connected applications. The tagline field SHALL state its 80-character limit, and a cleared field SHALL send an empty tagline. A created token's value SHALL be shown once with a copy control and SHALL NOT be kept after leaving the page. Unlinking, deleting a token and disconnecting an application SHALL ask for confirmation.

#### Scenario: Visibility back to default
- **WHEN** a user selects the instance default visibility and saves
- **THEN** the api receives `profileVisibility` `null`

#### Scenario: Set and clear tagline
- **WHEN** a user types `I like trains` into the tagline field and saves, then empties it and saves
- **THEN** the api receives tagline `I like trains`, then an empty tagline

#### Scenario: Token shown once
- **WHEN** a user creates a token named `laptop git` with scope `git:write`
- **THEN** the page shows the `katalog_pat_` value once, and after navigating away and back the list shows the token without its value

#### Scenario: Link a provider
- **WHEN** a user without a `dex` identity opens `/account/security`
- **THEN** the page links to `/api/v1/auth/oidc/dex/start?mode=link&returnTo=%2Faccount%2Fsecurity`

#### Scenario: Last sign-in method
- **WHEN** unlinking answers 409 with code `last_identity`
- **THEN** the page explains that a password or another provider is needed first
