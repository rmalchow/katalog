## Why

The two Angular apps, `www` (the public site at `https://www.katalog.acmealias.org`) and `admin`
(`https://admin.katalog.acmealias.org`), work, but they look like a first draft. The owner's verdict:
the web UI should be "waaaay nicer", and the example to follow is their other Angular app (called
"automation v3" below), whose pages all look calm and consistent.

Concretely, what makes today's UI look unfinished:

- **Everything is boxed in hard lines.** The one border colour, `--kt-border: #80858f`
  (`frontend/projects/shared/src/styles/_tokens.scss`), is dark enough for a form input (3.7:1
  against the page) and is used for every card, table and divider too, so every page looks like a
  wireframe. v3 uses a soft divider grey for cards and rows and keeps the strong grey for inputs only.
- **No layout to speak of.** The header is a horizontal row of links (`www/src/app/shell/header.html`:
  brand, Katas, Dashboard, Workspaces, Admin, a `<select>` for the theme, a `<details>` element as
  user menu); the admin app adds a second row of seven links. Pages are a heading followed by
  hand-styled paragraphs, lists and tables, each page with its own SCSS.
- **No shared building blocks.** "Loading…" is a hand-written paragraph on every page; empty lists,
  error boxes, status labels, list rows and buttons are styled per page, so no two pages agree.
- **No icons, the system font, one radius, one size of everything.**

v3 solved the same problem with a small **kit**: a tokens file (named CSS custom properties such as
`--color-surface` instead of literal colours) and ~40 small standalone Angular components (`page`,
`section`, `list`, `action`, `state`, …) that every page composes. Feature pages carry almost no
SCSS of their own. A research pass over v3 wrote that kit's visual language down without its
company branding; this change folds that write-up into `design.md` and builds Katalog's own kit.

Two pages the new navigation wants are missing today and cost no backend work, because the api
already serves their data:

- **`/attempts`**: "my attempts", open and completed, with a filter. Today attempts appear only as
  two dashboard sections. The data is `GET /api/v1/attempts?state=open|completed` (attempts spec,
  "Listing own attempts").
- **`/katas/mine`**: "my katas", including drafts, with how often each was started and passed.
  Today that is a dashboard section. The data is `GET /api/v1/katas?owner=<handle>` (which includes
  the drafts the requester may write) plus `GET /api/v1/katas/{owner}/{name}/attempts` for counts.

## What Changes

- **Design tokens, two layers** (`frontend/projects/shared/src/styles/_tokens.scss`): a raw palette
  (`--gray-200: #dde1e7`, `--blue-600: #0b5cad`, …) used only inside the tokens file, and semantic
  tokens (`--color-surface`, `--color-border`, `--color-text-muted`, `--tone-ok`, `--space-4`,
  `--radius-m`, `--control-height`, …) used everywhere else. Dark mode re-points only the semantic
  tokens; no component has dark-mode CSS. Softer borders, a sunken background behind cards, 15 px
  body text and 17 px for kata instructions.
- **Self-hosted fonts**: Katalog's CI face Roboto Condensed for everything (body 15px, one step
  larger than v3 because condensed reads smaller; roomier line height for kata instructions) and
  JetBrains Mono with ligatures off for code, commands and ids, both SIL Open Font Licence, from
  `@fontsource-variable/roboto-condensed` and `@fontsource-variable/jetbrains-mono`. No Google Fonts request.
- **Icons**: the plain `lucide` package with an explicit registry (`kit/icons.ts` maps our names
  such as `delete` to lucide's `Trash2`), so only listed icons are bundled.
- **The kit** (`frontend/projects/shared/src/kit/`, exported from `@katalog/shared`): app shell
  (top bar, grouped side navigation, mobile drawer, route progress bar, toast region, skip link,
  focus-to-heading), page header with breadcrumbs, section, card, buttons (`button[ktAction]`),
  inline confirmation, loading/empty/error state, badge, key–value facts, progress bar, list with
  rows, filter bar, search input, toggle button, "Load more" pager, form field, danger zone, menu,
  dialog, tooltip, tab-style sub-navigation, toasts. Built on `@angular/cdk` for the menu,
  dialog and tooltip overlay.
- **A kit demo page** at `www` `/_kit` that renders every component in every state; it is how the
  kit gets reviewed without a browser automation setup, and how a later page author finds the parts.
- **www restyled onto the kit**: signed-in pages get the shell with side navigation grouped Learn
  (Katas, Dashboard, Attempts), Build (My katas, Workspaces) and Account (Profile, Account, and Admin
  for admins); signed-out visitors get the top bar without side navigation; sign-in, sign-up and
  the email-link pages get a centred card. The theme `<select>` becomes one icon button that cycles
  System → Light → Dark. Native confirmation dialogs become inline "Confirm" buttons; creating a
  token moves into a dialog.
- **New www pages** `/attempts` and `/katas/mine` (above).
- **admin restyled onto the kit**: the same shell, side navigation grouped People (Users,
  Approvals with the pending count), Content (Personas, Agents, Repositories) and Instance
  (Settings, OIDC providers); the user page ends with a locked "Danger zone".
- **Removed**: `kt-confirm-dialog` (replaced by inline confirmation and the danger zone), the
  legacy token names (`--kt-fg`, `--kt-border`, …) and the global `.card`/`.badge`/`.alert` classes
  once no page uses them.

Not in this change: charts (the v3 approach is recorded in `design.md` for a later change), a
backend change, new api endpoints, the CLI, a localisation layer.

## Capabilities

### New Capabilities

None. The kit is frontend implementation; its visible effects belong to the existing web
capabilities.

### Modified Capabilities

- `web-app`: new requirements for the application layout (top bar, grouped side navigation,
  drawer on narrow screens, centred auth pages), the `/attempts` page, the `/katas/mine` page and
  the `/_kit` demo page; "Theme and accessibility" gains the one-button theme control and reduced
  motion.
- `admin-app`: a new requirement for the admin layout (grouped side navigation with the pending
  count); "Admin link in the public app" now speaks of the navigation instead of the header.

## Impact

- **Code**: `frontend/` only. `frontend/projects/shared/src/` gains `kit/` and rewrites `styles/`
  and `theme.ts`; every page of `www` and `admin` is rewritten onto the kit (templates and specs; the
  page logic and its api calls stay). Two new www pages.
- **Dependencies** (`frontend/package.json`, `package-lock.json`): `@angular/cdk` `~22.3.0`
  (matches Angular `~22.3.0`), `lucide` `1.70.0` (exact; released 2026-11-06),
  `@fontsource-variable/roboto-condensed` `5.3.0` and `@fontsource-variable/jetbrains-mono` `5.3.0` (exact).
  `node_modules` stays in `development/data/ui/`; the `ui` service reinstalls when the lockfile is
  newer.
- **Specs**: `web-app` and `admin-app` deltas as above. No backend, api, CLI or MCP spec changes.
- **Hosting**: none. Fonts and icons are bundled, so the apps make no third-party requests.
- **Bundle**: the initial bundle grows by the shell (CDK menu and overlay); the production budget
  (500 kB warning, 1 MB error) still applies and is checked by `development/dev ui-check`.
