## MODIFIED Requirements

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
