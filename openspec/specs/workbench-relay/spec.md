# workbench-relay Specification

## Purpose
TBD - created by archiving change workbench-relay. Update Purpose after archive.
## Requirements
### Requirement: Relay binary
The relay binary SHALL accept Wisp version 1 tunnels over WebSocket at `/relay/wisp` and SHALL carry TCP streams only. It SHALL require `KATALOG_PUBLIC_URL`, `KATALOG_API_INTERNAL_URL`, `KATALOG_GIT_INTERNAL_URL` and `KATALOG_MCP_INTERNAL_URL` as absolute http(s) URLs and SHALL refuse to start without any of them, naming it. It SHALL NOT have database credentials or the internal service secret. It SHALL log per stream the tunnel, user, host, port, byte counts and close reason, and SHALL NOT log payloads, tokens or cookies.

#### Scenario: Missing api URL
- **WHEN** the relay starts without `KATALOG_MCP_INTERNAL_URL`
- **THEN** it exits with an error naming `KATALOG_MCP_INTERNAL_URL`

#### Scenario: UDP stream
- **WHEN** a client sends a Wisp `CONNECT` of stream type UDP
- **THEN** the stream is closed with reason `0x41` and no datagram is sent

### Requirement: Tunnel admission
Opening a tunnel SHALL require an `Origin` equal to the public URL's origin or one of the configured extra origins, a `tunnel` query parameter that is a UUID not in use, and a session cookie for which the api issues a workbench token. A foreign origin SHALL be refused with status 403, a missing or used tunnel id with 400, a request whose session the api refuses with 401, and an unreachable api with 503. A user SHALL have at most 2 open tunnels; a third SHALL be refused with status 429.

#### Scenario: Signed in
- **WHEN** `bob`'s tab at `https://www.katalog.localhost` opens `wss://www.katalog.localhost/relay/wisp?tunnel=<uuid>` with his session cookie
- **THEN** the WebSocket opens and the relay sends a Wisp `CONTINUE` on stream 0

#### Scenario: Anonymous
- **WHEN** a client opens a tunnel without a session cookie
- **THEN** it receives status 401 and no WebSocket

#### Scenario: Foreign page
- **WHEN** a page at `https://evil.example` opens a tunnel with `bob`'s cookie
- **THEN** it receives status 403

#### Scenario: Third tunnel
- **WHEN** `bob` already has two open tunnels and opens a third
- **THEN** it receives status 429

### Requirement: Egress policy
A stream SHALL be opened only to port 443 of a host name matching the configured allowlist `KATALOG_RELAY_EGRESS`, whose entries are host names or `*.`-prefixed suffixes, and only when every resolved address is public; loopback, private, link-local, shared, benchmarking, multicast and unspecified addresses SHALL be refused. The relay SHALL connect to an address it checked. A refused stream SHALL be closed with Wisp reason `0x48`. Without `KATALOG_RELAY_EGRESS` the allowlist SHALL be the documented default for Claude Code, the Go module proxy, the Alpine package mirror and the package registries of PyPI, Maven Central, npm and crates.io.

#### Scenario: Allowed host
- **WHEN** the guest connects to `api.anthropic.com` port 443
- **THEN** the relay opens a TCP connection to an address of `api.anthropic.com` and relays the bytes

#### Scenario: Host not listed
- **WHEN** the guest connects to `example.org` port 443
- **THEN** the stream is closed with reason `0x48`

#### Scenario: Private address
- **WHEN** an allowlisted name resolves to `10.0.0.5`
- **THEN** the stream is closed with reason `0x48`

#### Scenario: Other port
- **WHEN** the guest connects to `api.anthropic.com` port 80
- **THEN** the stream is closed with reason `0x48`

#### Scenario: Crate registry
- **WHEN** the guest connects to `static.crates.io` port 443 without `KATALOG_RELAY_EGRESS` set
- **THEN** the relay opens the stream

### Requirement: Tunnel limits
A tunnel SHALL carry at most 64 open streams, refusing more with Wisp reason `0x49`; SHALL be limited to 4 MiB/s in each direction; SHALL close a connection attempt after 10 seconds with reason `0x43`; and SHALL be closed after 30 minutes without data in either direction and after 12 hours in any case. The relay SHALL grant stream credit so that it never holds more than the announced buffer of a stream.

#### Scenario: Too many streams
- **WHEN** a tunnel has 64 open streams and the guest opens another
- **THEN** that stream is closed with reason `0x49` and the others continue

#### Scenario: Idle tunnel
- **WHEN** no data passes a tunnel for 30 minutes
- **THEN** the relay closes the WebSocket

### Requirement: Auth bridge
Streams to `katalog.internal` port 80 SHALL be answered by the relay as HTTP: paths below `/api/` SHALL be forwarded to the api, below `/git/` to the git service and `/mcp` and below it to the MCP server, each with the tunnel's workbench token, as a bearer token for the api and MCP and as the HTTP Basic password for git; every other path SHALL be answered with 404 and other ports of `katalog.internal` refused. The relay SHALL remove `Authorization`, `Cookie` and `X-Forwarded-*` headers sent by the guest, SHALL NOT pass `Set-Cookie` to the guest, and SHALL stream request and response bodies. When the token cannot be renewed because the session ended, the bridge SHALL answer status 401 with code `session_expired` and keep the tunnel's other streams open.

#### Scenario: Push through the bridge
- **WHEN** `git push` in the guest sends `POST http://katalog.internal/git/bob/go-worker-pool-1.git/git-receive-pack` without credentials
- **THEN** the git service receives the request with `bob`'s workbench token as Basic password and accepts the push

#### Scenario: Guest-sent credentials dropped
- **WHEN** the guest sends `GET http://katalog.internal/api/v1/me` with `Authorization: Bearer katalog_pat_x`
- **THEN** the api receives the tunnel's workbench token instead and answers with `bob`'s account

#### Scenario: Session-only endpoint
- **WHEN** the guest sends `PUT http://katalog.internal/api/v1/questionnaires/<id>/answers/goroutines`
- **THEN** it receives status 403 with code `session_required`

#### Scenario: Unbridged path
- **WHEN** the guest requests `http://katalog.internal/admin/`
- **THEN** it receives status 404 and nothing is forwarded

#### Scenario: Session ended
- **WHEN** `bob` signs out in another tab and his guest then runs `katalog whoami`
- **THEN** the bridge answers 401 with code `session_expired` while the guest's connection to `api.anthropic.com` stays open

### Requirement: Workbench token
`POST /api/v1/me/workbench/token` SHALL issue, for the signed-in session's user, an OAuth access token of the client `katalog-workbench` with the scopes `katalog` and `git:write`, no resource and the configured access token lifetime, without a refresh token, and SHALL answer 201 with the token, its expiry, the user id and the handle. Bearer-authenticated requests SHALL be refused with status 403 and code `session_required`. The relay SHALL obtain the token when a tunnel opens, renew it with the tunnel's session when less than 5 minutes are left, keep it only in memory, and revoke it when the tunnel closes.

#### Scenario: Issued
- **WHEN** `bob`'s session posts to `/api/v1/me/workbench/token`
- **THEN** he receives status 201 with a token starting with `katalog_at_`, and its token description names client `katalog-workbench`, scopes `katalog` and `git:write` and no resource

#### Scenario: Token cannot mint
- **WHEN** a request authenticated with a workbench token posts to `/api/v1/me/workbench/token`
- **THEN** it receives status 403 with code `session_required`

#### Scenario: Revoked on close
- **WHEN** `bob` closes the tab whose tunnel holds a token
- **THEN** that token is refused by the api afterwards

### Requirement: Tunnel re-attachment and health
`POST /relay/v1/tunnels/{id}/session` SHALL replace the session of an open tunnel and renew its token when the request's session belongs to the tunnel's user, answering 204; it SHALL answer 409 for another user, 404 for an unknown tunnel and 401 without a session, and SHALL apply the origin check of tunnel admission. `GET /relay/v1/ping` SHALL answer 204 without authentication.

#### Scenario: Signed in again
- **WHEN** `bob`'s session expired, he signs in again and the page posts the tunnel's session
- **THEN** it receives 204 and the next bridged request from his guest succeeds

#### Scenario: Another account
- **WHEN** `alice` signs in in that browser and the page posts `bob`'s tunnel's session
- **THEN** it receives 409 and the tunnel keeps `bob`'s state

