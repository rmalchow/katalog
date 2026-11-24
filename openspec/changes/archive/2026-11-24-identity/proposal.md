## Why

After `platform-core` (F1) the api can read configuration, talk to PostgreSQL and answer
`GET /api/v1/instance`, but nobody can *be* anyone: there are no users, no login and no way to tell
an anonymous visitor from the instance's operator. Every later MVP change needs that. Katas have an
owner, an attempt belongs to a learner, the OAuth server of F3 issues tokens *for a user*, and the
admin app of F6 needs an admin. Identity also has to come early because it carries most of the
difference between the public SaaS and a self-hosted instance: the SaaS lets anyone sign up with a
password or a social login, while a company instance typically lets only its own identity provider
in, perhaps with an admin approving each new person.

This is change F2 of the foundation split (`docs/proposals/foundation/changes.html`). It depends on
F1 `platform-core` and must be archived after it. F3 `oauth-authorization-server` builds directly on
the users and sessions introduced here.

## What Changes

- **Users with handles.** A user is a row in a new `users` table, identified publicly by a *handle*:
  the short, unique, lowercase name that appears in URLs, like `ruben` in
  `https://www.katalog.acmealias.org/ruben` (GitHub calls this the username). Handles are 2–39
  characters of `a-z`, `0-9` and single inner hyphens; words the site needs for its own pages
  (`admin`, `api`, `mcp`, `signin`, `settings`, …) are reserved.
- **Two kinds of identity, any number per user.** An *identity* is a way to prove you are a user:
  - a **password** (email address plus password, hashed with argon2id, a deliberately slow and
    memory-hungry hash that makes guessing stolen hashes expensive);
  - an **OIDC identity**: a login at an external *identity provider* (IdP) such as a company
    Keycloak, Google, or the Dex server we add to the dev stack. OIDC (OpenID Connect) is the
    standard "log in with …" protocol; the IdP tells us a stable subject id (`sub`) for the person,
    and we remember the pair (provider, subject). Any number of IdPs can be configured.
  One user may hold a password and several OIDC identities at once (*account linking*). Linking is
  only ever done explicitly by a signed-in user, never automatically by matching email addresses.
- **Browser sessions.** Signing in creates a server-side session row and sets an opaque random token
  in an `HttpOnly`, `SameSite=Lax` cookie (`Secure` when the public URL is https). State-changing
  requests from other origins are refused with Go's built-in `http.CrossOriginProtection`.
- **Independent switches**, in any combination:
  - password auth on/off and self-signup on/off (both already stored by F1 in `instance_settings`;
    self-signup still requires password auth);
  - per IdP, *provisioning*: what happens when someone logs in at the IdP for whom we have no user
    yet: `off` (refused), `on` (a user is created) or `approval` (a user is created as *pending*
    and cannot sign in until an admin approves).
- **Roles** `admin` and `user`, and admin endpoints to list users, approve or reject pending ones,
  invite users by email, change roles and disable accounts.
- **First-admin bootstrap.** `KATALOG_BOOTSTRAP_ADMINS=ops@example.com` names email addresses that
  become admin on sign-in (with a verified address) *while the instance has no active admin*. This
  also lets a listed address sign up on an instance whose self-signup is off.
- **Email**: verification of password sign-ups, password reset, invitations and approval notices,
  sent through SMTP (Mailpit in development). Without `KATALOG_SMTP_HOST` the messages are written
  to the api log instead, so a self-hosted instance without mail still works.
- **Public profiles.** `GET /api/v1/users/{handle}` returns a user's public profile (handle, display
  name, join date; later changes add scores and katas). Each user chooses who may see it: `public`,
  `signed_in` (any signed-in user) or `private` (only themselves and admins), or leaves it at the
  instance default. The instance default, `KATALOG_PROFILE_VISIBILITY`, is the setting F1 deferred
  to this change: `public` under the `saas` profile, `signed_in` under `selfhosted`.
- **Dev stack**: a Dex OIDC provider at `https://dex.${BASE_DOMAIN}` with static test users, wired
  to the api, plus the SMTP settings for Mailpit.

Explicitly not in this change: API tokens, personal access tokens and the OAuth authorization server
(F3); any UI (F5 web-app, F6 admin-app); changing one's email address; account deletion and data
export; rate limiting; editing instance settings at runtime (F6). GitHub as a login is possible only
through Dex's GitHub connector, because GitHub speaks plain OAuth 2, not OIDC.

## Capabilities

### New Capabilities
- `identity`: users and handles, password and OIDC identities, provisioning modes, pending accounts,
  browser sessions and cross-origin protection, email verification and password reset, roles and
  admin user management, first-admin bootstrap, outbound email.
- `profiles`: public profile endpoint, per-user profile visibility, instance default visibility.

### Modified Capabilities

(none. `platform` is not yet archived; this change only adds a column to `instance_settings` and a
new configuration seed, which the general requirements of `platform` already cover.)

## Impact

- New packages: `backend/internal/identity` (models, handles, passwords, sessions, email tokens,
  password flows, OIDC, `/me`, admin), `backend/internal/mail` (SMTP and log senders),
  `backend/internal/profiles` (visibility rules, `GET /api/v1/users/{handle}`).
- `backend/internal/config`: OIDC providers, SMTP, public URL, session lifetime, bootstrap admins,
  profile-visibility seed.
- `backend/internal/instance`: one more settings column, `profile_visibility`.
- `backend/internal/db`: a helper recognising unique-constraint violations.
- `backend/migrations/`: `00002_identity.sql` (users, OIDC identities, sessions, email tokens),
  `00003_profile_visibility.sql`.
- `backend/cmd/api/main.go`: mail sender, identity routes, cross-origin protection and session
  middleware around `/api/v1/`.
- New Go dependencies: `golang.org/x/crypto` (argon2), `github.com/coreos/go-oidc/v3`,
  `golang.org/x/oauth2`; `github.com/jackc/pgx/v5` becomes a direct dependency.
- `development/`: Dex service and config, traefik network alias, api environment, `.env.example`,
  `dev status`; `docs/development.md`.
- API surface: `/api/v1/auth/*`, `/api/v1/me*`, `/api/v1/users/{handle}`, `/api/v1/admin/users*`.
