## MODIFIED Requirements

### Requirement: Application layout
Pages of `www` SHALL show a top bar and SHALL NOT show a side navigation. For signed-in users the top bar SHALL hold only, in this order, the instance's logo and name linking to `/dashboard`, the search box, an inbox link and the user menu; for signed-out visitors only the logo and name linking to `/`, the search box and sign-in. The inbox link SHALL link to `/<handle>/inbox` and carry a counter bubble that is gray with 0 when nothing is unread and red with the number otherwise, the link's accessible name stating the count ("Inbox, 3 unread", "Inbox, no unread"); the count SHALL refresh on `notification.created` and `notification.read`. The user menu's button SHALL show the user's avatar and handle, and the menu SHALL offer exactly, in this order, Profile linking to `/<handle>`, Account linking to `/<handle>/settings`, for admins Admin linking to `/admin`, the theme choice, and Sign out. For signed-out visitors the top bar SHALL also hold the theme control. Nothing of a side navigation SHALL be rendered: no side column, no navigation button and no drawer. Sign-up SHALL be offered on the sign-in page while sign-up is open. The sign-in, sign-up and email link pages SHALL show their form centred. On narrow viewports only the search box SHALL be collapsed, the handle beside the avatar SHALL be hidden from view but kept in the button's accessible name, and the page SHALL NOT scroll horizontally.

#### Scenario: Signed in
- **WHEN** `bob` opens `/dashboard`
- **THEN** the top bar shows the logo linking to `/dashboard`, the search box, the inbox link and his avatar menu, and the page has no side navigation and no navigation button

#### Scenario: User menu
- **WHEN** `bob`, an admin, opens the user menu
- **THEN** it offers exactly Profile linking to `/bob`, Account linking to `/bob/settings`, Admin linking to `/admin`, the theme choices System, Light and Dark, and Sign out

#### Scenario: User menu without the admin role
- **WHEN** `alice`, role `user`, opens the user menu
- **THEN** it offers exactly Profile, Account, the theme choices System, Light and Dark, and Sign out

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** the top bar shows the logo linking to `/`, the search box, Sign in and the theme control, and nothing else

#### Scenario: Sign-up from sign-in
- **WHEN** a signed-out visitor opens `/signin` on an instance with sign-up open
- **THEN** the page links to `/signup`

#### Scenario: Phone
- **WHEN** `bob` opens `/dashboard` at a viewport 390 px wide
- **THEN** the top bar shows the logo, a Search button, the inbox link and his avatar without the handle, and the page does not scroll horizontally

#### Scenario: Count follows
- **WHEN** `alice` has 3 unread notifications and marks one read in another tab
- **THEN** her inbox link shows 2 and is named "Inbox, 2 unread" without a reload

#### Scenario: Inbox link
- **WHEN** `alice` has no unread notifications and then `bob` starts an attempt at her kata
- **THEN** the inbox link leads to `/alice/inbox`, shows a gray 0 and is named "Inbox, no unread", and without a reload shows a red 1 and is named "Inbox, 1 unread"
