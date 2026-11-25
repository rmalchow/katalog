All paths are relative to the repository root; `shared/`, `www/` and `admin/` mean
`frontend/projects/shared/src/`, `frontend/projects/www/src/app/` and
`frontend/projects/admin/src/app/`. Read `design.md` first: visual language (tokens, type, spacing,
focus, motion), Decision 0 (one kit for both apps: apps supply only nav, routes and pages), 1 (file layout and barrels), 2 (theme), 3 (icons), 4–5 (shell and
navigation), 6–10 (component APIs), 11 (new pages), 12 (`/_kit`), 13 (legacy layer), 14 (page
mapping), 15 (dependencies). Frontend only: no Go, no api change. Each group ends green:
`development/dev ui-check` (prod builds of both apps + unit tests); groups touching nothing
outside `frontend/` need not run the Go checks. Page groups keep every api call and every spec
scenario of `openspec/specs/web-app` / `admin-app` and of this change's deltas; specs are updated
only where markup legitimately changed. Every page group (8–13) uses shared parts only: dates via
`kt-time`, statuses via `kt-status`, lists via `kt-list`, no page-local copies of kit look-alikes.

**Versions**: `@angular/cdk` `~22.3.0`, `lucide` `1.70.0`, `@fontsource-variable/roboto-condensed` `5.3.0`,
`@fontsource-variable/jetbrains-mono` `5.3.0` (exact). Install inside the `ui` image (design.md
Decision 15); never on the host.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 foundation: deps, tokens, base styles, theme, icons, tooltip (opus)
wave 2:  2 kit shell: shell, theme button, nav types, route progress, menu, toasts (opus; needs 1)
         3 kit core: action, confirm, page, section, card, state, badge, props, progress,
           identifier; restyle error-alert and copy-command (opus; needs 1)
wave 3:  4 kit data: list, row, filter bar, search input, toggle, more, field, danger zone,
           dialog, subnav (opus; needs 3)
         5 www shell integration, nav, new routes and stubs, status badge (opus; needs 2, 3)
         6 admin shell integration and nav (sonnet; needs 2, 3)
wave 4:  7 /_kit demo page (sonnet; needs 1–5)
         8 www auth pages, home, profile, not-found (sonnet; needs 4, 5)
         9 www catalogue, kata page, my katas (opus; needs 4, 5)
        10 www dashboard, attempts, attempt page (opus; needs 4, 5)
        11 www workspaces and account pages (sonnet; needs 4, 5)
        12 admin users, user, invite, approvals (sonnet; needs 4, 6)
        13 admin settings, oidc, definitions, repositories, forbidden, not-configured,
           not-found (sonnet; needs 4, 6)
wave 5: 14 legacy removal, docs, verification on the stack (opus; needs all)
```

## 1. Foundation (opus) — `frontend/package.json`, `frontend/package-lock.json`, `frontend/angular.json`, `shared/styles/*.scss`, `shared/theme.ts`, `shared/theme.spec.ts`, `shared/index.ts`, `shared/kit/{index.ts,icons.ts,icon.ts,icon.spec.ts,tooltip.ts,tooltip.spec.ts}`, `shared/kit/{shell,core,data}/index.ts` (empty barrels), both apps' `src/styles.scss`

- [x] 1.1 Add the four dependencies (exact/tilde as above) with `npm install` inside the `ui` image; `package-lock.json` updated; `development/data/ui/node_modules` holds them
- [x] 1.2 `angular.json` (both apps): `styles` gains `@angular/cdk/overlay-prebuilt.css`, `@fontsource-variable/roboto-condensed/wght.css`, `…/wght-italic.css`, `@fontsource-variable/jetbrains-mono/wght.css` before the app's `styles.scss`; `anyComponentStyle` warning 6 kB (error stays 8 kB)
- [x] 1.3 `_tokens.scss`: palette + semantic tokens light/dark exactly as design.md "Colour tokens" and "Spacing…" tables, the dark mixin applied by media query and `data-theme` (Decision 2), contrast table in the header comment, the legacy `--kt-*` aliases of Decision 13
- [x] 1.4 `_base.scss`: font stacks and type scale, body 15px on `--color-bg`, headings, links, focus ring rules (incl. inline-link outline, autofill), `prefers-reduced-motion`, keyframes (`kit-reveal`, pulse, spin), `.visually-hidden`, `.skip-link`, `.muted`, `.kit-num`, `.prose`, `.kit-mono` and mono with ligatures off on `code, pre, kbd, samp` (design.md "Typography")
- [x] 1.5 `_forms.scss`: native controls per Decision 9 (32px, strong border, focus), `.kit-form`, `.kit-grid`, `.kit-form-actions`, `.kit-switch`, `.kit-choices`; native `button` styled like a neutral action, `.secondary`/`.danger` kept for unmigrated pages; `_layout.scss` legacy classes re-pointed at semantic tokens (Decision 13)
- [x] 1.6 `theme.ts`: `next()` and `label()` per Decision 2; `theme.spec.ts` covers the cycle and storage throwing
- [x] 1.7 `kit/icons.ts` registry (Decision 3 table, names checked against lucide 1.70.0), `kit/icon.ts` `<kt-icon>`; `icon.spec.ts`: renders an `<svg>`, `aria-hidden` by default, `role="img"` + label, unknown name falls back to `info`
- [x] 1.8 `kit/tooltip.ts` `[ktTooltip]` (Decision 10) with a spec (shows on focus, hides on Escape)
- [x] 1.9 `kit/index.ts` exporting `./icons`, `./icon`, `./tooltip`, `./shell`, `./core`, `./data`; the three sub-barrels as `export {};`; `shared/index.ts` re-exports `./kit`
- [x] 1.10 `development/dev ui-check` green; `development/dev up` restarts `ui`/`admin-ui`, both serve through Traefik

## 2. Kit shell (opus) — `shared/kit/shell/**`

- [x] 2.1 `nav.ts` types (`NavEntry`, `NavSection`), `shell.ts` `<kt-shell>` per Decision 4: inputs `brand`, `brandSub`, `brandLink`, `nav`, `userMenu`, `layout`; slots `topbar`, default; footer with legal links from `InstanceInfo`; `<kt-user-menu>` (`user-menu.ts`) rendered while signed in; grid layout, sticky nav column, top bar with brand mark, drawer below 52rem (toggle with `aria-expanded`/`aria-controls`, closes on entry click, Escape, navigation), skip link, route progress bar, toast region, focus to `main h1` after navigation except the first
- [x] 2.2 `theme-button.ts` `<kt-theme-button>` (icon per choice, `aria-label` + tooltip "Theme: System. Switch to Light.", `theme.next()`)
- [x] 2.3 `menu.ts` `<kt-menu>` on CDK menu (Decision 10), `MenuItem` type
- [x] 2.4 `toasts.ts` `Toasts` service + `<kt-toast-region>` (Decision 10)
- [x] 2.5 `shell/index.ts` exports all; specs: shell renders nav entries with the current one `aria-current="page"`, no nav column for `layout='public'`, toggle flips `aria-expanded`, skip link is the first focusable element; theme button cycles and labels; menu opens and runs an item; toasts queue one at a time

## 3. Kit core (opus) — `shared/kit/core/**`, `shared/statuses.ts`, `shared/ui/error-alert.ts`, `shared/ui/copy-command.ts`, `shared/ui/copy-command.spec.ts`

- [x] 3.1 `action.ts` `button[ktAction], a[ktAction]` (tones, kinds, icon, busy, disabledReason) and `confirm.ts` `<kt-confirm>` (Decision 7: in-place confirm, focus moves, Escape/Cancel/8 s revert, 400 ms double-click guard)
- [x] 3.2 `page.ts` `<kt-page>` (Decision 6: crumbs nav, reserved rows, slots), `section.ts`, `card.ts` + `.kit-cards` grid
- [x] 3.3 `state.ts`, `badge.ts`, `status.ts` (`kt-status`) + `shared/statuses.ts` (`ATTEMPT_STATUS`, `USER_STATUS`, exported from `@katalog/shared`), `props.ts`, `progress.ts` (`aria-valuetext="2 of 3"`), `identifier.ts`, `time.ts` (`kt-time`), `avatar.ts` (`kt-avatar`), `not-found.ts` (`kt-not-found`) (Decision 7)
- [x] 3.4 Restyle `ui/error-alert.ts` and `ui/copy-command.ts` on the new tokens and icons, same selectors and inputs
- [x] 3.5 `core/index.ts` exports all; specs: `disabledReason` sets `aria-disabled` and swallows clicks; busy swallows clicks and sets `aria-busy`; confirm emits only after the second click and reverts on Escape; page renders crumbs with `aria-current` on the last; state error shows Retry and emits; progress value text; existing copy-command spec green

## 4. Kit data (opus) — `shared/kit/data/**`

- [x] 4.1 `list.ts` `<kt-list>` and `li[ktRow]` per Decision 8 (states, busy bar, empty / filtered empty with clear, slots band/head/default/foot, row link with chevron, `cols` grid, full bleed inside `kt-section`)
- [x] 4.2 `filter-bar.ts` `<kt-filter-bar>`, `<kt-search-input>` (300 ms debounce, Enter, Escape, clear), `button[ktToggle]`; `more.ts` `<kt-more>`
- [x] 4.3 `field.ts` `<kt-field>` (id, `for`, `aria-describedby`, `aria-invalid`, required marker; Decision 9)
- [x] 4.4 `danger-zone.ts` `<kt-danger-zone>` + `<kt-danger-op>`, `dialog.ts` `<kt-dialog>` (CDK Dialog, `open` model), `subnav.ts` `<kt-subnav>` (Decision 10)
- [x] 4.5 `data/index.ts` exports all; specs: list shows loading/error/empty/filtered-empty states and projects rows; row with link renders one anchor; search input commits on Enter and after debounce; field wires label and `aria-describedby`; danger zone unlocks only on the typed name (case-insensitive) and starts locked; dialog opens, focuses the first field, closes on Escape and sets `open` false

## 5. www shell integration (opus) — `www/app.ts`, `www/app.spec.ts`, `www/app.config.ts` (only if needed), `www/app.routes.ts`, `www/shell/**`, stubs `www/pages/{attempts,my-katas,kit}/` (one component each)

- [x] 5.1 `shell/nav.ts`: the www navigation of Decision 5 as `computed`s from `Session` and `InstanceInfo` (sections with Katas `exact`, Admin only for admins with `urls.admin`; user menu items Profile, Account, Sign out); the only app-specific shell code (Decision 0)
- [x] 5.2 `app.ts` renders `<kt-shell>` with brand = instance name, `nav` (empty when signed out), `userMenu`, layout from route data (`auth` on signin/signup/verify-email/reset-password) else `app`/`public` by session; top bar slot: Sign in / Sign up while signed out; old `header.*`/`footer.ts` deleted, their behaviour kept (legal links now come from the shell)
- [x] 5.3 `app.routes.ts`: `attempts` (authGuard), `katas/mine` (authGuard, before `katas/:owner/:name`), `_kit` (before `:handle`), `data.layout` on the auth routes; stubs for the three pages (`<kt-page heading>` only)
- [x] 5.4 (moved) www's `ui/status-badge.ts` and `ui/relative-time.ts` stay untouched until the page groups have switched to `kt-status` / `kt-time`; group 14 deletes them
- [x] 5.5 Specs: `app.spec.ts` (not-found route still works; skip link first), a nav spec replacing `shell/header.spec.ts` (signed out: Sign in, no side nav; signed in: entries + user menu; admin link for admins only, none for users; current entry marked)

## 6. admin shell integration (sonnet) — `admin/app.ts`, `admin/app.routes.ts` (route data only), `admin/shell/**` except `pending-count.ts`

- [x] 6.1 `shell/nav.ts`: admin navigation of Decision 5 with the Approvals badge from `PendingCount.label()` (`badgeLabel` "waiting"), empty for non-admins
- [x] 6.2 `app.ts` renders `<kt-shell>` (brand "Katalog admin", `brandSub` instance name, `userMenu` items Public profile and Sign out from `shell/nav.ts`, layout `auth` for forbidden/not-configured), top bar slot: "Public site" external link; old header deleted; nothing admin-specific beyond the nav definition (Decision 0)
- [x] 6.3 Spec replacing `shell/header.spec.ts`: entries and badge count "3" with sr-only "waiting"; no side nav on `/forbidden`; Public site link from `urls.public`

## 7. `/_kit` demo page (sonnet) — `www/pages/kit/**`

- [x] 7.1 The page of Decision 12 with static data, every component and state, `.demo-focus` forced focus looks, toasts buttons, a dialog and a danger zone; no api calls
- [x] 7.2 Spec: renders, lists every `ICON_NAMES` entry, makes no HTTP request (HttpTestingController `verify()`)

## 8. www auth pages, home, profile, not-found (sonnet) — `www/pages/{signin,signup,verify-email,reset-password,home,profile,not-found}/**`

- [x] 8.1 Auth pages in the auth layout per design.md Decision 14 (section card, `kt-field`s, full-width primary submit, provider buttons, inline errors); behaviour and specs unchanged except selectors
- [x] 8.2 `home/`: public hero and the three cards; `profile/`: `kt-avatar`, heading, katas list; `not-found/`: one-line `kt-not-found` with a Browse katas action; every date via `kt-time`, every status via `kt-status`

## 9. www catalogue, kata page, my katas (opus) — `www/pages/{katas,kata,my-katas}/**`

- [x] 9.1 `katas/`: `kt-page` + `kt-list` + `kt-filter-bar` per Decision 14; URL state, `forMe` only signed in, semantic notice; specs stay green
- [x] 9.2 `kata/`: `kt-page` with crumbs, badges, meta, actions (version select, Start attempt busy), sections per Decision 14, `.prose` instructions; specs stay green
- [x] 9.3 `my-katas/` per Decision 11 (drafts, counts, `kt-more` with `after`, write-a-kata section); spec for the "Draft listed" scenario and the `after` request on "Load more"

## 10. www dashboard, attempts, attempt page (opus) — `www/pages/{dashboard,attempts,attempt}/**`

- [x] 10.1 `dashboard/` as the worked example of design.md (sections, rows, empty sections, "All attempts" / "All my katas" / "New workspace" actions); specs stay green ("needs corrections", "2 of 3", section failure, empty link to `/katas`)
- [x] 10.2 `attempts/` per Decision 11 (All/Open/Completed via `?state=`; segmented control from 14.6); specs for "Completed filter" and "No attempts"
- [x] 10.3 `attempt/` and `review-form` per Decision 14; specs stay green

## 11. www workspaces and account (sonnet) — `www/pages/{workspaces,workspace-new,workspace,account}/**`

- [x] 11.1 Workspace list, creation (`.kit-choices`), detail (props, next steps, regenerate with toast/info) per Decision 14; specs stay green
- [x] 11.2 Account shell with `kt-subnav`; profile and security sections; unlink via `kt-confirm`; toasts on save
- [x] 11.3 Tokens: list + `kt-confirm` delete + "New token" `kt-dialog`, value shown once with `kt-identifier copy`; applications with `kt-confirm` disconnect; `account.spec.ts` green (token shown once, visibility `null`, link href)

## 12. admin users, user, invite, approvals (sonnet) — `admin/pages/{users,user,user-new,approvals}/**`

- [x] 12.1 `users/` cols list with filter bar and `kt-more`; `user-new/` form page; specs stay green (`q`/`status` forwarded)
- [x] 12.2 `user/` with props, role section, approval section (`kt-confirm` reject), `kt-danger-zone` (disable/enable); `approvals/` rows with Approve and `kt-confirm` Reject, pending count refreshed; specs updated from dialog to inline confirmation (nothing sent before the second click; `last_admin` message)

## 13. admin settings, oidc, definitions, repositories, small pages (sonnet) — `admin/pages/{settings,oidc,definitions,repositories,forbidden,not-configured,not-found}/**`

- [x] 13.1 `settings/` sections with `.kit-switch` and `.kit-choices`, reindex busy button; specs stay green (password off clears self-signup, `last_sign_in_method`, reindex messages)
- [x] 13.2 `oidc/`, `definitions/`, `repositories/` per Decision 14; specs stay green
- [x] 13.3 `forbidden/`, `not-configured/` (auth layout section), `not-found/` (one-line `kt-not-found`)
- [x] 13.4 Groups 12 and 13: no `table.dense`, no `date` pipe (use `kt-list` cols and `kt-time`), user status via `kt-status` with `USER_STATUS`, user header with `kt-avatar`

## 14. Legacy removal, docs, verification (opus) — anything left in `frontend/`, `docs/development.md`

- [x] 14.1 Remove `shared/ui/confirm-dialog.ts` and its export, www `ui/status-badge.ts` and `ui/relative-time.ts`, admin's `table.dense`, the `--kt-*` aliases, unused `_layout.scss`/`_forms.scss` legacy classes and empty page SCSS files, after `grep` shows no users; no page SCSS uses a literal colour; both apps' `src/styles.scss` are only the shared `@use` lines; nothing rendered the same way in both apps is implemented twice (Decision 0)
- [x] 14.6 Owner feedback: shared `kt-segmented` (radio-group semantics, roving tabindex) replaces `ktToggle` groups used as one choice (`/attempts`, `/_kit`, any other page), doc comments on when to use `ktToggle` vs `kt-segmented`, keyboard specs; `--shadow-section` on sections, cards and standalone lists
- [x] 14.7 Owner bug: controls without own margin, fixed 32px height and `font: inherit` for inputs/selects, styled select chevron, `.kit-inline` row helper used wherever a control sits beside a button, `/_kit` example
- [x] 14.2 `docs/development.md` frontend section: the kit (`shared/src/kit`, barrels, `/_kit`), how to add an icon, the fonts
- [x] 14.3 `development/dev check` (incl. `ui-check`) and `development/dev test` green; `npx openspec validate ui-kit --strict`
- [x] 14.4 On the stack (`development/dev up`): `https://www.<domain>/`, `/katas`, `/_kit`, and `https://admin.<domain>/` answer 200 through Traefik with the new bundles; the production build sizes are within budget
- [ ] 14.5 (open for the owner: browser click-through) (open for the owner: needs a real browser) Click through `/_kit` in light and dark, the signed-in shell on a phone width, keyboard-only pass over the drawer, user menu, inline confirm and the token dialog
