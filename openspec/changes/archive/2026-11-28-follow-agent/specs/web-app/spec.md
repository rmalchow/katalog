## MODIFIED Requirements

### Requirement: Application layout
Pages of `www` SHALL show a top bar and SHALL NOT show a side navigation. For signed-in users the top bar SHALL hold only, in this order, the instance's logo and name linking to `/dashboard`, the search box, while the tab follows the user's agent the follow pill, an inbox link and the user menu; for signed-out visitors only the logo and name linking to `/`, the search box and sign-in. The inbox link SHALL link to `/<handle>/inbox` and carry a counter bubble that is gray with 0 when nothing is unread and red with the number otherwise, the link's accessible name stating the count ("Inbox, 3 unread", "Inbox, no unread"); the count SHALL refresh on `notification.created` and `notification.read`. The user menu's button SHALL show the user's avatar and handle, and the menu SHALL offer exactly, in this order, Profile linking to `/<handle>`, Account linking to `/<handle>/settings`, for admins Admin linking to `/admin`, the follow item of the Following the agent requirement, the theme choice, and Sign out. For signed-out visitors the top bar SHALL also hold the theme control. Nothing of a side navigation SHALL be rendered: no side column, no navigation button and no drawer. Sign-up SHALL be offered on the sign-in page while sign-up is open. The sign-in, sign-up and email link pages SHALL show their form centred. On narrow viewports only the search box SHALL be collapsed, the handle beside the avatar SHALL be hidden from view but kept in the button's accessible name, and the page SHALL NOT scroll horizontally.

#### Scenario: Signed in
- **WHEN** `bob` opens `/dashboard`
- **THEN** the top bar shows the logo linking to `/dashboard`, the search box, the inbox link and his avatar menu, and the page has no side navigation and no navigation button

#### Scenario: User menu
- **WHEN** `bob`, an admin, opens the user menu
- **THEN** it offers exactly Profile linking to `/bob`, Account linking to `/bob/settings`, Admin linking to `/admin`, Follow your agent, the theme choices System, Light and Dark, and Sign out

#### Scenario: User menu without the admin role
- **WHEN** `alice`, role `user`, opens the user menu
- **THEN** it offers exactly Profile, Account, Follow your agent, the theme choices System, Light and Dark, and Sign out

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

## ADDED Requirements

### Requirement: Following the agent
`www` SHALL let a signed-in user hand the current tab over to their agent: the user menu item "Follow your agent" SHALL turn following on for this tab, and while on it SHALL read "Stop following your agent" and turn it off. Following SHALL be remembered for the tab across reloads in session storage, SHALL NOT carry over to other tabs, SHALL be off when the storage is unavailable and after sign-out, and SHALL never be on by default. While following, the tab's event stream SHALL be following, and the top bar SHALL show a pill "Following your agent" in the ember accent, announced when it appears, whose close button turns following off; on narrow viewports the pill's text SHALL be hidden from view but kept as its accessible name. On a `navigate` event the tab SHALL ignore a path that is not one of the shapes the navigate endpoint builds, SHALL do nothing when it already shows the path, SHALL show a toast naming the page with a link Open instead of navigating when the current page holds unsaved input, and SHALL otherwise navigate to the path and show above the page a notice that the agent opened it, naming the client when known, with Go back returning to the previous page and a close button; the notice SHALL disappear on the next navigation not made by the agent. A questionnaire page's saved drafts SHALL NOT count as unsaved input.

#### Scenario: Turn on
- **WHEN** `bob` chooses Follow your agent in the user menu on `/dashboard`
- **THEN** the tab reopens its stream with `follow=1`, the top bar shows "Following your agent", and after a reload it still does

#### Scenario: New tab
- **WHEN** `bob` opens `/katas` in a new tab while another tab follows
- **THEN** the new tab does not follow and shows no pill

#### Scenario: Agent shows the attempt
- **WHEN** the following tab receives `navigate` with path `/attempts/0b6f2c1e-…`, label `Attempt go-worker-pool-1` and client `Claude Code`
- **THEN** the tab shows the attempt page with focus on its heading and the notice "Opened by your agent (Claude Code)" with Go back

#### Scenario: Go back
- **WHEN** `bob` chooses Go back in the notice
- **THEN** the tab shows the page it showed before and the notice is gone

#### Scenario: Unsaved review
- **WHEN** `alice` has typed a summary into the human review form and her following tab receives `navigate` to `/dashboard`
- **THEN** the page and the summary stay, and a toast "Your agent wants to show Dashboard" offers Open

#### Scenario: Unexpected path
- **WHEN** a following tab receives `navigate` with path `/device?user_code=WDJB-MJHT`
- **THEN** the tab stays where it is

#### Scenario: Turn off from the pill
- **WHEN** `bob` activates the pill's close button
- **THEN** the pill disappears, the tab reopens its stream without `follow=1`, and the user menu offers Follow your agent again
