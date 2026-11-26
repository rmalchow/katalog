## ADDED Requirements

### Requirement: Workspace commands
The client SHALL offer the commands `workspace status` and `workspace regenerate`, acting on the workspace named in the nearest `.katalog/workspace.json` in the current directory or an ancestor, and requiring a login. Outside a workspace they SHALL fail with code `not_in_workspace` and exit code 1. When the workspace's owner differs from the logged-in handle they SHALL fail with code `wrong_account` and exit code 1 before any other api request; when the user has no workspace of that name, with code `not_found` and exit code 1. `workspace status` SHALL show the workspace's persona, agent, generated commit and generation time and whether it is outdated, and SHALL exit 0 whether or not it is. `workspace regenerate` SHALL regenerate the workspace through the api, passing `--persona` and `--agent` when given, SHALL report whether a commit was written and, if so, that `git pull` brings it into the clone, and SHALL NOT change the local clone. With `--json` each SHALL print the api's workspace object.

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

#### Scenario: Outside a workspace
- **WHEN** a user runs `katalog workspace status` in a directory without `.katalog/workspace.json` in it or above it
- **THEN** the exit code is 1 and the message names `not_in_workspace`

#### Scenario: Other account
- **WHEN** the CLI is logged in as `alice` and she runs `katalog workspace regenerate` in a clone of `bob/my-go-workspace`
- **THEN** the exit code is 1, the message names `bob`, `alice` and `katalog logout`, and no regeneration is requested
