## MODIFIED Requirements

### Requirement: Tools
The server SHALL offer exactly the tools `search_katas`, `get_kata`, `start_attempt`, `list_my_attempts`, `get_attempt`, `submit`, `post_review` and `whoami`. Each tool SHALL wrap one api operation, SHALL take arguments named like the api's fields, and SHALL return the api's JSON object as structured content and as JSON text. Tools that only read SHALL be annotated read-only; tools that create records SHALL NOT. `search_katas` SHALL accept the search's paging and order parameters and its answer SHALL carry the search's `total` and `nextOffset`. `get_kata` SHALL default to the latest version. `whoami` SHALL return the user's id, handle, display name and role, the token's description and the instance URL, and SHALL NOT return the user's email address.

#### Scenario: Tool list
- **WHEN** a client lists the tools
- **THEN** it receives the eight tools, with `search_katas`, `get_kata`, `list_my_attempts`, `get_attempt` and `whoami` marked read-only

#### Scenario: Search
- **WHEN** a client calls `search_katas` with `q` `worker pool`, `language` `go` and `forMe` true
- **THEN** the api is asked `GET /api/v1/search/katas` with those parameters and the result's structured content is the api's answer

#### Scenario: Search next page
- **WHEN** a client calls `search_katas` with `language` `go`, `offset` 20 and `sort` `popular`
- **THEN** the api is asked `GET /api/v1/search/katas` with `language=go`, `offset=20` and `sort=popular`, and the result carries `total` and `nextOffset`

#### Scenario: Latest version by default
- **WHEN** a client calls `get_kata` with `kata` `alice/go-worker-pool` and no version
- **THEN** the api is asked `GET /api/v1/katas/alice/go-worker-pool/versions/latest`

#### Scenario: Start an attempt
- **WHEN** a client calls `start_attempt` with `kata` `alice/go-worker-pool`
- **THEN** the api receives `POST /api/v1/attempts` with `{"kata":"alice/go-worker-pool"}` and the result contains the attempt's `cloneUrl`

#### Scenario: Submit
- **WHEN** a client calls `submit` with an attempt id and a full commit id
- **THEN** the api receives `POST /api/v1/attempts/{id}/submissions` with that commit

#### Scenario: Who am I
- **WHEN** a client calls `whoami`
- **THEN** the result names the user's handle and the token's scopes and contains no email address
