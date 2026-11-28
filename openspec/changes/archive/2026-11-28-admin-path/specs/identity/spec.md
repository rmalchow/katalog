## MODIFIED Requirements

### Requirement: Browser sessions
A sign-in SHALL create a server-side session identified by an unguessable random token, of which only a hash is stored. The token SHALL be sent in a cookie that is `HttpOnly`, `SameSite=Lax`, and `Secure` when the public URL uses https. The cookie SHALL carry the configured cookie domain when the request's host is that domain or a subdomain of it, and SHALL be host-only otherwise. The configured cookie domain SHALL be a domain name containing a dot that equals the public URL's host or is a parent of it; otherwise the api SHALL refuse to start. A request carrying several session cookies SHALL be authenticated by any one of them that belongs to a live session, and clearing the session cookie SHALL remove both the domain-scoped and the host-only cookie. Sessions SHALL expire after the configured lifetime of inactivity. Only active users SHALL have sessions. Signing out SHALL delete the session. Changing a password SHALL delete the user's other sessions; resetting a password or disabling the user SHALL delete all of them.

#### Scenario: Authenticated request
- **WHEN** a request carries the cookie of a live session of an active user
- **THEN** it is handled as that user

#### Scenario: Expired session
- **WHEN** a request carries the cookie of an expired session
- **THEN** it is handled as anonymous

#### Scenario: Sign-out
- **WHEN** a signed-in client posts to sign out
- **THEN** it receives status 204, the session is deleted and the cookie is cleared

#### Scenario: No session for protected endpoint
- **WHEN** an anonymous client requests an endpoint that requires a user
- **THEN** it receives status 401 with code `unauthorized`

#### Scenario: Host-only by default
- **WHEN** no cookie domain is configured and a user signs in
- **THEN** the session cookie has no `Domain` attribute

#### Scenario: Cookie domain configured
- **WHEN** `KATALOG_COOKIE_DOMAIN=katalog.acmealias.org` is set and a user signs in at `https://www.katalog.acmealias.org`
- **THEN** the session cookie carries `Domain=katalog.acmealias.org` and a request to `https://katalog.acmealias.org/api/v1/me` with it is handled as that user

#### Scenario: Cookie domain outside the public host
- **WHEN** the public URL is `https://www.katalog.acmealias.org` and `KATALOG_COOKIE_DOMAIN=example.org`
- **THEN** the api refuses to start with an error naming `KATALOG_COOKIE_DOMAIN`

#### Scenario: Stale host-only cookie next to a valid one
- **WHEN** a request carries a session cookie of a deleted session and a session cookie of a live session, in either order
- **THEN** it is handled as the live session's user

#### Scenario: Sign-out clears both cookies
- **WHEN** a cookie domain is configured and a signed-in client signs out
- **THEN** the response clears the session cookie both with and without the `Domain` attribute

#### Scenario: Host outside the cookie domain
- **WHEN** `KATALOG_COOKIE_DOMAIN=katalog.acmealias.org` is set and a user signs in at `https://www.katalog.localhost`
- **THEN** the session cookie has no `Domain` attribute and a request to `https://www.katalog.localhost/api/v1/me` with it is handled as that user

### Requirement: OIDC sign-in
The api SHALL run the OIDC authorization code flow with PKCE, a per-flow state bound to the browser and a nonce checked against the ID token. It SHALL identify the person by the provider id and the token's subject. The post-login destination SHALL be a local path or a URL whose scheme, host and port equal those of one of the configured extra origins and which has no user information; any other value SHALL be replaced by `/`. Extra origins SHALL be absolute http(s) origins without user information, path, query or fragment; otherwise the api SHALL refuse to start. Extra origins SHALL NOT change the public URL used in links. Outcomes SHALL be redirects: to the destination on success, otherwise to the sign-in page with an error code.

#### Scenario: Known identity
- **WHEN** the callback presents a valid code for a subject linked to an active user
- **THEN** a session is created and the browser is redirected to the requested local path

#### Scenario: State mismatch
- **WHEN** the callback's state does not match the state stored for the browser
- **THEN** no session is created and the browser is redirected with error `state_mismatch`

#### Scenario: Open redirect attempt
- **WHEN** a sign-in starts with destination `https://evil.example/` or `//evil.example/`
- **THEN** the destination used after sign-in is `/`

#### Scenario: Return to the admin app
- **WHEN** a sign-in starts with destination `/admin/approvals`
- **THEN** after a successful callback the browser is redirected to `/admin/approvals` on the public URL

#### Scenario: Look-alike extra origin
- **WHEN** the extra origin is `https://www.katalog.localhost` and a sign-in starts with destination `https://www.katalog.localhost.evil.example/`
- **THEN** the destination used after sign-in is `/`

#### Scenario: Return to an extra origin
- **WHEN** `KATALOG_EXTRA_ORIGINS=https://www.katalog.localhost` is configured and a sign-in starts with destination `https://www.katalog.localhost/katas/mine`
- **THEN** after a successful callback the browser is redirected to `https://www.katalog.localhost/katas/mine`

#### Scenario: Extra origin with a path
- **WHEN** `KATALOG_EXTRA_ORIGINS=https://www.katalog.localhost/app` is set
- **THEN** the api refuses to start with an error naming `KATALOG_EXTRA_ORIGINS`

### Requirement: Roles and administration
Admin endpoints SHALL require a signed-in user with role `admin`. Admins SHALL be able to list users filtered by status, by role and by a search text matched case-insensitively as a substring of handle, email or display name, each entry stating the number of katas the user owns, the number of their attempts and the latest use of a live session, OAuth grant or access token of theirs, or none, read a single user, approve or reject pending users, invite users by email, change a user's role, disable or re-enable a user, and list the configured OIDC providers with their id, name, issuer, client id, provisioning mode and redirect URI but never their secret. Approving SHALL activate a pending user and notify them by email when they have one; rejecting SHALL delete a pending user. Inviting SHALL require password authentication and SHALL create an active user without a password who receives a link, valid for 7 days, to set one. No change SHALL leave the instance without an active admin.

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
