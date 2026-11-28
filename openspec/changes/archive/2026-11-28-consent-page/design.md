## Context

Katalog's api is also an OAuth 2.1 **authorization server**: the component that asks the user
"may this application act as you?" and, on Allow, hands the application a short-lived
**authorization code** it exchanges for tokens. The browser-facing part of that is
`GET/POST /oauth/authorize` (`backend/internal/oauth/authorize.go`), which renders one of three
templates from `backend/internal/oauth/web/`:

- `signin.html` when the request carries no Katalog session cookie,
- `consent.html` when it does,
- `error.html` when the request cannot be trusted enough to redirect anywhere (unknown `client_id`,
  a `redirect_uri` the client never registered).

The pages are **server-rendered** (Go `html/template`, embedded with `//go:embed web`), not part of
the Angular app, on purpose: the consent decision must not depend on a large JavaScript bundle, and
the page is served with a strict **content security policy** (CSP: a response header telling the
browser which scripts, styles, images, frames … the page may load; anything else is blocked).

A worked example of the flow, with the values the tests use:

```text
1. Claude Code opens the browser at
   https://www.katalog.acmealias.org/oauth/authorize?response_type=code&client_id=0b6e…&
     redirect_uri=http%3A%2F%2Flocalhost%3A61489%2Fcallback&code_challenge=…&code_challenge_method=S256&
     state=xyz&scope=katalog&resource=https%3A%2F%2Fwww.katalog.acmealias.org%2Fmcp
2. No session cookie → sign-in page. ruben types email + password, presses "Sign in".
3. Signed in → consent page: "Claude Code wants to access your account @ruben …". ruben presses Allow.
4. 302 to http://localhost:61489/callback?code=…&state=xyz&iss=https://www.katalog.acmealias.org
```

What the owner asked for on 2026-11-28: the pages get Katalog's look (top bar with the dumbbell and
"Katalog", Katalog fonts and colours, dark mode, one centred card), the consent card gets a clearer
structure, and everything works **without JavaScript** while keeping every security property.

### Which pages exist (and which the request named that do not)

The request listed "authorize consent, `/device` code entry, the success page ("you can close this
window"), error pages". Looking at the code:

- **Consent, sign-in, error**: server-rendered by the api, as above. In scope.
- **`/device`** (where a user types the code `WDJB-MJHT` that `katalog login` prints) is **not**
  server-rendered: it is the Angular page `frontend/projects/www/src/app/pages/device/device.ts`,
  talking to `GET /api/v1/auth/device/{userCode}` and `POST …/approve|deny`. It already has
  Katalog's look (it is the web app). It already shows the confirmed code large and monospaced
  (`.code { font-size: 2.25rem }` on `kit-mono`); this change makes the **input** match (Decision 8).
- **"You can close this window"**: there is no such api page. The closest is the CLI's own loopback
  callback page (`callbackPage` in `backend/internal/cli/oauth.go`, served by the CLI on
  `127.0.0.1:<port>`), which the owner's in-flight change `cli-device-login` deletes together with
  the loopback login. The web device page's own success text ("Your terminal is logged in. You can
  close this page.") is Angular and already styled. Nothing to do here.

## Goals / Non-Goals

**Goals:**
- One layout for all OAuth pages; Katalog tokens; dark mode via `prefers-color-scheme`.
- A consent card a beginner can read in five seconds: who asks, from where, for which account, to do
  what, and where they will end up.
- Sign-in and sign-out on these pages without JavaScript.
- A CSP at least as strict as before (it gets stricter), framing still refused, cross-origin form
  posts still refused.

**Non-Goals:**
- A manual light/dark switch (the web app has one in its user menu, stored in `localStorage`;
  without JavaScript there is nothing to read it with, and a cookie for it is not worth the code).
- Remembering consent ("don't ask again"): the spec asks for consent on every request; unchanged.
- An allow-list of "known" third-party clients (Decision 3).

## Decisions

### Decision 1: Rendered before / after

Before (light mode, Claude Code registered dynamically, as it rendered until now):

```text
┌──────────────────────────────────────────────────────────────┐
│ Claude Code                                                  │   ← <h1>, browser default font
│ wants to use your Katalog account ruben                      │
│  • Use Katalog on your behalf: browse and manage katas and   │
│    your profile (not account security settings).            │
│ For: Katalog MCP server                                      │
│ You will be sent back to localhost:61489                     │
│ "Claude Code" is the name the application gave itself;      │
│ Katalog has not verified it.                                 │
│ [Allow] [Deny]                                               │
│                                                              │
│ Not ruben? Sign out   ← a <button> that did nothing w/o JS   │
└──────────────────────────────────────────────────────────────┘
```

After (light mode; the same request, and below it the origin line of a client that uses a client
ID metadata document):

```text
┌──────────────────────────────────────────────────────────────────────┐
│ ⚲ Katalog                                                            │  top bar, white, 1px border
└──────────────────────────────────────────────────────────────────────┘

        ┌──────────────────────────────────────────────────┐
        │ Claude Code                                      │  2rem, 600
        │ ⓘ Unverified application: it registered itself   │  small, muted, neutral icon
        │                                                  │
        │ wants to access your account                     │
        │ ┌──────────────────────────────────────────────┐ │
        │ │ (R) @ruben               Not you? Sign out   │ │  sunken strip
        │ └──────────────────────────────────────────────┘ │
        │ WHAT IT CAN DO                                   │
        │ 📖 Use Katalog as you: katas, attempts, reviews  │  primary-blue icons
        │    and your profile                              │
        │ ⛨̸ Cannot change your account security:           │  muted, neutral icon
        │    password, sign-in methods, tokens and         │
        │    connected applications                        │
        │ ⚠ "Claude Code" is the name the application gave │  warn tone
        │    itself; Katalog has not verified it.          │
        │ For: Katalog MCP server · You will be sent back  │  0.8125rem, muted
        │ to localhost:61489 (an app on this computer)     │
        │                                                  │
        │ [      Allow      ]  [      Deny       ]         │  primary | secondary, gap .75rem
        └──────────────────────────────────────────────────┘

  origin line variants:   ✔ from claude.ai            (green check: metadata document)
                          ✔ Built into Katalog         (green check: katalog-cli)
```

In dark mode the same structure uses the dark token set (`--color-bg: #0e1116`, card
`#161a20`, primary `#7ab4ff`).

### Decision 2: Shared layout with `{{template "head"}}` / `{{template "foot"}}`

`layout.html` defines `head` (doctype, `<title>…· Katalog</title>`, the stylesheet link, the top
bar, `<main><div class="card">`) and `foot` (closing tags). Each page is
`{{template "head" "Title"}} … {{template "foot"}}`. This is the pattern `head.html` already used,
extended with the top bar and card; the file is renamed so its name says what it is.

*Rejected:* Go 1.6+ `{{block}}` with one base template and per-page `{{define "content"}}`. With
all pages parsed into one `template.Template` (one `ParseFS`), every page would redefine the same
`content` name and the last one parsed would win; that needs one template set per page. More code
for the same output.

### Decision 3: "Verified" means "Katalog established it", nothing else

The oauth package knows three kinds of clients (`Client.Kind` in `backend/internal/oauth/models.go`):

| kind | example `client_id` | how Katalog learned the name | what is proven |
|---|---|---|---|
| `builtin` | `katalog-cli` | hard-coded in Katalog | everything: it is Katalog's own client |
| `metadata_document` (CIMD) | `https://claude.ai/oauth/mcp-oauth-client-metadata` | fetched that URL over https (public addresses only, no redirects) | the document is served from `claude.ai`, and its `client_id` equals the URL |
| `dynamic` (DCR) | `0b6e…` (a UUID Katalog generated) | the client POSTed `{"client_name":"Claude Code", …}` to `/oauth/register` | nothing; anyone can register any name |

The origin line therefore says:

- `builtin`: "Built into Katalog" with a check mark.
- `metadata_document`: "from claude.ai" (the `client_id` URL's host) with a check mark. The check
  says the **host** is proven, not that the application is good: whoever controls `claude.ai`
  published this client. The name inside the document is still the publisher's own claim, but it is
  bound to a host the user can judge.
- `dynamic`: "Unverified application: it registered itself" with a neutral info icon, plus the
  existing warning sentence that the name is self-given. **No host is shown at all**: a DCR client
  could send `client_uri: "https://claude.ai"` in its registration, and printing that as "from
  claude.ai" would be exactly the impersonation the line is meant to prevent. (Katalog does not
  store `client_uri` anyway.)

Whether a given tool appears verified is the tool's choice of registration: a tool that uses a
client ID metadata document gets the check, one that registers dynamically does not.

*Rejected:* an allow-list of well-known client names or redirect hosts ("Claude Code", "Cursor")
that earns a check. Names are free text in DCR, so a list keyed on names verifies nothing; a list
keyed on redirect URIs fails for loopback redirects (`http://localhost:61489/callback` is what
*every* local tool uses). And somebody would have to maintain it.

*Rejected:* showing the redirect URI's host as the origin for DCR clients. For the common case it is
`localhost`, which says nothing about who the application is; the redirect target is already in the
details line, with the right wording (Decision 5).

### Decision 4: The permission list is derived from scopes, plus one fixed "cannot" line

Each requested scope becomes one line with an icon (lucide icons, the web app's icon set, inlined as
SVG):

| scope | icon | text |
|---|---|---|
| `katalog` | book | Use Katalog as you: katas, attempts, reviews and your profile |
| `git:read` | download | Clone and fetch the repositories you can read |
| `git:write` | upload | Push to the repositories you can write to |

and always, last, muted, with a crossed-out shield: "Cannot change your account security: password,
sign-in methods, tokens and connected applications". That line is true for **every** OAuth token by
the oauth spec's "Bearer scope and session-only endpoints": personal access tokens, connected
applications, device approval, password, linked identities and admin refuse bearer requests with
`session_required`. Showing it tells the user the worst case is bounded.

The instance name in the `katalog` line comes from the instance settings ("Katalog" by default), as
the existing "For: Katalog MCP server" did.

`scopeDescription` (the longer sentences) stays as it is: it is also the `description` field of
`GET /api/v1/auth/device/{userCode}`, which the web device page shows; changing it would change
that API for a layout reason.

*Rejected:* listing all scopes with check/cross marks (e.g. "✗ push to repositories" when only
`katalog` is asked). Longer, and "cannot push" next to "can use Katalog as you" invites the question
why the app would want that; the consent card shows what is asked, plus the one boundary every token
has.

### Decision 5: Where you will be sent: loopback, private-use scheme, website

The details line names the redirect target and what kind of place it is
(`redirectTarget` in `authorize.go`):

| `redirect_uri` | shown | note |
|---|---|---|
| `http://localhost:61489/callback` | `localhost:61489` | an app on this computer |
| `http://127.0.0.1:19876/cb`, `http://[::1]:5000/cb` | host and port | an app on this computer |
| `cursor://anysphere.cursor-mcp/oauth/callback` | `cursor://anysphere.cursor-mcp` | an app on this computer |
| `https://claude.ai/api/mcp/auth_callback` | `claude.ai` | a website |

"Loopback" is the address range (`127.0.0.0/8`, `::1`, and the name `localhost`) that only the same
computer can reach: a code sent there can only be picked up by a program running on the machine the
browser runs on. A **private-use scheme** (`cursor://…`) is handled by whatever application
registered that scheme with the operating system, also on this computer. Anything else (`https`
with a public host) leaves the machine, so it is "a website". The redirect rules themselves
(spec "Redirect URIs") are unchanged; this is wording only.

The resource (RFC 8707 "resource indicator": which Katalog service the token will be valid for)
becomes "For: Katalog MCP server" for `…/mcp` and "For: Katalog API" for `…/api`, as before; with
no `resource` the part is left out.

### Decision 6: Sign-in and sign-out as plain HTML forms

**Sign-out.** The "Not you? Sign out" control is

```html
<button type="submit" form="consent" formaction="/oauth/signout" class="link">Sign out</button>
```

`form="consent"` attaches the button to the Allow/Deny form even though it sits in the account strip
above it, and `formaction` overrides that form's `action` for this one button. So pressing it POSTs
the consent form's hidden fields (`response_type`, `client_id`, `redirect_uri`, `code_challenge`,
`code_challenge_method`, `state`, `scope`, `resource`) to `/oauth/signout`, **without** a `decision`
(the button has no `name`). The handler validates the request like `/oauth/authorize` does, calls
`identity.Service.SignOut` (deletes the session row, publishes "sessions ended", clears the cookie
with and without `Domain`), and answers:

```text
HTTP/1.1 303 See Other
Location: /oauth/authorize?client_id=0b6e…&code_challenge=…&code_challenge_method=S256&
          redirect_uri=http%3A%2F%2Flocalhost%3A61489%2Fcallback&resource=…&response_type=code&scope=katalog&state=xyz
Set-Cookie: katalog_session=; Max-Age=0; …
```

The browser follows with a GET, has no session any more, and sees the sign-in page for the same
request. `303` (not `302`) guarantees the follow-up is a GET.

**Sign-in.** The password form posts `email`, `password` and the same hidden fields to
`/oauth/signin`. The handler calls `identity.Service.PasswordSignIn`, which is the old body of
`Login` (instance setting check, constant-time miss via `DummyHash`, verified email, pending /
disabled, first-admin bootstrap, session cookie) returning sentinel errors instead of writing JSON.
Success: `303` to `/oauth/authorize?…`, which now shows the consent page. Failure: the sign-in page
again, with the status the JSON endpoint uses (401 for wrong credentials, 403 otherwise), the email
kept and one message:

| error | message |
|---|---|
| `ErrInvalidCredentials` | Wrong email or password. |
| `ErrEmailUnverified` | Your email address is not verified yet. Please use the link in the email we sent you. |
| `ErrPending` | Your account is waiting for approval by an administrator. |
| `ErrDisabled` | Your account is disabled. |
| `ErrPasswordAuthDisabled` | Password sign-in is disabled on this instance. |

(the same texts `oauth.js` used). The password is never echoed.

**Why identity keeps its spec.** "Password sign-in" says *the system* signs a user in with email and
password and that unknown email and wrong password produce the same response; "Browser sessions"
says signing out deletes the session and clears both cookies. Both form endpoints use exactly that
code, so the requirements hold as written; their scenarios describe the JSON endpoint's status codes
and stay true.

**How oauth reaches identity.** `oauth.Server` gets a field `Sessions` of a two-method interface
(`PasswordSignIn`, `SignOut`) that `*identity.Service` satisfies; `cmd/api/main.go` sets
`oauthSrv.Sessions = svc`. Tests use a fake. oauth already imports identity (for `UserFrom`), so
this adds no new dependency direction.

*Rejected:* linking "Sign in" to the web app's `/signin?returnTo=/oauth/authorize?…`. One sign-in UI
would be nice, but `/signin` is the Angular app: JavaScript again, and a bundle download on the page
that is supposed to be lean.

*Rejected:* making the JSON endpoints also accept `application/x-www-form-urlencoded`. Then
`/api/v1/auth/login` would have to answer HTML or redirects for form posts and JSON otherwise, and
the error page would live in identity. Two small handlers in oauth that own the pages are simpler.

*Rejected:* a `decision=signout` value on `POST /oauth/authorize`. It works, but "decision" would no
longer mean the consent decision, and a sign-out route of its own is easier to read in the route list
and the spec.

*Rejected:* a GET link for sign-out. A GET that changes state can be triggered by any `<img>` on any
site; the identity spec's cross-origin requirement forbids state changes on safe methods.

### Decision 7: Security properties, one by one

- **CSRF (cross-site request forgery: another site making the user's browser submit a form to
  Katalog).** Katalog does not use CSRF tokens anywhere; it uses Go's `http.CrossOriginProtection`
  (`identity.CrossOrigin`), which refuses unsafe requests whose `Sec-Fetch-Site` header (sent by all
  current browsers) says `cross-site`/`same-site`, or whose `Origin` does not match the host. The
  two new routes are wrapped exactly like `/oauth/authorize`
  (`session(...)` = `identity.CrossOrigin(identity.Authenticate(svc, h))`). Covered by tests: a
  cross-site POST to `/oauth/signin` signs nobody in, one to `/oauth/signout` keeps the session.
  The sign-in form is also protected against **login CSRF** (an attacker signing the victim into the
  attacker's account) by the same check. The session cookie stays `SameSite=Lax`.
- **No JavaScript, stricter CSP.** `oauth.js` is gone, so `script-src` and `connect-src` go. Icons
  are inline `<svg>` elements, which CSP does not govern (they are markup, not loaded resources), so
  `img-src` goes too. The templates contain no `style="…"` attributes (a test checks), so
  `style-src 'self'` (the external `/oauth/assets/oauth.css`) suffices without `'unsafe-inline'`,
  hashes or nonces. New policy:
  `default-src 'none'; style-src 'self'; base-uri 'none'; frame-ancestors 'none'`.
- **Clickjacking** (a site showing Katalog's consent page in an invisible frame and tricking a click
  on Allow): `frame-ancestors 'none'` and `X-Frame-Options: DENY`, unchanged, also on the new 303
  answers.
- **Open redirect.** Sign-in and sign-out only ever redirect to the relative URL
  `/oauth/authorize?…`, built from the eight known parameters (`authorizeURL`); never to a URL taken
  from the form. And both validate the request first (unknown client or unregistered redirect URI →
  error page, as on `/oauth/authorize`).
- **`no-store`, `no-referrer`, `nosniff`** unchanged.

*Rejected:* adding `form-action 'self'`. It looks like a free tightening, but Chrome applies
`form-action` to the **redirects** that follow a form submission: pressing Allow posts to
`/oauth/authorize` (same origin, allowed), whose `302` to `http://localhost:61489/callback` would
then be blocked, breaking every login. Listing redirect targets in the policy per request is
possible but fragile; the forms only ever post to fixed same-origin paths in our own templates.

*Rejected:* inlining the CSS into each page with a CSP hash. It saves one request, but the hash has to
be recomputed and kept in sync with every CSS edit, and the stylesheet is cached for an hour anyway.

### Decision 8: Fonts and tokens

The web app's fonts (Roboto Condensed and JetBrains Mono, variable) are **self-hosted** through the
npm packages `@fontsource-variable/*`, bundled by the Angular build into hashed file names under the
web app. Serving them from the api would mean copying the woff2 files into the Go module and keeping
them in sync with the npm versions, for two pages. Not trivial enough: the OAuth stylesheet uses the
stack `'Roboto Condensed', system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Arial,
sans-serif` (the font where it is installed locally, the system UI font otherwise) and the
equivalent mono stack.

The colour tokens are copied by hand from `frontend/projects/shared/src/styles/_tokens.scss` into
`oauth.css`, only the ones the pages use, light set on `:root` and dark set under
`@media (prefers-color-scheme: dark)`. They are not generated: the Go module does not build the
frontend, and twenty values drifting is a small risk compared with a build step across the two
toolchains. The file says where they come from.

**Device page input.** `.code-input` on the `/device` code field: `--font-size-2xl`, monospace
(`kit-mono`), letter-spacing `0.2em`, uppercase display. Purely visual: the value is sent as typed,
and the api already compares codes ignoring case and non-letters. The web-app spec's "Device approval
page" ("sees the code prominently") already covers this; no delta.

## Risks / Trade-offs

- [Tokens drift from the web app] → the stylesheet names its source file; colours change rarely.
- [System font instead of Roboto Condensed on most machines] → acceptable for two short pages;
  revisit if the owner wants pixel parity (copying two woff2 files would do it).
- [Old browsers without `Sec-Fetch-Site` and without `Origin` on form posts] → cross-origin protection
  lets requests without either header through (by design, for non-browser clients); every browser
  that runs today sends at least `Origin` on cross-origin POSTs.
- [A user with JavaScript disabled previously could not sign in; now they can] → intended.
