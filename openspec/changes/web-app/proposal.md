## Why

By wave 10 of the MVP order (`docs/proposals/foundation/changes.html`) every api a learner needs
exists: sign-in and accounts (F2 `identity`), tokens (F3 `oauth-authorization-server`), katas (L2
`kata-catalogue`), attempts and reviews (L3 `attempts-and-reviews`), search (L4 `kata-search`),
workspaces (L5 `workspaces`), the CLI (L6 `cli`) and MCP (F4 `mcp-server`). But a person can only
reach them with `curl`, the CLI or an AI tool. Nobody can sign up, browse the catalogue, read a
kata, create a workspace or see their progress in a browser. The development stack already reserves
the place for it: the compose services `ui` (`ng serve www` on port 4400) and `admin-ui`
(`ng serve admin` on 4401) start as soon as `frontend/package.json` exists, and Traefik routes
`https://www.<domain>` to `ui`. This change creates that frontend and its public app, `www`.

The web app comes last on purpose: it adds no domain logic of its own. Every page is a view over an
api that is specified, implemented and tested already. Where a page needs one more value from the
api (the CLI install hint on the workspace page), this change adds exactly that value.

## What Changes

- **New Angular workspace `frontend/`** (Angular 22, the current stable major; standalone components,
  signals, the built-in control flow `@if`/`@for`, zoneless change detection, strict TypeScript and
  strict templates). It holds two applications, `www` (this change) and `admin` (an empty shell
  here, filled by F6 `admin-app`), plus `projects/shared/`, a source folder both apps import as
  `@katalog/shared`: the api client that understands the error envelope
  `{"error":{"code","message"}}`, the session service, the models, the Markdown renderer and the
  stylesheet tokens.
- **Styling**: plain SCSS with CSS custom properties (design tokens) for light and dark, semantic
  HTML, no component library. Angular Material was considered and rejected (design.md, Decision 3).
- **Pages of `www`** (route table and wireframes in design.md): sign-in (password and one button per
  OIDC provider, honouring `returnTo`), sign-up (only when the instance allows it), the email
  verification landing, password reset (which also serves the invitation link), the public profile
  `/<handle>`, the account area (profile and visibility, password and linked identities, personal
  access tokens, connected applications), the catalogue with search `/katas`, the kata page
  `/katas/<owner>/<name>` (metadata for everyone; instructions, objectives and checks for signed-in
  users; "start attempt"; the suggested persona), the attempt page `/attempts/<id>` (submissions,
  reviews per objective, progress, the clone and resume commands, and a human review form for the
  kata's writers), workspaces (create with a persona and an agent picker, list, regenerate, the clone
  command and the next steps) and the dashboard (open and completed attempts, my katas with attempts
  started and passed, my workspaces).
- **Markdown**: kata instructions are rendered with `marked` and bound through Angular's built-in
  HTML sanitiser; nothing ever calls `bypassSecurityTrustHtml`.
- **Authentication**: the browser session cookie the api already sets (`HttpOnly`, `SameSite=Lax`);
  `www` and the api share one origin through Traefik, so there is no CORS, no token in browser
  storage and no `Authorization` header from the browser.
- **API addition**: `GET /api/v1/instance` additionally returns `cliInstall`, the install hint the
  workspaces change already reads from `KATALOG_CLI_INSTALL`, so the workspace page shows the same
  command the generated `AGENTS.md` does.
- **Development**: the dev server accepts the Traefik host names (`--allowed-hosts`), and
  `development/dev ui-check` runs `frontend/scripts/check.sh` (production builds of both apps and the
  unit tests with Angular's default runner, Vitest); `development/dev check` runs it too once
  `frontend/` exists.

## Capabilities

### New Capabilities

- `web-app`: the public browser application `www` and the frontend workspace it lives in: routes,
  what each page shows and does, how it signs in and handles api errors, Markdown safety, theming
  and accessibility, and how it is built and checked.

### Modified Capabilities

- `platform`: the public instance information (`GET /api/v1/instance`) additionally carries the CLI
  install hint.

## Impact

- New: `frontend/` (package.json, package-lock.json, angular.json, tsconfig files,
  `projects/www/`, `projects/admin/` (shell), `projects/shared/`, `scripts/check.sh`).
- Backend: `backend/internal/instance/instance.go` (+ test) and its wiring in
  `backend/cmd/api/main.go` (pass the install hint).
- Development: `development/docker-compose.yml` (`--allowed-hosts` on both dev servers),
  `development/dev` (`ui-check`, `check` calls it), `docs/development.md` (frontend section).
- npm dependencies (runtime): Angular 22 packages, `marked`. Dev: Angular CLI/build, TypeScript,
  `vitest`, `jsdom`. No Go dependency.
- No migration, no new service, no new secret. CI integration of the frontend check comes with the
  packaging work that is not carried yet (foundation coverage row "Packaging").
