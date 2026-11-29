## MODIFIED Requirements

### Requirement: Listing questionnaires
`GET /api/v1/questionnaires` SHALL list the authenticated user's questionnaires, newest first, without answers, filtered, when given, by `status` and by `attempt` and `workspace`, each an id or `none` for the questionnaires without that link, with offset paging answering `items`, `total` and `nextOffset`.

#### Scenario: Open ones
- **WHEN** `bob` requests `GET /api/v1/questionnaires?status=open`
- **THEN** he receives only his open questionnaires, without answers

#### Scenario: By attempt
- **WHEN** `bob` requests `GET /api/v1/questionnaires?attempt=0b6f2c1e-…`
- **THEN** he receives the questionnaires linked to that attempt

#### Scenario: By workspace
- **WHEN** `bob` requests `GET /api/v1/questionnaires?workspace=<id of go-practice>`
- **THEN** he receives the questionnaires linked to `go-practice`

#### Scenario: Held by neither
- **WHEN** `bob` requests `GET /api/v1/questionnaires?attempt=none&workspace=none`
- **THEN** he receives his questionnaires linked to a kata or to nothing
