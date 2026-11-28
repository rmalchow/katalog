## ADDED Requirements

### Requirement: Uninstall hint
The client's command listing SHALL end with the uninstall command `curl -fsSL <instance>/uninstall.sh | sh`, naming the instance the client would use, or the placeholder `<instance>` when none is known. Determining it SHALL never fail the listing nor print a warning.

#### Scenario: Known instance
- **WHEN** `KATALOG_INSTANCE` is `https://www.katalog.acmealias.org` and a user runs `katalog help`
- **THEN** the output ends with `curl -fsSL https://www.katalog.acmealias.org/uninstall.sh | sh`

#### Scenario: No instance
- **WHEN** no instance is configured and a user runs `katalog help`
- **THEN** the output names `curl -fsSL <instance>/uninstall.sh | sh`
