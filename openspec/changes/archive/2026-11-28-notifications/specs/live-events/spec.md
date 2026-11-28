## ADDED Requirements

### Requirement: Notification events
The api SHALL publish `notification.created` to the recipient when a notification is delivered to their inbox, with data naming the notification, and `notification.read` to the user when the read state of their notifications changes, with data naming the notification or, when all were marked, the user.

#### Scenario: Notification arrives
- **WHEN** `bob` starts an attempt at `alice/go-worker-pool` while `alice` has a stream open
- **THEN** `alice`'s stream carries `event: notification.created` with data `{"notification":"<id>"}` and `bob`'s stream does not

#### Scenario: Read in another tab
- **WHEN** `alice` marks all notifications read in one tab while another tab of hers has a stream
- **THEN** both streams carry `notification.read` with data `{"user":"<alice's id>"}`

#### Scenario: Email only
- **WHEN** a notification is created for `alice` with inbox off and email on
- **THEN** no `notification.created` is published
