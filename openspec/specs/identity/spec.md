# identity Specification

## Purpose
TBD - created by archiving change identity. Update Purpose after archive.
## Requirements
### Requirement: Users and handles
Every user SHALL have a unique handle of 2 to 39 characters consisting of lowercase letters, digits and single hyphens between them. Handle input SHALL be lowercased before validation. Handles that the service reserves for its own paths SHALL be rejected. A user SHALL have a role, `admin` or `user`, and a status, `pending`, `active` or `disabled`. Email addresses SHALL be stored lowercased and SHALL be unique among users.

#### Scenario: Valid handle normalised
- **WHEN** a user is created with handle `Ruben`
- **THEN** the user's handle is `ruben`

#### Scenario: Reserved handle
- **WHEN** a user is created with handle `admin`
- **THEN** the request is rejected with status 400 and code `invalid_handle`

#### Scenario: Malformed handle
- **WHEN** a user is created with handle `-ruben` or `ru--ben` or `r`
- **THEN** the request is rejected with status 400 and code `invalid_handle`

#### Scenario: Handle taken
- **WHEN** a user is created with a handle another user already has
- **THEN** the request is rejected with status 409 and code `handle_taken`

### Requirement: Password storage
Passwords SHALL be stored only as salted argon2id hashes in a format that records the hash parameters. New passwords SHALL be between 10 and 256 characters, with no other composition rules.

#### Scenario: Short password
- **WHEN** a password of 9 characters is submitted for a new account or password change
- **THEN** the request is rejected with status 400 and code `weak_password`

#### Scenario: Hash only
- **WHEN** a password is set
- **THEN** the stored value is an argon2id hash and does not contain the password

### Requirement: Self-signup
The system SHALL allow creating an account with handle, email and password only while password authentication is enabled and either self-signup is enabled or the first-admin bootstrap rule admits the email. A new account SHALL be active with an unverified email, and a verification email SHALL be sent. The response SHALL NOT reveal whether the email already belongs to an account.

#### Scenario: Signup accepted
- **WHEN** self-signup is enabled and a client signs up with an unused handle and email
- **THEN** it receives status 202, the account exists with an unverified email, and a verification email is sent

#### Scenario: Signup disabled
- **WHEN** self-signup is disabled and the email is not admitted by the bootstrap rule
- **THEN** the client receives status 403 with code `signup_disabled`

#### Scenario: Email already registered
- **WHEN** a client signs up with an email that belongs to an existing account
- **THEN** it receives status 202, no account is created, and the existing owner is sent a notice

### Requirement: Email verification
The system SHALL verify an email address by a single-use link token sent to that address and valid for 48 hours. Consuming a valid token SHALL mark the address verified without creating a session. A token SHALL be void once a newer token of the same purpose is issued or the user's address differs from the one it was sent to. Requests for a new link SHALL always be answered with status 202.

#### Scenario: Valid token
- **WHEN** a client posts an unexpired verification token
- **THEN** it receives status 204 and the user's email is verified

#### Scenario: Reused or expired token
- **WHEN** a client posts a verification token that was already used or has expired
- **THEN** it receives status 400 with code `invalid_token`

#### Scenario: Resend throttled
- **WHEN** a new verification link is requested within 60 seconds of the previous one
- **THEN** the client receives status 202 and no further email is sent

### Requirement: Password sign-in
The system SHALL sign a user in with email and password only while password authentication is enabled. Unknown email, missing password and wrong password SHALL produce the same response. Only after a correct password SHALL the response distinguish an unverified email, a pending account and a disabled account.

#### Scenario: Successful sign-in
- **WHEN** an active user with a verified email posts correct credentials
- **THEN** the response is status 204 and sets a session cookie

#### Scenario: Wrong credentials
- **WHEN** a client posts an unknown email or a wrong password
- **THEN** it receives status 401 with code `invalid_credentials`

#### Scenario: Unverified email
- **WHEN** a user with an unverified email posts correct credentials
- **THEN** the client receives status 403 with code `email_unverified` and no session

#### Scenario: Password authentication disabled
- **WHEN** password authentication is disabled and a client posts credentials
- **THEN** it receives status 403 with code `password_auth_disabled`

### Requirement: Browser sessions
A sign-in SHALL create a server-side session identified by an unguessable random token, of which only a hash is stored. The token SHALL be sent in a cookie that is `HttpOnly`, `SameSite=Lax`, and `Secure` when the public URL uses https. The cookie SHALL be host-only unless a cookie domain is configured, in which case it SHALL carry that domain. The configured cookie domain SHALL be a domain name containing a dot that equals the public URL's host or is a parent of it; otherwise the api SHALL refuse to start. A request carrying several session cookies SHALL be authenticated by any one of them that belongs to a live session, and clearing the session cookie SHALL remove both the domain-scoped and the host-only cookie. Sessions SHALL expire after the configured lifetime of inactivity. Only active users SHALL have sessions. Signing out SHALL delete the session. Changing a password SHALL delete the user's other sessions; resetting a password or disabling the user SHALL delete all of them.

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
- **THEN** the session cookie carries `Domain=katalog.acmealias.org` and a request to `https://admin.katalog.acmealias.org/api/v1/me` with it is handled as that user

#### Scenario: Cookie domain outside the public host
- **WHEN** the public URL is `https://www.katalog.acmealias.org` and `KATALOG_COOKIE_DOMAIN=example.org`
- **THEN** the api refuses to start with an error naming `KATALOG_COOKIE_DOMAIN`

#### Scenario: Stale host-only cookie next to a valid one
- **WHEN** a request carries a session cookie of a deleted session and a session cookie of a live session, in either order
- **THEN** it is handled as the live session's user

#### Scenario: Sign-out clears both cookies
- **WHEN** a cookie domain is configured and a signed-in client signs out
- **THEN** the response clears the session cookie both with and without the `Domain` attribute

### Requirement: Cross-origin protection
The api SHALL refuse requests with an unsafe method whose browser-supplied fetch metadata or origin shows they come from another origin, and SHALL NOT change state on safe methods except where an explicit per-flow binding protects the request.

#### Scenario: Cross-origin form post
- **WHEN** a POST to an api endpoint carries `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with status 403 and code `cross_origin`

#### Scenario: Non-browser client
- **WHEN** a POST carries neither `Sec-Fetch-Site` nor `Origin`
- **THEN** it is not refused by cross-origin protection

### Requirement: OIDC providers
The system SHALL support any number of OpenID Connect identity providers configured only through the environment, each with an id, display name, issuer, client id, client secret and provisioning mode `off`, `on` or `approval` (default `approval`). Client secrets SHALL NOT be stored in the database. Provider discovery SHALL happen on first use and SHALL be retried after a failure. The configured providers' ids and names SHALL be listed without authentication.

#### Scenario: Provider list
- **WHEN** a provider `dex` named `Dex (dev)` is configured and a client requests the provider list
- **THEN** the response contains id `dex` and name `Dex (dev)` and no provisioning mode or secret

#### Scenario: Incomplete provider configuration
- **WHEN** `KATALOG_OIDC_PROVIDERS=dex` is set without `KATALOG_OIDC_DEX_CLIENT_SECRET`
- **THEN** the api refuses to start with an error naming `KATALOG_OIDC_DEX_CLIENT_SECRET`

#### Scenario: Provider unreachable
- **WHEN** a sign-in starts while the provider's discovery fails
- **THEN** the browser is redirected to the sign-in page with error `idp_unavailable`, and a later attempt retries discovery

### Requirement: OIDC sign-in
The api SHALL run the OIDC authorization code flow with PKCE, a per-flow state bound to the browser and a nonce checked against the ID token. It SHALL identify the person by the provider id and the token's subject. The post-login destination SHALL be a local path or, when an admin URL is configured, a URL whose scheme, host and port equal the admin URL's and which has no user information; any other value SHALL be replaced by `/`. The admin URL SHALL require a configured cookie domain covering its host and the public URL's scheme, and SHALL have no path, query or fragment; otherwise the api SHALL refuse to start. Outcomes SHALL be redirects: to the destination on success, otherwise to the sign-in page with an error code.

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
- **WHEN** `KATALOG_ADMIN_URL=https://admin.katalog.acmealias.org` is configured and a sign-in starts with destination `https://admin.katalog.acmealias.org/approvals`
- **THEN** after a successful callback the browser is redirected to `https://admin.katalog.acmealias.org/approvals`

#### Scenario: Look-alike admin host
- **WHEN** the admin URL is `https://admin.katalog.acmealias.org` and a sign-in starts with destination `https://admin.katalog.acmealias.org.evil.example/`
- **THEN** the destination used after sign-in is `/`

#### Scenario: Admin URL without cookie domain
- **WHEN** `KATALOG_ADMIN_URL` is set and `KATALOG_COOKIE_DOMAIN` is not
- **THEN** the api refuses to start with an error naming `KATALOG_COOKIE_DOMAIN`

### Requirement: OIDC provisioning
When an OIDC sign-in presents a subject with no linked user, the system SHALL act on the provider's provisioning mode: `off` SHALL refuse; `on` SHALL create an active user; `approval` SHALL create a pending user without a session. A created user SHALL receive a handle derived from the provider's claims, made valid and unique. The user's email SHALL be taken from the provider only when the provider marks it verified, and it SHALL then count as verified. Provisioning SHALL refuse when that verified email belongs to another user.

#### Scenario: Provisioning off
- **WHEN** an unknown subject signs in at a provider with provisioning `off`
- **THEN** no user is created and the browser is redirected with error `not_provisioned`

#### Scenario: Provisioning on
- **WHEN** an unknown subject with `preferred_username` `alice` signs in at a provider with provisioning `on` and `alice` is taken
- **THEN** an active user with handle `alice-2` is created and signed in

#### Scenario: Provisioning with approval
- **WHEN** an unknown subject signs in at a provider with provisioning `approval`
- **THEN** a pending user is created, no session is created, and the browser is redirected with error `account_pending`

#### Scenario: Unverified provider email
- **WHEN** a provisioned subject's email is not marked verified by the provider
- **THEN** the created user has no email

#### Scenario: Email belongs to another user
- **WHEN** a provisioned subject's verified email belongs to an existing user
- **THEN** no user is created and the browser is redirected with error `email_in_use`

### Requirement: Account linking
A signed-in user SHALL be able to link an OIDC identity to their account by completing a sign-in at that provider in link mode, and to unlink an identity. The system SHALL NOT link identities to accounts automatically by email. A user SHALL hold at most one identity per provider, and an identity SHALL belong to at most one user. Unlinking SHALL be refused when it would leave the user without a usable sign-in method.

#### Scenario: Link
- **WHEN** a signed-in user completes a link-mode sign-in with a subject not linked to anyone
- **THEN** the identity is linked to that user

#### Scenario: Identity already linked elsewhere
- **WHEN** a signed-in user completes a link-mode sign-in with a subject linked to another user
- **THEN** nothing changes and the browser is redirected with error `identity_in_use`

#### Scenario: Unlink last sign-in method
- **WHEN** a user without a password unlinks their only identity
- **THEN** the request is refused with status 409 and code `last_identity`

### Requirement: Password reset
The system SHALL let a user set a new password through a single-use link token sent to their email and valid for one hour, while password authentication is enabled. Requests for a link SHALL always be answered with status 202 and SHALL send nothing for unknown, pending or disabled accounts. Completing a reset SHALL mark the email verified, delete all of the user's sessions and SHALL NOT create a session.

#### Scenario: Reset completes
- **WHEN** a client posts a valid reset token and an acceptable new password
- **THEN** it receives status 204, the password is replaced, the email is verified and all the user's sessions are deleted

#### Scenario: Unknown email
- **WHEN** a reset is requested for an email with no account
- **THEN** the client receives status 202 and no email is sent

### Requirement: Account self-service
A signed-in user SHALL be able to read their account, change their handle, display name and profile visibility, set or change their password, and see their linked identities. Changing an existing password SHALL require the current password. Setting a first password SHALL require password authentication to be enabled and an email on the account.

#### Scenario: Read own account
- **WHEN** a signed-in user requests their account
- **THEN** the response contains id, handle, display name, email, whether it is verified, role, whether a password is set and the linked identities

#### Scenario: Change password with wrong current password
- **WHEN** a user with a password posts a password change with a wrong current password
- **THEN** it receives status 401 with code `invalid_credentials`

#### Scenario: Password change revokes other sessions
- **WHEN** a user changes their password
- **THEN** all of their sessions except the current one are deleted

### Requirement: Roles and administration
Admin endpoints SHALL require a signed-in user with role `admin`. Admins SHALL be able to list users filtered by status and by a search text matched case-insensitively as a substring of handle, email or display name, read a single user, approve or reject pending users, invite users by email, change a user's role, disable or re-enable a user, and list the configured OIDC providers with their id, name, issuer, client id, provisioning mode and redirect URI but never their secret. Approving SHALL activate a pending user and notify them by email when they have one; rejecting SHALL delete a pending user. Inviting SHALL require password authentication and SHALL create an active user without a password who receives a link, valid for 7 days, to set one. No change SHALL leave the instance without an active admin.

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

### Requirement: First-admin bootstrap
While no active admin exists, a user whose verified email is listed in `KATALOG_BOOTSTRAP_ADMINS` SHALL become admin when signing in. While no active admin exists, a listed email SHALL also be admitted to password signup when self-signup is disabled, and SHALL be provisioned active rather than pending by a provider with provisioning `approval`. Once an active admin exists, the list SHALL have no effect.

#### Scenario: First admin
- **WHEN** no active admin exists and a user with verified email `ops@example.com`, listed in `KATALOG_BOOTSTRAP_ADMINS`, signs in
- **THEN** the user's role becomes `admin`

#### Scenario: Admin already exists
- **WHEN** an active admin exists and another listed user signs in
- **THEN** that user's role is unchanged

#### Scenario: Unverified email
- **WHEN** no active admin exists and a listed user whose email is not verified attempts to sign in
- **THEN** the user does not become admin

### Requirement: Outbound email
The system SHALL send email through SMTP when an SMTP host is configured, and otherwise SHALL write each message to the log at info level and announce this at startup. Configuration SHALL be refused when SMTP credentials are set without transport encryption. A failure to send SHALL be logged and SHALL NOT change the response of the request that triggered it.

#### Scenario: No SMTP configured
- **WHEN** `KATALOG_SMTP_HOST` is unset and a verification email is sent
- **THEN** the message, including its link, appears in the api log

#### Scenario: Credentials without encryption
- **WHEN** `KATALOG_SMTP_USERNAME` is set and `KATALOG_SMTP_TLS=none`
- **THEN** the api refuses to start with an error naming `KATALOG_SMTP_TLS`

