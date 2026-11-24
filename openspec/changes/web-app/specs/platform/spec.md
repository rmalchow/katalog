## MODIFIED Requirements

### Requirement: Instance settings
The system SHALL keep runtime-changeable instance settings in a single database record, create that record from configuration when it does not exist, and otherwise leave it unchanged at startup. It SHALL expose the public part without authentication, together with the CLI install hint from configuration. Self-signup SHALL NOT be enabled while password authentication is disabled. Secrets SHALL NOT be stored as instance settings.

#### Scenario: First start seeds settings
- **WHEN** the api starts with `KATALOG_INSTANCE_NAME=Dojo` and no instance settings exist
- **THEN** the stored instance name is `Dojo` and unset values take their defaults

#### Scenario: Later start keeps stored settings
- **WHEN** instance settings exist and configuration specifies a different value
- **THEN** the stored value is kept

#### Scenario: Concurrent first start
- **WHEN** two processes seed instance settings at the same time
- **THEN** exactly one record exists afterwards

#### Scenario: Self-signup without password authentication
- **WHEN** configuration explicitly enables self-signup and disables password authentication
- **THEN** the api refuses to start with an error naming `KATALOG_SELF_SIGNUP`

#### Scenario: Public instance information
- **WHEN** an anonymous client requests `GET /api/v1/instance`
- **THEN** it receives status 200 with the instance name, whether password authentication and self-signup are enabled, the legal links and `cliInstall`

#### Scenario: CLI install hint
- **WHEN** the api runs with `KATALOG_CLI_INSTALL=brew install katalog`
- **THEN** `GET /api/v1/instance` has `cliInstall` `brew install katalog`
