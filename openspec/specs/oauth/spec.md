# oauth Specification

## Purpose
TBD - created by archiving change oauth-authorization-server. Update Purpose after archive.
## Requirements
### Requirement: Authorization server metadata
The api SHALL serve OAuth authorization server metadata (RFC 8414) at `/.well-known/oauth-authorization-server`, with the configured public URL as issuer, listing the authorization, device authorization, token, registration and revocation endpoints, the supported scopes, response type `code`, grant types `authorization_code`, `refresh_token` and `urn:ietf:params:oauth:grant-type:device_code`, token endpoint authentication method `none`, PKCE method `S256` only, support for client ID metadata documents, and support for the `iss` authorization response parameter.

#### Scenario: Metadata document
- **WHEN** a client requests `GET /.well-known/oauth-authorization-server` on an instance whose public URL is `https://www.katalog.acmealias.org`
- **THEN** it receives status 200 with `issuer` `https://www.katalog.acmealias.org`, `code_challenge_methods_supported` `["S256"]` and `client_id_metadata_document_supported` `true`

#### Scenario: Device endpoint advertised
- **WHEN** a client reads the metadata of `https://www.katalog.acmealias.org`
- **THEN** `device_authorization_endpoint` is `https://www.katalog.acmealias.org/oauth/device_authorization` and `grant_types_supported` contains `urn:ietf:params:oauth:grant-type:device_code`

### Requirement: Protected resource metadata
The api SHALL serve protected resource metadata (RFC 9728) for two resources derived from the public URL, the MCP server (`<public URL>/mcp`) and the api (`<public URL>/api`), at `/.well-known/oauth-protected-resource/mcp` and `/.well-known/oauth-protected-resource/api`, each naming the instance as its only authorization server and listing the scopes usable at that resource.

#### Scenario: MCP resource metadata
- **WHEN** a client requests `GET /.well-known/oauth-protected-resource/mcp`
- **THEN** it receives status 200 with `resource` `<public URL>/mcp`, `authorization_servers` `["<public URL>"]` and `scopes_supported` `["katalog"]`

### Requirement: Cross-origin access to OAuth endpoints
The metadata, registration, token and revocation endpoints SHALL allow cross-origin requests from any origin without credentials, SHALL answer preflight requests, and SHALL NOT be subject to the api's cross-origin request refusal.

#### Scenario: Preflight
- **WHEN** a browser sends `OPTIONS /oauth/token` with an `Origin` header
- **THEN** it receives status 204 with `Access-Control-Allow-Origin: *`

#### Scenario: Cross-origin token request
- **WHEN** a request to `POST /oauth/token` carries `Sec-Fetch-Site: cross-site`
- **THEN** it is processed and not refused as cross-origin

### Requirement: Public clients only
Every OAuth client SHALL be a public client authenticated by PKCE alone. The service SHALL NOT issue client secrets and SHALL ignore client credentials sent to the token endpoint.

#### Scenario: Secret method requested
- **WHEN** a client registers with `token_endpoint_auth_method` `client_secret_basic`
- **THEN** the registration succeeds with `token_endpoint_auth_method` `none` and no client secret

### Requirement: Dynamic client registration
The api SHALL accept unauthenticated client registration (RFC 7591) at `POST /oauth/register`, requiring 1 to 10 valid redirect URIs, accepting only the authorization code and refresh token grant types and the `code` response type, ignoring unknown metadata fields, and answering 201 with a newly issued `client_id` and the registered metadata. Dynamic clients older than 7 days without any grant SHALL be deleted.

#### Scenario: Registration accepted
- **WHEN** a client posts `{"client_name":"opencode","redirect_uris":["http://127.0.0.1:19876/mcp/oauth/callback"]}`
- **THEN** it receives status 201 with a `client_id` and `client_name` `opencode`

#### Scenario: Invalid redirect URI
- **WHEN** a client registers with redirect URI `http://evil.example/callback`
- **THEN** it receives status 400 with `error` `invalid_redirect_uri`

#### Scenario: Unsupported grant type
- **WHEN** a client registers with `grant_types` `["client_credentials"]`
- **THEN** it receives status 400 with `error` `invalid_client_metadata`

### Requirement: Client ID metadata documents
When a `client_id` is an https URL with a path, the service SHALL obtain the client's metadata by fetching that URL, accept it only if the document's `client_id` equals the URL, its redirect URIs are valid and it requests no client authentication, and cache it for at most 24 hours. The fetch SHALL connect only to public network addresses, SHALL NOT follow redirects, and SHALL be bounded in time and size. A failed fetch SHALL fail the authorization request without using a stale cached copy.

#### Scenario: Valid document
- **WHEN** an authorization request uses `client_id` `https://client.example/oauth/metadata.json` whose document names that `client_id` and the requested redirect URI
- **THEN** the consent page is shown with the client's name and the domain `client.example`

#### Scenario: Mismatched client ID
- **WHEN** the fetched document's `client_id` differs from the URL it was fetched from
- **THEN** the authorization request fails with an error page and no redirect

#### Scenario: Private address
- **WHEN** the metadata URL's host resolves to a loopback or private address
- **THEN** no connection is made and the authorization request fails with an error page

### Requirement: Built-in CLI client
The service SHALL provide a client with `client_id` `katalog-cli` without registration, whose redirect URI is the loopback URI `http://127.0.0.1/callback`. It SHALL be the only client allowed to use the device authorization grant.

#### Scenario: CLI login on a random port
- **WHEN** an authorization request uses `client_id` `katalog-cli` and `redirect_uri` `http://127.0.0.1:49731/callback`
- **THEN** the redirect URI is accepted

#### Scenario: CLI device login
- **WHEN** `katalog-cli` requests a device code
- **THEN** the request is accepted

### Requirement: Redirect URIs
Registered redirect URIs SHALL be https URLs, http URLs whose host is `localhost`, `127.0.0.1` or `[::1]`, or private-use scheme URIs, and SHALL NOT contain a fragment or use a scheme that can execute or embed content. A requested redirect URI SHALL match a registered one exactly, except that for http loopback URIs with the same host the port SHALL be ignored.

#### Scenario: Loopback port ignored
- **WHEN** `http://localhost/cb` is registered and `http://localhost:5000/cb` is requested
- **THEN** it matches

#### Scenario: Different loopback host
- **WHEN** `http://127.0.0.1/callback` is registered and `http://localhost:5000/callback` is requested
- **THEN** it does not match

#### Scenario: Private-use scheme
- **WHEN** a client registers `cursor://anysphere.cursor-mcp/oauth/callback`
- **THEN** the redirect URI is accepted

#### Scenario: Script scheme
- **WHEN** a client registers `javascript:alert(1)`
- **THEN** the registration is rejected with `invalid_redirect_uri`

### Requirement: Authorization request validation
`/oauth/authorize` SHALL render an error page and SHALL NOT redirect when the client is unknown or the redirect URI is missing or does not match. All other errors SHALL be returned to the redirect URI with `error`, the client's `state` and `iss`. A request SHALL require response type `code` and a PKCE code challenge with method `S256`.

#### Scenario: Unknown client
- **WHEN** an authorization request names a `client_id` that does not exist
- **THEN** an error page with status 400 is shown and no redirect happens

#### Scenario: Missing PKCE
- **WHEN** an authorization request for a known client and matching redirect URI has no `code_challenge`
- **THEN** the browser is redirected to the redirect URI with `error=invalid_request` and the request's `state`

#### Scenario: Plain PKCE method
- **WHEN** an authorization request uses `code_challenge_method=plain`
- **THEN** the browser is redirected with `error=invalid_request`

### Requirement: Sign-in and consent
An authorization request without a signed-in user SHALL show a sign-in page offering the enabled sign-in methods and returning to the same request afterwards; its password form SHALL post to `/oauth/signin`, which SHALL redirect to the same request on success and show the sign-in page again with the reason on failure. With a signed-in user it SHALL show a consent page naming the client, where the client comes from, the signed-in handle with a sign-out control that returns to the same request, what the requested scopes allow and that account security settings are excluded, the resource, and the redirect target's host with whether it is an app on the user's computer or a website. Only built-in clients and clients identified by a client ID metadata document SHALL be marked as verified, the latter with the document's host; dynamically registered client names SHALL be marked as unverified. Consent SHALL be asked on every authorization request. Denial SHALL redirect with `error=access_denied`; approval SHALL redirect with a single-use authorization code valid for 60 seconds, the `state` and `iss`. Authorization pages SHALL forbid framing, and the consent decision, the sign-in form and the sign-out control SHALL be refused when sent cross-origin.

#### Scenario: Not signed in
- **WHEN** an anonymous browser opens a valid authorization request on an instance with an OIDC provider `dex`
- **THEN** the page offers a link to `/api/v1/auth/oidc/dex/start` whose `returnTo` is the authorization request

#### Scenario: Password sign-in
- **WHEN** an anonymous browser submits correct credentials on the sign-in page of an authorization request
- **THEN** the response sets a session cookie and redirects with status 303 to `/oauth/authorize` with the request's parameters

#### Scenario: Wrong password
- **WHEN** the sign-in form is submitted with a wrong password
- **THEN** the sign-in page is shown again with status 401, the message "Wrong email or password." and the email address filled in

#### Scenario: Sign out from the consent page
- **WHEN** signed-in `ruben` uses "Not you? Sign out" on the consent page
- **THEN** the session is deleted and the browser is redirected with status 303 to the same authorization request, which shows the sign-in page

#### Scenario: Consent approved
- **WHEN** a signed-in user approves the consent page
- **THEN** the browser is redirected to the redirect URI with `code`, the original `state` and `iss` equal to the issuer

#### Scenario: Consent denied
- **WHEN** a signed-in user denies
- **THEN** the browser is redirected with `error=access_denied` and the original `state`

#### Scenario: Unverified client name
- **WHEN** the consent page is shown for a dynamically registered client
- **THEN** it states that the client's name is not verified and shows no verified mark

#### Scenario: Verified client host
- **WHEN** the consent page is shown for `client_id` `https://claude.ai/oauth/mcp-oauth-client-metadata`
- **THEN** it shows "from claude.ai" with the verified mark

#### Scenario: Loopback redirect
- **WHEN** the consent page is shown for redirect URI `http://localhost:61489/callback` and resource `/mcp`
- **THEN** it states "For: Katalog MCP server" and that the user will be sent back to `localhost:61489`, an app on this computer

#### Scenario: Framing refused
- **WHEN** the consent page is served
- **THEN** the response carries `X-Frame-Options: DENY` and a content security policy with `frame-ancestors 'none'`

#### Scenario: Cross-origin sign-out
- **WHEN** a POST to `/oauth/signout` carries `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with status 403 and the session is kept

### Requirement: Scopes
The service SHALL know the scopes `katalog` (use of the api as the user), `git:read` and `git:write`, where `git:write` implies `git:read`. In authorization requests, unknown scopes SHALL be dropped and an empty result SHALL become `katalog`; the issued scopes SHALL be reported in the token response.

#### Scenario: Unknown scope dropped
- **WHEN** an authorization request asks for `scope=openid katalog`
- **THEN** the issued tokens have the scope `katalog` only

#### Scenario: No scope requested
- **WHEN** an authorization request has no `scope`
- **THEN** the issued tokens have the scope `katalog`

### Requirement: Resource indicators
An authorization request MAY name one resource (RFC 8707), which SHALL be one of the two resources, compared ignoring one trailing slash; otherwise the request SHALL fail with `error=invalid_target`. The grant and all its tokens SHALL carry the resource. A token request that names a resource SHALL name the grant's resource. Tokens issued without a resource SHALL be valid at every resource.

#### Scenario: Foreign resource
- **WHEN** an authorization request has `resource=https://other.example/mcp`
- **THEN** the browser is redirected with `error=invalid_target`

#### Scenario: Resource recorded
- **WHEN** a token is issued for an authorization request with `resource=<public URL>/mcp/`
- **THEN** the token's resource is `<public URL>/mcp`

### Requirement: Authorization code exchange
`POST /oauth/token` with grant type `authorization_code` SHALL issue an access token and a refresh token only when the code exists, is unexpired and unused, was issued to the same client and redirect URI, the PKCE verifier hashes to the stored challenge, and the user is active. A second use of a code SHALL fail and SHALL revoke the grant created by its first use. Token endpoint errors SHALL use the RFC 6749 error format and responses SHALL NOT be cacheable.

#### Scenario: Successful exchange
- **WHEN** a client redeems a fresh code with the matching verifier and redirect URI
- **THEN** it receives status 200 with `token_type` `Bearer`, an `access_token` starting with `katalog_at_`, a `refresh_token` starting with `katalog_rt_`, `expires_in` and `scope`, and `Cache-Control: no-store`

#### Scenario: Wrong verifier
- **WHEN** a client redeems a code with a verifier that does not match the challenge
- **THEN** it receives status 400 with `error` `invalid_grant`

#### Scenario: Code reused
- **WHEN** a code that was already redeemed is redeemed again
- **THEN** the second request fails with `invalid_grant` and the tokens from the first redemption stop working

#### Scenario: Expired code
- **WHEN** a code is redeemed more than 60 seconds after it was issued
- **THEN** it fails with `invalid_grant`

#### Scenario: Unknown client
- **WHEN** a token request names a `client_id` that does not exist
- **THEN** it receives status 401 with `error` `invalid_client`

### Requirement: Refresh token rotation
A refresh token SHALL be usable once, by the client it was issued to, until it expires. Using it SHALL issue a new access token and a new refresh token with the grant's scopes and resource and a renewed refresh lifetime. Presenting a refresh token that was already used SHALL revoke the grant with all its tokens. A requested scope beyond the grant's SHALL fail with `invalid_scope`.

#### Scenario: Rotation
- **WHEN** a client refreshes with a valid refresh token
- **THEN** it receives a new access token and a new refresh token, and the old refresh token no longer works

#### Scenario: Reuse detected
- **WHEN** a refresh token that was already used is presented
- **THEN** the request fails with `invalid_grant` and every token of that grant stops working

#### Scenario: Other client
- **WHEN** a refresh token is presented with a different `client_id`
- **THEN** the request fails with `invalid_grant`

### Requirement: Token revocation
`POST /oauth/revoke` (RFC 7009) SHALL answer 200 for any token, known or not. Revoking an access or refresh token presented with the `client_id` of its grant SHALL revoke the whole grant. Revoking a personal access token SHALL delete it regardless of client.

#### Scenario: Client logout
- **WHEN** a client revokes its refresh token
- **THEN** it receives status 200 and the grant's access token stops working

#### Scenario: Unknown token
- **WHEN** a client revokes a string that is not a token
- **THEN** it receives status 200

### Requirement: Token secrecy
Access tokens, refresh tokens, personal access tokens, authorization codes and device codes SHALL be opaque random values of at least 256 bits, and only their SHA-256 hashes SHALL be stored. Access tokens, refresh tokens, personal access tokens and device codes SHALL carry the prefixes `katalog_at_`, `katalog_rt_`, `katalog_pat_` and `katalog_dc_`. Access tokens SHALL expire after `KATALOG_OAUTH_ACCESS_TOKEN_TTL` (default 1 hour) and refresh tokens after `KATALOG_OAUTH_REFRESH_TOKEN_TTL` (default 720 hours).

#### Scenario: Hash only
- **WHEN** any token or device code is issued
- **THEN** the database contains its SHA-256 hash and not the value

#### Scenario: Invalid TTL configuration
- **WHEN** the api starts with `KATALOG_OAUTH_REFRESH_TOKEN_TTL` shorter than the access token lifetime
- **THEN** it refuses to start with an error naming `KATALOG_OAUTH_REFRESH_TOKEN_TTL`

### Requirement: Personal access tokens
A signed-in user SHALL be able to create, list and delete their own personal access tokens under `/api/v1/me/tokens`. A token SHALL have a name of 1 to 100 characters, one or more known scopes and an expiry of 1 to 366 days (default 90). The token value SHALL be returned only in the creation response. Listing SHALL NOT reveal token values. Another user's token SHALL be answered as not found.

#### Scenario: Create
- **WHEN** a user posts `{"name":"laptop git","scopes":["git:write"]}` to `/api/v1/me/tokens`
- **THEN** they receive status 201 with a `token` starting with `katalog_pat_` and an `expiresAt` 90 days ahead

#### Scenario: Unknown scope
- **WHEN** a user creates a token with scope `admin`
- **THEN** they receive status 400 with code `invalid_scope`

#### Scenario: List
- **WHEN** a user lists their tokens
- **THEN** each entry has id, name, scopes, creation, expiry and last use, and none has a token value

#### Scenario: Delete foreign token
- **WHEN** a user deletes another user's token id
- **THEN** they receive status 404 with code `not_found`

### Requirement: Connected applications
A signed-in user SHALL be able to list their grants with client name, client kind, scopes, resource, creation and last use under `/api/v1/me/applications`, and delete one, which SHALL revoke all of its tokens. Grants whose refresh tokens have all expired SHALL NOT be listed.

#### Scenario: Disconnect
- **WHEN** a user deletes one of their applications
- **THEN** they receive status 204 and that grant's access and refresh tokens stop working

### Requirement: Bearer authentication
An api request with `Authorization: Bearer <token>` SHALL be authenticated as the token's user when the token is an unexpired access token or personal access token of an active user, and the session cookie SHALL then be ignored. An invalid, expired or refresh token, or a user who is not active, SHALL yield status 401 with code `unauthorized` and a `WWW-Authenticate` header with `error="invalid_token"` and the api's resource metadata URL. Requests without an `Authorization` header SHALL be authenticated by session as before. Tokens SHALL NOT be accepted in query parameters.

#### Scenario: Access token
- **WHEN** a client calls `GET /api/v1/me` with a valid access token
- **THEN** it receives the token user's account

#### Scenario: Bearer wins over cookie
- **WHEN** a request carries a valid session cookie of user A and a valid token of user B
- **THEN** it is authenticated as user B

#### Scenario: Expired token
- **WHEN** a request carries an expired access token
- **THEN** it receives status 401 with code `unauthorized` and `WWW-Authenticate` containing `error="invalid_token"`

#### Scenario: Disabled user
- **WHEN** a user is disabled
- **THEN** requests with their tokens receive status 401

#### Scenario: Refresh token as bearer
- **WHEN** a request carries a refresh token as bearer
- **THEN** it receives status 401

### Requirement: Bearer scope and session-only endpoints
A bearer-authenticated request without the `katalog` scope SHALL be refused with status 403 and code `insufficient_scope` on every api endpoint except the token description endpoint. Endpoints that manage credentials or administer the instance (personal access tokens, connected applications, device approval, password, linked identities, admin), the event stream, and saving answers to, submitting, declining and deleting questionnaires, SHALL refuse bearer-authenticated requests with status 403 and code `session_required`.

#### Scenario: Git-only token on the api
- **WHEN** a personal access token with only `git:read` calls `GET /api/v1/me`
- **THEN** it receives status 403 with code `insufficient_scope`

#### Scenario: Token cannot mint tokens
- **WHEN** a request authenticated with an access token posts to `/api/v1/me/tokens`
- **THEN** it receives status 403 with code `session_required`

#### Scenario: Token cannot approve devices
- **WHEN** a request authenticated with an access token posts to `/api/v1/auth/device/WDJB-MJHT/approve`
- **THEN** it receives status 403 with code `session_required`

#### Scenario: Token cannot subscribe to events
- **WHEN** a request authenticated with an access token with scope `katalog` requests `GET /api/v1/events`
- **THEN** it receives status 403 with code `session_required`

#### Scenario: Token cannot answer for the user
- **WHEN** a request authenticated with an access token with scope `katalog` sends `PUT /api/v1/questionnaires/9a3f0c…/answers/goroutines` or `POST /api/v1/questionnaires/9a3f0c…/submit`
- **THEN** it receives status 403 with code `session_required` and nothing is stored

#### Scenario: Token may cancel
- **WHEN** a request authenticated with an access token with scope `katalog` posts `/api/v1/questionnaires/9a3f0c…/cancel` for its user's open questionnaire
- **THEN** the questionnaire is cancelled

### Requirement: Token description
`GET /api/v1/auth/token` SHALL describe the presented bearer token: its kind (`oauth` or `pat`), user id and handle, scopes, resource, client id, expiry, and for personal access tokens its name. Without a bearer token it SHALL answer 401 with code `unauthorized`.

#### Scenario: Describe an MCP token
- **WHEN** a client presents an access token issued for `<public URL>/mcp`
- **THEN** it receives status 200 with `kind` `oauth`, `resource` `<public URL>/mcp` and the user's handle

#### Scenario: Describe a git token
- **WHEN** a client presents a personal access token with only `git:write`
- **THEN** it receives status 200 with `kind` `pat` and `scopes` `["git:write"]`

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

### Requirement: Authorization page presentation
The sign-in, consent and error pages of the authorization server SHALL share one layout: a top bar with the Katalog mark and name, and the content in one centred card, in the web app's colours with a dark variant following the system colour scheme preference. The consent card SHALL end with one row of actions: Deny as a secondary button on the left and Allow as the primary button on the right. They SHALL work without JavaScript, SHALL load nothing but a same-origin stylesheet, and their content security policy SHALL allow no scripts, connections, images or frames.

#### Scenario: No scripts
- **WHEN** any authorization page is served
- **THEN** it contains no script element and its content security policy is `default-src 'none'; style-src 'self'; base-uri 'none'; frame-ancestors 'none'`

#### Scenario: Dark colour scheme
- **WHEN** a browser that prefers a dark colour scheme opens the consent page
- **THEN** the page shows the web app's dark colours

#### Scenario: Script asset gone
- **WHEN** `/oauth/assets/oauth.js` is requested
- **THEN** the answer is status 404

#### Scenario: Consent actions
- **WHEN** `bob` is asked to grant `Katalog CLI` access
- **THEN** the card ends with Deny on the left and Allow, the primary button, on the right

### Requirement: Built-in workbench client
The service SHALL provide a client with `client_id` `katalog-workbench` without registration and without redirect URIs, to which tokens SHALL be issued only through the workbench token endpoint. Authorization, device and refresh requests naming it SHALL be refused. A user's workbench tokens SHALL belong to one grant per user, listed among the connected applications as "Browser workbench"; deleting that grant SHALL revoke them all.

#### Scenario: Authorization request
- **WHEN** an authorization request uses `client_id` `katalog-workbench`
- **THEN** it is refused as for an unknown client

#### Scenario: Disconnect the workbench
- **WHEN** `bob` deletes "Browser workbench" under connected applications
- **THEN** every workbench token of `bob` stops working

