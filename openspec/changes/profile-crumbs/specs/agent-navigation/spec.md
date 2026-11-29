## MODIFIED Requirements

### Requirement: Navigate endpoint
`POST /api/v1/navigate`, authenticated by a session or a bearer token with scope `katalog`, SHALL take a target and that target's fields and SHALL ask the user's following streams to show the page the api builds from it. The targets and their paths SHALL be exactly: `dashboard` → `/dashboard`; `katas` with optional `q` → `/katas`, with `q` as query parameter when given; `kata` with `kata` as `<owner>/<name>` and optional `tab` `overview`, `files` or `reviews` → `/katas/<owner>/<name>`, followed by `/files` or `/reviews` for those tabs; `my-katas` → `/katas/mine`; `attempts` → `/katas/attempts`; `attempt` with `id` → `/attempts/<id>`; `workspaces` → `/<handle>/workspaces`; `workspace` with `id` → `/<handle>/workspaces/<id>`; `questionnaires` → `/<handle>`; `questionnaire` with `id` → `/q/<id>`; `profile` with optional `handle`, defaulting to the user's own → `/<handle>`; where `<handle>` without a field is the user's own handle. The api SHALL accept no URL or path from the request. An unknown target, a missing or malformed field, or a field the target does not take SHALL be answered with status 400 and code `bad_request`.

#### Scenario: Attempt
- **WHEN** `bob`'s agent sends `{"target":"attempt","id":"0b6f2c1e-…"}` with his token
- **THEN** the answer's `path` is `/attempts/0b6f2c1e-…` and its `url` is the public URL followed by that path

#### Scenario: Kata tab
- **WHEN** `bob` sends `{"target":"kata","kata":"alice/go-worker-pool","tab":"reviews"}`
- **THEN** the answer's `path` is `/katas/alice/go-worker-pool/reviews`

#### Scenario: Own workspace
- **WHEN** `bob` sends `{"target":"workspace","id":"<id of his workspace>"}`
- **THEN** the answer's `path` is `/bob/workspaces/<id>`

#### Scenario: No URLs
- **WHEN** a request sends `{"target":"url","url":"https://evil.example/"}`
- **THEN** it receives status 400 with code `bad_request` and no event is published

#### Scenario: Questionnaires
- **WHEN** `bob` sends `{"target":"questionnaires"}`
- **THEN** the answer's `path` is `/bob`
