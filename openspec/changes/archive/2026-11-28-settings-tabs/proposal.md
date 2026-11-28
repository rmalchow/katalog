## Why

`profile-hub` (archived 2026-11-28) made `/<handle>/settings` the **Settings tab** of the user's own profile:
one page under the profile header (avatar, name as the page's `h1`, the profile's **tab row** Overview ·
Katas · Inbox · Attempts · Workspaces · Settings). On that page it put a second heading "Settings", a row of
plain **in-page links** (links to `#profile`, `#tokens` …, i.e. to an **anchor**, the part of a URL after
`#` that names an element on the same page), and below them all five sections stacked: Profile, Security,
Tokens, Applications, Notifications, plus Administration for admins. Its design.md Decision 4 chose that
deliberately ("one scrolling page while it is short") and named the alternative, sub-tabs, as "rejected
for now … if it grows, sub-tabs can be added later and the anchors redirect to them".

The owner settled on 2026-11-28 that the time has come:

- The second "Settings" heading is redundant: the profile tab "Settings" right above it already says
  where you are, and the page reads as if it had two titles.
- The stacked page is long (Security alone has Email, Password and Sign-in providers; Tokens has a form and
  a list), so the in-page links behave like tabs anyway, but without showing which one you are on, and
  "Save" buttons of five forms sit on one page where it is easy to wonder which one saves what.

## What Changes

- **The section links become real tabs**, using the same component as the profile's tab row
  (`kt-subnav`, a row of router links with an underline on the current one), drawn smaller as a second,
  secondary row directly below the profile tabs:

  ```
  Ada Lovelace                                         ← h1 (the profile header, unchanged)
  Overview · Katas · Inbox · Attempts · Workspaces · [Settings]      ← profile tabs
  [Profile] · Security · Tokens · Applications · Notifications · Administration   ← settings tabs, smaller
  ┌ Profile ─────────────────────────────┐              ← h2 of the section shown
  │ handle, display name, tagline …  [Save]
  ```

- **Each tab has its own address and shows only its section:** `/<handle>/settings/profile`,
  `…/security`, `…/tokens`, `…/applications`, `…/notifications`, and `…/administration` for admins (when
  the instance reports an admin URL, as before).
- **`/<handle>/settings` redirects** to `/<handle>/settings/profile`.
- **Old anchors keep working:** `/<handle>/settings#tokens` redirects to `/<handle>/settings/tokens`, and
  so on for every section anchor. An unknown tab (or Administration for a non-admin) redirects to Profile.
- **No "Settings" heading** on the page any more. The heading structure becomes: `h1` the user (profile
  header), `h2` the heading(s) of the section the active tab shows.
- **Every link into the settings points at the tab:** the `/account/*` redirects, the profile Overview's
  "Only you can see this" note, the inbox's "Notification settings" link, the Notifications section's
  "verify one" link, the Security section's OIDC `returnTo`, and the address after a handle change.
- Each section keeps its own Save (nothing about the forms changes).

Not in this change: titles per tab in the browser tab (the profile header sets the document title); any
change to the sections' content; the admin app's own `/settings` page.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `web-app`: "Profile settings" (tabs instead of stacked sections, the redirects, no own heading);
  "Handle-free addresses", "Profile inbox", "Notification settings" and "Profile activity" (their text or
  scenarios name `/<handle>/settings#…` anchors or "sections").
- `admin-app`: "Admin link in the public app" (an Administration *tab* instead of a *section*).

## Impact

- **Frontend (www):** `app.routes.ts` (the `settings` route gets children, the `/account/*` redirects lose
  their fragments), `pages/settings/settings.ts` (becomes the tab layout, plus a small Administration
  section component), `profile-section.ts`, `security-section.ts`, `notifications-section.ts`,
  `pages/profile/overview.ts`, `pages/profile/inbox/inbox.ts`; unit tests in `settings.spec.ts` and wherever
  a settings anchor is asserted.
- **Shared kit:** none; `kt-subnav` is reused as is and made smaller from the outside.
- **Backend, CLI, MCP:** none. The backend prints only handle-free addresses (`/account/notifications` in
  every notification email), which keep redirecting; no backend code names a settings anchor.
- **e2e:** `profile.spec.ts`, `top-bar.spec.ts`, `phone.spec.ts`, `profile-tagline.spec.ts`,
  `profile-activity.spec.ts`, `notifications-email.spec.ts` use `settings#…` or `section#…` and are updated.
- **Bookmarks** of `/<handle>/settings#tokens` keep working through the redirect.
