## MODIFIED Requirements

### Requirement: Admin layout
Admin pages SHALL use the application shell of the public application, with its top bar showing the application and instance names, a link to the public site and a user menu offering the theme choice and sign-out, and SHALL add a side navigation grouped into People (users, approvals with the number of pending users), Content (personas, agent definitions, repositories) and Instance (settings, AI, OIDC providers) that marks the entry of the current page. On narrow viewports the side navigation SHALL be hidden behind a button that states whether it is expanded. The forbidden page SHALL show no side navigation. Admin pages SHALL head their content with the neutral page header band of the public application.

#### Scenario: Shared shell with its own navigation
- **WHEN** an admin opens `/users` and then `/dashboard` of the public application
- **THEN** both pages show the same top bar layout, the theme choice in the user menu and the skip link, and only the admin page shows a side navigation

#### Scenario: Pending count in the navigation
- **WHEN** an admin opens `/users` while 3 users are pending
- **THEN** the Approvals entry of the side navigation shows 3

#### Scenario: Narrow viewport
- **WHEN** an admin on a narrow viewport activates the navigation button
- **THEN** the side navigation is shown and the button reports itself as expanded

#### Scenario: Not an admin
- **WHEN** a signed-in user with role `user` opens the admin app
- **THEN** the page has no side navigation

#### Scenario: AI entry
- **WHEN** an admin opens `/ai`
- **THEN** the Instance group of the side navigation lists Settings, AI and OIDC providers, with AI marked current

#### Scenario: Page header band
- **WHEN** an admin opens `/users`, and then `/ai`
- **THEN** each page is headed by a neutral band with a breadcrumb row, and on `/ai` the band includes its tabs
