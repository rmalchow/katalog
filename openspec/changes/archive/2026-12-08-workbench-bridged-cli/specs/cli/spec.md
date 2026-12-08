## ADDED Requirements

### Requirement: Bridged mode
When `KATALOG_BRIDGE` is set, the client SHALL run in bridged mode: `KATALOG_BRIDGE` SHALL be an absolute http(s) URL, else every command SHALL fail with a usage error naming it; the instance SHALL be resolved as without it; api requests for the instance SHALL be sent to the bridge URL without credentials; the client SHALL NOT read or write the credentials file; commands that require a login SHALL proceed as the bridge's user; and an answer 401 SHALL fail the command with code `session_expired` and exit code 3, saying that the Katalog session in the browser ended. Every repository the client clones or configures SHALL instead of the credential helper entries get, in its own git configuration, `url.<bridge>/git/.insteadOf` set to `<instance>/git/`, and the client's own git commands SHALL use that rewrite; the global git configuration SHALL NOT be changed. `login`, `logout`, `setup-git` and `update` SHALL fail with code `bridged` and exit code 1 before any other effect; `git-credential get` SHALL answer `quit=1`. `setup` SHALL skip logging in and the global git configuration and SHALL default the editor to `none`. `whoami` SHALL report the token kind `bridged`.

#### Scenario: Status through the bridge
- **WHEN** `KATALOG_INSTANCE=https://www.katalog.localhost`, `KATALOG_BRIDGE=http://katalog.internal` and no credentials file exist, and `bob` runs `katalog status` in his attempt clone
- **THEN** the api request goes to `http://katalog.internal/api/v1/…` without an `Authorization` header and the status is shown

#### Scenario: Clone in bridged mode
- **WHEN** `katalog start alice/go-worker-pool` runs in bridged mode with base `/work`
- **THEN** the attempt is cloned into `/work/katalog.localhost/bob/attempts/go-worker-pool-1` with `origin` `https://www.katalog.localhost/git/bob/go-worker-pool-1.git`, its git configuration rewrites `https://www.katalog.localhost/git/` to `http://katalog.internal/git/`, and it has no credential helper entry

#### Scenario: Login refused
- **WHEN** a user runs `katalog login` in bridged mode
- **THEN** the command fails with code `bridged` and exit code 1 and no file is written

#### Scenario: Browser session ended
- **WHEN** the bridge answers 401 to `katalog submit`
- **THEN** the command fails with code `session_expired` and exit code 3

#### Scenario: Setup in the machine
- **WHEN** `katalog setup bob/go-practice --harness claude-code --grant --yes --no-start` runs in bridged mode with `KATALOG_BASE_DIR=/work`
- **THEN** it clones the workspace to `/work/katalog.localhost/bob/workspaces/go-practice` without a login or global git change, writes the permission entries and starts nothing

#### Scenario: Invalid bridge
- **WHEN** `KATALOG_BRIDGE=katalog.internal` is set and a user runs `katalog whoami`
- **THEN** the command fails with a usage error naming `KATALOG_BRIDGE`
