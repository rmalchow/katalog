## MODIFIED Requirements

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
