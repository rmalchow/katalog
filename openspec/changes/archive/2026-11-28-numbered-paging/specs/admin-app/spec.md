## MODIFIED Requirements

### Requirement: User administration pages
The application SHALL list users with a search text, a status filter and a role filter kept in the page URL, paged as the List paging requirement of the public application defines, showing per user the handle, display name, email and whether it is verified, role, status, number of katas owned, number of attempts, when last seen and when joined; show a user's details and sign-in methods; change a user's role; disable and re-enable a user after confirmation; approve a pending user; and reject a pending user after a confirmation stating that the account is deleted. It SHALL show the number of pending users in its navigation and list them on an approvals page with approve and reject actions. It SHALL offer inviting a user by handle, email and role only while password authentication is enabled. The pending count, the approvals page and the user list SHALL refresh on `admin.users.changed`, the list keeping its search, filters and page.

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

#### Scenario: Users paged
- **WHEN** 23 users match and an admin activates page 3 on `/users?status=active`
- **THEN** the api is asked for users with `status=active`, `offset=20` and `limit=10`, the page shows "Showing 21–23 of 23" and the address becomes `/users?status=active&page=3`

### Requirement: Repositories page
The application SHALL list repositories read-only with owner, name, kind, visibility, creation time and clone URL, filtered by kind, owner and name kept in the page URL, paged as the List paging requirement of the public application defines, and SHALL state that workspaces are not listed.

#### Scenario: Filter by kind
- **WHEN** an admin opens `/repositories?kind=kata`
- **THEN** the api is asked for repositories of kind `kata`

#### Scenario: Repositories paged
- **WHEN** an admin opens `/repositories?kind=kata&page=2&size=20`
- **THEN** the api is asked for repositories of kind `kata` with `offset=20` and `limit=20`
