## MODIFIED Requirements

### Requirement: Roles and administration
Admin endpoints SHALL require a signed-in user with role `admin`. Admins SHALL be able to list users filtered by status, by role and by a search text matched case-insensitively as a substring of handle, email or display name, each entry stating the number of katas the user owns, the number of their attempts and the latest use of a live session, OAuth grant or access token of theirs, or none, paged by `after` (the id of the last user of the previous page) or by `offset` (0 or more), not both, and by `limit` (1 to 100, default 50), read a single user, approve or reject pending users, invite users by email, change a user's role, disable or re-enable a user, and list the configured OIDC providers with their id, name, issuer, client id, provisioning mode and redirect URI but never their secret. Approving SHALL activate a pending user and notify them by email when they have one; rejecting SHALL delete a pending user. Inviting SHALL require password authentication and SHALL create an active user without a password who receives a link, valid for 7 days, to set one. No change SHALL leave the instance without an active admin. When `offset` is given, the answer SHALL contain `total`, the number of users the same request would yield without `offset` and `limit`, and `nextOffset`, which SHALL be `offset + limit` when that is less than `total` and `null` otherwise.

#### Scenario: Non-admin
- **WHEN** a signed-in user with role `user` requests an admin endpoint
- **THEN** it receives status 403 with code `forbidden`

#### Scenario: Approve pending user
- **WHEN** an admin approves a pending user
- **THEN** the user becomes active and can sign in

#### Scenario: Approve non-pending user
- **WHEN** an admin approves or rejects a user who is not pending
- **THEN** it receives status 409 with code `not_pending`

#### Scenario: Invite
- **WHEN** an admin invites handle `bob` with email `bob@example.com`
- **THEN** an active user `bob` without a password exists and an email with a set-password link is sent

#### Scenario: Disable user
- **WHEN** an admin disables a user
- **THEN** all of that user's sessions are deleted and the user cannot sign in

#### Scenario: Last admin
- **WHEN** an admin demotes or disables the only active admin
- **THEN** the request is refused with status 409 and code `last_admin`

#### Scenario: Search users
- **WHEN** an admin requests `GET /api/v1/admin/users?q=ALI&status=active`
- **THEN** the response lists the active users whose handle, email or display name contains `ali` in any case, and no others

#### Scenario: Filter by role
- **WHEN** an admin requests `GET /api/v1/admin/users?role=admin`
- **THEN** the response lists only users with role `admin`, and `role=root` is rejected with status 400 and code `bad_request`

#### Scenario: Counts and last seen
- **WHEN** `bob` owns one kata, has two attempts and a live session, and `carol` has none of these
- **THEN** `bob`'s entry has `katas` 1, `attempts` 2 and a `lastSeenAt` time, and `carol`'s has 0, 0 and `null`

#### Scenario: Wildcard characters are literal
- **WHEN** an admin searches with `q=a%b`
- **THEN** only users whose handle, email or display name contains `a%b` are listed

#### Scenario: Read one user
- **WHEN** an admin requests `GET /api/v1/admin/users/{id}` for an existing user
- **THEN** the response has the same fields as that user's list entry

#### Scenario: Unknown user
- **WHEN** an admin requests a user id that does not exist
- **THEN** it receives status 404 with code `not_found`

#### Scenario: OIDC provider overview
- **WHEN** an admin requests `GET /api/v1/admin/oidc-providers` on an instance with provider `dex`
- **THEN** the entry has id, name, issuer, client id, provisioning mode and the redirect URI `<public URL>/api/v1/auth/oidc/dex/callback`, and the response contains no client secret

#### Scenario: Users by offset
- **WHEN** 12 users exist and an admin requests `GET /api/v1/admin/users?offset=10&limit=10`
- **THEN** the answer holds 2 users with `total` 12 and `nextOffset` `null`, and `offset` together with `after` is rejected with status 400 and code `bad_request`
