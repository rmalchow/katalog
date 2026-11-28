## MODIFIED Requirements

### Requirement: Workspace commands
The client SHALL offer the commands `workspace status`, `workspace regenerate` and `workspace edit`, acting on the workspace named in the nearest `.katalog/workspace.json` in the current directory or an ancestor, and requiring a login. Outside a workspace they SHALL fail with code `not_in_workspace` and exit code 1. When the workspace's owner differs from the logged-in handle they SHALL fail with code `wrong_account` and exit code 1 before any other api request; when the user has no workspace of that name, with code `not_found` and exit code 1, saying that the workspace was deleted or never existed on the instance. `workspace status` SHALL show the workspace's objective, persona, agent, generated commit and generation time and whether it is outdated, and SHALL exit 0 whether or not it is. `workspace regenerate` SHALL regenerate the workspace through the api, passing `--persona` and `--agent` when given, SHALL report whether a commit was written and, if so, that `git pull` brings it into the clone, and SHALL NOT change the local clone. `workspace edit --objective <text>` SHALL set the objective through the api, the empty text clearing it, and SHALL say, when the api reports the workspace outdated, that `katalog workspace regenerate` brings the objective into the workspace; without `--objective` it SHALL be a usage error. With `--json` each SHALL print the api's workspace object.

#### Scenario: Outdated workspace
- **WHEN** `bob` runs `katalog workspace status` in `~/my-go-workspace/attempts/go-worker-pool-1/` and the api reports his workspace `bob/my-go-workspace` with `outdated` `true`
- **THEN** the output names the persona and agent and says the workspace is outdated, and the exit code is 0

#### Scenario: Regenerate
- **WHEN** `bob` runs `katalog workspace regenerate` in his outdated workspace
- **THEN** the api receives `POST /api/v1/workspaces/{id}/regenerate` for it, the output names the new commit and `git pull --ff-only`, and the clone's files and `HEAD` are unchanged

#### Scenario: Already current
- **WHEN** the regeneration answers `changed` `false`
- **THEN** the output says the workspace is already up to date and the exit code is 0

#### Scenario: Switch persona
- **WHEN** `bob` runs `katalog workspace regenerate --persona beginner-coach --json`
- **THEN** the api receives `{"persona":"beginner-coach"}` and stdout is the api's workspace object with `changed`

#### Scenario: Edit the objective
- **WHEN** `bob` runs `katalog workspace edit --objective "I want to learn Python"` in his workspace
- **THEN** the api receives `PATCH /api/v1/workspaces/{id}` with `{"objective":"I want to learn Python"}` and the output names `katalog workspace regenerate`

#### Scenario: Deleted workspace
- **WHEN** `bob` runs `katalog workspace status` in a clone of his workspace `bob/py-start` after deleting it
- **THEN** the exit code is 1 and the message names `not_found` and says that the workspace was deleted or never existed

#### Scenario: Outside a workspace
- **WHEN** a user runs `katalog workspace status` in a directory without `.katalog/workspace.json` in it or above it
- **THEN** the exit code is 1 and the message names `not_in_workspace`

#### Scenario: Other account
- **WHEN** the CLI is logged in as `alice` and she runs `katalog workspace regenerate` in a clone of `bob/my-go-workspace`
- **THEN** the exit code is 1, the message names `bob`, `alice` and `katalog logout`, and no regeneration is requested

## ADDED Requirements

### Requirement: Workspace create
`katalog workspace create <name> --persona <ref> --agent <ref> [--objective <text>]` SHALL create a workspace of the logged-in user through the api, `<ref>` being `<owner>/<name>` or `<name>`, and SHALL print the workspace's page URL and the command `katalog setup <owner>/<name>` that clones it; with `--json` it SHALL print the api's workspace object. Without `--persona` or `--agent` it SHALL be a usage error before any api request. It SHALL NOT clone the workspace.

#### Scenario: Create
- **WHEN** `bob` runs `katalog workspace create py-start --persona beginner-coach --agent claude-code --objective "I want to learn Python"`
- **THEN** the api receives `POST /api/v1/workspaces` with those values and the output names `https://www.katalog.acmealias.org/bob/workspaces/<id>` and `katalog setup bob/py-start`

#### Scenario: Persona missing
- **WHEN** a user runs `katalog workspace create py-start --agent claude-code`
- **THEN** the exit code is 2 and no api request is made

### Requirement: Workspace delete
`katalog workspace delete <name>` SHALL delete the logged-in user's workspace of that name through the api after confirmation: on a terminal by asking the user to type the workspace's name, and with `--yes` without asking. Without a terminal and without `--yes` it SHALL fail as a usage error before any api request. A confirmation that does not match SHALL delete nothing and exit 1. When the user has no workspace of that name it SHALL fail with code `not_found` and exit code 1. Local clones SHALL be left untouched, and the output SHALL say so. The MCP server SHALL offer no tool that deletes a workspace.

#### Scenario: Delete on a terminal
- **WHEN** `bob` runs `katalog workspace delete py-start` on a terminal and types `py-start`
- **THEN** the api receives `DELETE /api/v1/workspaces/{id}` for it and the output says that local clones are untouched

#### Scenario: Agent without --yes
- **WHEN** an agent runs `katalog workspace delete py-start` without a terminal
- **THEN** it fails as a usage error naming `--yes` and no api request is made

#### Scenario: Wrong confirmation
- **WHEN** `bob` types `py` at the prompt
- **THEN** the exit code is 1, the message names `not_confirmed` and the workspace remains
