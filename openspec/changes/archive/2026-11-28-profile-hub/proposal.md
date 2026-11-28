## Why

Everything personal in the web app (`www`, the learner-facing Angular app in `frontend/projects/www/`) is
spread over three unrelated areas today:

| Today | File | What it is |
|---|---|---|
| `/<handle>`, e.g. `/alice` | `pages/profile/profile.ts` | the public profile: avatar, `@alice`, display name, "Joined 2026-11-28", a plain list of her katas |
| `/account/profile`, `/account/security`, `/account/tokens`, `/account/applications`, `/account/inbox`, `/account/notifications` | `pages/account/*` | "Account": six sub-tabs under one heading, the inbox among them |
| `/workspaces`, `/workspaces/new`, `/workspaces/<id>` | `pages/workspaces/`, `workspace-new/`, `workspace/` | a separate "Build" area in the side navigation |

The owner decided on 2026-11-28 (shaping proposal `docs/proposals/site-structure/`): "'my profile' and
another user's profile: always the same page, just with different tabs depending on the situation".
Anyone who may see a profile gets **Overview** and **Katas**; on your **own** profile you also get
**Inbox**, **Attempts**, **Workspaces** and **Settings**, and Settings holds what Account held. This
change builds that page. It comes before `top-bar`, which removes the side navigation: the side
navigation can only go once every destination it links to has another home.

## What Changes

- **One profile page, `/<handle>`, with link tabs.** The header (avatar, display name, `@handle`, and the
  tagline line `I like trains | Joined Dec 2019` from `profile-tagline`) stays on every tab. Tabs:
  - for everyone who may see the profile: **Overview** (`/alice`) with three public numbers (published
    katas, stars on them, attempts started at them) and the three newest katas; **Katas**
    (`/alice/katas`) with all her katas as the rich rows of `kata-lists`, 10 per page;
  - on your own profile only: **Inbox** (`/bob/inbox[/<id>]`, labelled with the unread count),
    **Attempts** (`/bob/attempts`, the same list component as Katas → My attempts), **Workspaces**
    (`/bob/workspaces`, `/bob/workspaces/new`, `/bob/workspaces/<id>`) and **Settings** (`/bob/settings`).
- **Settings is one page** (owner, refined 2026-11-28) with the sections Profile, Security, Tokens,
  Applications and Notifications stacked, each with an anchor: `/bob/settings#tokens`. No sub-tabs.
- **Own-only tabs of another user answer like a missing page.** `bob` opening `/alice/inbox` sees the
  not-found page, exactly as for `/nobody/inbox`; never a 403 ("forbidden") that would confirm `alice`
  exists. A signed-out visitor on any own-only tab is sent to sign-in first, for every handle alike.
- **Old addresses redirect** for the signed-in user, keeping the query and adding no history entry:
  `/account` and `/account/<section>` → `/<me>/settings#<section>`, `/account/inbox[/<id>]` →
  `/<me>/inbox[/<id>]`, `/workspaces[/new|/<id>]` → `/<me>/workspaces[/new|/<id>]`. They stay
  permanently: emails (`/account/notifications`) and the CLI (`/workspaces/new`) print them, and unlike
  `/<handle>/…` they survive a handle change.
- **Api:** `GET /api/v1/users/{handle}` (the profile) gains `stats` (`katas`, `stars`,
  `attemptsStarted`), counted over the user's published, non-private katas.
- **Interim navigation:** until `top-bar` lands, the side navigation and the user menu point at the new
  addresses (Profile `/<me>`, Settings `/<me>/settings`, Workspaces `/<me>/workspaces`, Inbox
  `/<me>/inbox`).
- **Kata page:** the suggested persona's "Create a workspace with it" links to `/<me>/workspaces/new?persona=…`.
- **Reserved first segments are guarded by a test**: a route's first path segment must be reserved or
  impossible as a handle, so `/<handle>` can never shadow an app or server path.

Not in this change: the top bar and removing the side navigation (`top-bar`), search (`global-search`),
redirects from a renamed handle's old address, settings sub-tabs.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `web-app`: "Public profile page" becomes "Profile page"; "Account pages" becomes "Profile settings";
  "Account inbox" becomes "Profile inbox"; "Notification settings page" becomes "Notification settings"
  (renamed and rewritten); "Workspace pages", "Kata page" (persona link) and "Application layout"
  (interim links) are modified; "Own profile tabs" and "Handle-free addresses" are added.
- `profiles`: "Public profile" gains `stats`.

## Impact

- **Backend:** `backend/internal/profiles/profiles.go` (`stats` in the profile response, one query);
  a test in `backend/internal/identity/` that reads the web app's and Traefik's first path segments and
  checks them against `reserved` in `handle.go`.
- **Frontend (www):** `app.routes.ts` (the `:handle` route gets children, redirects), new
  `pages/profile/` layout, overview, katas tab; `pages/account/*` move to `pages/settings/` as sections
  of one page; `pages/account/inbox/` → `pages/profile/inbox/`; workspace pages under the profile;
  `shell/nav.ts`, `app.ts` (inbox link), `pages/kata/overview.html` (persona link),
  `pages/account/security/security.ts` (OIDC link `returnTo`); shared `Profile` model.
- **CLI / MCP:** none (the old addresses they print keep working).
- **Tests:** Go tests (profile stats, reserved segments), ui-check unit tests, Playwright e2e in `e2e/tests/`.
- **Depends on:** `kata-lists` (rows, `PagedList`, the attempts list), `profile-tagline` (its text is the
  base of three MODIFIED blocks here).
