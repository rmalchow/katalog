## ADDED Requirements

### Requirement: Admin repository listing
Admins SHALL be able to list repositories with `GET /api/v1/admin/repositories`, each with id, owner, name, kind, visibility, clone URL and creation time, filtered by kind, by owner (a handle or `katalog`) and by a substring of the name, combined with AND, and paged by `after` and `limit` (1 to 100, default 50). Repositories of kind `workspace` SHALL never be listed, and filtering by that kind or any unknown kind SHALL be rejected with status 400 and code `bad_request`. An unknown owner SHALL yield an empty list.

#### Scenario: Platform personas
- **WHEN** an admin requests `GET /api/v1/admin/repositories?kind=persona&owner=katalog`
- **THEN** the response lists the platform persona repositories with their clone URLs and nothing else

#### Scenario: Workspaces hidden
- **WHEN** `alice` owns a workspace and an admin requests `GET /api/v1/admin/repositories?owner=alice`
- **THEN** the workspace is not listed

#### Scenario: Workspace kind requested
- **WHEN** an admin requests `GET /api/v1/admin/repositories?kind=workspace`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Non-admin
- **WHEN** a user without the admin role requests `GET /api/v1/admin/repositories`
- **THEN** it receives status 403 with code `forbidden`
