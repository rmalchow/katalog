## MODIFIED Requirements

### Requirement: Application layout
Signed-in pages of `www` SHALL show a top bar with the instance name, the theme control and a user menu offering the profile, the inbox, the account and sign-out, and a side navigation grouped into Learn (katas, dashboard, attempts), Build (own katas, workspaces) and Account (profile, account and, for admins, the admin application) that marks the entry of the current page. The top bar SHALL show, next to the user menu, a message icon linking to `/account/inbox` with a counter bubble that is gray with 0 when nothing is unread and red with the number otherwise, its accessible name stating the count ("Inbox, 3 unread", "Inbox, no unread"); the number SHALL refresh on `notification.created` and `notification.read`. The user menu SHALL offer the inbox without a count. Signed-out visitors SHALL see the top bar with sign-in and, while sign-up is open, sign-up, and no side navigation. The sign-in, sign-up and email link pages SHALL show their form centred without side navigation. On narrow viewports the side navigation SHALL be hidden behind a button that states whether it is expanded.

#### Scenario: Current page marked
- **WHEN** `bob` opens `/workspaces`
- **THEN** the side navigation lists Katas, Dashboard, Attempts, My katas, Workspaces, Profile and Account, and marks Workspaces as the current page

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** the page has no side navigation and the top bar offers sign-in

#### Scenario: Narrow viewport
- **WHEN** a signed-in user on a narrow viewport activates the navigation button
- **THEN** the side navigation is shown and the button reports itself as expanded

#### Scenario: Unread count
- **WHEN** `alice` has 3 unread inbox notifications
- **THEN** the top-bar message icon links to `/account/inbox`, shows a red 3 and is named "Inbox, 3 unread", and the side navigation has no Inbox entry

#### Scenario: Count follows
- **WHEN** `alice` marks a notification read in one tab
- **THEN** the count in her other open tabs drops to 2 without a reload

#### Scenario: Inbox icon
- **WHEN** `alice` has no unread notifications and then `bob` starts an attempt at her kata
- **THEN** the top-bar message icon shows a gray 0 and is named "Inbox, no unread", and without a reload shows a red 1 and is named "Inbox, 1 unread"

#### Scenario: No inbox icon when signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** the top bar has no message icon

#### Scenario: Phone width
- **WHEN** `alice` has 1 unread notification and opens `/dashboard` on a phone-width viewport
- **THEN** the message icon is in the top bar, named "Inbox, 1 unread", and links to `/account/inbox`
