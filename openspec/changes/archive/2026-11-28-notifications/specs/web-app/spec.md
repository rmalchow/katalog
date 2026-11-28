## ADDED Requirements

### Requirement: Account inbox
`/account/inbox` SHALL show, as a tab of the account pages, two separate cards of equal height side by side, about a quarter and three quarters wide: the signed-in user's inbox notifications, and the selected one. The first card SHALL hold the filter, the mark-all control and the list, newest first and scrolling inside the card when long, with unread ones marked, each showing title, a short text and age, with a filter for all or unread kept in the page URL and a control loading more; and the selected notification's title, time, text and links. Selecting a notification SHALL change the address to `/account/inbox/<id>`, so that it can be linked, and SHALL mark it read. The selected notification SHALL offer marking it unread, and the list SHALL offer marking all shown notifications read. On narrow viewports the cards SHALL stack, showing either the list or the selected notification, the latter with a control returning to the list. Without notifications the page SHALL say so and link to the notification settings. The page SHALL refresh on `notification.created` and `notification.read`.

#### Scenario: Open a notification
- **WHEN** `alice` opens `/account/inbox` with 3 unread notifications and selects the newest
- **THEN** the address becomes `/account/inbox/<id>`, its text and its link are shown beside the list, the api receives `PATCH /api/v1/me/notifications/<id>` with `{"read":true}`, and it is no longer marked unread

#### Scenario: Unread filter
- **WHEN** `alice` chooses the unread filter
- **THEN** the address becomes `/account/inbox?state=unread` and only unread notifications are listed

#### Scenario: Mark all read
- **WHEN** `alice` activates "Mark all read"
- **THEN** the api receives `PATCH /api/v1/me/notifications` with `read` true and `until` the creation time of the newest listed notification

#### Scenario: Arrives live
- **WHEN** `alice` has the inbox open and `bob` starts an attempt at her kata
- **THEN** the new notification appears at the top of the list, marked unread, without a reload

#### Scenario: Two cards
- **WHEN** `alice` opens `/account/inbox` at a viewport 1440 px wide
- **THEN** a card "Inbox" with the filter, "Mark all read" and the list stands left and a card for the selected notification ("Select a notification." until one is chosen) stands right, top-aligned and of equal height

#### Scenario: Phone
- **WHEN** `alice` opens `/account/inbox/<id>` at a viewport 390 px wide
- **THEN** only the notification is shown, with a control back to the list

### Requirement: Notification settings page
`/account/notifications` SHALL show, as a tab of the account pages, every notification type with its label and a description, and a switch per channel `inbox` and `email` showing the current preference, and SHALL save a changed switch at once with `PUT /api/v1/me/notification-preferences`, showing that it was saved or, on failure, the error and the switch's previous state. When the account has no verified email address, the page SHALL say that no email is sent until one is verified.

#### Scenario: Turn email off
- **WHEN** `alice` turns off email for `attempt_started`
- **THEN** the api receives a preference for `attempt_started` with `inbox` true and `email` false, and the page confirms the save

#### Scenario: No verified address
- **WHEN** `bob`, whose address is not verified, opens `/account/notifications`
- **THEN** the page says that emails are sent only to a verified address

## MODIFIED Requirements

### Requirement: Application layout
Signed-in pages of `www` SHALL show a top bar with the instance name, the theme control and a user menu offering the profile, the inbox, the account and sign-out, and a side navigation grouped into Learn (katas, dashboard, attempts), Build (own katas, workspaces) and Account (profile, inbox, account and, for admins, the admin application) that marks the entry of the current page. The user menu's button SHALL show the number of unread inbox notifications when there are any, also in its accessible name, and the menu's inbox entry SHALL show it too; the number SHALL refresh on `notification.created` and `notification.read`. The Account group's Inbox entry SHALL link to `/account/inbox` and carry a counter bubble that is gray with 0 when nothing is unread and red with the number otherwise, the entry's accessible name stating the count ("Inbox, 3 unread", "Inbox, no unread"); it SHALL refresh like the user menu's count. Signed-out visitors SHALL see the top bar with sign-in and, while sign-up is open, sign-up, and no side navigation. The sign-in, sign-up and email link pages SHALL show their form centred without side navigation. On narrow viewports the side navigation SHALL be hidden behind a button that states whether it is expanded.

#### Scenario: Current page marked
- **WHEN** `bob` opens `/workspaces`
- **THEN** the side navigation lists Katas, Dashboard, Attempts, My katas, Workspaces, Profile, Inbox and Account, and marks Workspaces as the current page

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** the page has no side navigation and the top bar offers sign-in

#### Scenario: Narrow viewport
- **WHEN** a signed-in user on a narrow viewport activates the navigation button
- **THEN** the side navigation is shown and the button reports itself as expanded

#### Scenario: Unread count
- **WHEN** `alice` has 3 unread inbox notifications
- **THEN** the user menu's button shows 3 and its accessible name includes "3 unread notifications", and its inbox entry links to `/account/inbox`

#### Scenario: Count follows
- **WHEN** `alice` marks a notification read in one tab
- **THEN** the count in her other open tabs drops to 2 without a reload

#### Scenario: Inbox entry
- **WHEN** `alice` has no unread notifications and then `bob` starts an attempt at her kata
- **THEN** the Inbox entry in the side navigation's Account group links to `/account/inbox`, shows a gray 0 and is named "Inbox, no unread", and without a reload shows a red 1 and is named "Inbox, 1 unread"
