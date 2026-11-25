## Context

Everything a learner or author does in Katalog already has an api. What is missing is a browser
front end. This document fixes how that front end is built, what each page shows, and the few
places where it touches the backend and the development stack.

### What exists before this change

- **The api** (`backend/cmd/api`) serves everything under `https://www.<domain>/api/v1/…`. Every
  error is the envelope `{"error":{"code":"handle_taken","message":"handle is taken"}}`, where
  `code` is stable and meant for programs and `message` is meant for people (platform spec, "API
  conventions"). The pages below use these endpoints, all specified elsewhere:

  | Area | Endpoints (owner spec / change) |
  |---|---|
  | instance | `GET /api/v1/instance` (platform) |
  | sign-in | `GET /api/v1/auth/providers`, `POST /api/v1/auth/login`, `POST /api/v1/auth/logout`, `GET /api/v1/auth/oidc/{provider}/start?returnTo=&mode=login\|link` (identity) |
  | sign-up, verify, reset | `POST /api/v1/auth/signup`, `POST /api/v1/auth/verify`, `POST /api/v1/auth/verify/resend`, `POST /api/v1/auth/password-reset`, `POST /api/v1/auth/password-reset/confirm` (identity) |
  | account | `GET/PATCH /api/v1/me`, `POST /api/v1/me/password`, `DELETE /api/v1/me/identities/{id}` (identity, profiles) |
  | credentials | `GET/POST /api/v1/me/tokens`, `DELETE /api/v1/me/tokens/{id}`, `GET /api/v1/me/applications`, `DELETE /api/v1/me/applications/{id}` (oauth) |
  | profiles | `GET /api/v1/users/{handle}` (profiles) |
  | katas | `GET /api/v1/katas?owner=`, `GET /api/v1/katas/{owner}/{name}`, `…/versions`, `…/versions/{version\|latest}` (L2 `kata-catalogue`) |
  | search | `GET /api/v1/search/katas?q=&language=&tool=&topic=&difficulty=&maxMinutes=&owner=&forMe=&limit=` (L4 `kata-search`) |
  | attempts, reviews | `POST /api/v1/attempts`, `GET /api/v1/attempts?state=open\|completed`, `GET /api/v1/attempts/{id}`, `GET /api/v1/katas/{owner}/{name}/attempts`, `POST /api/v1/submissions/{id}/reviews` (L3 `attempts-and-reviews`) |
  | workspaces | `GET /api/v1/personas`, `GET /api/v1/personas/{owner}/{name}`, `GET /api/v1/agents`, `GET/POST /api/v1/workspaces`, `GET /api/v1/workspaces/{id}`, `POST /api/v1/workspaces/{id}/regenerate` (L5 `workspaces`) |

- **Sessions.** Signing in sets the cookie `katalog_session`: `HttpOnly` (JavaScript cannot read
  it), `SameSite=Lax` (the browser does not send it on cross-site sub-requests such as a form
  posted from another site), host-only (only `www.<domain>` receives it) and `Secure` on https.
  The api refuses state-changing requests that the browser marks as cross-origin
  (`Sec-Fetch-Site: cross-site`, identity spec "Cross-origin protection").
- **The OAuth pages are not part of this change.** `/oauth/authorize` renders its own sign-in and
  consent pages on the server (`backend/internal/oauth/web/*.html`), because they must work when an
  AI tool opens a browser and must forbid framing. The web app only has to cooperate: those pages
  link OIDC providers with `returnTo=/oauth/authorize?...`, and the identity service redirects
  OIDC failures to `https://www.<domain>/signin?error=<code>`. Both land in this app.
- **Links in emails** already point at web-app paths: `/verify-email?token=…` (verification),
  `/reset-password?token=…` (reset, and the invitation an admin sends, which is a "set your first
  password" link), `/signin` (approval notice). See `backend/internal/identity/auth.go` and
  `admin.go`. The routes below keep exactly these paths.
- **Reserved handles.** `backend/internal/identity/handle.go` reserves `signin signup verify-email
  reset-password account settings katas workspaces attempts dashboard …`. That is what makes the
  profile route `/<handle>` safe: no user can be called `katas`, so `/katas` is never a profile.
- **The dev stack.** `development/docker-compose.yml` has `ui` (`node:24-bookworm-slim`, runs
  `npm ci` when the lockfile is newer than the last install, then `ng serve www --host 0.0.0.0
  --port 4400`) and `admin-ui` (`ng serve admin` on 4401, sharing `ui`'s `node_modules`), both under
  the compose profile `ui`, which `development/dev` switches on when `frontend/package.json` exists.
  Traefik sends `www.<domain>` to `ui` with the lowest priority, so `/api`, `/mcp`, `/git/`,
  `/oauth/` and `/.well-known/…` still go to their services. `admin.<domain>` goes to `admin-ui`,
  with `/api` to the api.

### Who reads this

The implementer of each task group, who knows Angular but not this project. Angular terms used
below, explained once:

- A **standalone component** declares its own imports; there are no `NgModule`s.
- A **signal** is a value container Angular tracks: `count = signal(0)`, read as `count()`, changed
  with `count.set(1)`. A `computed(() => …)` derives from other signals. Templates re-render when a
  signal they read changes.
- **Zoneless** means Angular no longer patches every browser API (via the `zone.js` library) to
  guess when to re-render; it re-renders when a signal changes or an event handler in a template
  runs. New Angular 21+ applications are zoneless by default, and it is what makes signals the one
  state mechanism.
- The **built-in control flow** is the template syntax `@if (x) { … } @else { … }` and
  `@for (k of katas(); track k.id) { … }`, replacing `*ngIf`/`*ngFor`.
- A **guard** (`CanActivateFn`) runs before a route activates and may return a redirect.
- **`strictTemplates`** makes the compiler type-check templates, so a misspelt field in a template
  fails the build.

## Goals / Non-Goals

**Goals:**

- One Angular workspace in `frontend/` with the apps `www` and `admin` and shared code, buildable
  and unit-tested by one script.
- Every page listed in the proposal, each a thin view over existing endpoints.
- Light and dark themes, keyboard use, screen-reader labels, readable on a phone.
- Safe rendering of community Markdown.
- Works on the dev stack at `https://www.<domain>` with hot reload.

**Non-Goals:**

- The admin app's pages (F6 `admin-app`). Here `admin` is an empty shell so the workspace layout
  and the `admin-ui` dev service work from day one.
- Production images and serving the built files (foundation coverage: "Packaging … not carried
  yet"). `ng build` output is checked, not deployed.
- Server-side rendering, a service worker, i18n (English only), stars and follows, reports,
  questionnaires (not specified anywhere yet), submitting from the browser (the api needs a commit
  id; the CLI's `katalog submit` knows it, the browser does not).
- End-to-end browser tests. See Decision 12.

## Worked example: Bob's first evening

1. Bob opens `https://www.katalog.acmealias.org/`. He is signed out, so `/` shows the landing page
   with the instance name from `GET /api/v1/instance` and a "Browse katas" link.
2. On `/katas?q=channels&language=go` the page calls
   `GET /api/v1/search/katas?q=channels&language=go&limit=50` and lists "Worker pool with channels"
   by `alice`.
3. `/katas/alice/go-worker-pool` shows title, summary, licence `MIT`, difficulty, estimated minutes
   and the three objective titles from `GET /api/v1/katas/alice/go-worker-pool`. Instead of the
   instructions it says "Sign in to read the instructions".
4. He clicks "Sign in" and lands on `/signin?returnTo=%2Fkatas%2Falice%2Fgo-worker-pool`, presses
   "Sign in with Dex (dev)", which is a plain link to
   `/api/v1/auth/oidc/dex/start?returnTo=%2Fkatas%2Falice%2Fgo-worker-pool`. After Dex, the api
   redirects him back to the kata page, now signed in.
5. The page loads `GET /api/v1/katas/alice/go-worker-pool/versions/latest` and renders the learner
   instructions from Markdown, the objectives with their checks, and "Suggested persona: Socratic
   questioner". He has no workspace yet, so the hint links to
   `/workspaces/new?persona=katalog/socratic-questioner`.
6. On `/workspaces/new` he keeps the preselected persona, picks the agent "Claude Code", names the
   workspace `my-go-workspace` and submits. `POST /api/v1/workspaces` answers 201 and he lands on
   `/workspaces/0193e0a1-…`, which shows the next steps: install the CLI (the `cliInstall` hint),
   `katalog login --instance https://www.katalog.acmealias.org`, `katalog setup-git`,
   `git clone https://www.katalog.acmealias.org/git/bob/my-go-workspace.git`, open it in Claude Code
   and say "start the kata alice/go-worker-pool".
7. Later, `/dashboard` lists his attempt `go-worker-pool-1` under "Open attempts" with status
   "needs corrections" and progress "2 of 3", and the attempt page shows `submission/1` with its AI
   review, one row per objective.

## Decisions

### 1. Workspace layout: one Angular workspace, two apps, a shared source folder

```
frontend/
  angular.json                 projects: www (application), admin (application)
  package.json, package-lock.json
  tsconfig.json                strict; paths: "@katalog/shared" -> projects/shared/src/index.ts
  scripts/check.sh             what `development/dev ui-check` runs (Decision 12)
  projects/
    shared/src/
      index.ts                 the public surface: export * from each file below
      api.ts                   ApiClient, ApiError, the envelope parser
      session.ts               Session (me signal, load, signOut), authGuard, adminGuard (F6)
      instance.ts              InstanceInfo (the public instance info, loaded once), provideInstance()
      models.ts                TypeScript interfaces of the JSON shapes used
      markdown.ts              renderMarkdown(md): string (Decision 7)
      return-to.ts             safeReturnTo(value): string (Decision 6)
      messages.ts              error code -> sentence (Decision 5)
      theme.ts                 Theme service (Decision 3)
      styles/                  _tokens.scss, _base.scss, _forms.scss, _layout.scss
    www/
      src/main.ts, index.html, styles.scss, app/app.config.ts, app/app.routes.ts, app/shell/…
      src/app/pages/<page>/<page>.ts (+ .html, .scss, .spec.ts)
      public/favicon.svg
    admin/
      src/main.ts, index.html, styles.scss, app/app.config.ts, app/app.routes.ts (one placeholder page)
```

- **`projects/shared` is a source folder, not a built library.** Both apps import
  `@katalog/shared` through a TypeScript path mapping, and the application builder compiles it with
  the app. **Rejected:** `ng generate library shared`, which builds the library with `ng-packagr`
  into `dist/shared` first and makes the apps consume the build output. That is the right shape for
  publishing a package to npm; for two apps in one repository it adds a build step and a second
  `package.json` with nothing gained.
- **Shared tests run under `www`'s test target**: `angular.json` sets `www`'s `test.options.include`
  to `["**/*.spec.ts", "../../shared/src/**/*.spec.ts"]`. The unit-test builder resolves these globs
  against the project's *source* root (`projects/www/src`), not its root, hence `../../`;
  `projects/www/tsconfig.spec.json` adds `../shared/src/**/*.spec.ts` to its `include` (that one is
  relative to the tsconfig file). Verified with Angular 22.3.0: a spec in `projects/shared/src/` runs
  under `ng test www`. Had the builder refused the glob, the fallback was a `shared` project of type
  `library` with only a `test` target, and `ng test shared` in `check.sh`.
- **The path mapping is written `"./projects/shared/src/index.ts"`**, with a leading `./`:
  TypeScript 6 has no `baseUrl` in the generated `tsconfig.json` and refuses a non-relative target
  (TS5090).
- **Rejected: two Angular workspaces** (`frontend/www`, `frontend/admin`). Two lockfiles and two
  `node_modules`, while the compose file already shares one between `ui` and `admin-ui`.
- **Rejected: one app with an `/admin` area.** The foundation proposal puts the admin interface on its
  own host so its routes and code never ship to the public, and the dev stack already routes
  `admin.<domain>`.

### 2. Angular 22, zoneless, signals, typed reactive forms, Promises at the edge

- **Version**: Angular 22 (`@angular/*` `~22.3.0` at the time of writing; take the current 22.x
  patch), TypeScript as Angular 22 requires (6.0), Node 24 as in the compose image (Angular 22
  supports `^24.15`). Created with `ng new frontend --create-application=false`, then
  `ng generate application www --style=scss --routing --ssr=false` and the same for `admin`, so the
  files match the CLI's current defaults. `angular.json` sets the component prefix `kt` for both.
- **Zoneless**: `provideZonelessChangeDetection()` (the default in new apps); `zone.js` is not
  installed. With zoneless, any state a template reads must be a signal, which keeps the state model
  uniform.
- **State**: components hold signals. A page loads its data in the constructor or in an `effect`
  keyed on the route parameter signal (`input()` bound from the route through
  `withComponentInputBinding()`), e.g. `kata = signal<Kata | null>(null)`, `error = signal<ApiError
  | null>(null)`, `loading = signal(true)`. No store library. **Rejected:** NgRx or a signal store;
  pages do not share mutable state except the session and the instance info, which are two services.
- **HTTP**: `ApiClient` wraps `HttpClient` and returns Promises (`firstValueFrom`), so components
  write `try { … await api.get(…) } catch (e) { … }` and never subscribe. RxJS stays inside
  `HttpClient`. **Rejected:** `httpResource` everywhere: convenient for reads, but writes and error
  mapping still need a client, and two styles side by side is more to learn than one.
- **Forms**: typed reactive forms (`NonNullableFormBuilder`, `Validators.required`,
  `Validators.minLength(10)` for passwords), because they are stable and validate before the request
  is sent. The api remains the authority: a form also shows the api's error for a field (e.g.
  `handle_taken` under the handle input). **Rejected:** signal forms (still marked experimental in
  the Angular versions this was written against).
- **Routing**: `provideRouter(routes, withComponentInputBinding(), withInMemoryScrolling({
  scrollPositionRestoration: 'enabled' }))`, every page lazily loaded with `loadComponent`, each
  route with a `title`; a `TitleStrategy` appends the instance name ("Worker pool with channels ·
  Katalog (dev)").

### 3. Styling: plain SCSS with CSS custom properties, no component library

**Decision:** a small stylesheet layer in `projects/shared/src/styles/`, imported by each app's
`styles.scss`:

- `_tokens.scss`: CSS custom properties on `:root` for colours, spacing, radii, font sizes, e.g.
  `--kt-bg`, `--kt-fg`, `--kt-muted`, `--kt-accent`, `--kt-danger`, `--kt-ok`, `--kt-border`,
  `--kt-space-1…6`, `--kt-radius`. Dark values under `@media (prefers-color-scheme: dark)` for
  `:root:not([data-theme="light"])` and again under `:root[data-theme="dark"]`, so the system
  setting applies unless the user chose otherwise. `color-scheme: light dark` so native controls
  and scrollbars follow.
- `_base.scss`: system font stack, readable line length (`max-width: 72ch` for prose), visible
  focus rings (`:focus-visible { outline: 2px solid var(--kt-accent) }`), `prefers-reduced-motion`.
- `_forms.scss`, `_layout.scss`: styles for native elements (`input`, `select`, `button`,
  `table`, `dialog`, `details`), a `.stack`/`.cluster` layout pair, a `.card`, a `.badge`, a
  `.progress` bar, a `.code` block with a copy button.
- **Theme toggle** in the header: "System / Light / Dark", stored in `localStorage` under
  `katalog.theme` (read and write in `try/catch`; without storage the choice lasts until reload) and
  applied as `data-theme` on `<html>`. An inline script in `index.html` applies it before Angular
  boots, so the page does not flash.
- **Contrast**: token pairs chosen for WCAG AA (4.5:1 for text) in both themes; checked once with a
  contrast tool when the tokens are written, noted in `_tokens.scss`.

**Why:** the app is forms, lists, tables and prose. Native HTML elements styled through tokens
cover that, are accessible by default (a `<button>` is focusable and announces itself; a `<dialog>`
traps focus), and add no dependency.

**Rejected:**

- **Angular Material**: a complete, accessible component set, but large for what is used here, with
  its own theming system (Material 3 design tokens via Sass mixins) that changes across majors, and
  the look of every other Material app. Its strongest pieces (date pickers, virtual scroll, complex
  overlays) are not needed.
- **Tailwind CSS**: needs its build integration and moves styling into long class lists in every
  template; for a dozen pages the tokens above are less to learn.
- **Angular CDK alone** (for focus traps, overlays): native `<dialog>` and `<details>` cover the two
  places that need it (confirmations, collapsible teacher instructions).

### 4. Routes, guard and session

The route table of `www` (`projects/www/src/app/app.routes.ts`, in this order; the profile route
must come after every fixed path):

| Path | Page | Access | Data |
|---|---|---|---|
| `/` | home | anyone; signed-in users are redirected to `/dashboard` | instance |
| `/signin` | sign-in | anyone | instance, providers |
| `/signup` | sign-up | anyone (form only when sign-up is open) | instance |
| `/verify-email` | email verification landing (`?token=`) | anyone | – |
| `/reset-password` | request a reset link, or (with `?token=`) set a new password | anyone | – |
| `/katas` | catalogue and search | anyone | search |
| `/katas/:owner/:name` | kata page (`?version=v1.0.0`) | anyone; content signed-in | kata, versions, version content, kata attempts, my attempts |
| `/attempts/:id` | attempt | signed-in | attempt |
| `/workspaces` | my workspaces | signed-in | workspaces |
| `/workspaces/new` | create workspace (`?persona=`, `?agent=`) | signed-in | personas, agents |
| `/workspaces/:id` | workspace, next steps, regenerate | signed-in | workspace, personas, agents, instance |
| `/dashboard` | dashboard | signed-in | attempts, katas, kata attempts, workspaces |
| `/account` | redirect to `/account/profile` | signed-in | – |
| `/account/profile` | handle, display name, visibility | signed-in | me |
| `/account/security` | email, password, linked identities | signed-in | me, providers, instance |
| `/account/tokens` | personal access tokens | signed-in | tokens |
| `/account/applications` | connected applications | signed-in | applications |
| `/:handle` | public profile | anyone (api decides) | user, katas by owner |
| `**` | not found | anyone | – |

- **Session**: `Session` (in shared) holds `me = signal<Me | null | undefined>(undefined)`
  (`undefined` = not loaded yet) and loads it with `GET /api/v1/me` once at start
  (`provideAppInitializer`), treating 401 as signed out. `signOut()` posts
  `/api/v1/auth/logout`, sets `me` to `null` and navigates to `/`. Pages that change the account
  (`PATCH /api/v1/me`) put the response into `me`.
- **`authGuard`**: when `me()` is `null`, returns
  `router.createUrlTree(['/signin'], { queryParams: { returnTo: state.url } })`, so opening
  `/dashboard` signed out ends on `/signin?returnTo=%2Fdashboard`. Angular encodes the query value;
  the spec scenario is written with the decoded path.
- **A 401 later** (session expired while the page was open): `ApiClient` sets `me` to `null` and
  the page shows its "sign in" state; it does not redirect by itself, so a half-filled form is not
  thrown away.
- **Shell**: header with the instance name (links to `/`), "Katas", and when signed in "Dashboard",
  "Workspaces" and a menu with the handle (links: "Profile" → `/<handle>`, "Account", "Sign out");
  when signed out "Sign in" (and "Sign up" when open). Footer with the legal links from
  `instance.legal` when set. A skip link "Skip to content" as the first focusable element; after
  each navigation the page's `<h1>` receives focus (`tabindex="-1"`), so screen readers announce the
  new page.

### 5. API client and the error envelope

```ts
export class ApiError extends Error {
  constructor(readonly status: number, readonly code: string, message: string) { super(message); }
}
```

- Every non-2xx response is turned into an `ApiError` from the envelope. A response that is not an
  envelope (e.g. Traefik's 502 page while the api restarts) becomes
  `ApiError(status, 'unavailable', 'The service is not reachable. Try again in a moment.')`; a
  network failure (`status 0`) the same with status 0.
- `messages.ts` maps codes the pages handle to sentences in the app's voice, e.g.
  `invalid_credentials` → "Email or password is wrong.", `email_unverified` → "Your email address
  is not verified yet.", `handle_taken`, `invalid_handle`, `weak_password`, `signup_disabled`,
  `invalid_token`, `last_identity`, `invalid_scope`, `repository_exists`, `invalid_repository`,
  `unknown_persona`, `unknown_agent`, `git_unavailable`, `invalid_review`, `forbidden`,
  `not_found`; and the sign-in redirect codes `idp_unavailable`, `state_mismatch`,
  `not_provisioned`, `account_pending`, `email_in_use`, `identity_in_use`,
  `link_requires_session`. An unknown code shows the envelope's `message`. Pages render errors in
  an element with `role="alert"`.
- Requests are relative (`/api/v1/...`), so they go to the page's own origin. The browser sends
  the session cookie by itself and marks the request `Sec-Fetch-Site: same-origin`, which the api's
  cross-origin protection accepts. No `withCredentials`, no CORS configuration, no
  `Authorization` header, no token in `localStorage`.

### 6. Sign-in and `returnTo`

```
┌──────────────────────────────────────────────┐
│ Sign in to Katalog (dev)                     │
│ ┌──────────────────────────────────────────┐ │
│ │ ! Your account waits for approval by an  │ │  <- ?error=account_pending
│ │   admin.                                 │ │
│ └──────────────────────────────────────────┘ │
│ Email     [_______________________]          │  <- only when instance.passwordAuth
│ Password  [_______________________]          │
│ [ Sign in ]          Forgot your password?   │
│ ───────────── or ─────────────               │
│ [ Sign in with Dex (dev) ]                   │  <- one link per provider
│ No account? Sign up                          │  <- only when instance.selfSignup
└──────────────────────────────────────────────┘
```

- **`returnTo` rule** (`safeReturnTo` in shared): the same rule the api applies to OIDC sign-in
  (identity spec "OIDC sign-in"; `safeReturnTo` in `backend/internal/identity/oidc.go`): a value
  is used only when it starts with a single `/`, not `//` or `/\`, and has no scheme or host;
  anything else becomes `/`. Implemented as a port of the Go function, with the Go function's cases
  as the unit test table.
- **Password sign-in**: `POST /api/v1/auth/login {email, password}`; on 204, a full page navigation
  to the safe `returnTo` (`location.assign`). A full load rather than a router navigation because
  `returnTo` may be a server page (`/oauth/authorize?…`) that the router does not know, and because
  it reloads the session cleanly. *ponytail: one rule for every destination; costs one page load
  after sign-in.*
- **`email_unverified`** (403 after a correct password): the alert offers "Send a new link", which
  posts `/api/v1/auth/verify/resend {email}` and then says "If the address belongs to an account, a
  new link is on its way."
- **OIDC buttons** are plain links (`<a class="button" href="/api/v1/auth/oidc/dex/start?returnTo=…">`)
  because the flow is a chain of redirects that must happen in the top-level window.
- **`?error=` codes** from the identity redirects are shown with the messages of Decision 5.
- A signed-in visitor of `/signin` without `error` is sent to the safe `returnTo` straight away.

### 7. Markdown: `marked` plus Angular's sanitiser

Kata learner and teacher instructions are Markdown written by any user (kata-manifest spec;
kata-catalogue "Signed-in content"). They must render as formatted text and must never run script.

- `renderMarkdown(md)` calls `marked.parse(md, { async: false, gfm: true })` and returns an HTML
  string. Templates bind it with `[innerHTML]="html()"`. Angular's built-in sanitiser runs on every
  `[innerHTML]` binding: it keeps an allow-list of elements and attributes and drops `<script>`,
  `<iframe>`, `<style>`, event-handler attributes like `onerror` and `javascript:` URLs. The code
  never calls `DomSanitizer.bypassSecurityTrustHtml`; the spec makes that a requirement and the
  unit test feeds `<img src=x onerror=alert(1)>` and `[x](javascript:alert(1))` through the real
  binding and asserts both are neutralised.
- Links in rendered Markdown get `rel="noopener noreferrer"` and `target="_blank"` through a
  `marked` renderer override for `link`.
- Reviews' `summary` and per-objective `comment` are shown as plain text (`white-space: pre-wrap`),
  not Markdown: short, and no reason to give them formatting.

**Rejected:**

- **DOMPurify** after `marked`: a second sanitiser doing what Angular's already does on the same
  string; one more dependency to keep current.
- **`ngx-markdown`**: wraps `marked` (and optionally Prism, KaTeX, Mermaid) in a component; more
  dependencies for features nobody asked for.
- **Rendering Markdown on the server**: the specs define the api to return Markdown text (the CLI
  and MCP pass it to AI tools unchanged); changing that is not this change's business.

### 8. Pages

Wireframes show content and order, not pixels. Buttons in `[ ]`, inputs as `[____]`.

**Home `/`** (signed out): instance name as `<h1>`, the tagline "Katas: small lessons you practise
with your AI coding tool", buttons "Browse katas" and "Sign in" / "Sign up". Signed-in visitors go
to `/dashboard`.

**Sign-up `/signup`**: only when `instance.passwordAuth && instance.selfSignup`; otherwise "Sign-up
is closed on this instance." with a link to sign in. Fields handle, email, password (10+
characters). Above the button: "Your handle is public. Who can see your profile can be changed in
your account." On 202: "Check your inbox: we sent a link to verify your email address." (the api
answers 202 whether or not the email was new, and so does the page). Field errors:
`invalid_handle`, `handle_taken` under handle; `weak_password` under password.

**Verify `/verify-email?token=…`**: posts the token on load. 204 → "Your email address is verified."
with "Sign in". `invalid_token` → "This link is used or expired." with an email field and "Send a
new link". No token → the same resend form.

**Reset `/reset-password`**: without `token`, an email field and "Send reset link" → always "If an
account exists for this address, we sent a link." With `token`: "Set a new password" (new password
twice, compared in the form) → `POST /api/v1/auth/password-reset/confirm {token, password}` → 204
"Password set. Sign in with it." (the api deletes all sessions and does not sign in). The heading
says "Set your password", which reads right for both a reset and an invitation.

**Public profile `/:handle`**:

```
┌───────────────────────────────────────────┐
│ Alice Example          @alice              │
│ Joined November 2026                       │
│                                            │
│ Katas                                      │
│  Worker pool with channels  go · beginner  │
│  Generics in practice       go · advanced  │
└───────────────────────────────────────────┘
```

`GET /api/v1/users/{handle}`; 404 (unknown, or not visible to this viewer: the api answers both
the same) shows the not-found page. Katas from `GET /api/v1/katas?owner={handle}` (published, plus
drafts when the viewer may write them, marked "draft"). A handle that does not match the handle
pattern is not sent to the api at all and shows not-found.

**Account** (`/account/*`), a sub-navigation "Profile · Security · Tokens · Applications":

```
Profile                                  Security
 Handle        [alice______]              Email  alice@example.com  (verified)
  ! Changing it changes your profile        [Send verification link]  <- when unverified
    URL and the git URLs of your             Password
    repositories (/git/alice/...).            Current  [____]  <- when hasPassword
 Display name  [Alice Example]                New      [____]
 Profile visible to                           [ Change password ]
  (•) Instance default (signed-in users)    Linked sign-in methods
  ( ) Everyone                                Dex (dev)  alice@example.com  [Unlink]
  ( ) Signed-in users                        [ Link GitHub ]   <- providers not linked yet
  ( ) Only me and admins
 [ Save ]
```

- Profile: `PATCH /api/v1/me` with only the changed fields; `profileVisibility: null` for "Instance
  default", whose label names `profileVisibilityDefault` from `/me`.
- Security: password change `POST /api/v1/me/password {currentPassword?, newPassword}`; setting a
  first password is offered only when `instance.passwordAuth` and the account has an email. Linking
  is a link to `/api/v1/auth/oidc/{id}/start?mode=link&returnTo=%2Faccount%2Fsecurity`. Unlinking
  asks for confirmation in a `<dialog>`; `last_identity` is shown as "This is your only way to
  sign in. Set a password or link another provider first."
- Tokens:

```
Personal access tokens: for git over HTTPS and scripts. Treat them like passwords.
 Name [laptop git____]  Scopes [x] git:write  [ ] git:read  [ ] katalog   Expires in [90] days
 [ Create token ]
 ┌───────────────────────────────────────────────────────────────┐
 │ Copy your new token now. It is shown only once.               │
 │ katalog_pat_8Hq…                                    [ Copy ]  │
 └───────────────────────────────────────────────────────────────┘
 Name        Scopes     Created     Expires     Last used
 laptop git  git:write  2026-11-24  2027-02-22  never        [Delete]
```

  The token value lives only in a component signal and disappears on navigation; it is never
  stored. Scope help text: `katalog` = "use the api as you (CLI, scripts)", `git:read` = "clone and
  fetch", `git:write` = "also push".
- Applications: table of `GET /api/v1/me/applications` (client name, kind, scopes, resource,
  connected, last used) with "Disconnect" (confirm dialog) → `DELETE …/{id}`.

**Catalogue and search `/katas`**:

```
┌──────────────────────────────────────────────────────────────────┐
│ Katas                                                            │
│ [ concurrency for someone coming from python________ ] [Search] │
│ Language [go__]  Tool [____]  Topic [____]  Difficulty [any ▾]   │
│ At most [__] minutes   Owner [____]   [x] Only katas I have not passed (signed in)
│ ⓘ Semantic search is unavailable right now; results match words only.
│                                                                  │
│ Worker pool with channels                    alice · v1.2.0      │
│ Bounded concurrency with goroutines and channels.                │
│ go · concurrency · beginner · 45 min · MIT                       │
│ ───────────────────────────────────────────────────────────────  │
│ Goroutines for asyncio users                 katalog · v1.0.0    │
│ …                                                                │
└──────────────────────────────────────────────────────────────────┘
```

- All search state is in the URL query (`q`, `language`, `tool`, `topic`, `difficulty`,
  `maxMinutes`, `owner`, `forMe`), so results can be linked and the back button works. Submitting
  the form navigates with the new query; the page reacts to the query signal and calls
  `GET /api/v1/search/katas` with the same parameters and `limit=50`.
- Without any query or filter the same endpoint returns published katas ordered newest first
  (`matchedBy: filters`). *ponytail: one endpoint for browsing and searching; ceiling: the first 50
  katas, no paging (the search api has none). Upgrade path: when nothing is typed, page through
  `GET /api/v1/katas?after=` instead.*
- The notice appears when `semantic` is `unavailable`; nothing is said for `used` or `off`.
- "Only katas I have not passed" sends `forMe=true` and is shown only to signed-in users.
- Difficulty is a `<select>` of `beginner`, `intermediate`, `advanced` (kata-manifest spec);
  language, tool, topic and owner are text inputs (there is no facet api).
- `bad_request` (e.g. `q` over 500 characters) is shown as the envelope message.

**Kata page `/katas/:owner/:name`**:

```
┌────────────────────────────────────────────────────────────────────┐
│ Worker pool with channels                                          │
│ by alice · MIT · go · concurrency · beginner · ~45 min             │
│ Version [v1.2.0 (latest) ▾]   published 2026-11-20 · 5c0ffee        │
│ Bounded concurrency with goroutines and channels.                  │
│ Prerequisites: You can write a Go function and run go test.        │
│ Authors: Alice Example (https://alice.example)                     │
│ 12 attempts started, 5 passed                       (signed in)    │
│                                                                    │
│ [ Start attempt at v1.2.0 ]   Suggested persona: Socratic questioner│
│                                (Create a workspace with it)        │
│ Your attempts: go-worker-pool-1 (needs corrections, 2 of 3) →      │
│                                                                    │
│ Instructions                                                       │
│  …rendered Markdown…                                               │
│ ▸ For your AI teacher (teacher instructions)       <details>       │
│                                                                    │
│ Objectives                                                         │
│  1. At most N jobs run at the same time                            │
│     Bounded concurrency is enforced …                              │
│     Checks: · no more than N goroutines run jobs at once …         │
│  2. …                                                              │
│ Clone the kata: git clone https://www.…/git/alice/go-worker-pool.git│
└────────────────────────────────────────────────────────────────────┘
```

- Everyone: metadata from `GET /api/v1/katas/{owner}/{name}`, versions from `…/versions`. Signed
  out, the content area says "Sign in to read the instructions and checks" with a sign-in link
  carrying `returnTo`, and objectives show title and description only (both are public metadata).
- Signed in: `GET …/versions/{version}` (`latest` unless `?version=` names one) for instructions,
  teacher instructions (when present) and checks; `GET …/attempts` for the counts; the viewer's own
  attempts at this kata from `GET /api/v1/attempts`, filtered by kata in the browser.
- "Start attempt" posts `POST /api/v1/attempts {kata: "alice/go-worker-pool", version}` (version
  only when not the latest) and navigates to `/attempts/{id}`; `git_unavailable` is shown as "Git
  hosting is not reachable right now; nothing was created."
- **Suggested persona**: when the manifest has `suggestedPersona`, the bare form means owner
  `katalog` (as workspaces do). The page asks `GET /api/v1/personas/{owner}/{name}` for its title;
  on 404 (community personas are not offered yet, workspaces spec "Personas") it shows the raw
  reference without a link. With a title it links "Create a workspace with it" to
  `/workspaces/new?persona={owner}/{name}`. It is only a hint; workspaces keep their persona.
- A draft kata (only visible to its writers) shows "Draft: publish a version tag to make it public"
  and no start button.
- Unknown kata → not-found page.

**Attempt `/attempts/:id`**:

```
┌───────────────────────────────────────────────────────────────────┐
│ go-worker-pool-1 · bob                                             │
│ Worker pool with channels (alice) at v1.0.0                        │
│ Status: needs corrections   Progress ███████░░░ 2 of 3             │
│ Started 2026-11-25 · last activity 2026-11-26                      │
│                                                                   │
│ Continue (own attempt only)                                        │
│  katalog resume go-worker-pool-1                         [Copy]   │
│  or: git clone https://www.…/git/bob/go-worker-pool-1.git [Copy]   │
│  Submit from inside the clone: katalog submit            [Copy]   │
│                                                                   │
│ Objectives (latest reviewed submission)                            │
│  ✓ At most N jobs run at the same time                             │
│  ✓ Every result is returned                                        │
│  ✗ Cancellation stops the workers                                  │
│                                                                   │
│ submission/1 · a1b2c3d · 2026-11-26 09:12                          │
│  AI review by bob · self-reported · needs work · 2 of 3            │
│   ✓ bounded-concurrency                                            │
│   ✓ all-results                                                    │
│   ✗ clean-cancellation — leaks the feeder goroutine                │
│   Summary: …                                                       │
│  [ Write a human review ]   (kata writers, not the learner)        │
└───────────────────────────────────────────────────────────────────┘
```

- `GET /api/v1/attempts/{id}`; any signed-in user may read any attempt (no spoiler protection, L3).
- Status labels: `in_progress` "in progress", `submitted` "submitted, waiting for review",
  `needs_corrections` "needs corrections", `passed` "passed". Progress as a `<progress>` element
  with text "2 of 3".
- Commands with a copy button (`navigator.clipboard.writeText`, with a visible "Copied" state and
  a fallback of selecting the text). The "Continue" box only for the learner.
- Trust labels from the review's `trust`: `self_reported` "self-reported", `reviewer` "reviewer",
  `trusted` "trusted".
- **Human review form**, shown under each submission to a signed-in user who may write the kata —
  the kata owner, or an admin for platform katas (owner `katalog`) — and who is not the learner.
  The api is the authority (`forbidden` is shown if the guess is wrong). One row per objective of the
  attempt's version with "met" checkbox and optional comment, a verdict (`passed` / `needs work`; `passed`
  ticks and locks every objective, matching the "Verdict consistency" rule) and a required summary;
  `POST /api/v1/submissions/{id}/reviews {reviewerKind:"human", verdict, objectives:[{id, met,
  comment}], summary}`; on 201 the attempt reloads. The learner's own AI reviews come from their AI
  tool through the CLI or MCP, so the page has no AI review form.

**Workspaces**:

```
/workspaces                                   /workspaces/new
 My workspaces              [ New workspace ]   Name    [my-go-workspace]
 my-go-workspace  Socratic questioner ·         Persona  (•) Socratic questioner
   Claude Code · generated 2026-11-26                       Asks instead of telling …
   ⚠ outdated                                            ( ) Patient beginner coach
 rust-ws          Patient beginner coach ·              ( ) Terse senior reviewer
   Codex                                        Agent    (•) Claude Code  ( ) Codex  ( ) opencode
                                                [ Create workspace ]
```

```
/workspaces/:id
 my-go-workspace
 Persona: Socratic questioner · Agent: Claude Code · generated 2026-11-26 · 5c0ffee
 ⚠ Newer templates are available.                       [ Regenerate ]
 Next steps
  1. Install the CLI         go install gitlab.rand0m.me/…/cmd/katalog@latest   [Copy]
  2. Log in                  katalog login --instance https://www.katalog…      [Copy]
  3. Let git use the CLI     katalog setup-git                                  [Copy]
  4. Clone the workspace     git clone https://www.…/git/bob/my-go-workspace.git [Copy]
  5. Open the folder in Claude Code and say: "start a kata about Go channels".
 Change persona or agent
  Persona [Socratic questioner ▾]  Agent [Claude Code ▾]  [ Regenerate ]
  Your own files in the workspace are kept; generated files are replaced (git pull to get them).
```

- Names are prefilled with `my-workspace` and validated against the repository name rule
  (lowercase letters, digits, single hyphens, 1–100) before sending; the api's
  `invalid_repository`/`repository_exists` appear under the name.
- `?persona=` and `?agent=` preselect a picker entry when they match one listed.
- Regenerate posts `POST /api/v1/workspaces/{id}/regenerate` (with `persona`/`agent` when changed)
  and says "Regenerated: a new commit is on main. Run git pull in your clone." when `changed`, else
  "Already up to date."
- `git_unavailable` on create: "The workspace was created but its files could not be generated
  yet. Press Regenerate in a moment." (api spec: it stays without a generated commit.) The 503
  envelope carries no workspace id, so the page cannot navigate to the new workspace; the message
  links to `/workspaces`, where it is listed and can be opened and regenerated.
- Step 1 uses `instance.cliInstall` (the platform modification below); step 5 uses the agent's title.

**Dashboard `/dashboard`**:

```
┌───────────────────────────────────────────────────────────────────┐
│ Open attempts                                                      │
│  Worker pool with channels  v1.0.0  needs corrections  2 of 3  1d →│
│  Generics in practice       v2.1.0  in progress        0 of 4  3d →│
│ Completed attempts                                                 │
│  Error wrapping             v1.0.0  passed 2026-11-20             →│
│ My katas                                    [ How to write a kata ]│
│  Worker pool with channels  v1.2.0   12 started · 5 passed        →│
│  Generics draft             draft                                 →│
│ My workspaces                                  [ New workspace ]   │
│  my-go-workspace  Socratic questioner · Claude Code               →│
└───────────────────────────────────────────────────────────────────┘
```

- Four independent loads, each section with its own loading and error state:
  `GET /api/v1/attempts?state=open`, `GET /api/v1/attempts?state=completed`,
  `GET /api/v1/katas?owner={me.handle}`, `GET /api/v1/workspaces`.
- "Started · passed" per kata from `GET /api/v1/katas/{owner}/{name}/attempts?limit=1` for each
  published kata in the list. *ponytail: one request per kata (N+1); ceiling: the first 50 of the
  user's katas, fine for an author with a handful. Upgrade path: counts in the catalogue listing.*
- Empty states are calls to action: no attempts → "Find a kata" (→ `/katas`); no workspaces →
  "Create a workspace"; no katas → a pointer to `katalog kata init` (CLI).
- "Last activity" is relative ("1d"), with the absolute time in a `title` attribute and a
  `<time datetime>` element.

**Not found**: "Nothing here." with links to `/` and `/katas`. Used for `**`, unknown katas,
attempts, workspaces and profiles.

### 9. Platform addition: `cliInstall` in the public instance information

The workspace page must tell a learner how to install the CLI. The workspaces change already reads
that hint from `KATALOG_CLI_INSTALL` (default `go install
gitlab.rand0m.me/share/katalog/backend/cmd/katalog@latest`) and renders it into the workspace's
`AGENTS.md`. `GET /api/v1/instance` gains `"cliInstall": "<that value>"`, so both say the same.

**Rejected:** hard-coding the command in the app (wrong as soon as an operator changes the
variable); adding it to the workspace response (the workspaces change owns that shape and it is
an instance fact, not a workspace fact).

### 10. Dev server behind Traefik

- The Angular dev server (Vite underneath) refuses requests whose `Host` header is not
  `localhost` or an IP, answering "Blocked request. This host is not allowed." That protects against
  DNS rebinding, where a hostile web page makes the browser treat the dev server as its own origin.
  Through Traefik the host is `www.<domain>`, so the compose commands add
  `--allowed-hosts www.${BASE_DOMAIN}` (ui) and `--allowed-hosts admin.${BASE_DOMAIN}` (admin-ui).
  Compose substitutes `${BASE_DOMAIN}` from `development/.env`, so the domain stays written down in
  one place. **Rejected:** `"allowedHosts": true` in `angular.json` (turns the protection off);
  a fixed host list in `angular.json` (repeats the domain).
- Live reload: the dev server's client connects back to the page's own host and port (443 through
  Traefik, which passes WebSockets). If verification shows it connecting to `:4400`, add
  `--public-host www.${BASE_DOMAIN}` to the same command; the docs record which was needed.
- No dev proxy configuration: `/api` already reaches the api through Traefik on the same origin.

### 11. Backend touch points

Only Decision 9: `backend/internal/instance/instance.go` (`Handler` takes the install hint),
its test, and `backend/cmd/api/main.go` passing `cfg.CLIInstall` (added by the workspaces
change). Nothing else in the backend changes.

### 12. Checks: `frontend/scripts/check.sh` and `development/dev ui-check`

```sh
#!/bin/sh
# What CI will run for the frontend. Run through development/dev ui-check.
set -eu
cd "$(dirname "$0")/.."
[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund
node_modules/.bin/ng build www
node_modules/.bin/ng build admin
node_modules/.bin/ng test www --watch=false
node_modules/.bin/ng test admin --watch=false
```

- **Build** in the production configuration catches type errors, template errors
  (`strictTemplates`) and bundle budgets (`angular.json` budgets: initial 500 kB warning, 1 MB
  error, the CLI default).
- **Unit tests** with Angular's default runner since v21, **Vitest** in a `jsdom` environment
  (a simulated DOM in Node). It needs no browser, so it runs in the same `node:24-bookworm-slim`
  image as the dev server. **Rejected:** Karma (needs Chrome in the container), Jest (not the
  CLI's default; extra config).
- **No lint step for now.** `angular-eslint` would add a dozen packages and a config whose value,
  on top of strict TypeScript and strict templates, is mostly style. **Rejected for now**, can be
  added when CI is set up. **No end-to-end browser tests**: they need a browser image and a
  running stack; the pages are thin, and the api behaviour they rely on is tested in Go.
- **`development/dev ui-check`** runs the script in a one-off container of the `ui` service:
  `compose --profile ui run --rm --no-deps ui sh scripts/check.sh` (the `ui` service's volumes give
  it `node_modules` and the caches). **`development/dev check`** runs the backend check and then,
  when `frontend/package.json` exists, `ui-check`. When the stack's `ui` service is running at the
  same moment, both write the same `node_modules` only if the lockfile changed; `npm ci` is then
  run by whichever comes first, and the other sees a fresh install.

### 13. Tests worth writing

Small and few, aimed at the logic that would silently break:

- `return-to.spec.ts`: the Go function's table (`/katas` kept; `//evil.example/`,
  `https://evil.example/`, `/\evil`, `javascript:alert(1)`, empty → `/`).
- `api.spec.ts` (with `HttpTestingController`): envelope → `ApiError(status, code, message)`;
  non-envelope 502 → `unavailable`; 401 sets `me` to `null`.
- `markdown.spec.ts`: renders headings and code; through a test host component bound with
  `[innerHTML]`, `<img src=x onerror=alert(1)>` loses `onerror`, `<script>` disappears, a
  `javascript:` link loses its `href`; links get `rel="noopener noreferrer"`.
- `session.spec.ts` / guard: signed out, `authGuard` on `/dashboard` yields
  `/signin?returnTo=%2Fdashboard`.
- `signin.spec.ts`: providers rendered as links with the encoded `returnTo`; password form hidden
  when `passwordAuth` is false; `?error=account_pending` shows its message.
- `kata.spec.ts`: signed out → no content request and the sign-in prompt; signed in → content
  request for `latest`.
- `tokens.spec.ts`: the created token is shown once and gone after the list reloads.
- `admin` app: the CLI's generated `app.spec.ts` stays green.

## Risks / Trade-offs

- [Angular's sanitiser drops content an author meant to show (e.g. `<details>` inside Markdown is
  kept, but `<iframe>` embeds are not)] → Accepted; the instructions are text. A dev-mode console
  warning shows what was stripped.
- [Search shows at most 50 katas] → Recorded with its upgrade path (Decision 8).
- [Dashboard N+1 requests] → Bounded by the author's own katas; upgrade path recorded.
- [Full page load after sign-in] → One reload; buys correct handling of server pages in `returnTo`.
- [Human review form shown to someone the api then refuses] → The guess (owner, or admin for
  platform katas) matches the git-hosting write rule; a refusal is shown, nothing breaks.
- [`npm ci` in `ui-check` and the running `ui` service at the same time] → Both only run it when the
  lockfile is newer than the install; worst case one re-runs it.
- [Angular 22 changes defaults between patch releases] → Versions pinned with `~` in
  `package.json` and the lockfile committed.

## Migration Plan

Nothing to migrate. Creating `frontend/package.json` makes `development/dev up` start `ui` and
`admin-ui` (profile `ui`), as already prepared. Rollback: delete `frontend/`; the stack goes back to
running without the ui profile. The `cliInstall` field is additive.

## Open Questions

None blocking. Production serving of the built apps (static files, SPA fallback to `index.html`,
cache headers) belongs to the packaging work, which is not carried yet.
