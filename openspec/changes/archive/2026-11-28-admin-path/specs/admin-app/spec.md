## MODIFIED Requirements

### Requirement: Admin application
The `admin` application SHALL be served below the path `/admin` of every origin the public site is served on, SHALL call the api only by paths on its own origin with the session cookie, and SHALL link to the public application by paths on its own origin. A request to the former admin host SHALL be redirected to the same path and query below `/admin` of the public site. Page paths of the admin application in this specification are relative to `/admin`.

#### Scenario: Same-origin call
- **WHEN** an admin opens `https://www.<domain>/admin/users`
- **THEN** the user list is requested from `https://www.<domain>/api/v1/admin/users` with the session cookie and without an `Authorization` header

#### Scenario: Extra origin
- **WHEN** an admin signed in on the extra origin `https://www.katalog.localhost` opens `https://www.katalog.localhost/admin/users`
- **THEN** the user list is shown without another sign-in

#### Scenario: Former admin host
- **WHEN** a browser opens `https://admin.<domain>/users?status=pending`
- **THEN** it is redirected to `https://www.<domain>/admin/users?status=pending`

### Requirement: Admin access
Every page except the forbidden page SHALL require a signed-in admin. A signed-out visitor SHALL be sent to the public app's sign-in page on the same origin with the requested admin path as `returnTo`, and SHALL return to it after signing in. A signed-in user without the admin role SHALL see a page stating so, offering sign-out, and the application SHALL call no admin endpoint for them.

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `https://www.<domain>/admin/approvals`
- **THEN** the browser is sent to `https://www.<domain>/signin?returnTo=%2Fadmin%2Fapprovals`

#### Scenario: Round trip
- **WHEN** that visitor signs in as an admin with a password or an OIDC provider
- **THEN** the browser ends on `https://www.<domain>/admin/approvals` showing the pending users

#### Scenario: Not an admin
- **WHEN** a signed-in user with role `user` opens `https://www.<domain>/admin/users`
- **THEN** the page states that the user is not an admin and no `/api/v1/admin/` request is made

### Requirement: User administration pages
The application SHALL list users with a search text, a status filter and a role filter kept in the page URL and load further pages on request, showing per user the handle, display name, email and whether it is verified, role, status, number of katas owned, number of attempts, when last seen and when joined; show a user's details and sign-in methods; change a user's role; disable and re-enable a user after confirmation; approve a pending user; and reject a pending user after a confirmation stating that the account is deleted. It SHALL show the number of pending users in its navigation and list them on an approvals page with approve and reject actions. It SHALL offer inviting a user by handle, email and role only while password authentication is enabled. The pending count, the approvals page and the user list SHALL refresh on `admin.users.changed`, the list keeping its search, filters and the rows loaded on request.

#### Scenario: Search in the URL
- **WHEN** an admin opens `/users?q=ali&status=pending`
- **THEN** the api is asked for users with `q=ali` and `status=pending`

#### Scenario: Role filter
- **WHEN** an admin opens `/users?role=admin`
- **THEN** the api is asked for users with `role=admin`

#### Scenario: Row content
- **WHEN** the api lists `alice` with email `alice@example.com` verified, 1 kata, 2 attempts and last seen two days ago
- **THEN** her row shows `@alice`, the email marked verified, 1, 2, "2 days ago" and her joining date

#### Scenario: Approve from the approvals page
- **WHEN** an admin approves `carol` on `/approvals`
- **THEN** `carol` disappears from the list and the pending count decreases by one

#### Scenario: Reject needs confirmation
- **WHEN** an admin presses reject for a pending user
- **THEN** nothing is sent until the admin confirms that the account will be deleted

#### Scenario: Last admin
- **WHEN** demoting a user answers 409 with code `last_admin`
- **THEN** the page explains that another admin is needed first

#### Scenario: Invitation unavailable
- **WHEN** password authentication is disabled and an admin opens `/users/new`
- **THEN** the page explains that invitations need password sign-in and shows no form

#### Scenario: Sign-up arrives live
- **WHEN** an admin has `/approvals` open showing 3 pending users and `dave` signs up and awaits approval
- **THEN** `dave` appears in the list and the navigation shows 4 without a reload

#### Scenario: Another admin decides
- **WHEN** two admins have `/approvals` open and one approves `carol`
- **THEN** `carol` disappears from the other admin's list without a reload

### Requirement: Admin link in the public app
The public application SHALL offer signed-in admins an Admin entry in the user menu and an Administration tab, last in the settings' row of tabs, at `/<handle>/settings/administration`, both linking to `/admin`, and SHALL show neither to anyone else, for whom that address SHALL redirect to `/<handle>/settings/profile`.

#### Scenario: Admin sees the link
- **WHEN** an admin `root-admin` opens the user menu and `/root-admin/settings/administration`
- **THEN** the user menu has an entry Admin linking to `/admin`, and the settings have a tab Administration whose section links to `/admin`

#### Scenario: User does not
- **WHEN** a user with role `user` opens the user menu and their settings page
- **THEN** the user menu has no Admin entry, the settings have no tab Administration, and `/<handle>/settings/administration` redirects to `/<handle>/settings/profile`

### Requirement: Admin layout
Admin pages SHALL use the application shell of the public application, with its top bar showing the application and instance names, a link to the public site and a user menu offering the theme choice and sign-out, and SHALL add a side navigation grouped into People (users, approvals with the number of pending users), Content (personas, agent definitions, repositories) and Instance (settings, OIDC providers) that marks the entry of the current page. On narrow viewports the side navigation SHALL be hidden behind a button that states whether it is expanded. The forbidden page SHALL show no side navigation.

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
