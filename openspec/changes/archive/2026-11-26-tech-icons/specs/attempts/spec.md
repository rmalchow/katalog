## MODIFIED Requirements

### Requirement: Listing own attempts
A signed-in user SHALL be able to list their own attempts with `GET /api/v1/attempts`, most recent activity first, each with the kata's owner, name and title, the attempted version's languages and tools, version, repository name, branch, clone URL, status, progress, start time, last activity, time passed and number of submissions. The parameter `state` SHALL filter to `open` (not passed) or `completed` (passed) attempts; any other value SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Open attempts
- **WHEN** `bob` has one passed and one unpassed attempt and requests `GET /api/v1/attempts?state=open`
- **THEN** only the unpassed attempt is returned

#### Scenario: Resume information
- **WHEN** `bob` lists his attempts from a new workspace
- **THEN** each attempt carries the clone URL, repository name and branch needed to clone it

#### Scenario: Languages of the attempted version
- **WHEN** `bob` has an attempt at a kata version whose manifest lists the language `go` and no tools
- **THEN** the attempt's kata carries the languages `["go"]` and an empty list of tools

#### Scenario: Anonymous
- **WHEN** an anonymous client requests `GET /api/v1/attempts`
- **THEN** it receives status 401
