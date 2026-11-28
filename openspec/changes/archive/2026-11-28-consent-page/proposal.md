## Why

When an AI coding tool connects to Katalog, the learner's browser lands on pages that the **api**
renders itself, not on the Angular web app. These are the pages of Katalog's OAuth authorization
server (OAuth is the protocol by which an application such as Claude Code asks "may I act as this
user?" and the user answers in the browser):

| page | address | when it appears |
|---|---|---|
| sign-in | `GET /oauth/authorize?client_id=…` | the browser has no Katalog session yet |
| consent | the same address | the browser is signed in; the user is asked to Allow or Deny |
| error | the same address | the request names an unknown client, a redirect address the client never registered, … |

They live in `backend/internal/oauth/web/*.html` and are Go `html/template` files embedded into the
`api` binary. Until now they looked like a bare HTML document: the client's name as a plain heading,
the scopes as raw bullet sentences, two default buttons, no Katalog branding at all. A learner who
types `claude mcp add katalog https://www.katalog.acmealias.org/mcp` and is sent to this page sees
nothing that tells them it is really Katalog asking. On a page whose whole job is to make a security
decision understandable, that is a problem: the user should recognise the site, recognise the
application, see which account is about to be handed over, and understand what it will be allowed to
do.

The pages also depended on JavaScript: `oauth.js` submitted the password form as JSON to
`/api/v1/auth/login` and implemented "Sign out" with `fetch`. Without JavaScript (a hardened browser,
a text browser, a script blocker) a learner could neither sign in nor sign out there. The owner
decided on 2026-11-28 that these pages get Katalog's look and work **without any JavaScript**.

## What Changes

- **One shared layout** for every OAuth page (`backend/internal/oauth/web/layout.html`): a top bar
  with the dumbbell mark (the same drawing as `frontend/projects/www/public/favicon.svg`, without the
  blue tile around it) and the word "Katalog", then the content in **one centred card**. Colours are
  Katalog's design tokens (copied from `frontend/projects/shared/src/styles/_tokens.scss`), with the
  dark set applied through `prefers-color-scheme: dark`.
- **The consent card is redesigned.** For Claude Code connecting to the MCP server it reads, top to
  bottom: "Claude Code" large; a small origin line ("from claude.ai" with a green check mark, or
  "Unverified application: it registered itself" with a neutral info icon); "wants to access your
  account"; an avatar circle with the handle's initial, `@ruben`, and "Not you? Sign out"; a short
  icon list of what the application can do, ending with what it **cannot** do (account security
  settings); a small details line "For: Katalog MCP server · You will be sent back to
  **localhost:61489** (an app on this computer)"; and Allow (primary) and Deny (secondary) side by
  side.
- **Sign-in and sign-out work without JavaScript.** Two new form endpoints on the root mux, next to
  `/oauth/authorize`:
  - `POST /oauth/signin`: the sign-in page's password form posts there (email, password, and the
    authorization request as hidden fields). On success it answers `303 See Other` to
    `/oauth/authorize?…`, now signed in, which shows the consent page. On failure it shows the
    sign-in page again with the reason and the email address kept.
  - `POST /oauth/signout`: the consent page's "Sign out" button submits the consent form's hidden
    fields there. It ends the session and answers `303` to the same `/oauth/authorize?…`, which
    now shows the sign-in page.
  - `oauth.js` is deleted; `/oauth/assets/oauth.js` answers 404.
- **The content security policy is tightened** from
  `default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; frame-ancestors 'none'`
  to `default-src 'none'; style-src 'self'; base-uri 'none'; frame-ancestors 'none'`. No scripts,
  no `fetch`, no images (icons are inline SVG), only the same-origin stylesheet
  `/oauth/assets/oauth.css`. `X-Frame-Options: DENY`, `Cache-Control: no-store`,
  `Referrer-Policy: no-referrer` stay.
- **identity** exposes the password check and the sign-out it already had as two methods,
  `PasswordSignIn` and `SignOut`, so the JSON endpoints (`/api/v1/auth/login`, `/logout`) and the
  new form endpoints share one implementation. No behaviour of the JSON endpoints changes.
- **Web device page** (`/device` in the Angular app, `frontend/projects/www/src/app/pages/device/device.ts`):
  the code input is now as large and monospaced as the confirmed code it leads to.

## Capabilities

### New Capabilities

_None._

### Modified Capabilities

- `oauth`: "Sign-in and consent" now names the form endpoints, the client origin and verification
  rule, the sign-out control, the permission and redirect wording, and cross-origin refusal of the
  new forms; a new requirement "Authorization page presentation" fixes the shared layout, the
  dark variant, the absence of JavaScript and the content security policy.

`identity` keeps its requirements: "Password sign-in" and "Browser sessions" are written about the
system, not about one endpoint, and both form endpoints obey them unchanged (design.md Decision 6).
`cli` is not touched; the owner's in-flight `cli-device-login` change modifies only `cli`
requirements, so the two changes do not overlap.

## Impact

- `backend/internal/oauth/web/`: `layout.html` (new, replaces `head.html`), `consent.html`,
  `signin.html`, `error.html`, `oauth.css` rewritten; `oauth.js` deleted.
- `backend/internal/oauth/web.go`: template function `icon`, inline SVG icons, `pageCSP`; the
  assets handler serves only `oauth.css`.
- `backend/internal/oauth/authorize.go`: consent data (origin, initial, permissions, redirect note),
  `SignIn` and `SignOut` handlers, `authorizeURL` and `hiddenFields` helpers.
- `backend/internal/oauth/server.go`: `Sessions` interface and field; `routes.go`: the two routes.
- `backend/internal/identity/auth.go`: `PasswordSignIn`, `SignOut`, three sentinel errors; `Login`
  and `Logout` use them.
- `backend/cmd/api/main.go`: `oauthSrv.Sessions = svc`.
- Tests: `backend/internal/oauth/authorize_test.go` (render, CSP, verified marks, redirect wording),
  `backend/internal/oauth/signin_test.go` (new: form sign-in and sign-out, cross-origin refusal).
- `frontend/projects/www/src/app/pages/device/device.ts`: code input style.
- No database, MCP, CLI or deployment change; Traefik and nginx already route all of `/oauth/` to
  the api.
