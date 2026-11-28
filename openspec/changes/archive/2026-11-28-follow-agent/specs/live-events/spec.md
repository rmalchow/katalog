## MODIFIED Requirements

### Requirement: Event stream endpoint
`GET /api/v1/events` SHALL answer a request authenticated by a browser session with a Server-Sent Events stream (`Content-Type: text/event-stream`, `Cache-Control: no-store`, `X-Accel-Buffering: no`) that stays open, begins with a reconnect delay of 5000 ms and an event `hello` whose data names the stream by a random id and states with `follow` whether the stream is following, and carries the events addressed to the session's user. It SHALL answer an anonymous request with status 401 and code `unauthorized`, and a bearer-authenticated request with status 403 and code `session_required`, without opening a stream. Stream records SHALL carry no event ids.

#### Scenario: Stream opens
- **WHEN** signed-in `bob` requests `GET /api/v1/events` with his session cookie
- **THEN** he receives status 200 with `Content-Type: text/event-stream`, a line `retry: 5000`, and an event `hello` with data `{"stream":"<uuid>","follow":false}` before any other event

#### Scenario: Anonymous
- **WHEN** a request without a session cookie or token requests the stream
- **THEN** it receives status 401 with code `unauthorized`

#### Scenario: Bearer token
- **WHEN** a request authenticated with an access token with scope `katalog` requests the stream
- **THEN** it receives status 403 with code `session_required`

## ADDED Requirements

### Requirement: Following streams
A stream requested with the query parameter `follow=1` SHALL be following, and any other stream SHALL NOT. A following stream SHALL record its presence for its user when it opens, refresh it at every heartbeat and remove it when it ends; a failure to record presence SHALL NOT end the stream. Only following streams SHALL carry `navigate` events.

#### Scenario: Following stream opens
- **WHEN** `bob` requests `GET /api/v1/events?follow=1`
- **THEN** `hello` carries `"follow":true` and a navigate request of his answers `shown` `true` while the stream is open

#### Scenario: Stream closed
- **WHEN** `bob` closes his only following tab
- **THEN** a navigate request of his made afterwards answers `shown` `false`

#### Scenario: Normal stream
- **WHEN** `bob`'s agent asks to show a page while `bob` holds only a stream without `follow=1`
- **THEN** the stream carries no `navigate` event
