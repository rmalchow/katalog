## Context

F1 `platform-core` (being implemented in parallel) gives the api:

- `internal/config`: `config.LoadAPI()` reads every `KATALOG_*` variable into `config.API` with an
  error-collecting loader (`str`, `required`, `boolean`, `duration`, `oneOf`, `httpURL`); an empty
  value counts as unset; the profile (`KATALOG_PROFILE=saas|selfhosted`) only picks defaults.
- `internal/db`: `db.Open`, `db.Migrate` (goose, embedded `backend/migrations/*.sql`, advisory
  lock), `db.Model` (UUIDv7 `ID`, `CreatedAt`, `UpdatedAt`), `dbtest.New(t)` (a migrated schema per
  test).
- `internal/httpx`: `WriteJSON`, `ReadJSON` (strict, 1 MiB), the error envelope
  `{"error":{"code","message"}}`, `NotFound`, `Internal`.
- `internal/instance`: the single `instance_settings` row (`name`, `password_auth`, `self_signup`,
  legal links), seeded from configuration on first start, served at `GET /api/v1/instance`.
- `internal/server`: `server.Run(Options, *http.ServeMux)` adds `/livez` and `/readyz` to the mux it
  is given.

The dev stack (`development/docker-compose.yml`) already passes the api `KATALOG_PUBLIC_URL`
(`https://www.${BASE_DOMAIN}`), `KATALOG_SMTP_HOST=mailpit` and `KATALOG_SMTP_PORT=1025`, which
nothing reads yet; F1 deliberately left them for this change. Traefik routes `/api` on both
`www.${BASE_DOMAIN}` and `admin.${BASE_DOMAIN}` to the api, and `mail.${BASE_DOMAIN}` to Mailpit.

The foundation proposal fixed the shape: three independent switches (password auth, self-signup
which needs password auth, zero or more IdPs each with provisioning off / on / on with approval),
account linking, browser sessions, roles admin and user, a first admin bootstrapped from
configuration, email as an optional outbound interface, handles rather than real names, and a
per-user profile visibility with an instance default (`public` on the SaaS, typically `signed_in`
or `private` self-hosted).

Words used below, each explained once:

- **Handle**: the public, unique, lowercase user name used in URLs (`/ruben`).
- **Identity**: one way to prove who you are. Here: a password, or an OIDC subject at an IdP.
- **IdP / OIDC**: an *identity provider* is an external login service; *OpenID Connect* is the
  protocol. The browser is sent to the IdP, the person logs in there, the IdP sends the browser back
  to us with a one-time *code*, and the api exchanges that code (server to server, with the client
  secret) for an *ID token*: a signed JSON Web Token stating `iss` (the IdP), `sub` (a stable id of
  the person at that IdP), `aud` (our client id), `email`, `email_verified`, `preferred_username`.
- **Provisioning**: creating a local user the first time an unknown person logs in at an IdP.
- **Pending account**: a user created by provisioning in `approval` mode, who cannot sign in until
  an admin approves them.
- **Session**: the server-side record that a browser is signed in as a user.

## Goals / Non-Goals

**Goals:**

- Every combination of the switches works, from "SaaS: anyone signs up with a password or Google"
  to "company: only our Keycloak, every new person approved by an admin".
- A self-hosted instance can be set up from nothing with only environment variables: no SQL, no
  shell into a container, no mail server required.
- Secrets (password hashes, session tokens, email links, OIDC client secrets) are never stored or
  logged in a form that grants access if read, with one explicit, documented exception: without
  SMTP, email links are written to the operator's log.
- Everything is testable with `dbtest` and `httptest`, including the OIDC flow against a fake IdP.

**Non-Goals:**

- Bearer tokens of any kind: OAuth access tokens, personal access tokens, CLI login (F3). The
  session middleware is written so F3 can add a second way to resolve the user, nothing more.
- UI. The web pages the api redirects to or links in emails (`/signin`, `/verify-email`,
  `/reset-password`) are built by F5 `web-app`; this change fixes their paths and query parameters.
- Changing one's email address (needs a re-verification flow of its own), account deletion, data
  export, rate limiting, editing instance settings at runtime: listed as uncarried in the
  foundation split or deferred to F6.
- Sharing a session between `www.` and `admin.` hosts (see "Cookie scope" below).

## Decisions

### Package layout

```
backend/internal/identity/
  models.go      User, OIDCIdentity, Session, EmailToken, Role, Status, Visibility
  handle.go      ValidHandle, reserved words, DeriveHandle
  password.go    HashPassword, CheckPassword (argon2id, PHC string)
  service.go     Service struct: DB, Mail, Config (identity.Config: PublicURL, SessionTTL,
                 BootstrapAdmins, copied from config.API by cmd/api); signIn (status checks,
                 bootstrap, session)
  session.go     create/lookup/delete sessions, cookie, Authenticate middleware, UserFrom,
                 RequireUser, RequireAdmin
  tokens.go      email tokens: issue (with 60 s throttle), consume
  auth.go        signup, login, logout, verify, resend, password reset (handlers)
  oidc.go        provider registry, /auth/providers, /auth/oidc/{provider}/start and /callback
  me.go          GET/PATCH /me, POST /me/password, DELETE /me/identities/{id}
  admin.go       /admin/users endpoints
  routes.go      Mount(mux): the only place that knows URL patterns
backend/internal/mail/      Sender interface, SMTP sender, log sender, the message texts;
                            mail/mailtest: an in-memory Recorder for tests
backend/internal/profiles/  effective visibility, GET /api/v1/users/{handle}
```

One package `identity` rather than `users`, `auth`, `sessions`, `oidc` packages: the pieces share
the `User` type, the session cookie and the sign-in rules, and splitting them would only create
import cycles or an extra "types" package. `profiles` is separate because it is a separate
capability that later grows (scores, stars, katas on the profile) and only *reads* identity.
`mail` is separate because F3 and later changes send mail too.

Rejected: a generic auth library (authboss, goth, Ory Kratos as a sidecar). Kratos would be a second
service with its own database and UI flows for self-hosters to run; goth/authboss bring their own
session and storage abstractions that fight GORM and our error envelope. The pieces we need are
small and well understood: argon2 from `x/crypto`, OIDC from `go-oidc`, cookies from `net/http`.

### Schema

`backend/migrations/00002_identity.sql`:

```sql
-- +goose Up
CREATE TABLE users (
    id                 uuid        PRIMARY KEY,
    handle             text        NOT NULL UNIQUE
                                   CHECK (handle ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(handle) BETWEEN 2 AND 39),
    email              text        CHECK (email = lower(email)),
    email_verified_at  timestamptz,
    display_name       text        NOT NULL DEFAULT '',
    password_hash      text,
    role               text        NOT NULL DEFAULT 'user'  CHECK (role IN ('admin', 'user')),
    status             text        NOT NULL DEFAULT 'active' CHECK (status IN ('pending', 'active', 'disabled')),
    profile_visibility text        CHECK (profile_visibility IN ('public', 'signed_in', 'private')),
    created_at         timestamptz NOT NULL,
    updated_at         timestamptz NOT NULL,
    CHECK (password_hash IS NULL OR email IS NOT NULL)
);
CREATE UNIQUE INDEX users_email_key ON users (email);

CREATE TABLE oidc_identities (
    id         uuid        PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider   text        NOT NULL,
    subject    text        NOT NULL,
    email      text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (provider, subject),
    UNIQUE (user_id, provider)
);

CREATE TABLE sessions (
    id         uuid        PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash bytea       NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);

CREATE TABLE email_tokens (
    id         uuid        PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose    text        NOT NULL CHECK (purpose IN ('verify_email', 'reset_password')),
    token_hash bytea       NOT NULL UNIQUE,
    email      text        NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);
CREATE INDEX email_tokens_user_id_idx ON email_tokens (user_id);

-- +goose Down
DROP TABLE email_tokens;
DROP TABLE sessions;
DROP TABLE oidc_identities;
DROP TABLE users;
```

Three example rows of `users` after a few days on the dev stack:

| handle    | email               | email_verified_at | password_hash        | role  | status  | profile_visibility |
|-----------|---------------------|-------------------|----------------------|-------|---------|--------------------|
| `admin-2` | `admin@example.com` | 2026-11-24 10:02  | NULL                 | admin | active  | NULL (default)     |
| `ruben`   | `ruben@example.org` | 2026-11-24 10:15  | `$argon2id$v=19$…`   | user  | active  | `private`          |
| `alice`   | `alice@example.com` | 2026-11-24 11:40  | NULL                 | user  | pending | NULL               |

`admin-2` came from Dex (the derived handle `admin` is reserved, so it got a suffix) and was made
admin by the bootstrap rule; `ruben` signed up with a password; `alice` logged in through Dex while
its provisioning was `approval`.

Choices inside the schema:

- **Password hash as a nullable column on `users`**, not its own identity row. A user has at most
  one password, and password login is by email, which is already on `users`. The check
  `password_hash IS NULL OR email IS NOT NULL` keeps "password but no way to type a login"
  impossible. Rejected: one polymorphic `identities` table with `kind IN ('password','oidc')` and
  nullable `password_hash` / `provider` / `subject`. Every query would filter on `kind`, half the
  columns would be NULL in every row, and the unique constraints become partial indexes.
- **Email nullable and unique when present.** Password users always have one. OIDC users have one
  only if the IdP *verified* it (see provisioning). PostgreSQL unique indexes allow many NULLs,
  which is exactly "unique when present". Emails are lowercased on input and the check enforces it,
  so `Ruben@Example.org` and `ruben@example.org` are one address. (Strictly, the local part of an
  address may be case-sensitive; no mail provider that matters treats it so, and a duplicate
  account is the worse failure.)
- **Handles checked in SQL too.** The Go validator is the real gate (it also knows the reserved
  words); the `CHECK` stops a bug or a hand-written `UPDATE` from storing a handle that breaks URLs.
- **`UNIQUE (user_id, provider)`**: one identity per IdP per user. Linking a second Google account
  to the same user is a corner case that would complicate every "which account?" UI for nothing.
- **Tokens stored as SHA-256 hashes** (`token_hash bytea`). The token itself is 32 random bytes,
  base64url-encoded (43 characters), and exists only in the cookie or the email link. A leaked
  database backup therefore yields no usable session or reset link. SHA-256 (fast) is right here,
  unlike for passwords: the input is 256 random bits, so there is nothing to guess.
- **`ON DELETE CASCADE`** everywhere: rejecting a pending user deletes its identities, sessions and
  tokens in one statement. No soft deletes (F1: "make deletion real").

`backend/migrations/00003_profile_visibility.sql` adds the instance default:

```sql
-- +goose Up
ALTER TABLE instance_settings
    ADD COLUMN profile_visibility text NOT NULL DEFAULT 'public'
        CHECK (profile_visibility IN ('public', 'signed_in', 'private'));

-- +goose Down
ALTER TABLE instance_settings DROP COLUMN profile_visibility;
```

The column default only fills rows that existed before the migration (dev databases); a fresh
instance's row is inserted by `instance.EnsureSeeded` with the configured value. A separate file
from `00002` because it belongs to the `profiles` capability and is implemented by a different task
group.

GORM structs embed `db.Model`; `Role`, `Status` and `Visibility` are `string` types with constants.
`User.Email` is `*string`, `User.ProfileVisibility` is `*Visibility`, `User.PasswordHash` is
`*string`: NULL must stay distinguishable from empty.

### Handles

```go
var handleRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
func NormalizeHandle(s string) string           // strings.ToLower(strings.TrimSpace(s))
func ValidHandle(h string) error                 // length 2–39, regexp, not reserved
func DeriveHandle(candidates ...string) string   // for OIDC provisioning, see below
```

Input is lowercased before validation, so `Ruben` signs up as `ruben`. 39 is GitHub's limit; the
hyphen rule (no leading, trailing or double hyphens) is GitHub's too and keeps handles readable in
URLs and git remotes (`/ruben/go-channels` in kata-library later).

**Reserved words** are the first path segments the web app and the routing need for themselves,
because the public profile lives at `/<handle>` on `www.`: `admin`, `api`, `mcp`, `git`, `auth`,
`oauth`, `signin`, `signup`, `login`, `logout`, `register`, `verify-email`, `reset-password`,
`settings`, `account`, `me`, `users`, `user`, `new`, `explore`, `search`, `katas`, `kata`,
`workspaces`, `attempts`, `dashboard`, `docs`, `help`, `about`, `legal`, `imprint`, `privacy`,
`terms`, `status`, `support`, `security`, `assets`, `static`, `www`, `mail`, `dex`, `katalog`,
`root`, `system`, `livez`, `readyz`. A Go `map[string]bool` in `handle.go`; adding a word later
does not touch existing users. (Paths with dots, like `favicon.ico` or `.well-known`, cannot
collide: handles have no dots.)

**Deriving a handle** for a provisioned OIDC user: take the first non-empty of
`preferred_username`, the email's local part, `name`; lowercase; replace runs of characters outside
`[a-z0-9]` by one hyphen; trim hyphens; cut to 39; if shorter than 2 or empty use `user`. Then, if
that handle is reserved or taken, try `<base>-2`, `<base>-3`, … (cutting the base so the result
stays ≤ 39). Examples: `preferred_username=Alice.Smith` → `alice-smith`; email `admin@example.com`
→ `admin` is reserved → `admin-2`; a second `alice` → `alice-2`. The user can change it with
`PATCH /api/v1/me`. Taken-ness is checked with a query and the insert retried on a unique
violation of `users_handle_key` (up to 20 attempts), so two simultaneous provisionings of `alice`
cannot both win.

Recognising which unique constraint failed needs the PostgreSQL error, so a small new file
`backend/internal/db/errors.go` adds:

```go
// UniqueViolation reports the constraint name when err is a PostgreSQL unique violation (23505).
func UniqueViolation(err error) (constraint string, ok bool)   // errors.As(err, *pgconn.PgError)
```

This makes `github.com/jackc/pgx/v5` (already in `go.sum` through the GORM driver) a direct
dependency. Rejected: GORM's `TranslateError: true` and `gorm.ErrDuplicatedKey`. It loses the
constraint name, and signup must tell "handle taken" (answer 409) from "email taken" (answer as if
it succeeded, see below).

### Passwords: argon2id

`golang.org/x/crypto/argon2.IDKey` with the OWASP baseline parameters: memory 19 MiB (`m=19456`
KiB), 2 iterations (`t=2`), 1 lane (`p=1`), 16-byte random salt, 32-byte key. Stored in the
standard PHC string format, which carries its parameters so they can be raised later without
invalidating old hashes:

```
$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0c2FsdA$9n1H0oR8x2Wm1nE2kKq3lD7mTqv6fY4wV0aB1cC2dE4
```

`CheckPassword(hash, password) (bool, error)` parses the parameters from the string, recomputes,
and compares with `crypto/subtle.ConstantTimeCompare`. Rules on new passwords: at least 10
characters, at most 256, nothing else (no "one digit, one symbol": NIST SP 800-63B advises against
composition rules; length is what counts). Violations answer 400 `weak_password`.

`// ponytail:` no automatic rehash on login when the parameters change; the upgrade path is to
compare the parsed parameters with the current ones in `signIn` and rehash then.

**Timing.** Login with an unknown email still runs `CheckPassword` against a fixed dummy hash, so
"no such user" and "wrong password" take the same ~20 ms and answer the same 401
`invalid_credentials`.

Rejected: bcrypt (truncates input at 72 bytes, not memory-hard); scrypt (fine, but argon2id is the
current recommendation and equally available in `x/crypto`); a pepper (a server-side secret mixed
into every hash), which adds a secret to manage and rotate for a marginal gain.

### Sessions: server-side rows, opaque cookie

On sign-in the api creates a 32-byte random token, stores `sha256(token)` in `sessions` with
`expires_at = now + KATALOG_SESSION_TTL` (default `720h`, 30 days), and answers with:

```
Set-Cookie: katalog_session=Jx3v…43 chars…; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Lax
```

- `HttpOnly`: JavaScript (and so an injected script) cannot read it.
- `Secure`: only sent over https. Set when `KATALOG_PUBLIC_URL` starts with `https://`, so tests
  and a plain-http local run still work.
- `SameSite=Lax`: the browser omits the cookie on cross-site subrequests and cross-site POSTs, but
  sends it on a top-level navigation, which the OIDC callback (a redirect from the IdP) needs.
  `Strict` would drop it on that redirect and on every link to the site from elsewhere.
- No `Domain` attribute, so the cookie belongs only to the host that set it (see "Cookie scope").

**Sliding expiry.** `Authenticate` looks the token up on each request. If the session's
`updated_at` is more than an hour old, it moves `expires_at` to `now + TTL` and re-sends the cookie
with a fresh `Max-Age`. A user active at least once a month stays signed in; one write per session
per hour, not per request. Expired sessions are rejected by the lookup (`expires_at > now()`) and
deleted opportunistically whenever a new session is created
(`DELETE FROM sessions WHERE expires_at < now()`). `// ponytail:` that sweep runs on each sign-in
and is unindexed on `expires_at`; with millions of rows, add an index or a periodic job.

**Revocation.** Logout deletes the row and clears the cookie (`Max-Age=-1`). Changing or resetting
a password deletes all of the user's other sessions (reset: all of them). Disabling a user deletes
all of theirs. Because sessions are rows, revocation is immediate.

`Authenticate(next http.Handler) http.Handler` puts the user in the request context when the cookie
names a live session of an `active` user; otherwise the request continues anonymously (and a stale
cookie is cleared). `identity.UserFrom(ctx) (*User, bool)` reads it. `RequireUser` answers 401
`unauthorized`, `RequireAdmin` 401 or 403 `forbidden`. F3 will add "or an `Authorization: Bearer`
token" inside `Authenticate`; handlers never look at cookies.

Rejected: **stateless signed cookies or JWT sessions.** They save one indexed lookup per request
but cannot be revoked before they expire (logout, "disable this user", "password changed" would
all lie), and they need a signing key that must be configured, kept secret and rotated. Rejected:
`gorilla/sessions` or `scs`: a dependency for ~80 lines of code we need to understand anyway.

### Cookie scope: one host only

Traefik sends `/api` on both `www.` and `admin.` to the api. A host-only cookie set on
`www.katalog.acmealias.org` is not sent to `admin.katalog.acmealias.org`, so F6's admin app will
sign in separately on its own host (password login works there unchanged; the OIDC redirect URI
is per host, which F6 settles). Rejected for now: `Domain=katalog.acmealias.org` to share the
session across subdomains. It would also send the cookie to `mail.` in dev and to any future
subdomain, and it widens what a cookie-injection bug on one subdomain can do. If F6 wants it, it
adds `KATALOG_COOKIE_DOMAIN`.

### Cross-site request forgery: `http.CrossOriginProtection`

CSRF is a page on another site making the victim's browser send a state-changing request to us
with the victim's cookie, e.g. an auto-submitting `<form action="https://www.katalog…/api/v1/me/password" method="post">`.
`SameSite=Lax` already stops cross-*site* POSTs, but "site" means the registrable domain, so
`mail.katalog.acmealias.org` counts as the same site as `www.`; and older browsers ignore SameSite.

Go 1.25 added `net/http.CrossOriginProtection`. It rejects requests with an unsafe method (POST,
PUT, PATCH, DELETE) whose `Sec-Fetch-Site` header (sent by every current browser) says
`cross-site` or `same-site`, or, when that header is missing, whose `Origin` host differs from the
request's `Host`. Requests with neither header are let through: those are not from a browser (curl,
the CLI later). GET, HEAD and OPTIONS are never blocked, which is why no handler may change state on
GET; the OIDC callback is a GET but is protected by its `state` parameter instead.

Wiring: the api builds an inner mux with all `/api/v1/…` routes and mounts it on the mux given to
`server.Run` as

```go
cop := http.NewCrossOriginProtection()
root.Handle("/api/v1/", cop.Handler(identity.Authenticate(svc, api)))
```

(`server.Run` takes a `*http.ServeMux` and adds `/livez`, `/readyz` to it, so the wrapping happens
one level down.) A rejected request answers 403; `cop.SetDenyHandler` makes it the envelope
`{"error":{"code":"cross_origin","message":"cross-origin request refused"}}`.

Traefik passes the original `Host` header through (its default), so the `Origin`/`Host` comparison
sees `www.katalog.acmealias.org` on both sides.

Rejected: a custom header (`X-Katalog-CSRF: 1`) that every client must send; it works, but every
client must remember it and the stdlib check needs nothing. Rejected: requiring
`Content-Type: application/json` on every unsafe request; also works (a cross-origin form cannot
send that type without a CORS preflight, which we never allow), but it is our own code doing what
the standard library already does. Rejected: synchronizer or double-submit tokens; they need
server state or JavaScript reading a cookie, and solve a problem the browser headers now solve.

### Password sign-up, verification, login

**`POST /api/v1/auth/signup`** `{"handle": "ruben", "email": "ruben@example.org", "password": "…"}`

1. Allowed when password auth is on (read from `instance_settings` on each request) and either
   self-signup is on or the bootstrap rule applies (email listed in `KATALOG_BOOTSTRAP_ADMINS` and
   no active admin exists). Otherwise 403 `signup_disabled`.
2. Validate: handle (400 `invalid_handle`, the message says why: "reserved", "2–39 characters"…),
   email (`net/mail.ParseAddress`, no display name, lowercased; 400 `bad_request`), password (400
   `weak_password`).
3. Insert the user (`status=active`, `email_verified_at=NULL`, hash set) and a `verify_email`
   token; send the verification mail. Answer **202 Accepted**, empty body.
4. Handle taken: 409 `handle_taken`. Handles are public anyway (`/ruben` exists or not).
5. **Email taken: still 202**, nothing created, and the existing owner receives a notice ("someone
   tried to create an account with this address; if it was you, reset your password here"). The
   answer must not reveal whether an address has an account: emails are private, handles are not.

Worked example of why (5) matters and is safe: Mallory signs up as `mallory` with Ruben's address
`ruben@example.org` but cannot open Ruben's mailbox, so the account stays unverified and cannot
sign in. Later Ruben signs up with his address and handle `ruben`: he gets 202 and, in his inbox,
the notice instead of a verification link. He resets his password through it; the reset link
proves he owns the mailbox, so it sets his password, marks the email verified and deletes any
sessions (there are none). He now owns the account, renames `mallory` to `ruben` with
`PATCH /api/v1/me`, and Mallory never had access.

**`POST /api/v1/auth/verify`** `{"token": "…"}` consumes a `verify_email` token: when it exists,
is unexpired, and its `email` still equals the user's email, sets `email_verified_at`; 204.
Otherwise 400 `invalid_token`. It does not sign in: the link may be opened on another device than
the one signing up, and an emailed link that creates a session is a phishing magnet.
**`POST /api/v1/auth/verify/resend`** `{"email": "…"}` always answers 202 and sends a new link if an
active, unverified password user has that address.

**`POST /api/v1/auth/login`** `{"email": "…", "password": "…"}`:

| Situation                                   | Answer                              |
|---------------------------------------------|-------------------------------------|
| password auth off                           | 403 `password_auth_disabled`        |
| unknown email, no password, wrong password  | 401 `invalid_credentials`           |
| correct, email not verified                 | 403 `email_unverified`              |
| correct, `status=pending`                   | 403 `account_pending`               |
| correct, `status=disabled`                  | 403 `account_disabled`              |
| correct, active, verified                   | 204, `Set-Cookie`                   |

The 403 answers only come after the password was right, so they reveal nothing to a guesser.
A successful login answers 204 with no body; the client reads its account with `GET /api/v1/me`
(one shape, built in one place, rather than a second copy in the login handler).
Login is by email only, not "email or handle": one lookup path, and the handle is public, which
would make it half of the credentials for anyone.

**`POST /api/v1/auth/logout`** deletes the current session, clears the cookie, 204 (also 204 with no
session: the result the client wants holds either way).

All of these are POSTs, so cross-origin protection applies to each, including logout, which takes
no body (a cross-site page must not be able to sign you out either).

### Email tokens and links

`email_tokens` holds both link kinds:

| purpose          | lifetime | link sent                                   | consumed by                               |
|------------------|----------|---------------------------------------------|-------------------------------------------|
| `verify_email`   | 48 h     | `${PUBLIC_URL}/verify-email?token=…`        | `POST /api/v1/auth/verify`                |
| `reset_password` | 1 h      | `${PUBLIC_URL}/reset-password?token=…`      | `POST /api/v1/auth/password-reset/confirm`|
| `reset_password` (invite) | 7 days | `${PUBLIC_URL}/reset-password?token=…` | same                                      |

- Issuing a token deletes the user's earlier tokens of the same purpose, so only the latest link
  works.
- **Throttle:** if a token of that purpose was issued for the user less than 60 seconds ago, no new
  token or mail is produced (the endpoint still answers 202). This stops `resend` and
  `password-reset` from being used to flood someone's inbox, without a rate limiter.
- Consuming deletes the token (single use) in the same transaction as its effect.
- Expired tokens are deleted when a new token is issued for anyone (same sweep pattern as sessions).
- The `email` column pins the address the link was sent to; if the user's email changed since
  (a later change), the link is void.

The paths `/verify-email` and `/reset-password` are pages of F5's web app, which read `token` from
the query and call the api. Until F5 exists, the dev stack's Mailpit shows the link and a `curl`
does the rest (see docs/development.md task).

### Password reset

**`POST /api/v1/auth/password-reset`** `{"email": "…"}` always 202. When password auth is on and an
active user has that address, a `reset_password` token is mailed. Users without a password (OIDC
only) get one too: setting a password is how they add a password identity. Pending and disabled
users get nothing.

**`POST /api/v1/auth/password-reset/confirm`** `{"token": "…", "password": "…"}`: valid token →
set the hash, set `email_verified_at` if NULL (the link proved the mailbox), delete *all* the
user's sessions, delete the token; 204. Invalid or expired: 400 `invalid_token`; weak password: 400
`weak_password`. It does not sign in, for the same reason as verification.

### OIDC providers: configured in the environment

```
KATALOG_OIDC_PROVIDERS=dex,google
KATALOG_OIDC_DEX_ISSUER=https://dex.katalog.acmealias.org
KATALOG_OIDC_DEX_CLIENT_ID=katalog
KATALOG_OIDC_DEX_CLIENT_SECRET=katalog-dev
KATALOG_OIDC_DEX_NAME=Dex (dev)
KATALOG_OIDC_DEX_PROVISIONING=on
KATALOG_OIDC_GOOGLE_ISSUER=https://accounts.google.com
…
```

- Provider ids match `^[a-z][a-z0-9]{0,30}$`; the variable infix is the id uppercased. The id is
  stored in `oidc_identities.provider` and appears in URLs, so renaming an id orphans its
  identities (documented; the id is meant to be stable, the `_NAME` is the display label).
- `_ISSUER` (absolute http(s) URL), `_CLIENT_ID`, `_CLIENT_SECRET` required; `_NAME` defaults to
  the id; `_PROVISIONING` is `off`, `on` or `approval`, default `approval`: the safest setting that
  still lets new people in.
- The redirect URI registered at the IdP is `${KATALOG_PUBLIC_URL}/api/v1/auth/oidc/<id>/callback`,
  e.g. `https://www.katalog.acmealias.org/api/v1/auth/oidc/dex/callback`. The startup log prints
  it for each provider so operators can copy it.
- Scopes are fixed: `openid email profile`.

`config.API` gains `OIDC []config.OIDCProvider{ID, Name, Issuer, ClientID, ClientSecret,
Provisioning}`. Validation errors join the others (`config: KATALOG_OIDC_DEX_CLIENT_SECRET is
required`).

Why env and not the database (the foundation proposal lists "OIDC providers" under instance
settings): the client secret is a secret, and F1 settled that secrets never go into
`instance_settings`. Splitting one provider across env (secret) and database (everything else)
makes "why does Google not work" a two-place hunt. Changing a provider means a restart, which is
acceptable for something configured once. F6 may later show them read-only.

**Lazy discovery.** `go-oidc`'s `oidc.NewProvider` fetches the IdP's
`/.well-known/openid-configuration`. Doing that at startup would make the api fail to start, or
start without that provider, whenever an IdP is briefly unreachable. Instead each provider is
discovered on first use, under a mutex; a failure is not cached, so the next login retries, and the
user is sent to `/signin?error=idp_unavailable`. One subtle point: go-oidc's key set (the IdP's
signing keys, fetched and refreshed lazily) keeps the context given to `NewProvider` and uses it
for every later key fetch. Passing the request's context would break key refreshes once that
request ends, so discovery uses `oidc.ClientContext(context.Background(), &http.Client{Timeout: 10 * time.Second})`.

`GET /api/v1/auth/providers` → `{"providers": [{"id": "dex", "name": "Dex (dev)"}]}` for the
sign-in page's buttons. Provisioning mode is not exposed. A separate endpoint rather than a field
on `GET /api/v1/instance`, so identity does not reach into F1's instance handler.

Rejected: generic OAuth 2 providers (GitHub, which has no OIDC). Each needs its own user-info
mapping; Dex's GitHub connector covers it for operators who want GitHub. Rejected: the `goth`
library (many providers, but its own session store and no PKCE+nonce discipline we can see).

### OIDC flow

**`GET /api/v1/auth/oidc/{provider}/start?returnTo=/settings&mode=login`**

1. Unknown provider: 404 `not_found`. `mode` is `login` (default) or `link`; `link` requires a
   session (else redirect to `/signin?error=link_requires_session`).
2. `returnTo` must be a local path: starts with `/`, not `//` or `/\`, parses as a URL without
   scheme or host; anything else becomes `/`. This prevents an *open redirect* (our domain used to
   bounce a victim to a phishing site).
3. Generate `state` (CSRF binding of the callback to this browser), `nonce` (binds the ID token to
   this login), and a PKCE verifier (`oauth2.GenerateVerifier()`). PKCE, *Proof Key for Code
   Exchange*: we send the IdP a hash of a random verifier with the authorization request and the
   verifier itself with the code exchange, so a stolen code is useless to anyone else.
4. Store them, with `returnTo` and `mode`, in a cookie `katalog_oidc` (JSON, base64url;
   `Path=/api/v1/auth/oidc/`, `Max-Age=600`, `HttpOnly`, `Secure` as for sessions,
   `SameSite=Lax`) and redirect 302 to the IdP's authorization URL with
   `oauth2.S256ChallengeOption(verifier)` and `oidc.Nonce(nonce)`.

The cookie is not signed or encrypted, deliberately: every value in it only has meaning for the
browser that holds it. Tampering with your own state, nonce or verifier only breaks your own login;
`returnTo` is re-validated at the callback. Rejected: a database table of pending logins (needs
cleanup and buys nothing over the cookie); a signed cookie (needs a signing key in configuration
for no added safety).

**`GET /api/v1/auth/oidc/{provider}/callback?code=…&state=…`**

1. Read and clear `katalog_oidc`. Missing cookie, or `state` ≠ cookie state → `state_mismatch`.
   An `error` parameter from the IdP (user cancelled) → `idp_error`.
2. Exchange the code with `oauth2.VerifierOption(verifier)`; verify the ID token with
   `provider.Verifier(&oidc.Config{ClientID: …})` (signature, `iss`, `aud`, expiry); check
   `nonce`. Any failure → `idp_error` (logged with detail, not shown).
3. Claims used: `sub` (required), `email`, `email_verified`, `preferred_username`, `name`.
4. Look up `oidc_identities` by (provider, `sub`).

| Found? | mode  | Result |
|--------|-------|--------|
| yes    | login | `signIn(user)`; refresh the identity's stored `email` |
| yes    | link  | same user as the session: no-op, back to `returnTo`; other user: `identity_in_use` |
| no     | link  | attach to the session's user (`UNIQUE (user_id, provider)` violation: `identity_in_use`) |
| no     | login | provisioning, below |

**Provisioning** (no identity, mode login):

- `off` → `not_provisioned`. Off does not mean "useless": on an instance with password auth, an IdP
  set to `off` is a second way in for existing users who linked it. An OIDC-only instance uses `on`
  or `approval`.
- `on` / `approval` → create user and identity in one transaction:
  - handle: `DeriveHandle(preferred_username, email local part, name)`;
  - email: the claim, lowercased, **only if `email_verified` is true**; then also
    `email_verified_at = now`. An unverified claim is kept only on the identity row (for display),
    never on the user, so an IdP that lets people type any address cannot squat someone else's
    email on our side;
  - if that verified email already belongs to another user → `email_in_use` (no user created; the
    person should sign in to that account and link the IdP from there);
  - status: `active` for `on`; `pending` for `approval`, unless the bootstrap rule applies (then
    `active`, see below);
  - `display_name`: the `name` claim, cut to 100 characters.
- An active new user goes through `signIn`; a pending one is redirected to
  `/signin?error=account_pending` without a session.

**No automatic linking by email.** If someone who signed up with a password as
`ruben@example.org` later clicks "log in with Google" and Google says `ruben@example.org`,
verified, we answer `email_in_use` instead of attaching the Google identity to Ruben's account.
Auto-linking trusts every configured IdP's `email_verified` as much as our own verification; one
sloppy IdP (or a company IdP where admins can set any address) would let its users take over any
account with a matching email. Explicit linking (sign in, then `start?mode=link`) costs one extra
step, once.

**Redirects.** Success: `${PUBLIC_URL}${returnTo}`. Failure:
`${PUBLIC_URL}/signin?error=<code>` with codes `state_mismatch`, `idp_error`, `idp_unavailable`,
`not_provisioned`, `account_pending`, `account_disabled`, `email_in_use`, `identity_in_use`,
`link_requires_session`. The browser is mid-navigation, so a JSON envelope would be a dead end; the
web app's `/signin` page turns the code into a message.

### `signIn`: one place for status, bootstrap and session

Password login, OIDC login and OIDC provisioning all end in

```go
func (s *Service) signIn(w http.ResponseWriter, r *http.Request, u *User) error
```

which (1) refuses `pending` / `disabled` (callers map that to their own error shape), (2) applies
the bootstrap rule, (3) creates the session and sets the cookie. Keeping it in one function is what
makes "pending users never get a session" true for every path.

### Roles and first-admin bootstrap

Two roles, a column on `users`: `user` (default) and `admin`. Admin endpoints are wrapped in
`RequireAdmin`. No permission tables: the foundation proposal asks only for "simple role checks".

`KATALOG_BOOTSTRAP_ADMINS=ops@example.com,second@example.com` (comma-separated, each parsed by
`net/mail.ParseAddress`, lowercased). **The rule:** when a user signs in, their email is verified
and listed, and no `active` user with role `admin` exists, they become admin. And: while no active
admin exists, a listed email may sign up even with self-signup off; a listed email arriving through
OIDC in `approval` mode is created `active`, not pending.

Worked example, a fresh self-hosted instance with the default `selfhosted` profile (password auth
on, self-signup off), no OIDC, no SMTP, `KATALOG_BOOTSTRAP_ADMINS=ops@example.com`:

1. The operator POSTs `/api/v1/auth/signup` with `ops@example.com`, handle `ops`. Self-signup is
   off, but the email is listed and no admin exists: 202.
2. No SMTP, so the verification mail is written to the api log:
   `msg="mail (no SMTP configured)" to=ops@example.com subject="Verify your email for Katalog" body="…/verify-email?token=…"`.
   The operator copies the token and POSTs `/api/v1/auth/verify`.
3. Login: verified, listed, no admin yet → promoted to admin, signed in.
4. A second signup with `ops@example.com`… impossible (email taken). A signup with another listed
   address now gets 403 `signup_disabled`: an admin exists. The operator invites the rest via
   `POST /api/v1/admin/users`.

Why "while no active admin exists" rather than "always": if listed emails were promoted on every
login, an admin could never demote a bootstrap admin (they would come back on next login), and the
variable would stay a standing privilege grant in the deployment config. Limited to the empty-admin
state, it is a setup tool and, as a side effect, a recovery path: if every admin is disabled, a
listed person can regain admin by signing in. Two listed people signing in at the very same moment
may both be promoted; harmless.

Why verified email is required: otherwise anyone reaching a fresh instance first could sign up
with the listed address and become admin.

Rejected: a one-time setup token printed at first start (the "Grafana/Jenkins initial password"
pattern). It needs extra state ("setup done?"), and on a restarted container the token scrolls out
of the log. Rejected: an `api create-admin` subcommand. It needs a shell in the running container,
which the goal "set up only with environment variables" rules out, and duplicates the signup path.

### Mail: SMTP, or the log

```go
package mail
type Message struct{ To, Subject, Body string }        // plain text, UTF-8
type Sender interface{ Send(ctx context.Context, m Message) error }
type SMTPOptions struct{ Host string; Port int; TLS, Username, Password, From string }
func NewSMTP(o SMTPOptions) Sender
func NewLog() Sender                                   // slog.Info, for instances without SMTP
```

`mail` does not import `config`: `cmd/api` copies `config.SMTP` into `mail.SMTPOptions`, so the two
packages can be written in parallel and `mail` stays reusable. `mail/mailtest.Recorder` is a
`Sender` that keeps sent messages in memory for tests in any package.

Configuration (`config.SMTP` in `config.API`):

| Variable                 | Default                         | Notes |
|--------------------------|---------------------------------|-------|
| `KATALOG_SMTP_HOST`      | empty → log sender              | |
| `KATALOG_SMTP_PORT`      | `587`                           | integer 1–65535 |
| `KATALOG_SMTP_TLS`       | `starttls`                      | `starttls` (upgrade required, fail otherwise), `tls` (implicit TLS, port 465 style), `none` |
| `KATALOG_SMTP_USERNAME`  | empty                           | with `_PASSWORD`; both or neither |
| `KATALOG_SMTP_PASSWORD`  | empty                           | |
| `KATALOG_SMTP_FROM`      | `noreply@<host of PUBLIC_URL>`  | `net/mail.ParseAddress` |

A username together with `TLS=none` is a configuration error: it would send the password in clear
text. The dev stack sets `KATALOG_SMTP_TLS=none` for Mailpit.

The SMTP sender uses the standard library's `net/smtp` (`smtp.NewClient` over a `net.Dialer`
connection with a 10 s dial timeout and a 30 s deadline; `StartTLS` or `tls.Dial` per mode;
`smtp.PlainAuth`). Headers: `From`, `To`, `Subject` (`mime.QEncoding` for non-ASCII), `Date`,
`Message-ID`, `MIME-Version`, `Content-Type: text/plain; charset=utf-8`,
`Content-Transfer-Encoding: quoted-printable` (`mime/quotedprintable`). `net/smtp` is frozen
upstream but complete for "send one plain-text mail"; rejected: `go-mail`/`gomail` as dependencies
for the same.

Messages are sent synchronously after the database transaction commits. A send failure is logged
and does not fail the request (the user can ask for a new link); the answer stays 202 either way,
so failure behaviour leaks nothing. Rejected: an outbox table and worker; worth it once mail volume
or reliability matters, and the upgrade path is local to `mail`.

The texts (verification, reset, invite, signup-with-existing-email notice, approval notice) live in
`backend/internal/mail/messages.go` as `text/template`s taking the instance name and the link.
English only for now.

**The log sender** is what makes "no mail server" a working configuration: email links appear in
the api log at info level. The log is the operator's, so this is acceptable on a self-hosted
instance and is announced at startup (`msg="KATALOG_SMTP_HOST not set: emails are written to the
log"`). A public SaaS must configure SMTP; there is no profile-based enforcement because nothing may
branch on the profile (F1).

### Pending accounts, invitations and the rest of admin

```
GET   /api/v1/admin/users?status=pending&after=<id>&limit=50
POST  /api/v1/admin/users                      {"handle","email","role"?}
PATCH /api/v1/admin/users/{id}                 {"role"?, "status"? ("active"|"disabled")}
POST  /api/v1/admin/users/{id}/approve
POST  /api/v1/admin/users/{id}/reject
```

- **List**: ordered by `id` (UUIDv7, so creation order), optionally filtered by `status`; `after`
  is the last id of the previous page (keyset pagination: no `OFFSET`, stable while rows are added), `limit` 1–100 (default 50). Items:
  `{id, handle, email, emailVerified, displayName, role, status, providers: ["dex"], hasPassword, createdAt}`;
  response `{"users": […]}`.
- **Approve**: `pending` → `active`, mail the user ("your account was approved") if they have an
  email; 204. Not pending: 409 `not_pending`.
- **Reject**: deletes a pending user (cascade); 204. Not pending: 409 `not_pending`. The person may
  try again later and land in pending again; that is fine.
- **Invite** (`POST`): needed because the default self-hosted setup has password auth on and
  self-signup off, so without invitations the only password users would be bootstrap admins.
  Requires password auth on (else 409 `password_auth_disabled`). Creates an `active` user with no
  password and an unverified email, issues a 7-day `reset_password` token and mails an invitation
  with the link; setting the password verifies the email. 201 with the list item. Handle/email
  taken: 409 `handle_taken` / `email_taken` (admins may know which emails exist).
- **Patch**: change role or disable/re-enable. Disabling deletes the user's sessions. If the change
  would leave no active admin (demoting or disabling the last one, including oneself) → 409
  `last_admin`. Setting `pending` through PATCH is not allowed (400). Answers 200 with the list
  item. *Added while implementing:* changing `status` of a user who is still `pending` answers 409
  `pending` ("approve a pending user instead"), so PATCH cannot skip the approve/reject step and
  its mail. Malformed bodies, filters, `limit`/`after` and invite emails answer 400 `bad_request`.
  Invite and approval mail failures are logged; the request still succeeds since the row exists.

### Account self-service: `/me`

`GET /api/v1/me` (401 `unauthorized` without session):

```json
{
  "id": "0193a6f2-5c1e-7b3a-9f4d-2e8c1a7b6d05",
  "handle": "ruben",
  "displayName": "Ruben",
  "email": "ruben@example.org",
  "emailVerified": true,
  "role": "user",
  "hasPassword": true,
  "identities": [{ "id": "0193…", "provider": "dex", "email": "ruben@example.org", "createdAt": "…" }],
  "profileVisibility": "private",
  "profileVisibilityDefault": "signed_in",
  "createdAt": "2026-11-24T10:15:00Z"
}
```

`profileVisibility` is the user's own choice or `null` (follows the instance default, given as
`profileVisibilityDefault`, so a settings page can say "Instance default (signed-in users)").
`status` is omitted: only active users have sessions.

- `PATCH /api/v1/me` `{"handle"?, "displayName"?, "profileVisibility"?}`. `profileVisibility: null`
  resets to the default; that needs telling "absent" from "null" apart, so the request struct uses
  `json.RawMessage` for that field. Handle rules as at signup; old handle is free immediately.
  `displayName`: trimmed, at most 100 characters, no control characters. 200 with the `/me` body.
- `POST /api/v1/me/password` `{"currentPassword"?, "newPassword"}`. With an existing password,
  `currentPassword` is required and checked (401 `invalid_credentials`); without one (OIDC-only
  user) it sets the first password, which needs password auth on (403 `password_auth_disabled`)
  and an email on the user (409 `email_required`). Deletes the user's other sessions; 204.
- `DELETE /api/v1/me/identities/{id}`: unlink one of the user's OIDC identities; 204. If it would
  leave no way to sign in (no other identity, and no password or password auth off) → 409
  `last_identity`. Someone else's identity id → 404.

### Profiles

`GET /api/v1/users/{handle}` (handle lowercased before lookup):

```json
{ "handle": "ruben", "displayName": "Ruben", "createdAt": "2026-11-24T10:15:00Z" }
```

No email, ever. Later changes add scores, stars, katas.

Effective visibility = the user's `profile_visibility`, or the instance's when NULL. Who sees the
profile:

| effective    | anonymous | signed-in user | the user | admin |
|--------------|-----------|----------------|----------|-------|
| `public`     | yes       | yes            | yes      | yes   |
| `signed_in`  | 404       | yes            | yes      | yes   |
| `private`    | 404       | 404            | yes      | yes   |

Pending and disabled users' profiles answer 404 to everyone but admins. Not allowed means 404 with
`not_found`, the same as a handle that does not exist, so a private profile does not even confirm
the account exists. (Signup's `handle_taken` does reveal that a handle is in use; that is unavoidable
for unique handles and only says "taken", nothing more.)

The instance default is seeded like F1's other settings: `KATALOG_PROFILE_VISIBILITY`
(`public`|`signed_in`|`private`), default by profile (`saas` → `public`, `selfhosted` →
`signed_in`), stored in `instance_settings.profile_visibility`, never changed by later starts.
Changing the instance default (F6) changes every user who has not chosen; users who chose keep
their choice. This is the second row of F1's profile table:

| Setting (env var)                              | `saas`   | `selfhosted` |
|------------------------------------------------|----------|--------------|
| self-signup (`KATALOG_SELF_SIGNUP`)            | `true`   | `false`      |
| profile visibility (`KATALOG_PROFILE_VISIBILITY`) | `public` | `signed_in`  |

`internal/instance` gains `Settings.ProfileVisibility` and `config.InstanceSeed.ProfileVisibility`;
`EnsureSeeded` copies it. `GET /api/v1/instance` does not change.

### Configuration added to `config.API`

| Field              | Env var                        | Default                 | Validation |
|--------------------|--------------------------------|-------------------------|------------|
| `PublicURL`        | `KATALOG_PUBLIC_URL`           | `http://localhost:8080` | absolute http(s) URL, trailing `/` trimmed |
| `SessionTTL`       | `KATALOG_SESSION_TTL`          | `720h`                  | duration > 0 |
| `BootstrapAdmins`  | `KATALOG_BOOTSTRAP_ADMINS`     | empty                   | comma list of addresses |
| `SMTP`             | `KATALOG_SMTP_*`               | see Mail                | see Mail |
| `OIDC`             | `KATALOG_OIDC_*`               | none                    | see OIDC |
| `Instance.ProfileVisibility` | `KATALOG_PROFILE_VISIBILITY` | by profile        | one of three |

`KATALOG_PUBLIC_URL` gets a default rather than becoming required so that F1's "starts with only
`KATALOG_DATABASE_URL`" scenario keeps holding; the default is right for `go run` on a laptop.
The loader gains an `integer(key, def, min, max)` method and a `list(key)` helper (split on commas,
trim, drop empties).

### Routes and wiring

`identity.Mount(mux *http.ServeMux, s *Service, o *OIDC)` registers, on the inner api mux:

```
GET    /api/v1/auth/providers
POST   /api/v1/auth/signup
POST   /api/v1/auth/login
POST   /api/v1/auth/logout
POST   /api/v1/auth/verify
POST   /api/v1/auth/verify/resend
POST   /api/v1/auth/password-reset
POST   /api/v1/auth/password-reset/confirm
GET    /api/v1/auth/oidc/{provider}/start
GET    /api/v1/auth/oidc/{provider}/callback
GET    /api/v1/me                        RequireUser
PATCH  /api/v1/me                        RequireUser
POST   /api/v1/me/password               RequireUser
DELETE /api/v1/me/identities/{id}        RequireUser
GET    /api/v1/admin/users               RequireAdmin
POST   /api/v1/admin/users               RequireAdmin
PATCH  /api/v1/admin/users/{id}          RequireAdmin
POST   /api/v1/admin/users/{id}/approve  RequireAdmin
POST   /api/v1/admin/users/{id}/reject   RequireAdmin
```

`profiles.Mount(mux, gdb)` adds `GET /api/v1/users/{handle}`. `cmd/api/main.go` builds the mail
sender (SMTP or log), `identity.Service`, `identity.OIDC`, the inner mux (instance, identity,
profiles routes, catch-all `/api/v1/` → `httpx.NotFound`), and mounts it on the root mux behind
cross-origin protection and `Authenticate`. Malformed UUIDs in `{id}` answer 404.

New error codes: `unauthorized` (401), `forbidden` (403), `cross_origin` (403),
`invalid_credentials` (401), `email_unverified`, `account_pending`, `account_disabled`,
`password_auth_disabled`, `signup_disabled` (403), `invalid_handle`, `weak_password`,
`invalid_token` (400), `handle_taken`, `email_taken`, `email_required`, `not_pending`,
`last_admin`, `last_identity` (409).

### Dev stack: Dex

Dex (`ghcr.io/dexidp/dex`, a small OIDC provider with a built-in user list) runs as service `dex`
with in-memory storage and `development/dex/config.yaml`:

```yaml
issuer: https://dex.${BASE_DOMAIN}
storage: { type: memory }
web: { http: 0.0.0.0:5556 }
oauth2: { skipApprovalScreen: true }
enablePasswordDB: true
staticClients:
  - id: katalog
    name: Katalog (dev)
    secret: ${DEV_DEX_CLIENT_SECRET}
    redirectURIs: ["https://www.${BASE_DOMAIN}/api/v1/auth/oidc/dex/callback"]
staticPasswords:      # password for all: "password" (bcrypt hash from Dex's own example config)
  - { email: admin@example.com, username: admin, userID: "…uuid…", hash: "$2a$10$2b2cU8CPhOTaGrs1HRQuAueS7JTT5ZHsHSzYiFPm1leZck7Mc8T4W" }
  - { email: alice@example.com, username: alice, userID: "…uuid…", hash: "…same…" }
```

**Deviation found while implementing:** Dex does *not* expand `${VAR}` in its config (with the
literal `${BASE_DOMAIN}` it fails with "can't parse issuer URL", and `DEX_EXPAND_ENV=true` did not
change that). The image's entrypoint instead renders gomplate templates for files ending in `.tpl`,
so the real `development/dex/config.yaml` writes `{{ getenv "BASE_DOMAIN" }}` and
`{{ getenv "DEV_DEX_CLIENT_SECRET" }}` where the sketch above shows `${…}`; compose mounts it as
`/etc/dex/config.yaml.tpl` and runs `dex serve /etc/dex/config.yaml.tpl`. The compose service
still passes `BASE_DOMAIN` and `DEV_DEX_CLIENT_SECRET` in its environment. A traefik
label routes `dex.${BASE_DOMAIN}` to port 5556; the wildcard certificate already covers it.

**The one wrinkle: the api must reach Dex under the same URL as the browser.** The issuer in the
ID token is `https://dex.katalog.acmealias.org`, and go-oidc insists the discovery URL matches it.
From the browser that name resolves to 127.0.0.1 (Traefik on :443). Inside the api container,
127.0.0.1 is the container itself. So the traefik service gets a compose network alias
`dex.${BASE_DOMAIN}`: containers resolve it to Traefik, which routes it to Dex with the valid
certificate. Without `development/traefik.env` Traefik serves a self-signed certificate and the
api's TLS check fails: OIDC login then ends in `idp_unavailable` (password login is unaffected).
Rejected: an `http://dex:5556` issuer (the browser cannot resolve `dex`); go-oidc's
`InsecureIssuerURLContext` (fixes discovery but not the token and key URLs inside the discovery
document, which still name the public host); Keycloak (a JVM and a database for what Dex does in
one small container).

The api's dev environment: `KATALOG_SMTP_TLS: none`, `KATALOG_OIDC_PROVIDERS: dex` with
`KATALOG_OIDC_DEX_PROVISIONING: ${KATALOG_OIDC_DEX_PROVISIONING:-on}`, and
`KATALOG_BOOTSTRAP_ADMINS: ${KATALOG_BOOTSTRAP_ADMINS:-admin@example.com}`, so on a fresh dev
database the first Dex login as `admin@example.com` yields admin `admin-2`. `DEV_DEX_CLIENT_SECRET`
goes into `development/.env.example` like the dev database password (it only works against the
local in-memory Dex).

### Testing

- Pure unit tests: handles (validation, reserved, derivation), passwords (round trip, wrong
  password, PHC parsing, tampered string), returnTo validation, mail message encoding, config.
- Database tests with `dbtest.New(t)` and `httptest`: each handler file has its test file, calling
  the handlers through a mux built by `Mount` and a `mail` fake that records messages (a
  `[]mail.Message` behind a mutex), so tests read tokens from the "sent" mail exactly as a user
  would.
- **OIDC against a fake IdP** in `oidc_test.go`: an `httptest.Server` serving
  `/.well-known/openid-configuration`, `/keys` (a JWKS for an in-test RSA key) and `/token`
  (returns an ID token signed RS256 with the test's claims). Signing is ~20 lines of standard
  library (`crypto/rsa`, `crypto/sha256`, base64url of header and payload); no JOSE dependency.
  The test calls `start`, reads `state` and `nonce` from the redirect URL and the cookie, then calls
  `callback` with a code the fake accepts.
- SMTP: a minimal in-test SMTP server (`net.Listen` plus `net/textproto`, ~40 lines) for the
  `none` mode; message headers checked as text.

### Settled while implementing (password flows)

Small gaps the design above left open, and how the code fills them:

- **Signup with a taken email** mails the "you already have an account" notice with a reset link
  only when the existing owner is `active`. A `pending` or `disabled` owner would get a reset link
  that the reset rules refuse anyway, so nothing is sent; the answer is still 202 and nothing is
  created. Example: Mallory's `pending` account at `ruben@example.org` receives no reset link when
  someone signs up with that address again.
- **Concurrent signup race**: if another signup inserts the same email between lookup and insert
  (`users_email_key` unique violation), the answer is the same 202 with no mail, so the race leaks
  nothing an attacker could not learn from the normal path.
- **Confirming a reset with password auth off** answers 403 `password_auth_disabled` (the spec's
  "while password authentication is enabled" covers confirmation, not only the request). The
  password strength check runs before the token is consumed, so a `weak_password` answer leaves the
  token usable for a second try.
- **Validation order** of `POST /api/v1/auth/signup`: switches (403 `signup_disabled` /
  `password_auth_disabled`) first, then handle, email, password. An invalid email with self-signup
  off therefore gets 403, since the bootstrap rule cannot admit it.
- `ResendVerification` does not check the password-auth switch; signup is already gated on it.

### Settled while implementing (OIDC)

- A database failure during `callback` (or no free handle after `base`, `base-2` … `base-20`)
  answers the standard JSON 500 envelope rather than a `/signin?error=` redirect: the error-code
  list above has no `internal`, and a 500 is what such failures are everywhere else in the api.
- Handle candidates skip reserved handles and are checked with a lookup before insert; a lost race
  on `users_handle_key` moves on to the next suffix. More than 19 users sharing one base fails.
- `DeriveHandle` may use the local part of an unverified email claim; the address itself is still
  stored only on `oidc_identities`, never on `users`.
- `mode` values other than `link` mean `login`. If the session is gone when a link-mode callback
  arrives, the answer is `link_requires_session`. A concurrent `users_email_key` violation during
  provisioning answers `email_in_use`.

## Risks / Trade-offs

- [No rate limiting: password guessing and signup spam are limited only by argon2's cost and the
  60 s mail throttle] → abuse protection is explicitly uncarried in the foundation split; a
  limiter middleware can wrap `/api/v1/auth/*` later without touching handlers.
- [Without SMTP, email links sit in the api log] → only when no SMTP is configured, announced at
  startup, documented; the alternative is that such instances cannot verify anyone at all.
- [Admin and www need separate sign-ins] → accepted; F6 decides on a shared cookie domain.
- [Handle changes break links to the old `/ruben`] → no redirect from old handles; when katas carry
  handles in git URLs (kata-library), that change decides whether to restrict renames.
- [Provider id renamed in env orphans its identities] → documented in the config reference; ids are
  stable keys, `_NAME` is the label.
- [A Dex/IdP outage blocks OIDC sign-in] → lazy discovery retries per request; password login and
  existing sessions are unaffected.
- [Disabling password auth (F6) could lock out admins who only have a password] → no runtime switch
  edit exists yet; F6 must refuse to turn password auth off while an admin has no OIDC identity, or
  keep the bootstrap recovery path in mind.
- [Unverified password accounts accumulate] → no cleanup yet; harmless rows. A later job may delete
  unverified accounts older than N days.

## Migration Plan

Additive: two new migrations on top of F1's `00001`. Existing dev databases get the new tables and
`instance_settings.profile_visibility='public'`; a `development/dev reset` reseeds with the
configured value. No production data exists. Rollback: goose down of `00003` and `00002` drops
everything identity created.

## Open Questions

None blocking. Decided here in the owner's absence (each recorded above): password hash on `users`
instead of an identity row; `http.CrossOriginProtection` instead of a custom header; host-only
cookie (no shared session with `admin.`); no automatic linking by email; verified IdP emails only;
default provisioning `approval`; bootstrap only while no active admin exists, which also allows a
listed address to sign up with self-signup off; log sender when SMTP is unset; admin invitations
included (needed by the default self-hosted setup); login by email only; `KATALOG_PUBLIC_URL`
defaulted instead of required; OIDC providers in env only.
