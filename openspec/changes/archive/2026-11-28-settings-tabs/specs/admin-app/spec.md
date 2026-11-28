## MODIFIED Requirements

### Requirement: Admin link in the public app
The public application SHALL show signed-in admins, when the instance reports an admin URL, an Administration tab, last in the settings' row of tabs, at `/<handle>/settings/administration`, linking to the admin URL, and SHALL show it to no one else, for whom that address SHALL redirect to `/<handle>/settings/profile`; neither its top bar nor its user menu SHALL link to the admin application.

#### Scenario: Admin sees the link
- **WHEN** an admin `root-admin` opens `/root-admin/settings/administration` and the instance reports an admin URL
- **THEN** the settings have a tab Administration, whose section links to the admin URL, and the user menu has no admin entry

#### Scenario: User does not
- **WHEN** a user with role `user` opens their settings page
- **THEN** the settings have no tab Administration, and `/<handle>/settings/administration` redirects to `/<handle>/settings/profile`
