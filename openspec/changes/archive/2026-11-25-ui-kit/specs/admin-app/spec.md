## ADDED Requirements

### Requirement: Admin layout
Admin pages SHALL use the same application shell as the public application: a top bar with the application and instance names, a link to the public site, the theme control and a user menu offering sign-out, and a side navigation grouped into People (users, approvals with the number of pending users), Content (personas, agent definitions, repositories) and Instance (settings, OIDC providers) that marks the entry of the current page. The forbidden and not-configured pages SHALL show no side navigation.

#### Scenario: Same shell as the public application
- **WHEN** an admin opens `/users` and then `https://www.<domain>/dashboard`
- **THEN** both pages show the same top bar, theme control, user menu and side navigation layout, differing only in their entries

#### Scenario: Pending count in the navigation
- **WHEN** an admin opens `/users` while 3 users are pending
- **THEN** the Approvals entry of the side navigation shows 3

#### Scenario: Not an admin
- **WHEN** a signed-in user with role `user` opens the admin app
- **THEN** the page has no side navigation

## MODIFIED Requirements

### Requirement: Admin link in the public app
The public application SHALL show signed-in admins a link to the admin URL in its navigation when the instance reports one, and SHALL show it to no one else.

#### Scenario: Admin sees the link
- **WHEN** an admin is signed in on `www` and the instance reports an admin URL
- **THEN** the navigation links to the admin URL

#### Scenario: User does not
- **WHEN** a user with role `user` is signed in on `www`
- **THEN** the navigation has no admin link
