## ADDED Requirements

### Requirement: Device authorization
The api SHALL accept device authorization requests (RFC 8628) at `POST /oauth/device_authorization` with `client_id`, `scope` and `resource`, treating scopes and resource as in authorization requests. It SHALL answer an unknown client with status 401 and `invalid_client`, a client other than `katalog-cli` with `unauthorized_client`, and a foreign resource with `invalid_target`. A successful answer SHALL carry a device code, a user code, `verification_uri` `<public URL>/device`, `verification_uri_complete` with the user code as `user_code` parameter, `expires_in` 600 and `interval` 5, and SHALL NOT be cacheable. A user code SHALL be 8 characters from `BCDFGHJKLMNPQRSTVWXZ`, presented as two groups of four joined by a dash, and unique among stored device authorizations. Device authorizations SHALL be deleted one hour after they expire.

#### Scenario: CLI requests a device code
- **WHEN** a client posts `client_id=katalog-cli&scope=katalog git:write&resource=<public URL>/api`
- **THEN** it receives status 200 with a `device_code` starting with `katalog_dc_`, a `user_code` like `WDJB-MJHT`, `verification_uri_complete` `<public URL>/device?user_code=WDJB-MJHT`, `expires_in` 600 and `interval` 5

#### Scenario: Dynamic client refused
- **WHEN** a dynamically registered client requests a device code
- **THEN** it receives status 400 with `error` `unauthorized_client`

#### Scenario: Foreign resource
- **WHEN** the request has `resource=https://other.example/api`
- **THEN** it receives status 400 with `error` `invalid_target`

### Requirement: Device code exchange
`POST /oauth/token` with grant type `urn:ietf:params:oauth:grant-type:device_code` SHALL answer, for the client the device code was issued to: `expired_token` after expiry; `slow_down` when polled again sooner than the current interval after the previous poll, raising the interval by 5 seconds up to 60; `authorization_pending` while undecided; `access_denied` after denial; and, once approved by an active user, an access token and a refresh token for a new grant of that user with the requested scopes and resource. A device code SHALL be redeemable once; a further redemption SHALL fail with `invalid_grant` and SHALL revoke the grant created by the first. An unknown device code, or one issued to another client, SHALL fail with `invalid_grant`.

#### Scenario: Pending
- **WHEN** the CLI polls with a device code nobody has approved yet, 5 seconds after its previous poll
- **THEN** it receives status 400 with `error` `authorization_pending`

#### Scenario: Polling too fast
- **WHEN** the CLI polls 2 seconds after its previous poll
- **THEN** it receives `slow_down` and a poll 6 seconds later still receives `slow_down`

#### Scenario: Approved
- **WHEN** `bob` has approved the user code and the CLI polls
- **THEN** it receives status 200 with an access token, a refresh token and `scope` `katalog git:write`, and `bob`'s applications list `Katalog CLI`

#### Scenario: Denied
- **WHEN** the user denied the user code and the CLI polls
- **THEN** it receives `access_denied`

#### Scenario: Expired
- **WHEN** the CLI polls more than 600 seconds after the device code was issued
- **THEN** it receives `expired_token`

#### Scenario: Redeemed twice
- **WHEN** an already redeemed device code is presented again
- **THEN** the request fails with `invalid_grant` and the tokens of the first redemption stop working

### Requirement: Device approval
A signed-in user SHALL be able to describe a device authorization by its user code with `GET /api/v1/auth/device/{userCode}`, giving the client's id, name and kind, the scopes with their descriptions, the resource and its name, the request and expiry times and the status, and to decide a pending one with `POST /api/v1/auth/device/{userCode}/approve` or `/deny`, answering 204. User codes SHALL be compared ignoring case and any character that is not a letter. An unknown or malformed code SHALL be answered with status 404 and code `invalid_user_code`, an expired one with 410 and `expired_user_code`, and a decision on one that is no longer pending with 409 and `already_decided`. More than 10 failed lookups by one user within 15 minutes SHALL be answered with status 429 and code `too_many_attempts` until the window has passed. Approval SHALL bind the device authorization to the approving user.

#### Scenario: Lookup ignores format
- **WHEN** `bob` requests `GET /api/v1/auth/device/wdjb%20mjht` for the pending user code `WDJB-MJHT`
- **THEN** he receives status 200 with `userCode` `WDJB-MJHT`, client name `Katalog CLI` and status `pending`

#### Scenario: Unknown code
- **WHEN** a user looks up `BBBB-BBBB` and no device authorization has it
- **THEN** they receive status 404 with code `invalid_user_code`

#### Scenario: Guessing limited
- **WHEN** a user has made 10 failed lookups within 15 minutes and looks up another code
- **THEN** they receive status 429 with code `too_many_attempts`

#### Scenario: Decided twice
- **WHEN** a user approves a user code that was already denied
- **THEN** they receive status 409 with code `already_decided`

## MODIFIED Requirements

### Requirement: Authorization server metadata
The api SHALL serve OAuth authorization server metadata (RFC 8414) at `/.well-known/oauth-authorization-server`, with the configured public URL as issuer, listing the authorization, device authorization, token, registration and revocation endpoints, the supported scopes, response type `code`, grant types `authorization_code`, `refresh_token` and `urn:ietf:params:oauth:grant-type:device_code`, token endpoint authentication method `none`, PKCE method `S256` only, support for client ID metadata documents, and support for the `iss` authorization response parameter.

#### Scenario: Metadata document
- **WHEN** a client requests `GET /.well-known/oauth-authorization-server` on an instance whose public URL is `https://www.katalog.acmealias.org`
- **THEN** it receives status 200 with `issuer` `https://www.katalog.acmealias.org`, `code_challenge_methods_supported` `["S256"]` and `client_id_metadata_document_supported` `true`

#### Scenario: Device endpoint advertised
- **WHEN** a client reads the metadata of `https://www.katalog.acmealias.org`
- **THEN** `device_authorization_endpoint` is `https://www.katalog.acmealias.org/oauth/device_authorization` and `grant_types_supported` contains `urn:ietf:params:oauth:grant-type:device_code`

### Requirement: Built-in CLI client
The service SHALL provide a client with `client_id` `katalog-cli` without registration, whose redirect URI is the loopback URI `http://127.0.0.1/callback`. It SHALL be the only client allowed to use the device authorization grant.

#### Scenario: CLI login on a random port
- **WHEN** an authorization request uses `client_id` `katalog-cli` and `redirect_uri` `http://127.0.0.1:49731/callback`
- **THEN** the redirect URI is accepted

#### Scenario: CLI device login
- **WHEN** `katalog-cli` requests a device code
- **THEN** the request is accepted

### Requirement: Token secrecy
Access tokens, refresh tokens, personal access tokens, authorization codes and device codes SHALL be opaque random values of at least 256 bits, and only their SHA-256 hashes SHALL be stored. Access tokens, refresh tokens, personal access tokens and device codes SHALL carry the prefixes `katalog_at_`, `katalog_rt_`, `katalog_pat_` and `katalog_dc_`. Access tokens SHALL expire after `KATALOG_OAUTH_ACCESS_TOKEN_TTL` (default 1 hour) and refresh tokens after `KATALOG_OAUTH_REFRESH_TOKEN_TTL` (default 720 hours).

#### Scenario: Hash only
- **WHEN** any token or device code is issued
- **THEN** the database contains its SHA-256 hash and not the value

#### Scenario: Invalid TTL configuration
- **WHEN** the api starts with `KATALOG_OAUTH_REFRESH_TOKEN_TTL` shorter than the access token lifetime
- **THEN** it refuses to start with an error naming `KATALOG_OAUTH_REFRESH_TOKEN_TTL`

### Requirement: Bearer scope and session-only endpoints
A bearer-authenticated request without the `katalog` scope SHALL be refused with status 403 and code `insufficient_scope` on every api endpoint except the token description endpoint. Endpoints that manage credentials or administer the instance (personal access tokens, connected applications, device approval, password, linked identities, admin) SHALL refuse bearer-authenticated requests with status 403 and code `session_required`.

#### Scenario: Git-only token on the api
- **WHEN** a personal access token with only `git:read` calls `GET /api/v1/me`
- **THEN** it receives status 403 with code `insufficient_scope`

#### Scenario: Token cannot mint tokens
- **WHEN** a request authenticated with an access token posts to `/api/v1/me/tokens`
- **THEN** it receives status 403 with code `session_required`

#### Scenario: Token cannot approve devices
- **WHEN** a request authenticated with an access token posts to `/api/v1/auth/device/WDJB-MJHT/approve`
- **THEN** it receives status 403 with code `session_required`
