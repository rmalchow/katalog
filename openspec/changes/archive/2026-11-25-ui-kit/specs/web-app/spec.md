## ADDED Requirements

### Requirement: Application layout
Signed-in pages of `www` SHALL show a top bar with the instance name, the theme control and a user menu offering the profile, the account and sign-out, and a side navigation grouped into Learn (katas, dashboard, attempts), Build (own katas, workspaces) and Account (profile, account and, for admins, the admin application) that marks the entry of the current page. Signed-out visitors SHALL see the top bar with sign-in and, while sign-up is open, sign-up, and no side navigation. The sign-in, sign-up and email link pages SHALL show their form centred without side navigation. On narrow viewports the side navigation SHALL be hidden behind a button that states whether it is expanded.

#### Scenario: Current page marked
- **WHEN** `bob` opens `/workspaces`
- **THEN** the side navigation lists Katas, Dashboard, Attempts, My katas, Workspaces, Profile and Account, and marks Workspaces as the current page

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** the page has no side navigation and the top bar offers sign-in

#### Scenario: Narrow viewport
- **WHEN** a signed-in user on a narrow viewport activates the navigation button
- **THEN** the side navigation is shown and the button reports itself as expanded

### Requirement: Attempts page
`/attempts` SHALL list the signed-in user's attempts with kata, version, status, progress and last activity, each linking to its attempt page, and SHALL offer a filter for all, open or completed attempts that is kept in the page URL.

#### Scenario: Completed filter
- **WHEN** `bob` opens `/attempts?state=completed`
- **THEN** the page requests `/api/v1/attempts?state=completed` and lists the returned attempts

#### Scenario: No attempts
- **WHEN** the user has no attempts
- **THEN** the page links to `/katas`

### Requirement: Own katas page
`/katas/mine` SHALL list the signed-in user's katas including drafts, with each kata's latest version and, for published katas, the number of attempts started and passed, and SHALL load further katas on request.

#### Scenario: Draft listed
- **WHEN** `alice` owns the published kata `go-worker-pool` and the draft `rust-lifetimes`
- **THEN** `/katas/mine` lists both, marks `rust-lifetimes` as a draft and links `go-worker-pool` to its kata page

### Requirement: Component demo page
`www` SHALL serve at `/_kit` a page that shows every shared interface component in each of its states without calling the api, and SHALL NOT link to it from its navigation.

#### Scenario: Demo page
- **WHEN** a visitor opens `/_kit`
- **THEN** the page shows the shared components and makes no api request beyond those of the application shell

## MODIFIED Requirements

### Requirement: Theme and accessibility
The applications SHALL follow the system colour scheme by default and SHALL offer a choice of system, light or dark that is remembered in the browser when storage is available and applied before the first render. The choice SHALL be made with one control in the top bar that names the current choice and switches from system to light, light to dark and dark to system. Every interactive element SHALL be reachable and operable by keyboard with a visible focus indicator, every form control SHALL have a label, and after each navigation focus SHALL move to the new page's main heading. Animations SHALL be reduced to the minimum when the system requests reduced motion.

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
- **WHEN** the current choice is system and the user activates the theme control
- **THEN** the light theme is chosen and the control names light as the current choice

#### Scenario: Skip link
- **WHEN** a keyboard user presses Tab on a fresh page
- **THEN** the first focused element is a link that skips to the main content

#### Scenario: Focus after navigation
- **WHEN** a user follows a link from the dashboard to `/workspaces`
- **THEN** focus is on the page's main heading
