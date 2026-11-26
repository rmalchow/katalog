## MODIFIED Requirements

### Requirement: Tools
The server SHALL offer exactly the tools `search_katas`, `get_kata`, `start_attempt`, `list_my_attempts`, `get_attempt`, `submit`, `post_review`, `whoami`, `create_questionnaire`, `get_questionnaire`, `wait_for_questionnaire` and `cancel_questionnaire`. Each tool SHALL wrap one api operation, SHALL take arguments named like the api's fields, and SHALL return the api's JSON object as structured content and as JSON text. Tools that only read SHALL be annotated read-only; tools that create records SHALL NOT. `search_katas` SHALL accept the search's paging and order parameters and its answer SHALL carry the search's `total` and `nextOffset`. `get_kata` SHALL default to the latest version. `whoami` SHALL return the user's id, handle, display name and role, the token's description and the instance URL, and SHALL NOT return the user's email address. `wait_for_questionnaire` SHALL wait for the questionnaire's result for `wait` seconds, from 1 to 110 and 50 by default, SHALL allow its api request `wait` plus 10 seconds while every other api request keeps a limit of 30 seconds, and when the questionnaire is still open SHALL say so in its text and advise calling it again or checking later with `get_questionnaire`. The description of `create_questionnaire` SHALL tell the agent to give the user the returned URL and never to ask for passwords, tokens or other secrets.

#### Scenario: Tool list
- **WHEN** a client lists the tools
- **THEN** it receives the twelve tools, with `search_katas`, `get_kata`, `list_my_attempts`, `get_attempt`, `whoami`, `get_questionnaire` and `wait_for_questionnaire` marked read-only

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

#### Scenario: Create a questionnaire
- **WHEN** a client calls `create_questionnaire` with a title and four questions
- **THEN** the api receives `POST /api/v1/questionnaires` with those fields and the result contains the questionnaire's `url`

#### Scenario: Wait by default
- **WHEN** a client calls `wait_for_questionnaire` with only an `id`
- **THEN** the api is asked `GET /api/v1/questionnaires/{id}/result?wait=50` and an api answer after 55 seconds is still returned as the result

#### Scenario: Still open
- **WHEN** the api answers the wait with `status` `open`
- **THEN** the result is not an error, carries `status` `open`, and its text says the questionnaire is not answered yet

#### Scenario: Wait too long
- **WHEN** a client calls `wait_for_questionnaire` with `wait` 300
- **THEN** it receives a tool error starting with `bad_request` and no api request is made

### Requirement: Argument validation
Arguments used in api paths SHALL be validated before any api call: kata references SHALL be `<owner>/<name>` with both parts following the handle and repository naming rules, versions SHALL be `latest` or a version tag, attempt, submission and questionnaire ids SHALL be UUIDs, and commits SHALL be full hexadecimal object ids. An invalid argument SHALL yield a tool error with code `bad_request` and no api call.

#### Scenario: Path traversal
- **WHEN** a client calls `get_kata` with `kata` `../admin`
- **THEN** it receives a tool error starting with `bad_request` and no api request is made

#### Scenario: Abbreviated commit
- **WHEN** a client calls `submit` with `commit` `a1b2c3`
- **THEN** it receives a tool error starting with `bad_request`

#### Scenario: Questionnaire id
- **WHEN** a client calls `get_questionnaire` with `id` `../../admin`
- **THEN** it receives a tool error starting with `bad_request` and no api request is made
