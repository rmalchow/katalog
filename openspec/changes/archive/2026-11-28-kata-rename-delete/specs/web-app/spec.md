## ADDED Requirements

### Requirement: Kata danger zone
The kata page SHALL end, for users who may write the kata, with a danger zone that is unlocked by typing the kata's name and offers renaming the kata, for a published kata making it private or readable again, and for a draft deleting it. After a rename the page SHALL show the kata at its new address; after a deletion the browser SHALL show `/katas/mine`. An api error SHALL be shown in the danger zone and change nothing. Other users SHALL NOT be shown the danger zone.

#### Scenario: Rename
- **WHEN** `smoke` unlocks the danger zone of `/katas/smoke/cc-first-session` and renames the kata to `claude-code-first-session`
- **THEN** the api receives `{"name":"claude-code-first-session"}` and the browser shows `/katas/smoke/claude-code-first-session`

#### Scenario: Name taken
- **WHEN** the api answers the rename with code `repository_exists`
- **THEN** the danger zone says the name is taken and the address is unchanged

#### Scenario: Make private
- **WHEN** `alice` makes her published kata `go-worker-pool` private in the danger zone
- **THEN** the api receives `{"visibility":"private"}` and the page marks the kata as private and offers making it readable again

#### Scenario: Delete a draft
- **WHEN** `smoke` deletes the draft `smoke/sdd-first-change` in the danger zone
- **THEN** the api receives `DELETE /api/v1/katas/smoke/sdd-first-change` and the browser shows `/katas/mine` without the draft

#### Scenario: Published kata offers no deletion
- **WHEN** `alice` unlocks the danger zone of her published kata
- **THEN** it offers renaming and making it private, and no deletion

#### Scenario: Other user
- **WHEN** `bob` opens `alice`'s published kata
- **THEN** the page has no danger zone

### Requirement: Renamed kata addresses in the web app
When the kata page receives the kata under another owner segment or name than its address, it SHALL replace its address with the kata's current path, keeping the tab, the file path and the query, without adding a history entry.

#### Scenario: Old link
- **WHEN** a visitor opens `/katas/alice/go-worker-pool/files/pool.go?version=v1.0.0` after the kata was renamed to `go-bounded-workers`
- **THEN** the page shows the kata and its address is `/katas/alice/go-bounded-workers/files/pool.go?version=v1.0.0`

### Requirement: Private katas in the web app
The kata page and `/katas/mine` SHALL mark a private kata as private. The attempt page of an attempt whose kata is not available to the user SHALL show the kata's owner, name and title without a link and say that the kata is private.

#### Scenario: Own katas page
- **WHEN** `alice` opens `/katas/mine` while `go-worker-pool` is private
- **THEN** the kata is listed and marked as private

#### Scenario: Learner's attempt page
- **WHEN** `bob` opens his attempt `go-worker-pool-1` after `alice` made the kata private
- **THEN** the page names `alice/go-worker-pool` and its title without a link, says the kata is private, and still shows his objectives, submissions and reviews
