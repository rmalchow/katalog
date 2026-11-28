## MODIFIED Requirements

### Requirement: Account self-service
A signed-in user SHALL be able to read their account, change their handle, display name, tagline and profile visibility, set or change their password, and see their linked identities. A tagline SHALL be one line of plain text of at most 80 characters after surrounding whitespace is trimmed; an empty tagline clears it, and a longer one, or one containing control characters including line breaks, SHALL be rejected with status 400 and code `bad_request`. Changing an existing password SHALL require the current password. Setting a first password SHALL require password authentication to be enabled and an email on the account.

#### Scenario: Read own account
- **WHEN** a signed-in user requests their account
- **THEN** the response contains id, handle, display name, tagline, email, whether it is verified, role, whether a password is set and the linked identities

#### Scenario: Set tagline
- **WHEN** a user patches their account with tagline `  I like trains  `
- **THEN** the account and the public profile carry the tagline `I like trains`

#### Scenario: Clear tagline
- **WHEN** a user patches their account with tagline `   `
- **THEN** the tagline is the empty string

#### Scenario: Invalid tagline
- **WHEN** a user patches their account with a tagline of 81 characters, or one containing a line break
- **THEN** it receives status 400 with code `bad_request` and the tagline is unchanged

#### Scenario: Change password with wrong current password
- **WHEN** a user with a password posts a password change with a wrong current password
- **THEN** it receives status 401 with code `invalid_credentials`

#### Scenario: Password change revokes other sessions
- **WHEN** a user changes their password
- **THEN** all of their sessions except the current one are deleted
