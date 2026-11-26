## ADDED Requirements

### Requirement: Device approval page
`/device` SHALL be a signed-in page where the user enters a user code, or arrives with it in the `user_code` query parameter and has it looked up immediately, and then sees the code prominently with the request to compare it with the terminal, the client, the signed-in handle, the scope descriptions, the resource and when the request was made, a warning to approve only a request they just started themselves, and controls to approve or deny. It SHALL show the outcome of the decision and remove the code from the address, SHALL present expired, already decided, unknown and rate-limited codes with their own messages, and SHALL NOT offer the decision when it is displayed inside a frame.

#### Scenario: Prefilled code
- **WHEN** signed-in `bob` opens `/device?user_code=WDJB-MJHT`
- **THEN** the page requests `GET /api/v1/auth/device/WDJB-MJHT` and shows `WDJB-MJHT`, `Katalog CLI`, `@bob` and the request time with Approve and Deny

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/device?user_code=WDJB-MJHT`
- **THEN** they are sent to `/signin?returnTo=%2Fdevice%3Fuser_code%3DWDJB-MJHT`

#### Scenario: Approve
- **WHEN** `bob` approves
- **THEN** the page posts to `/api/v1/auth/device/WDJB-MJHT/approve` and states that the terminal is logged in

#### Scenario: Expired code
- **WHEN** the lookup answers 410 with code `expired_user_code`
- **THEN** the page says the code has expired and to run the command again

#### Scenario: Framed
- **WHEN** the page is loaded inside a frame
- **THEN** it shows no Approve control and asks to open the page directly

## MODIFIED Requirements

### Requirement: Workspace pages
Signed-in users SHALL be able to list their workspaces, create one by choosing a name, a persona from the listed personas and an agent from the listed agent definitions, and open a workspace page that shows its persona, agent, generation state, whether it is outdated, how to set it up on a computer, and a control to regenerate it, optionally with another persona or agent. When the instance reports an install script, the setup SHALL be the single command `curl -fsSL <installScript> | sh -s -- <owner>/<name>` with a disclosure explaining what it does and how to read the script first, and a disclosure with the individual commands to install the CLI, log in, configure git and clone the workspace; otherwise the page SHALL show those individual commands. No setup instruction SHALL require a Go toolchain. A persona or agent named in the creation page's query SHALL be preselected when listed.

#### Scenario: Create
- **WHEN** a user creates `my-go-workspace` with persona `katalog/socratic-questioner` and agent `katalog/claude-code`
- **THEN** the browser shows the new workspace's page with its setup command

#### Scenario: One-line setup
- **WHEN** the instance reports `installScript` `https://www.katalog.acmealias.org/install.sh` and `bob` opens his workspace `my-go-workspace`
- **THEN** the page shows `curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- bob/my-go-workspace` with a copy control

#### Scenario: No install script
- **WHEN** the instance reports `installScript` `null` and `cliInstall` `brew install katalog`
- **THEN** the page shows the individual steps, the first being `brew install katalog`, and no one-line command

#### Scenario: Preselected persona
- **WHEN** a user opens `/workspaces/new?persona=katalog/socratic-questioner`
- **THEN** that persona is selected

#### Scenario: Regenerate without change
- **WHEN** regeneration answers with `changed` false
- **THEN** the page states that the workspace is already up to date

#### Scenario: Outdated
- **WHEN** a workspace is reported `outdated`
- **THEN** the list and the workspace page mark it and offer regeneration
