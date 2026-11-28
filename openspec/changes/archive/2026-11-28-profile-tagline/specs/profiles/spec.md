## MODIFIED Requirements

### Requirement: Public profile
The api SHALL serve a user's profile by handle, matched case-insensitively, containing the handle, display name, tagline and join date, and SHALL NOT include the email address. The tagline SHALL be an empty string when the user has none. A profile the requester may not see SHALL be answered exactly like a handle that does not exist, and so SHALL its tagline.

#### Scenario: Visible profile
- **WHEN** an anonymous client requests the profile of an active user whose effective visibility is `public`
- **THEN** it receives status 200 with handle, display name, tagline and join date and no email

#### Scenario: Unknown handle
- **WHEN** a client requests a handle that no user has
- **THEN** it receives status 404 with code `not_found`

#### Scenario: Tagline of a hidden profile
- **WHEN** an anonymous client requests the profile of a user whose effective visibility is `signed_in` and who has a tagline
- **THEN** it receives status 404 with code `not_found` and no part of the tagline
