## MODIFIED Requirements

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
