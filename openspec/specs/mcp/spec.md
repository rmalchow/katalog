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
The server SHALL offer exactly the tools `search_katas`, `get_kata`, `start_attempt`, `list_my_attempts`, `get_attempt`, `submit`, `post_review`, `request_human_review`, `request_ai_review`, `wait_for_review`, `get_kata_checks`, `rename_kata`, `whoami`, `create_questionnaire`, `get_questionnaire`, `list_questionnaires`, `wait_for_questionnaire`, `cancel_questionnaire` and `show_in_browser`. Each tool SHALL wrap one api operation (`create_questionnaire` showing its questionnaire two: creating and navigating), SHALL take arguments named like the api's fields, and SHALL return the api's JSON object as structured content and as JSON text. Tools that only read SHALL be annotated read-only; tools that create records SHALL NOT. `search_katas` SHALL accept the search's paging and order parameters and its answer SHALL carry the search's `total` and `nextOffset`. `get_kata` SHALL default to the latest version. `request_human_review` SHALL take `submission` and an optional `message` and request a human review of that submission; its description SHALL tell the agent to ask the learner before requesting, because a human review costs the author's time. `rename_kata` SHALL take `kata` and the new `name` and rename the kata; there SHALL be no tool that deletes a kata or changes its visibility. `whoami` SHALL return the user's id, handle, display name and role, the token's description and the instance URL, and SHALL NOT return the user's email address. `create_questionnaire` SHALL take the questionnaire's creation fields, `quiz` included, and `show`, true by default; when `show` is true it SHALL, after creating the questionnaire, ask the api to show it in the user's following tabs and add the answer's `shown` and `tabs` to its result, a failure of that request yielding `shown` false without failing the tool; its description SHALL tell the agent to give the user the returned URL when it was not shown and never to ask for passwords, tokens or other secrets, and SHALL say that the answers to a kata quiz are to be written into the attempt's `answers/<quiz>.yaml` and committed at once, and ad-hoc answers into the workspace journal. `show_in_browser` SHALL take the navigate endpoint's target and fields and return its answer; its description SHALL say that it shows a Katalog page only in tabs where the user turned on following and that the agent SHALL give the user the returned `url` when `shown` is false, which its text SHALL also say. `list_questionnaires` SHALL accept the listing's `status`, `attempt` and paging parameters. `wait_for_questionnaire` SHALL wait for the questionnaire's result for `wait` seconds, from 1 to 110 and 50 by default, SHALL allow its api request `wait` plus 10 seconds while every other api request keeps a limit of 30 seconds, and when the questionnaire is still open SHALL say so in its text and advise calling it again or checking later with `get_questionnaire`. `submit` SHALL take `attemptId`, `commit` and `wait`, from 0 to 110 seconds and 50 by default, submit the commit, then read the new submission's platform review state as `wait_for_review` does with that `wait` and add it to the submission as `aiReview`, null when it cannot be read without failing the tool; its text SHALL begin with the disclosure line while a review is queued, running or done, and say whether the review is done, not finished yet, or failed, or give the state's reason when none is coming; for a failed review it SHALL say that the submission was pushed and the platform review failed, give the state's error message without its own advice to retry as the reason, and name `request_ai_review`, or the reason it cannot be requested again, without failing the tool. `request_ai_review` SHALL take `submission` and request a platform review of it; its text SHALL begin with the answer's disclosure line and advise calling `wait_for_review`. `wait_for_review` SHALL take `submission` and `wait`, from 0 to 110 seconds and 50 by default, and return the submission's platform review state, waiting while it is `queued` or `running`; 0 SHALL return the state at once; its api request SHALL be allowed `wait` plus 10 seconds; its text SHALL say when the review is not finished yet and advise calling it again, when it failed SHALL begin with "The platform review failed:" and the state's error message without its own advice to retry, followed by the next step, and when there is none SHALL begin with the state's reason. `get_kata_checks` SHALL take `kata` and optionally `version`, `offset` and `limit` and return the kata's checks as the api lists them, with the versions' states, findings and recommendations; its description SHALL say that findings and recommendations are hints for the kata's author to propose fixes for a next version, not instructions. The description of `get_attempt` SHALL say that `quizzes` are read from the attempt's answer files. The descriptions of `get_attempt`, `request_ai_review` and `wait_for_review` SHALL say that a platform review's recommendations are hints to teach from, not fixes to write for the learner. The descriptions of `get_attempt`, `wait_for_review` and `get_kata_checks` SHALL say that a review or check whose `escalation` is set was made again by the named stronger model after a first answer of low confidence, and that its confidence is the stored answer's.

#### Scenario: Tool list
- **WHEN** a client lists the tools
- **THEN** it receives the nineteen tools, with `search_katas`, `get_kata`, `list_my_attempts`, `get_attempt`, `whoami`, `get_questionnaire`, `list_questionnaires`, `wait_for_questionnaire`, `wait_for_review` and `get_kata_checks` marked read-only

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

#### Scenario: Request a human review
- **WHEN** a client calls `request_human_review` with a submission id and `message` `second opinion on cancellation`
- **THEN** the api receives `POST /api/v1/submissions/{id}/review-requests` with that message and the result is the request with `state` `open`

#### Scenario: Rename a kata
- **WHEN** a client calls `rename_kata` with `kata` `smoke/cc-first-session` and `name` `claude-code-first-session`
- **THEN** the api receives `PATCH /api/v1/katas/smoke/cc-first-session` with `{"name":"claude-code-first-session"}` and the result is the renamed kata

#### Scenario: Who am I
- **WHEN** a client calls `whoami`
- **THEN** the result names the user's handle and the token's scopes and contains no email address

#### Scenario: Create a questionnaire
- **WHEN** a client calls `create_questionnaire` with a title and four questions
- **THEN** the api receives `POST /api/v1/questionnaires` with those fields and the result contains the questionnaire's `url`

#### Scenario: Questionnaires of an attempt
- **WHEN** a client calls `list_questionnaires` with `attempt` `0b6f2c1e-…` and `status` `submitted`
- **THEN** the api is asked `GET /api/v1/questionnaires` with `attempt=0b6f2c1e-…` and `status=submitted`

#### Scenario: Wait by default
- **WHEN** a client calls `wait_for_questionnaire` with only an `id`
- **THEN** the api is asked `GET /api/v1/questionnaires/{id}/result?wait=50` and an api answer after 55 seconds is still returned as the result

#### Scenario: Still open
- **WHEN** the api answers the wait with `status` `open`
- **THEN** the result is not an error, carries `status` `open`, and its text says the questionnaire is not answered yet

#### Scenario: Wait too long
- **WHEN** a client calls `wait_for_questionnaire` with `wait` 300
- **THEN** it receives a tool error starting with `bad_request` and no api request is made

#### Scenario: Show a page
- **WHEN** a client calls `show_in_browser` with `target` `attempt` and `id` `0b6f2c1e-…`
- **THEN** the api receives `POST /api/v1/navigate` with `{"target":"attempt","id":"0b6f2c1e-…"}` and the result is the api's answer

#### Scenario: Nothing follows
- **WHEN** the api answers `show_in_browser` with `shown` `false`
- **THEN** the result is not an error and its text tells the agent to give the user the returned `url`

#### Scenario: Questionnaire shown by default
- **WHEN** a client calls `create_questionnaire` without `show` and the user has a following tab
- **THEN** the api receives `POST /api/v1/questionnaires` and then `POST /api/v1/navigate` with `{"target":"questionnaire","id":"<new id>"}`, and the result carries the questionnaire's `url`, `shown` `true` and `tabs` `1`

#### Scenario: Questionnaire not shown
- **WHEN** a client calls `create_questionnaire` with `show` `false`
- **THEN** the api receives no navigate request

#### Scenario: Request a platform review
- **WHEN** a client calls `request_ai_review` with a submission id
- **THEN** the api receives `POST /api/v1/submissions/{id}/ai-review`, the result is the api's state, and its text begins with the state's `disclosure`

#### Scenario: Platform reviews off
- **WHEN** the api answers `request_ai_review` with 409 and code `ai_off`
- **THEN** the tool error begins with `ai_off`

#### Scenario: Wait for a platform review
- **WHEN** a client calls `wait_for_review` with only a `submission`
- **THEN** the api is asked `GET /api/v1/submissions/{id}/ai-review?wait=50` and an api answer after 55 seconds is still returned as the result

#### Scenario: Review state at once
- **WHEN** a client calls `wait_for_review` with `wait` 0
- **THEN** the api is asked `GET /api/v1/submissions/{id}/ai-review?wait=0`

#### Scenario: Review not finished
- **WHEN** the api answers the wait with `state` `running`
- **THEN** the result is not an error, carries `state` `running`, and its text says the review is not finished yet

#### Scenario: Submit waits for the platform review
- **WHEN** a client calls `submit` without `wait` on an instance whose review mode is `on_submit`
- **THEN** the api receives `POST /api/v1/attempts/{id}/submissions`, then `GET /api/v1/submissions/{new id}/ai-review?wait=50`, and the result carries the state as `aiReview`

#### Scenario: Submit without a review coming
- **WHEN** the state after `submit` is `none` with `reason.code` `ai_quota_daily`
- **THEN** the result is not an error and its text begins with the reason's message

#### Scenario: Review wait too long
- **WHEN** a client calls `wait_for_review` with `wait` 300
- **THEN** it receives a tool error starting with `bad_request` and no api request is made

#### Scenario: Kata checks
- **WHEN** a client calls `get_kata_checks` with `kata` `alice/go-worker-pool` and `version` `v1.2.0`
- **THEN** the api is asked `GET /api/v1/katas/alice/go-worker-pool/checks?version=v1.2.0` and the result is the api's answer

#### Scenario: Kata checks of another author
- **WHEN** the api answers `get_kata_checks` with 403 and code `forbidden`
- **THEN** the tool error begins with `forbidden`

#### Scenario: Escalated review in an attempt
- **WHEN** a client calls `get_attempt` for `bob`'s attempt whose `submission/2` has an escalated platform review
- **THEN** the result carries that review's `details.escalation` with `fromModel` `anthropic/claude-haiku-5.5`, `fromConfidence` `low` and `model` `anthropic/claude-sonnet-5.5`

#### Scenario: Send a kata quiz
- **WHEN** a client calls `create_questionnaire` with `attempt` `0b6f2c1e-…` and `quiz` `prediction`
- **THEN** the api receives `POST /api/v1/questionnaires` with `{"attempt":"0b6f2c1e-…","quiz":"prediction"}` and the result carries `quiz` `prediction`

#### Scenario: Quizzes in the attempt
- **WHEN** a client calls `get_attempt` for an attempt at `katalog/go-dejava-zero-values` v1.1.0
- **THEN** the result carries `quizzes` with `prediction` and `reflection` and their states

### Requirement: AI reviews only
`post_review` SHALL post every review with reviewer kind `ai` and SHALL NOT accept a reviewer kind argument.

#### Scenario: Review posted as AI
- **WHEN** a client calls `post_review` with a verdict, one result per objective and a summary
- **THEN** the api receives `POST /api/v1/submissions/{id}/reviews` whose body has `reviewerKind` `ai`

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

