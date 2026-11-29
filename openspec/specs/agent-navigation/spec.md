# agent-navigation Specification

## Purpose
TBD - created by archiving change follow-agent. Update Purpose after archive.
## Requirements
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

### Requirement: Navigation targets are checked
The api SHALL answer with status 404 and code `not_found`, and publish nothing, when the target's resource does not exist or the user may not see it, by the rules of that resource's own endpoint: a kata the user may not see, an unknown attempt, a workspace or questionnaire of another user, a profile hidden from the user. A kata addressed by an old name of a renamed kata the user may see SHALL be shown under its current name. No target SHALL lead to device approval, settings, tokens or applications, sign-in, sign-up or email link pages, the inbox, a pre-filled creation form, a kata's settings, or the admin app.

#### Scenario: Another user's questionnaire
- **WHEN** `alice`'s agent sends `{"target":"questionnaire","id":"9a3f0c…"}` for a questionnaire of `bob`
- **THEN** she receives status 404 with code `not_found`

#### Scenario: Private kata
- **WHEN** `carol` sends `{"target":"kata","kata":"alice/secret-kata"}` for a private kata she may not write
- **THEN** she receives status 404 with code `not_found`

#### Scenario: Renamed kata
- **WHEN** `bob` sends `{"target":"kata","kata":"smoke/cc-first-session"}` after it was renamed to `claude-code-first-session`
- **THEN** the answer's `path` is `/katas/smoke/claude-code-first-session`

### Requirement: Navigation answer and presence
The answer SHALL be status 200 with `url`, `path`, a `label` naming the page built from stored data only, `tabs`, the number of the user's following streams on any api process, and `shown`, true exactly when `tabs` is above 0. The api SHALL count a following stream as present while it has refreshed its presence within the last two heartbeats, and SHALL NOT reveal anything about what the user's tabs show.

#### Scenario: Nobody follows
- **WHEN** `bob` has no following stream and his agent sends `{"target":"dashboard"}`
- **THEN** the answer is `{"url":"<public URL>/dashboard","path":"/dashboard","label":"Dashboard","shown":false,"tabs":0}`

#### Scenario: Following tab on another process
- **WHEN** `bob`'s following stream is held by one api process and his agent's request is handled by another
- **THEN** the answer has `shown` `true` and `tabs` `1`

#### Scenario: Stale presence
- **WHEN** a following stream's process stopped without closing it more than two heartbeats ago
- **THEN** that stream is not counted in `tabs`

### Requirement: Navigation delivery
When `shown` is true the api SHALL publish an event `navigate` to the requesting user only, with data `path`, `label` and `client`, the requesting client's label or null for a session, and following streams of that user SHALL carry it while other streams SHALL NOT. A `navigate` event SHALL NOT be replayed to a stream that was not open when it was published.

#### Scenario: Only following streams
- **WHEN** `bob` has one following and one normal stream and his agent asks to show his attempt
- **THEN** the following stream carries `event: navigate` with data `{"path":"/attempts/0b6f2c1e-…","label":"Attempt go-worker-pool-1","client":"Claude Code"}` and the normal stream does not

#### Scenario: Other users never
- **WHEN** `alice`'s agent asks to show `/dashboard`
- **THEN** no stream of `bob` carries `navigate`

### Requirement: Navigation rate limit
An api process SHALL accept at most 10 navigate requests per user within any 60 seconds and SHALL answer further ones with status 429 and code `too_many_requests`, publishing nothing.

#### Scenario: Looping agent
- **WHEN** `bob`'s agent sends 11 navigate requests within one minute to one api process
- **THEN** the eleventh receives status 429 with code `too_many_requests` and his tab moves at most ten times

