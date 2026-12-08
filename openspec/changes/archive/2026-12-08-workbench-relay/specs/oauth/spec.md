## ADDED Requirements

### Requirement: Built-in workbench client
The service SHALL provide a client with `client_id` `katalog-workbench` without registration and without redirect URIs, to which tokens SHALL be issued only through the workbench token endpoint. Authorization, device and refresh requests naming it SHALL be refused. A user's workbench tokens SHALL belong to one grant per user, listed among the connected applications as "Browser workbench"; deleting that grant SHALL revoke them all.

#### Scenario: Authorization request
- **WHEN** an authorization request uses `client_id` `katalog-workbench`
- **THEN** it is refused as for an unknown client

#### Scenario: Disconnect the workbench
- **WHEN** `bob` deletes "Browser workbench" under connected applications
- **THEN** every workbench token of `bob` stops working
