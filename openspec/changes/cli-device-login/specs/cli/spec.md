## MODIFIED Requirements

### Requirement: Device login
`katalog login` without `--with-token` SHALL obtain tokens with the device authorization grant as the client `katalog-cli`: it SHALL read the instance's authorization server metadata and require its issuer to equal the instance URL, request the scopes `katalog` and `git:write` and the resource `<instance>/api`, print the verification URI and the user code to stderr, open the complete verification URI in the browser unless `--no-browser` is given, and poll the token endpoint at the announced interval, slowing down when asked. The client SHALL NOT open a local port for the login. Denial or expiry SHALL fail the login with exit code 3 and store nothing; an instance whose metadata names no device authorization endpoint SHALL fail it with code `device_unsupported` and exit code 1, pointing to `--with-token`. On success the client SHALL store the tokens and the user's handle and make the instance the most recent login. A new login to the same instance SHALL replace the stored tokens and revoke the replaced refresh token. `--device` SHALL be accepted without effect; `--device` and `--with-token` SHALL exclude each other.

#### Scenario: Login with a code
- **WHEN** a user runs `katalog login --instance https://www.katalog.acmealias.org` and approves the shown code in a browser
- **THEN** stderr showed `https://www.katalog.acmealias.org/device` and the code, the tokens are stored, and the output is `Logged in to https://www.katalog.acmealias.org as bob.`

#### Scenario: Old flag
- **WHEN** a user runs `katalog login --device --instance https://www.katalog.acmealias.org`
- **THEN** the login runs exactly as without `--device`

#### Scenario: Issuer mismatch
- **WHEN** the metadata of `https://katalog.acmealias.org` names the issuer `https://www.katalog.acmealias.org`
- **THEN** the login fails with exit code 1, names the issuer, and opens no browser

#### Scenario: Denied
- **WHEN** the user denies the code on the device page
- **THEN** the login fails with exit code 3 and no credentials are stored

#### Scenario: Code expired
- **WHEN** nobody approves the code before it expires
- **THEN** the login fails with exit code 3 and no credentials are stored

#### Scenario: Instance without device support
- **WHEN** the instance's metadata has no `device_authorization_endpoint` and a user runs `katalog login`
- **THEN** the exit code is 1 and the message names `device_unsupported` and `--with-token`

## REMOVED Requirements

### Requirement: Browser login
**Reason**: The CLI logs in only with the device grant; the loopback authorization code flow guessed wrong in containers, remote terminals and sandboxed agent shells.
**Migration**: `katalog login` now shows a code to approve at `<instance>/device`; nothing to change for users. The server keeps the `katalog-cli` loopback redirect URI, so older CLIs still log in.
