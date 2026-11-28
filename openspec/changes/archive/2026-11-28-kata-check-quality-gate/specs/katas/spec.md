## MODIFIED Requirements

### Requirement: Version states
Every indexed version SHALL have a state: `pending_check` while it waits for its kata check, `published`, or `held` after a check flagged it, as the kata-checks capability defines. Only `published` versions SHALL count as published versions: they alone SHALL be listed, searched, startable, eligible as the latest version, and count towards a kata no longer being a draft. A version that is `pending_check` or `held` SHALL be visible, with its state, its content, the reason a pending version waits and the hold reason of a held version, only to users who may write the kata and to admins; to everyone else it SHALL be answered like a version that does not exist. A version's number SHALL stay taken in every state. A published version SHALL carry whether it was published without a check, and its publication time SHALL be the time it became published.

#### Scenario: Pending version hidden
- **WHEN** `v1.1.0` of `alice/go-worker-pool` is `pending_check` and `bob` requests its versions
- **THEN** the list has `v1.0.0` only and `bob` receives status 404 for `v1.1.0`

#### Scenario: Author sees the pending version
- **WHEN** `alice` requests the versions of `alice/go-worker-pool`
- **THEN** the list has `v1.1.0` with state `pending_check` and `v1.0.0` with state `published`

#### Scenario: First version pending
- **WHEN** `alice` pushes `v1.0.0` of her draft and it is `pending_check`
- **THEN** the kata stays a draft for everyone else until `v1.0.0` is published

#### Scenario: Number taken
- **WHEN** `v1.1.0` is `held` and `alice` pushes the tag `v1.1.0` again on another commit
- **THEN** the push is rejected because the version exists
