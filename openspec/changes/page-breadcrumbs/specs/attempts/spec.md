## ADDED Requirements

### Requirement: Attempt workspace
An attempt MAY be linked to one workspace of its learner, the one it is worked in. `POST /api/v1/attempts` SHALL accept an optional `workspace` as `<owner>/<name>`, and `PUT /api/v1/attempts/{id}/workspace` with `{"workspace":"<owner>/<name>"}` SHALL set or replace the link of the caller's own attempt; for another user's attempt it SHALL answer status 403 with code `forbidden`, as abandoning does. A workspace that does not exist or is not the caller's SHALL be refused with status 400 and code `unknown_workspace`, and a refused start SHALL create nothing. Every read of an attempt SHALL carry `workspace`, the workspace's current `<owner>/<name>`, and `workspaceId`, both null without a link and null for every reader other than the learner. Deleting the workspace SHALL remove the link.

#### Scenario: Started in a workspace
- **WHEN** `bob` posts `{"kata":"katalog/go-worker-pool","workspace":"bob/go-practice"}`
- **THEN** the response has status 201, `workspace` `bob/go-practice` and `workspaceId` the workspace's id

#### Scenario: Linked later
- **WHEN** `bob` puts `{"workspace":"bob/go-practice"}` to `/api/v1/attempts/{id}/workspace` of his attempt without a link
- **THEN** his next read of the attempt carries `workspace` `bob/go-practice`

#### Scenario: Someone else's workspace
- **WHEN** `bob` starts an attempt with `workspace` `alice/go-practice`
- **THEN** he receives status 400 with code `unknown_workspace` and no attempt is created

#### Scenario: Private to the learner
- **WHEN** `alice`, the kata's owner, reads `bob`'s attempt linked to `bob/go-practice`
- **THEN** its `workspace` and `workspaceId` are null

#### Scenario: Workspace deleted
- **WHEN** `bob` deletes his workspace `go-practice`
- **THEN** his attempts linked to it are read with `workspace` null
