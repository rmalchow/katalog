## 1. Routes

- [x] 1.1 `app.routes.ts`: the `settings` route under `:handle` gets children `''` (guard redirect, design.md Decision 2), `profile`, `security`, `tokens`, `applications`, `notifications`, `administration` (`canMatch`: admin with admin URL, Decision 4) and `**` → `profile`
- [x] 1.2 The empty child's guard maps `#profile` … `#administration` to the tab, anything else to `profile`, keeping the query and dropping the anchor
- [x] 1.3 `/account`, `/account/<section>` redirect to `/<me>/settings/<section>`; `toMe` loses its `fragment` parameter

## 2. Settings page

- [x] 2.1 `pages/settings/settings.ts`: no `h2` "Settings"; `kt-subnav label="Settings"` with the five tabs (six for an admin with an admin URL), drawn smaller (Decision 3), and a `router-outlet`; the Administration block becomes a routed component in the same file
- [x] 2.2 Remove the anchor scrolling and the `section#…` wrappers

## 3. Links into the settings

- [x] 3.1 `profile-section.ts`: after a handle change navigate to `/<new>/settings/profile` (`replaceUrl`)
- [x] 3.2 `security-section.ts`: OIDC `returnTo` `/<handle>/settings/security`
- [x] 3.3 `notifications-section.ts` ("verify one" → `…/settings/security`), `pages/profile/overview.ts` ("Change in settings" → `…/settings/profile`), `pages/profile/inbox/inbox.ts` ("Notification settings" → `…/settings/notifications`)
- [x] 3.4 No `settings#` or settings `fragment=` left in `frontend/` (grep)

## 4. Unit tests (ui-check)

- [x] 4.1 `settings.spec.ts`: tab row labels and links, no "Settings" heading, Administration only for an admin with an admin URL; the anchor guard for each anchor, none and nonsense; the Administration `canMatch`; handle change → `['/', 'alicia', 'settings', 'profile']`; OIDC `returnTo` `%2Falice%2Fsettings%2Fsecurity`
- [x] 4.2 Overview and inbox specs asserting the old anchor links follow
- [x] 4.3 `development/dev ui-check` passes

## 5. End-to-end

- [x] 5.1 `profile.spec.ts`: "#tokens in view" becomes "lands on the Tokens tab"; handle change lands on `/<new>/settings/profile`; `/account/notifications` → `/<u>/settings/notifications`
- [x] 5.2 `top-bar.spec.ts`: avatar menu "Account" lands on `/<u>/settings/profile`; Administration tests look for the tab and its panel
- [x] 5.3 `phone.spec.ts`: the settings tab row scrolls inside itself, no page side scroll; `profile-tagline.spec.ts`, `profile-activity.spec.ts`, `notifications-email.spec.ts` open tab addresses
- [x] 5.4 Screenshots of the Tokens tab at 1440 and 390 px in `e2e/screenshots/`
- [x] 5.5 The affected e2e files pass

## 6. Wrap-up

- [x] 6.1 `npx openspec validate settings-tabs --strict` passes
- [ ] 6.2 Stage the work for the owner's review (no commit without review)
