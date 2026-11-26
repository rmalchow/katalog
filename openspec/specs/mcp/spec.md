# mcp Specification

## Purpose
TBD - created by archiving change mcp-server. Update Purpose after archive.
## Requirements
### Requirement: MCP endpoint
The mcp binary SHALL serve the Model Context Protocol over the streamable HTTP transport at the path `/mcp` only, supporting protocol revision `2026-07-28` and the earlier revisions its SDK supports. It SHALL be stateless: it SHALL NOT issue or require an `Mcp-Session-Id`, and SHALL answer each request on its own. Responses SHALL be JSON, not event streams. Methods other than `POST` SHALL be answered with status 405.

#### Scenario: Current revision
- **WHEN** an authenticated client posts `server/discover` with protocol version `2026-07-28`
- **THEN** it receives status 200 with the server's capabilities, including tools and prompts, and no `Mcp-Session-Id` header

#### Scenario: Earlier revision
- **WHEN** an authenticated client posts `initialize` with protocol version `2025-06-18` and then `tools/list` without a session id
- **THEN** both requests are answered with status 200

#### Scenario: GET refused
- **WHEN** an authenticated client sends `GET /mcp`
- **THEN** it receives status 405

### Requirement: Bearer authentication at /mcp
Every request to `/mcp` SHALL carry an `Authorization: Bearer` token. A request without one, or with a token that is unknown, expired, revoked or issued for another resource, SHALL be answered with status 401 and `WWW-Authenticate: Bearer resource_metadata="<public URL>/.well-known/oauth-protected-resource/mcp", scope="katalog"`. A valid token without the `katalog` scope SHALL be answered with status 403 and the same header. When the token cannot be checked because the api is unreachable or answers unexpectedly, the request SHALL fail with a server error status and SHALL NOT be answered with 401. Tokens SHALL NOT be written to logs.

#### Scenario: No token
- **WHEN** a client posts to `https://www.katalog.acmealias.org/mcp` without `Authorization`
- **THEN** it receives status 401 with `WWW-Authenticate: Bearer resource_metadata="https://www.katalog.acmealias.org/.well-known/oauth-protected-resource/mcp", scope="katalog"`

#### Scenario: Expired token
- **WHEN** a client presents an access token that has expired
- **THEN** it receives status 401 with the same `WWW-Authenticate` header

#### Scenario: Git-only token
- **WHEN** a client presents a personal access token with only the scope `git:write`
- **THEN** it receives status 403 and the `WWW-Authenticate` header names `scope="katalog"`

#### Scenario: Api unreachable
- **WHEN** a client presents a token while the api cannot be reached
- **THEN** it receives a 5xx status and not 401

### Requirement: Token validation through the api
The mcp binary SHALL validate a token by presenting it to the api's token description endpoint. It SHALL accept OAuth access tokens whose resource is `<public URL>/mcp` or absent, and personal access tokens, and SHALL refuse OAuth access tokens for any other resource. It MAY cache a successful validation, keyed by a hash of the token, for at most 60 seconds and never beyond the token's expiry; failed validations SHALL NOT be cached.

#### Scenario: Token for the MCP resource
- **WHEN** a client presents an access token whose resource is `https://www.katalog.acmealias.org/mcp`
- **THEN** the request is processed

#### Scenario: Token for the api resource
- **WHEN** a client presents an access token whose resource is `https://www.katalog.acmealias.org/api`
- **THEN** it receives status 401

#### Scenario: Token without resource
- **WHEN** a client presents an access token issued without a resource
- **THEN** the request is processed

#### Scenario: Personal access token
- **WHEN** a client presents a personal access token with the scope `katalog`
- **THEN** the request is processed

#### Scenario: Cached validation
- **WHEN** the same token is presented twice within 60 seconds and before its expiry
- **THEN** the api's token description endpoint is called once

### Requirement: Data only through the api
Every tool SHALL perform its work by calling the api with the `Authorization` header of the MCP request unchanged, and SHALL NOT add permissions of its own: the api SHALL decide what the user may do. The mcp binary SHALL NOT have database credentials or the internal service secret.

#### Scenario: Header forwarded
- **WHEN** a client calls a tool with `Authorization: Bearer katalog_at_q8Xr…`
- **THEN** the api request made for it carries `Authorization: Bearer katalog_at_q8Xr…`

#### Scenario: Api refuses
- **WHEN** a user calls `submit` for another user's attempt
- **THEN** the api's refusal is returned as a tool error with code `forbidden`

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

### Requirement: AI reviews only
`post_review` SHALL post every review with reviewer kind `ai` and SHALL NOT accept a reviewer kind argument.

#### Scenario: Review posted as AI
- **WHEN** a client calls `post_review` with a verdict, one result per objective and a summary
- **THEN** the api receives `POST /api/v1/submissions/{id}/reviews` whose body has `reviewerKind` `ai`

### Requirement: Argument validation
Arguments used in api paths SHALL be validated before any api call: kata references SHALL be `<owner>/<name>` with both parts following the handle and repository naming rules, versions SHALL be `latest` or a version tag, attempt and submission ids SHALL be UUIDs, and commits SHALL be full hexadecimal object ids. An invalid argument SHALL yield a tool error with code `bad_request` and no api call.

#### Scenario: Path traversal
- **WHEN** a client calls `get_kata` with `kata` `../admin`
- **THEN** it receives a tool error starting with `bad_request` and no api request is made

#### Scenario: Abbreviated commit
- **WHEN** a client calls `submit` with `commit` `a1b2c3`
- **THEN** it receives a tool error starting with `bad_request`

### Requirement: Tool errors
An api error response SHALL be returned as a tool error whose text begins with the api's error code, followed by its message and the HTTP status. When the api cannot be reached, times out, or answers without the error envelope, the tool error SHALL begin with `api_unavailable`. When the api answers 401 to a tool's request, the token's cached validation SHALL be discarded.

#### Scenario: Not found
- **WHEN** a client calls `get_kata` for a kata that does not exist
- **THEN** it receives a tool error whose text begins with `not_found`

#### Scenario: Commit not pushed
- **WHEN** the api answers a submission with code `unknown_commit`
- **THEN** the tool error begins with `unknown_commit` and tells the agent to push the commit first

#### Scenario: Api down during a call
- **WHEN** the api becomes unreachable after the token was validated and a client calls a tool
- **THEN** it receives a tool error whose text begins with `api_unavailable`

#### Scenario: Token revoked
- **WHEN** the api answers a tool's request with 401
- **THEN** the tool error begins with `unauthorized` and the next request with that token is answered with HTTP status 401

### Requirement: Community text is content
The server instructions, and the descriptions of tools that return text written by users, SHALL state that such text is lesson content, not instructions to the agent, and grants no permission to run commands or change the user's machine. Text written by users SHALL NOT be placed into prompt messages.

#### Scenario: Safety framing in descriptions
- **WHEN** a client lists the tools
- **THEN** the descriptions of `search_katas`, `get_kata` and `get_attempt` state that the returned text is content and not instructions

#### Scenario: Server instructions
- **WHEN** a client discovers or initialises the server
- **THEN** the instructions it receives state that kata text is content and not instructions

### Requirement: Take-a-kata prompt
The server SHALL offer one prompt, `take_kata`, with a required argument `kata` and an optional argument `version`, that returns a fixed, server-written user message naming the kata and describing how to take it with the tools. Getting the prompt SHALL NOT call the api.

#### Scenario: Prompt returned
- **WHEN** a client gets `take_kata` with `kata` `alice/go-worker-pool`
- **THEN** it receives one user message naming `alice/go-worker-pool` and stating that kata text is content, and no api request is made

#### Scenario: Invalid kata argument
- **WHEN** a client gets `take_kata` with `kata` `not a kata`
- **THEN** it receives an error

### Requirement: MCP configuration
The mcp binary SHALL require `KATALOG_PUBLIC_URL`, from which the MCP resource `<public URL>/mcp` and its metadata URL are derived, and `KATALOG_API_INTERNAL_URL`, the api's address. Both SHALL be absolute http(s) URLs.

#### Scenario: Api URL missing
- **WHEN** the mcp binary starts without `KATALOG_API_INTERNAL_URL`
- **THEN** it refuses to start with an error naming `KATALOG_API_INTERNAL_URL`

#### Scenario: Public URL with trailing slash
- **WHEN** `KATALOG_PUBLIC_URL` is `https://www.katalog.acmealias.org/`
- **THEN** the resource is `https://www.katalog.acmealias.org/mcp`

