# admin-app Specification

## Purpose
TBD - created by archiving change admin-app. Update Purpose after archive.
## Requirements
### Requirement: Admin application
The `admin` application SHALL be served on the admin host, SHALL call the api only by paths on its own origin with the session cookie, and SHALL obtain the public and admin URLs from the public instance information.

#### Scenario: Same-origin call
- **WHEN** an admin opens `https://admin.<domain>/users`
- **THEN** the user list is requested from `https://admin.<domain>/api/v1/admin/users` with the session cookie and without an `Authorization` header

### Requirement: Admin access
Every page except the forbidden page SHALL require a signed-in admin. A signed-out visitor SHALL be sent to the public app's sign-in page with the requested admin URL as `returnTo`, and SHALL return to it after signing in. A signed-in user without the admin role SHALL see a page stating so, offering sign-out, and the application SHALL call no admin endpoint for them. When the instance reports no admin URL, the application SHALL state which configuration is missing instead of offering sign-in.

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `https://admin.<domain>/approvals`
- **THEN** the browser is sent to `https://www.<domain>/signin?returnTo=https://admin.<domain>/approvals`

#### Scenario: Round trip
- **WHEN** that visitor signs in as an admin with a password or an OIDC provider
- **THEN** the browser ends on `https://admin.<domain>/approvals` showing the pending users

#### Scenario: Not an admin
- **WHEN** a signed-in user with role `user` opens `https://admin.<domain>/users`
- **THEN** the page states that the user is not an admin and no `/api/v1/admin/` request is made

#### Scenario: Admin URL not configured
- **WHEN** the instance reports `urls.admin` `null` and a signed-out visitor opens the admin app
- **THEN** the page names `KATALOG_ADMIN_URL` and `KATALOG_COOKIE_DOMAIN` and no sign-in redirect happens

### Requirement: User administration pages
The application SHALL list users with a search text and a status filter kept in the page URL and load further pages on request; show a user's details and sign-in methods; change a user's role; disable and re-enable a user after confirmation; approve a pending user; and reject a pending user after a confirmation stating that the account is deleted. It SHALL show the number of pending users in its navigation and list them on an approvals page with approve and reject actions. It SHALL offer inviting a user by handle, email and role only while password authentication is enabled. The pending count, the approvals page and the user list SHALL refresh on `admin.users.changed`, the list keeping its search, filter and the rows loaded on request.

#### Scenario: Search in the URL
- **WHEN** an admin opens `/users?q=ali&status=pending`
- **THEN** the api is asked for users with `q=ali` and `status=pending`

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

### Requirement: Instance settings page
The application SHALL let admins edit the instance name, password authentication, self-signup, legal links and default profile visibility, sending only changed fields, and SHALL make self-signup unavailable in the form while password authentication is off. It SHALL offer rebuilding the search index and report the number of katas queued, or that semantic search is not configured or not reachable.

#### Scenario: Password off clears self-signup
- **WHEN** an admin unticks password authentication
- **THEN** self-signup is unticked and disabled in the form

#### Scenario: Lock-out refused
- **WHEN** saving answers 409 with code `last_sign_in_method`
- **THEN** the page explains that an admin needs a linked OIDC identity first

#### Scenario: Reindex
- **WHEN** an admin rebuilds the search index and the api answers 202 with 12 queued
- **THEN** the page states that 12 katas are queued

#### Scenario: Semantic search off
- **WHEN** the reindex answers 409 with code `semantic_search_off`
- **THEN** the page states that semantic search is not configured

### Requirement: OIDC providers page
The application SHALL show the configured OIDC providers read-only with name, id, issuer, client id, provisioning mode with its meaning, and the redirect URI with a copy control, and SHALL state that providers are configured through the environment.

#### Scenario: Provider shown
- **WHEN** the instance has provider `dex` with provisioning `approval`
- **THEN** the page lists it with its redirect URI and explains that new users wait for approval

### Requirement: Personas and agent definitions pages
The application SHALL list platform personas and platform agent definitions with title, summary, reference and clone URL, SHALL flag a platform repository of that kind that has no indexed definition, and SHALL create a new platform repository of that kind by name, showing its clone URL.

#### Scenario: Unindexed persona repository
- **WHEN** the platform repository `katalog/strict-mentor` of kind `persona` exists but no persona is indexed for it
- **THEN** the personas page lists it as not indexed yet with its clone URL

#### Scenario: Create agent repository
- **WHEN** an admin creates the agent repository `cursor`
- **THEN** the api receives owner `katalog`, name `cursor`, kind `agent` and visibility `signed_in`, and the page shows the new clone URL

### Requirement: Repositories page
The application SHALL list repositories read-only with owner, name, kind, visibility, creation time and clone URL, filtered by kind, owner and name kept in the page URL, and SHALL state that workspaces are not listed.

#### Scenario: Filter by kind
- **WHEN** an admin opens `/repositories?kind=kata`
- **THEN** the api is asked for repositories of kind `kata`

### Requirement: Admin link in the public app
The public application SHALL show signed-in admins a link to the admin URL in its navigation when the instance reports one, and SHALL show it to no one else.

#### Scenario: Admin sees the link
- **WHEN** an admin is signed in on `www` and the instance reports an admin URL
- **THEN** the navigation links to the admin URL

#### Scenario: User does not
- **WHEN** a user with role `user` is signed in on `www`
- **THEN** the navigation has no admin link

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

