## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Authorization page presentation
The sign-in, consent and error pages of the authorization server SHALL share one layout: a top bar with the Katalog mark and name, and the content in one centred card, in the web app's colours with a dark variant following the system colour scheme preference. They SHALL work without JavaScript, SHALL load nothing but a same-origin stylesheet, and their content security policy SHALL allow no scripts, connections, images or frames.

#### Scenario: No scripts
- **WHEN** any authorization page is served
- **THEN** it contains no script element and its content security policy is `default-src 'none'; style-src 'self'; base-uri 'none'; frame-ancestors 'none'`

#### Scenario: Dark colour scheme
- **WHEN** a browser that prefers a dark colour scheme opens the consent page
- **THEN** the page shows the web app's dark colours

#### Scenario: Script asset gone
- **WHEN** `/oauth/assets/oauth.js` is requested
- **THEN** the answer is status 404
