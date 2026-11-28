## MODIFIED Requirements

### Requirement: Admin link in the public app
The public application SHALL show signed-in admins, when the instance reports an admin URL, an Administration section on their settings page linking to the admin URL, and SHALL show it to no one else; neither its top bar nor its user menu SHALL link to the admin application.

#### Scenario: Admin sees the link
- **WHEN** an admin `root-admin` opens `/root-admin/settings` and the instance reports an admin URL
- **THEN** the page has a section Administration linking to the admin URL, and the user menu has no admin entry

#### Scenario: User does not
- **WHEN** a user with role `user` opens their settings page
- **THEN** the page has no Administration section

### Requirement: Admin layout
Admin pages SHALL use the application shell of the public application, with its top bar showing the application and instance names, a link to the public site and a user menu offering the theme choice and sign-out, and SHALL add a side navigation grouped into People (users, approvals with the number of pending users), Content (personas, agent definitions, repositories) and Instance (settings, OIDC providers) that marks the entry of the current page. On narrow viewports the side navigation SHALL be hidden behind a button that states whether it is expanded. The forbidden and not-configured pages SHALL show no side navigation.

#### Scenario: Shared shell with its own navigation
- **WHEN** an admin opens `/users` and then `https://www.<domain>/dashboard`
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
