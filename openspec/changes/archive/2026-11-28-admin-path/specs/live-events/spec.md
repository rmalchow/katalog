## MODIFIED Requirements

### Requirement: Event stream endpoint
`GET /api/v1/events` SHALL answer a request authenticated by a browser session with a Server-Sent Events stream (`Content-Type: text/event-stream`, `Cache-Control: no-store`, `X-Accel-Buffering: no`) that stays open, begins with a reconnect delay of 5000 ms and an event `hello` whose data names the stream by a random id, and carries the events addressed to the session's user. It SHALL answer an anonymous request with status 401 and code `unauthorized`, and a bearer-authenticated request with status 403 and code `session_required`, without opening a stream. Stream records SHALL carry no event ids.

#### Scenario: Stream opens
- **WHEN** signed-in `bob` requests `GET /api/v1/events` with his session cookie
- **THEN** he receives status 200 with `Content-Type: text/event-stream`, a line `retry: 5000`, and an event `hello` with data `{"stream":"<uuid>"}` before any other event

#### Scenario: Anonymous
- **WHEN** a request without a session cookie or token requests the stream
- **THEN** it receives status 401 with code `unauthorized`

#### Scenario: Bearer token
- **WHEN** a request authenticated with an access token with scope `katalog` requests the stream
- **THEN** it receives status 403 with code `session_required`
