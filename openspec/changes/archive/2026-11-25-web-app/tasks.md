All paths are relative to the repository root. Read `design.md` first: it fixes the workspace
layout (Decision 1), the Angular conventions (2), the styling tokens (3), the route table and session
(4), the error handling (5), the sign-in rules (6), Markdown (7), every page's content and api calls
(8, with wireframes) and the check script (12). Requires every earlier MVP change implemented and
archived (F1–F4, K1, L1–L6), in particular L5 `workspaces` (`config.API.CLIInstall`). Each group ends
green: `development/dev check` (and, from group 3 on, `development/dev ui-check`) pass.
**Versions**: Angular `~22.3` (current 22.x patch), TypeScript as Angular requires, `marked` `^18`,
`vitest` and `jsdom` as the Angular 22 unit-test builder expects. No Go dependency.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 frontend workspace scaffold (opus)
         2 backend: cliInstall in /api/v1/instance (sonnet)
wave 2:  3 dev stack: allowed hosts, ui-check, docs (sonnet; needs 1)
         4 shared core: api client, session, instance, returnTo, messages, models (opus; needs 1)
         5 shared styles and theme (sonnet; needs 1)
         6 shared Markdown renderer (sonnet; needs 1)
wave 3:  7 www shell, routes, page stubs, ui pieces, home, not found (opus; needs 4, 5)
wave 4:  8 auth pages (sonnet; needs 7)
         9 account pages and public profile (sonnet; needs 7)
        10 catalogue and kata page (opus; needs 6, 7)
        11 attempt page and human review form (opus; needs 7)
        12 workspace pages (sonnet; needs 2, 7)
        13 dashboard (sonnet; needs 7)
wave 5: 14 verification on the stack (sonnet; needs all)
```

## 1. Frontend workspace scaffold (opus) — `frontend/` (package.json, package-lock.json, angular.json, tsconfig*.json, .gitignore, projects/www, projects/admin, projects/shared/src/index.ts, scripts/check.sh)

- [x] 1.1 Generate with the Angular 22 CLI inside the `ui` image (`docker run --rm -u $(id -u):$(id -g) -v "$PWD":/w -w /w node:24-bookworm-slim npx -y @angular/cli@22 new frontend --create-application=false --skip-git --package-manager=npm`), then `ng generate application www --style=scss --routing --ssr=false --prefix=kt` and the same for `admin`; keep the CLI's defaults (zoneless, standalone, Vitest unit tests); add `jsdom` if the CLI did not
- [x] 1.2 `frontend/tsconfig.json`: `strict`, `noImplicitOverride`, `noPropertyAccessFromIndexSignature`, `angularCompilerOptions.strictTemplates`/`strictInjectionParameters`; `paths: {"@katalog/shared": ["./projects/shared/src/index.ts"]}`; `frontend/projects/shared/src/index.ts` with a comment naming it the shared surface (empty exports until group 4)
- [x] 1.3 `frontend/angular.json`: `www` test `include` adds `../shared/src/**/*.spec.ts` (fallback of design.md Decision 1 if refused); budgets as Decision 12; `serve` defaults unchanged (ports come from the compose command)
- [x] 1.4 `frontend/projects/admin/src/app/app.ts` + `app.routes.ts`: one placeholder page "Katalog admin: coming with admin-app" so `ng serve admin` and `ng build admin` work; generated spec adjusted to it
- [x] 1.5 `frontend/package.json`: add `marked`; `npm install` once to write `package-lock.json`; `frontend/.gitignore` covers `node_modules/`, `.angular/`, `dist/`
- [x] 1.6 `frontend/scripts/check.sh` exactly as design.md Decision 12, executable; run it once in the container, green

## 2. Backend: `cliInstall` in `/api/v1/instance` (sonnet) — `backend/internal/instance/instance.go`, `instance_test.go`, `backend/cmd/api/main.go`

- [x] 2.1 `instance.go`: `Handler(gdb, cliInstall string)`; the public JSON gains `"cliInstall"`
- [x] 2.2 `instance_test.go`: the response carries `cliInstall` as passed (scenario "CLI install hint"); existing cases updated to the new signature
- [x] 2.3 `backend/cmd/api/main.go`: pass `cfg.CLIInstall`

## 3. Dev stack: allowed hosts, ui-check, docs (sonnet) — `development/docker-compose.yml`, `development/dev`, `docs/development.md`

- [x] 3.1 `development/docker-compose.yml`: `ui` command gains `--allowed-hosts www.${BASE_DOMAIN}`, `admin-ui` gains `--allowed-hosts admin.${BASE_DOMAIN}` (design.md Decision 10; mind `$$` only for container-side variables)
- [x] 3.2 `development/dev`: command `ui-check` (`prepare`; fail with a message when `frontend/package.json` is missing; `compose --profile ui run --rm --no-deps ui sh scripts/check.sh`); `check` runs the backend check then `ui-check` when `frontend/package.json` exists; `usage` lists `ui-check`
- [x] 3.3 `docs/development.md`: frontend section (workspace layout in five lines, `dev ui-check`, where `node_modules` lives, the allowed-hosts flag and why, live reload through Traefik and whether `--public-host` was needed)

## 4. Shared core (opus) — `frontend/projects/shared/src/` (api.ts, session.ts, instance.ts, models.ts, messages.ts, return-to.ts, index.ts, and their .spec.ts)

- [x] 4.1 `models.ts`: interfaces for the JSON shapes design.md lists (Instance incl. `cliInstall`, Provider, Me, Identity, Profile, Token, Application, KataSummary, Kata, KataVersion, Objective, SearchResponse, Attempt, AttemptDetail, Submission, Review, Persona, Agent, Workspace), field names exactly as the api's `camelCase`
- [x] 4.2 `api.ts`: `ApiError`; `ApiClient` (`get/post/patch/delete` returning Promises, relative URLs, envelope parsing, non-envelope and status 0 → `unavailable`, 401 → `Session.me.set(null)`), per design.md Decision 5
- [x] 4.3 `session.ts`: `Session` (`me` signal with `undefined` = loading, `load()`, `signOut()`), `provideSession()` using `provideAppInitializer`; `authGuard` redirecting to `/signin` with `returnTo` = `state.url`
- [x] 4.4 `instance.ts`: `InstanceInfo` service loading `GET /api/v1/instance` once (initializer) and `GET /api/v1/auth/providers` lazily
- [x] 4.5 `return-to.ts`: `safeReturnTo(value)`, a port of `backend/internal/identity/oidc.go` `safeReturnTo`; `messages.ts`: code → sentence map of Decision 5 and `messageFor(err)`
- [x] 4.6 Specs: `return-to.spec.ts` (Go table), `api.spec.ts` (envelope, 502 non-envelope, status 0, 401 clears `me`), `session.spec.ts` (guard yields `/signin?returnTo=%2Fdashboard` when signed out, passes when signed in); `index.ts` exports all

## 5. Shared styles and theme (sonnet) — `frontend/projects/shared/src/styles/*.scss`, `theme.ts`, `theme.spec.ts`, both apps' `src/styles.scss` and `src/index.html`

- [x] 5.1 `styles/_tokens.scss`, `_base.scss`, `_forms.scss`, `_layout.scss` per design.md Decision 3 (light and dark tokens, AA contrast noted, focus ring, reduced motion, native element styles, `.stack`, `.cluster`, `.card`, `.badge`, `.code`)
- [x] 5.2 `theme.ts`: `Theme` service (`choice` signal `system|light|dark`, storage key `katalog.theme`, every storage access in `try/catch`, sets `data-theme` on `<html>` or removes it for `system`); `theme.spec.ts` covers storage throwing
- [x] 5.3 `projects/www/src/index.html`, `projects/admin/src/index.html`: inline script applying the stored choice before boot (in `try/catch`); `styles.scss` of both apps `@use` the shared partials

## 6. Shared Markdown renderer (sonnet) — `frontend/projects/shared/src/markdown.ts`, `markdown.spec.ts`

- [x] 6.1 `markdown.ts`: `renderMarkdown(md: string): string` with `marked` (sync, GFM), link renderer adding `target="_blank" rel="noopener noreferrer"`; a comment that output must only be bound through `[innerHTML]` and never through `bypassSecurityTrustHtml`
- [x] 6.2 `markdown.spec.ts`: headings/code render; through a test host component with `[innerHTML]`: `onerror` attribute gone, no `script` element, `javascript:` link has no such `href`, links carry `rel`

## 7. www shell, routes, page stubs, ui pieces, home, not found (opus) — `frontend/projects/www/src/app/` (app.config.ts, app.routes.ts, app.ts, title-strategy.ts, shell/**, ui/**, pages/home/**, pages/not-found/**, one stub per other page)

- [x] 7.1 `app.config.ts`: zoneless, `provideHttpClient()`, `provideRouter(routes, withComponentInputBinding(), withInMemoryScrolling(...))`, `provideSession()`, instance initializer, the `TitleStrategy` of `title-strategy.ts` (page title · instance name)
- [x] 7.2 `app.routes.ts`: exactly the route table of design.md Decision 4, lazy `loadComponent`, `authGuard` where the table says signed-in, `/:handle` after all fixed paths, `**` last; a stub component (`<h1>` + "coming") at each page path for groups 8–13 to replace: `pages/{signin,signup,verify-email,reset-password,profile,katas,kata,attempt,workspaces,workspace-new,workspace,dashboard}/` and `pages/account/{profile,security,tokens,applications}/`
- [x] 7.3 `shell/`: header (instance name, nav per Decision 4, handle menu, sign out, theme choice), footer (legal links), skip link, focus to `<h1>` after navigation
- [x] 7.4 `ui/`: `copy-command` (code + copy button with "Copied" state and select-text fallback), `error-alert` (`role="alert"`, uses `messageFor`), `status-badge` (attempt status labels of Decision 8), `relative-time` (`<time datetime>` with absolute `title`), `confirm-dialog` (native `<dialog>`)
- [x] 7.5 `pages/home/`: landing for signed-out visitors, redirect to `/dashboard` for signed-in; `pages/not-found/`
- [x] 7.6 Specs: header shows "Sign in" signed out and the handle menu signed in; `copy-command` writes to the clipboard; `/no/such/page` renders not-found (router harness)

## 8. Auth pages (sonnet) — `frontend/projects/www/src/app/pages/{signin,signup,verify-email,reset-password}/**`

- [x] 8.1 `signin/`: per design.md Decision 6 (password form only with `passwordAuth`, provider links with encoded `returnTo`, `?error=` message, `email_unverified` resend, `location.assign(safeReturnTo(returnTo))` after 204, signed-in visitor without `error` forwarded)
- [x] 8.2 `signup/`: closed state, form, public-handle notice, 202 confirmation, field errors
- [x] 8.3 `verify-email/` and `reset-password/`: per design.md Decision 8 (token consumed on load; resend form; request form; set-password form with confirmation field)
- [x] 8.4 Specs: `signin.spec.ts` (provider link href; no password fields when disabled; `account_pending` message; `//evil.example/` → `location.assign('/')` via an injected location wrapper), `signup.spec.ts` (closed state), `verify-email.spec.ts` (`invalid_token` offers resend)

## 9. Account pages and public profile (sonnet) — `frontend/projects/www/src/app/pages/account/**`, `pages/profile/**`

- [x] 9.1 `account/` shell with sub-navigation; `account/profile/` (handle warning, display name, visibility radios incl. instance default → `null`, PATCH only changed fields, updates `Session.me`)
- [x] 9.2 `account/security/` (email state and resend, password change/set rules, identities with unlink confirm, link links for unlinked providers, `last_identity` message)
- [x] 9.3 `account/tokens/` (create form with scopes and `expiresInDays`, once-only value with copy, list, delete confirm) and `account/applications/` (list, disconnect confirm)
- [x] 9.4 `profile/` (`/:handle`): handle pattern check before calling, profile + katas by owner, 404 → not-found
- [x] 9.5 Specs: visibility default sends `null`; token value absent after reload of the list; link href for `dex`; invalid handle makes no request

## 10. Catalogue and kata page (opus) — `frontend/projects/www/src/app/pages/{katas,kata}/**`

- [x] 10.1 `katas/`: query-param-driven search per design.md Decision 8 (form → navigate; query signal → `GET /api/v1/search/katas` with `limit=50`; `forMe` only signed in; semantic notice; result cards with owner, version, classification, licence); a `ponytail:` comment naming the 50-result ceiling and the upgrade path
- [x] 10.2 `kata/`: metadata, versions select bound to `?version=`, signed-out prompt with `returnTo`, signed-in content (instructions via `renderMarkdown`, teacher instructions in `<details>`, objectives with checks), counts, own attempts, start attempt → `/attempts/:id`, draft notice, suggested persona lookup and link, clone command, 404 → not-found
- [x] 10.3 Specs: `katas.spec.ts` (URL params forwarded; no `forMe` control signed out; notice for `unavailable`), `kata.spec.ts` (signed out: no content request; signed in: `versions/latest` requested; `?version=v1.0.0` sent on start; persona link)

## 11. Attempt page and human review form (opus) — `frontend/projects/www/src/app/pages/attempt/**`

- [x] 11.1 `attempt/`: header, status, `<progress>`, objectives, submissions with reviews (trust labels, plain-text summary and comments), learner-only "Continue" box with `copy-command`s
- [x] 11.2 `attempt/review-form.ts`: shown when viewer ≠ learner and (viewer is kata owner, or kata owner is `katalog` and viewer is admin); one row per objective, verdict `passed` checks and disables every objective, summary required; POST and reload; `forbidden`/`invalid_review` shown
- [x] 11.3 Specs: learner sees resume command and no form; owner sees form; `passed` marks all objectives met in the request body; summary rendered literally

## 12. Workspace pages (sonnet) — `frontend/projects/www/src/app/pages/{workspaces,workspace-new,workspace}/**`

- [x] 12.1 `workspaces/`: list with persona, agent, generated time, outdated badge, "New workspace"
- [x] 12.2 `workspace-new/`: name (prefilled, repository name pattern), persona and agent radio groups from the api, `?persona=`/`?agent=` preselection, create → `/workspaces/:id`, `git_unavailable` message
- [x] 12.3 `workspace/`: details, next steps 1–5 with `instance.cliInstall` and the agent's title, regenerate (optionally with new persona/agent) and its two outcomes, outdated notice, 404 → not-found
- [x] 12.4 Specs: preselection from query; install hint shown; `changed:false` message

## 13. Dashboard (sonnet) — `frontend/projects/www/src/app/pages/dashboard/**`

- [x] 13.1 `dashboard/`: four independently loaded sections per design.md Decision 8, empty-state actions, per-kata counts with a `ponytail:` comment (N+1, ceiling, upgrade path), drafts marked
- [x] 13.2 Specs: open attempt row shows status label and "2 of 3"; workspaces failure leaves attempts visible; empty attempts link to `/katas`

## 14. Verification on the stack (sonnet) — no new files except fixes and `docs/development.md` notes

- [x] 14.1 `development/dev up`; `ui` and `admin-ui` start, `https://www.<domain>/` and `https://admin.<domain>/` load without "Blocked request"; edit a template and see live reload through Traefik (add `--public-host` if needed, note it in docs)
- [x] 14.2 Walk the worked example of design.md with `development/dev seed` data and the Dex user `alice@example.com`: sign in via Dex with `returnTo`, search, kata page signed out and in, start attempt, create workspace, dashboard; sign-up and the verify link from Mailpit; reset password; create and delete a token
- [ ] 14.3 (open for the owner: needs a real browser) Keyboard-only pass over sign-in, kata page and workspace creation; dark theme via the system setting and via the toggle
- [x] 14.4 `development/dev check` (includes `ui-check`) and `development/dev test` green; `npx openspec validate web-app --strict`
