## MODIFIED Requirements

### Requirement: Reading notifications
A signed-in user SHALL be able to list the notifications delivered to their inbox with `GET /api/v1/me/notifications`, newest first, each with id, type, creation time, read state, title, text and links, filtered by `state` `all` (default) or `unread` and paged by `after` (the id of the last notification of the previous page) or by `offset` (0 or more), not both, and by `limit` (1 to 100, default 50), together with `unread`, the number of their unread inbox notifications. When `offset` is given, the answer SHALL contain `total`, the number of notifications the same request would yield without `offset` and `limit`, and `nextOffset`, which SHALL be `offset + limit` when that is less than `total` and `null` otherwise. `GET /api/v1/me/notifications/{id}` SHALL return one of them. A notification of another user, or one not delivered to the inbox, SHALL be answered with status 404 and code `not_found`. Anonymous requests SHALL receive status 401.

#### Scenario: Unread first page
- **WHEN** `alice` has 3 unread and 10 read notifications and requests `GET /api/v1/me/notifications?state=unread`
- **THEN** she receives the 3 unread ones, newest first, and `unread` 3

#### Scenario: Another user's notification
- **WHEN** `bob` requests `GET /api/v1/me/notifications/{id}` with the id of one of `alice`'s notifications
- **THEN** he receives status 404 with code `not_found`

#### Scenario: Email only
- **WHEN** `alice` has inbox off and email on for a type and receives a notification of it
- **THEN** it is not listed in her inbox

#### Scenario: Notifications by offset
- **WHEN** `alice` has 13 inbox notifications and requests `GET /api/v1/me/notifications?offset=10&limit=10`
- **THEN** she receives the 3 oldest with `total` 13 and `nextOffset` `null`
