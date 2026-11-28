All paths are relative to the repository root. Read `design.md` first (Decision numbers refer to it).
Start only after `kata-lists` and `profile-tagline` are archived. Each group ends green with
`development/dev check` and, for backend groups, `development/dev test`.

## 1. Api: profile stats and reserved segments

- [x] 1.1 `backend/internal/profiles/profiles.go`: the profile response gains `stats` (`katas`, `stars`, `attemptsStarted`) from one query over the owner's published, non-private katas (Decision 6); hidden profiles stay 404 before the query runs
- [x] 1.2 Tests: the spec's example (2 published katas, 41 stars, 120 attempts; private and draft excluded) for anonymous, another user and `alice` herself; a hidden profile answers 404 without stats; a user without katas has zeros
- [x] 1.3 `backend/internal/identity/routes_reserved_test.go`: read first path segments from `frontend/projects/www/src/app/app.routes.ts` (`path: '…'`) and `development/docker-compose.yml` (`Path(`/…`)`, `PathPrefix(`/…`)`), skip `:handle` and `**`, and fail for any segment that passes `ValidHandle`; assert that `katas`, `account`, `api` and `k` were found (Decision 1)

## 2. Profile layout, overview and katas tab

- [x] 2.1 `frontend/projects/shared/src/models.ts`: `Profile.stats`
- [x] 2.2 `frontend/projects/www/src/app/pages/profile/profile.ts`: `ProfileLayout` with header (avatar, display name as h1 or `@handle`, handle, tagline line from `profile-tagline`), `kt-subnav` tabs (Decision 5), `router-outlet`; own-only children of another user render `kt-not-found-page` without loading the profile (Decision 3); canonical handle via `replaceUrl` (Decision 10); not-found for 404 and invalid handles
- [x] 2.3 `pages/profile/overview.ts`: stats (`3 katas`, `41 stars`, `120 attempts`), the three newest katas as `kt-kata-row` without owner (`GET /api/v1/katas?owner=<h>&limit=3`), link "All katas" to `/<h>/katas`
- [x] 2.4 `pages/profile/katas.ts`: `PagedList` (cursor, 10), `kt-kata-row` without owner, Draft/Private marks, `n` in the address, live refresh as `/katas/mine`
- [x] 2.5 `app.routes.ts`: the `:handle` layout route with its children (Decision 2), `**` child → not-found; keep it after every fixed path
- [x] 2.6 ui-check unit tests: tabs for own vs. other profile; Inbox label with count; `/alice/inbox` as `bob` shows not-found and makes no request; signed-out own-only tab redirects to sign-in; `/Alice` → `/alice`; overview stats and three rows; katas tab requests `limit=10`, load more sets `n=20`; `/alice/stars` not-found

## 3. Own-only tabs

- [x] 3.1 Inbox: move `pages/account/inbox/` to `pages/profile/inbox/`; links and `routerLink`s use `/<me>/inbox[/<id>]`; empty state links `/<me>/settings#notifications`
- [x] 3.2 Attempts: mount `kata-lists`' attempts list component at `/<h>/attempts`; its filter navigates relative to its own route
- [x] 3.3 Workspaces: move the three pages under the profile; their links (`New workspace`, created workspace, list rows) use `/<me>/workspaces…`
- [x] 3.4 Settings: `pages/settings/settings.ts` with the five section components made from `pages/account/{profile,security,tokens,applications,notifications}` (forms and api calls unchanged), ids `profile` … `notifications`, a row of in-page links; `withInMemoryScrolling({ anchorScrolling: 'enabled' })` in `app.config.ts`; OIDC link `returnTo=/<me>/settings#security`; after a handle change `replaceUrl` to `/<new>/settings#profile` (Decision 4); delete `pages/account/account.ts`
- [x] 3.5 ui-check unit tests: inbox selection address `/<me>/inbox/<id>`; settings renders five sections in order without sub-tabs; anchor scroll; OIDC link `returnTo`; handle change navigates to the new address; token value not kept after leaving; workspace creation lands on `/<me>/workspaces/<id>`

## 4. Redirects and links

- [x] 4.1 `app.routes.ts`: handle-free redirects of Decision 8 behind `authGuard`, keeping query parameters and setting the fragment
- [x] 4.2 `shell/nav.ts` and `app.ts`: Profile `/<me>`, Settings `/<me>/settings`, Workspaces `/<me>/workspaces`, Inbox `/<me>/inbox` (Decision 9)
- [x] 4.3 `pages/kata/overview.html`: persona hint links `/<me>/workspaces/new?persona=…`
- [x] 4.4 Search the code for remaining `/account` and `/workspaces` links in `frontend/projects/www/src` (outside the redirect routes) and point them at the new addresses
- [x] 4.5 ui-check unit tests: every row of the Decision 8 table, with a query parameter and, for inbox, an id; signed-out redirect to sign-in with the old address as `returnTo`; nav and user menu links
- [x] 4.6 The tab row scrolls the current tab into view on load (phone)

## 5. End-to-end tests (`e2e/`, `development/dev e2e`, signed in on `https://www.katalog.localhost` with suite-created users)

- [x] 5.1 New `e2e/tests/profile.spec.ts`: user A publishes a kata; user B opens `/<A>`: header, tagline line, tabs Overview and Katas only, stats, the kata row; `/<A>/katas` lists it
- [x] 5.2 Own profile: user A sees six tabs; Inbox shows the count after B starts an attempt at A's kata; `/<A>/attempts` lists A's attempt and filters Open/Completed; `/<A>/workspaces/new` creates a workspace and lands on `/<A>/workspaces/<id>`
- [x] 5.3 Privacy: B opens `/<A>/inbox`, `/<A>/settings`, `/<A>/workspaces` → the not-found page, same as `/e2e-nobody-<hex>/inbox`, and no request to `/api/v1/me/notifications` is made for it; signed out, `/<A>/settings` goes to `/signin?returnTo=…`
- [x] 5.4 Settings: `/<A>/settings#tokens` shows the Tokens section in view; create a token, value shown once; change the display name and see it in the header; change the handle and land on `/<new>/settings#profile`
- [x] 5.5 Redirects: `/account/notifications` → `/<A>/settings#notifications`; `/account/inbox` → `/<A>/inbox`; `/workspaces/new?persona=katalog/socratic-questioner` keeps the query; `/attempts?state=open` → `/katas/attempts?state=open` (from `kata-lists`)
- [x] 5.6 Update existing specs that open `/account/*` or `/workspaces*` (`inbox-nav.spec.ts`, `notifications-email.spec.ts`, `lifecycle.spec.ts` and others found by search)
- [x] 5.7 `e2e/tests/phone.spec.ts`: at 390 px the own profile's tab row scrolls inside itself, the page has no horizontal scroll, the settings sections stack

## 6. Close-out

- [x] 6.1 Run `development/dev check`, `development/dev test`, `development/dev e2e`; screenshots of another user's profile, the own profile and settings at 1440 and 390 px in `e2e/screenshots/`
- [x] 6.2 Before archiving, re-check that the MODIFIED and RENAMED blocks match the then-current text of "Public profile page", "Account pages", "Account inbox", "Notification settings page", "Workspace pages", "Kata page", "Application layout" (web-app) and "Public profile" (profiles), including `profile-tagline`'s edits; `npx openspec validate profile-hub --strict`
