## Context

What exists when this change starts (F1 `platform-core` archived, F2 `identity` implemented):

- `internal/config`: `config.LoadAPI()` with the error-collecting loader (`str`, `required`,
  `boolean`, `duration`, `oneOf`, `httpURL`, plus identity's `integer` and `list`);
  `API.PublicURL` (`KATALOG_PUBLIC_URL`, e.g. `https://www.katalog.acmealias.org`, trailing `/`
  trimmed) and `API.OIDC []OIDCProvider{ID, Name, …}`.
- `internal/db`: `db.Model` (UUIDv7 `ID`, timestamps), goose migrations embedded from
  `backend/migrations/` (`00001_instance_settings`, `00002_identity`, `00003_profile_visibility`),
  `db.UniqueViolation`, `dbtest.New(t)`.
- `internal/httpx`: `WriteJSON`, `ReadJSON`, the envelope `{"error":{"code","message"}}`.
- `internal/identity`: `User` (with `Status` `active|pending|disabled`, `Role`), the
  `katalog_session` cookie, `identity.Authenticate(s, next)` which puts a `principal` into the
  context, `identity.UserFrom(ctx)`, `RequireUser`, `RequireAdmin`; JSON endpoints
  `POST /api/v1/auth/login`, `POST /api/v1/auth/logout`, and the browser flow
  `GET /api/v1/auth/oidc/{provider}/start?returnTo=<local path>`. identity's design said: "F3 will
  add 'or an `Authorization: Bearer` token'; handlers never look at cookies."
- `cmd/api/main.go`: an inner mux with every `/api/v1/…` route, mounted on the root mux as
  `cop.Handler(identity.Authenticate(svc, api))`, where `cop` is Go's
  `http.NewCrossOriginProtection()`.
- Traefik (`development/docker-compose.yml`): `/api` on `www.` and `admin.` → api; `/mcp` on `www.`
  → mcp; everything else on `www.` → the Angular dev server (not created yet). The reserved handles
  already include `oauth`, so `/oauth` can never be a profile URL.

The MCP authorization specification (revision 2025-11-25, the current one) is the main external
constraint. In short, for a *remote* MCP server (one reached over HTTPS, which is the only kind
Katalog has):

1. The MCP server is an OAuth *protected resource*: it answers an unauthenticated request with
   `401` and `WWW-Authenticate: Bearer resource_metadata="<url>"`.
2. That URL serves *protected resource metadata* (RFC 9728) naming the *authorization server*
   (AS) that issues tokens for it.
3. The client reads the AS's metadata (RFC 8414 at `/.well-known/oauth-authorization-server`; it
   also tries OpenID Connect discovery) and refuses to continue unless `code_challenge_methods_supported`
   is present, i.e. PKCE is supported.
4. The client identifies itself in one of three ways, in this order of preference: a *client ID
   metadata document* (the client's `client_id` is an https URL the AS fetches; advertised by
   `client_id_metadata_document_supported: true`), a pre-registered client id, or *dynamic client
   registration* (RFC 7591, `registration_endpoint`).
5. Authorization code flow with PKCE `S256`, always sending `resource=<MCP server URL>` (RFC 8707)
   on both the authorization and the token request.
6. The MCP server must only accept tokens issued for itself, and must not forward a client's token
   to some *other* service ("token passthrough").

The clients this has to work with, as of writing: Claude Code (dynamic registration; metadata
documents in newer versions), Codex CLI, opencode, Cursor, VS Code, Gemini CLI (dynamic
registration). They use loopback redirect URIs like `http://localhost:54213/callback` or
`http://127.0.0.1:33418/`, with a port chosen at random per login; Cursor uses a private-use
scheme `cursor://anysphere.cursor-mcp/oauth/callback`.

Words used below, each explained once where it first matters:

- **Client**: a program that wants a token: Claude Code, the `katalog` CLI. All our clients are
  *public clients*: they run on the user's machine and cannot keep a secret, so they authenticate
  with PKCE instead of a client secret.
- **Grant**: our name for one "user U allowed client C" event: created when an authorization code
  is redeemed, it owns the refresh token chain and the access tokens. Revoking the grant logs that
  client out. The user's "connected applications" list is the list of their grants.
- **Access token**: short-lived (1 hour) bearer token sent with each request.
- **Refresh token**: long-lived (30 days) token used only at `/oauth/token` to get a new access
  token. *Rotation*: each use returns a new refresh token and burns the old one.
- **Bearer token**: any token where possession is enough (`Authorization: Bearer <token>`).
- **Resource**: a thing a token is used at. We have two, identified by URL:
  `https://www.katalog.acmealias.org/mcp` (the MCP server) and `https://www.katalog.acmealias.org/api`
  (the HTTP API). A token's *audience* is the resource it was issued for.
- **Scope**: a named permission inside a token (`katalog`, `git:read`, `git:write`).
- **PAT**: personal access token, created by the user by hand, not through OAuth.

## Goals / Non-Goals

**Goals:**

- `claude mcp add --transport http katalog https://www.katalog.acmealias.org/mcp` (and the
  equivalent in Codex, opencode, Cursor) ends, after one browser round trip, with a working token,
  without the user copying anything. (The `/mcp` half of that is F4; this change makes every OAuth
  step before the first MCP call work and testable.)
- The CLI (L6) can log in with the same server, using a loopback redirect (RFC 8252, "OAuth for
  native apps"), without registering anything.
- git over HTTPS (L1) and scripts can use a PAT; L1 and F4 have one way to validate any token.
- A leaked database backup yields no usable token; a leaked refresh token is detected on reuse.
- Everything testable with `dbtest` and `httptest`, including a full register → authorize →
  token → refresh → revoke flow, without a browser.

**Non-Goals:**

- OpenID Connect provider features (ID tokens, `userinfo`, `/.well-known/openid-configuration`,
  JWKS). We are a plain OAuth server; nobody "logs in with Katalog" elsewhere.
- JWT access tokens and token introspection by third parties (RFC 7662). Tokens are opaque; only
  our own binaries validate them, through the api.
- Confidential clients (client secrets), `client_credentials`, device authorization grant
  (RFC 8628). The CLI uses loopback; a headless machine can use a PAT. The device flow can be added
  later without touching anything here.
- The MCP server's own 401 / `WWW-Authenticate` and its token check (F4); git's credential
  handling (L1); the CLI's login command and token storage (L6).
- A styled UI. The sign-in and consent pages are deliberately plain; F5 may restyle or replace
  them. Token and application management pages are F5 (this change provides their JSON API).
- Rate limiting of `/oauth/register` and `/oauth/token` (abuse protection is uncarried in the
  foundation split).

## Decisions

### Worked example: an MCP client's first login

Instance `https://www.katalog.acmealias.org`, user `ruben` with a Dex identity, opencode freshly
pointed at `https://www.katalog.acmealias.org/mcp`. Steps 1 and 8 are F4; the rest is this change.

**1. opencode calls the MCP server without a token** and gets (from F4)

```
HTTP/1.1 401 Unauthorized
WWW-Authenticate: Bearer resource_metadata="https://www.katalog.acmealias.org/.well-known/oauth-protected-resource/mcp", scope="katalog"
```

**2. It fetches the protected resource metadata** (served by the api):

```
GET /.well-known/oauth-protected-resource/mcp
```
```json
{
  "resource": "https://www.katalog.acmealias.org/mcp",
  "authorization_servers": ["https://www.katalog.acmealias.org"],
  "scopes_supported": ["katalog"],
  "bearer_methods_supported": ["header"],
  "resource_name": "Katalog MCP server"
}
```

**3. It fetches the authorization server metadata:**

```
GET /.well-known/oauth-authorization-server
```
```json
{
  "issuer": "https://www.katalog.acmealias.org",
  "authorization_endpoint": "https://www.katalog.acmealias.org/oauth/authorize",
  "token_endpoint": "https://www.katalog.acmealias.org/oauth/token",
  "registration_endpoint": "https://www.katalog.acmealias.org/oauth/register",
  "revocation_endpoint": "https://www.katalog.acmealias.org/oauth/revoke",
  "scopes_supported": ["katalog", "git:read", "git:write"],
  "response_types_supported": ["code"],
  "response_modes_supported": ["query"],
  "grant_types_supported": ["authorization_code", "refresh_token"],
  "token_endpoint_auth_methods_supported": ["none"],
  "revocation_endpoint_auth_methods_supported": ["none"],
  "code_challenge_methods_supported": ["S256"],
  "client_id_metadata_document_supported": true,
  "authorization_response_iss_parameter_supported": true
}
```

**4. It registers itself** (opencode uses dynamic registration):

```
POST /oauth/register
Content-Type: application/json

{"client_name": "opencode", "redirect_uris": ["http://127.0.0.1:19876/mcp/oauth/callback"],
 "grant_types": ["authorization_code", "refresh_token"], "response_types": ["code"],
 "token_endpoint_auth_method": "none"}
```
```
HTTP/1.1 201 Created
{"client_id": "0193b0c4-7e21-7d4a-8f3e-5a1c9b2d6e80", "client_id_issued_at": 1795600000,
 "client_name": "opencode", "redirect_uris": ["http://127.0.0.1:19876/mcp/oauth/callback"],
 "grant_types": ["authorization_code", "refresh_token"], "response_types": ["code"],
 "token_endpoint_auth_method": "none"}
```

A client that supports metadata documents skips this and uses e.g.
`client_id=https://opencode.ai/oauth/client-metadata.json` (illustrative URL) in step 5; the api
then fetches that document instead (see "Client ID metadata documents").

**5. It opens the browser** at

```
https://www.katalog.acmealias.org/oauth/authorize?response_type=code
  &client_id=0193b0c4-7e21-7d4a-8f3e-5a1c9b2d6e80
  &redirect_uri=http%3A%2F%2F127.0.0.1%3A19876%2Fmcp%2Foauth%2Fcallback
  &code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM&code_challenge_method=S256
  &state=af0ifjsldkj&scope=katalog
  &resource=https%3A%2F%2Fwww.katalog.acmealias.org%2Fmcp
```

The `code_challenge` is `base64url(sha256(verifier))` of a random `verifier` that opencode keeps in
memory.

**6. Ruben is not signed in in this browser**, so the page shows "Sign in to continue to opencode"
with a "Dex (dev)" button (and a password form if password auth is on). The button links to
`/api/v1/auth/oidc/dex/start?returnTo=%2Foauth%2Fauthorize%3Fresponse_type%3Dcode%26…`; identity's
OIDC flow signs him in and redirects back to the same authorize URL, now with a session cookie.

**7. The consent screen:**

```
  opencode
  wants to use your Katalog account ruben

  ✓ Use Katalog as you: your katas, attempts and profile
  For: Katalog MCP server
  You will be sent back to 127.0.0.1:19876

  ⚠ "opencode" is the name the application gave itself; Katalog has not verified it.

  [ Allow ]  [ Deny ]          Not ruben? Sign out
```

"Allow" posts the form back to `POST /oauth/authorize`. The api re-validates every parameter,
stores an authorization code (hashed) and redirects:

```
HTTP/1.1 302 Found
Location: http://127.0.0.1:19876/mcp/oauth/callback?code=Vb3m…43 chars…&state=af0ifjsldkj&iss=https%3A%2F%2Fwww.katalog.acmealias.org
```

**8. opencode swaps the code** (within 60 seconds, once):

```
POST /oauth/token
Content-Type: application/x-www-form-urlencoded

grant_type=authorization_code&code=Vb3m…&client_id=0193b0c4-…
&redirect_uri=http%3A%2F%2F127.0.0.1%3A19876%2Fmcp%2Foauth%2Fcallback
&code_verifier=dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk
&resource=https%3A%2F%2Fwww.katalog.acmealias.org%2Fmcp
```
```json
{"access_token": "katalog_at_q8Xr…", "token_type": "Bearer", "expires_in": 3600,
 "refresh_token": "katalog_rt_M2kd…", "scope": "katalog"}
```

From now on opencode sends `Authorization: Bearer katalog_at_q8Xr…` to `/mcp`. F4's server
validates it with `GET /api/v1/auth/token` (same header) and gets
`{"kind":"oauth","resource":"https://www.katalog.acmealias.org/mcp","scopes":["katalog"],…}`.

**9. An hour later** the access token expires; opencode posts
`grant_type=refresh_token&refresh_token=katalog_rt_M2kd…&client_id=…` and gets a new access token
*and* a new refresh token `katalog_rt_Zp0w…`. `katalog_rt_M2kd…` is now burned: if anyone presents
it again, the api deletes the whole grant and opencode (and the thief) must log in again.

**10. Ruben disconnects** opencode on the settings page (F5, calling
`DELETE /api/v1/me/applications/{grantId}`) or opencode logs out (`POST /oauth/revoke`). Either
deletes the grant with all its tokens.

### Worked example: the CLI (L6)

`katalog login https://www.katalog.acmealias.org` will: listen on `127.0.0.1:<random port>`, open
`/oauth/authorize?response_type=code&client_id=katalog-cli&redirect_uri=http%3A%2F%2F127.0.0.1%3A49731%2Fcallback&scope=katalog%20git%3Awrite&resource=https%3A%2F%2Fwww.katalog.acmealias.org%2Fapi&code_challenge=…&code_challenge_method=S256&state=…`,
receive the code on its loopback listener, swap it, store the refresh token. `katalog-cli` is a
*built-in* client: a row the migration inserts, with the redirect URI
`http://127.0.0.1/callback`. Because RFC 8252 says loopback redirect URIs must match on any port,
`http://127.0.0.1:49731/callback` matches it. No registration call, no metadata document to host.

### Package layout

```
backend/internal/oauth/
  server.go        Server{DB, Cfg, MetadataClient}, Config, New; resource URLs; instance name lookup
  models.go        Client, AuthorizationCode, Grant, Token, PersonalAccessToken
  secret.go        newSecret(prefix) (token, hash), hashSecret, token prefixes
  scopes.go        known scopes, parseScopes, descriptions for the consent page
  clients.go       redirect URI rules and matching, POST /oauth/register, resolveClient
  cimd.go          client ID metadata documents: fetch with SSRF guard, validate, cache in oauth_clients
  metadata.go      /.well-known/oauth-authorization-server, /.well-known/oauth-protected-resource/{mcp,api}
  cors.go          CORS wrapper for the non-browser OAuth endpoints
  grants.go        issueCode, redeemCode, refresh, revokeGrant, sweep (database logic, no HTTP)
  authorize.go     GET/POST /oauth/authorize: validation, sign-in page, consent page, redirect
  web/             consent.html, signin.html, error.html, oauth.css, oauth.js (embed.FS)
  token.go         POST /oauth/token (form parsing, RFC 6749 error JSON)
  revoke.go        POST /oauth/revoke
  bearer.go        Authenticate middleware, Verify, CredentialFrom, session-only and scope rules
  pat.go           /api/v1/me/tokens
  applications.go  /api/v1/me/applications
  tokeninfo.go     GET /api/v1/auth/token
  routes.go        MountRoot (/.well-known, /oauth), MountAPI (/api/v1/…): the only place with paths
```

One package, because PATs, OAuth tokens and the bearer middleware share the secret format, the
hashing, the scope list and the `Credential` type. It imports `identity` (for `User` and
`WithUser`), never the reverse, so identity stays ignorant of tokens.

Rejected: **an off-the-shelf AS** (Ory Hydra, Keycloak, Zitadel as a sidecar): the owner's decision,
and for good reasons: a second service with its own database and login/consent integration for
self-hosters to run, for a feature set that is a few hundred lines when limited to public clients
and opaque tokens. Rejected: **a Go OAuth library** (`ory/fosite`, `go-oauth2/oauth2`). fosite is
complete but large, built around its own storage interfaces and JWT strategies, and still leaves
DCR policy, metadata documents, consent and resource indicators to us; `go-oauth2/oauth2` lags
OAuth 2.1 (PKCE optional, plain allowed). The parts that are hard to get right (constant-time
compare, randomness, hashing) are standard library calls.

### Schema

`backend/migrations/00004_oauth.sql` (the next free number after identity's `00003`):

```sql
-- +goose Up
CREATE TABLE oauth_clients (
    id                  uuid        PRIMARY KEY,
    client_id           text        NOT NULL UNIQUE,
    kind                text        NOT NULL CHECK (kind IN ('builtin', 'dynamic', 'metadata_document')),
    name                text        NOT NULL,
    redirect_uris       text[]      NOT NULL CHECK (cardinality(redirect_uris) BETWEEN 1 AND 10),
    metadata_fetched_at timestamptz,
    created_at          timestamptz NOT NULL,
    updated_at          timestamptz NOT NULL
);

CREATE TABLE oauth_grants (
    id           uuid        PRIMARY KEY,
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    client_id    uuid        NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    scopes       text[]      NOT NULL,
    resource     text,
    last_used_at timestamptz NOT NULL,
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL
);
CREATE INDEX oauth_grants_user_id_idx ON oauth_grants (user_id);

CREATE TABLE oauth_authorization_codes (
    id             uuid        PRIMARY KEY,
    code_hash      bytea       NOT NULL UNIQUE,
    client_id      uuid        NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    user_id        uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    redirect_uri   text        NOT NULL,
    code_challenge text        NOT NULL,
    scopes         text[]      NOT NULL,
    resource       text,
    expires_at     timestamptz NOT NULL,
    used_at        timestamptz,
    grant_id       uuid        REFERENCES oauth_grants (id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL,
    updated_at     timestamptz NOT NULL
);

CREATE TABLE oauth_tokens (
    id         uuid        PRIMARY KEY,
    grant_id   uuid        NOT NULL REFERENCES oauth_grants (id) ON DELETE CASCADE,
    kind       text        NOT NULL CHECK (kind IN ('access', 'refresh')),
    token_hash bytea       NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);
CREATE INDEX oauth_tokens_grant_id_idx ON oauth_tokens (grant_id);

CREATE TABLE personal_access_tokens (
    id           uuid        PRIMARY KEY,
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         text        NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    token_hash   bytea       NOT NULL UNIQUE,
    scopes       text[]      NOT NULL CHECK (cardinality(scopes) >= 1),
    expires_at   timestamptz NOT NULL,
    last_used_at timestamptz,
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL
);
CREATE INDEX personal_access_tokens_user_id_idx ON personal_access_tokens (user_id);

INSERT INTO oauth_clients (id, client_id, kind, name, redirect_uris, created_at, updated_at)
VALUES ('0193b000-0000-7000-8000-000000000001', 'katalog-cli', 'builtin', 'Katalog CLI',
        ARRAY['http://127.0.0.1/callback'], now(), now());

-- +goose Down
DROP TABLE personal_access_tokens;
DROP TABLE oauth_tokens;
DROP TABLE oauth_authorization_codes;
DROP TABLE oauth_grants;
DROP TABLE oauth_clients;
```

Three rows of `oauth_clients` on the dev stack after a day:

| client_id                                   | kind                | name        | redirect_uris                                   |
|---------------------------------------------|---------------------|-------------|-------------------------------------------------|
| `katalog-cli`                               | builtin             | Katalog CLI | `{http://127.0.0.1/callback}`                   |
| `0193b0c4-7e21-7d4a-8f3e-5a1c9b2d6e80`      | dynamic             | opencode    | `{http://127.0.0.1:19876/mcp/oauth/callback}`   |
| `https://opencode.ai/oauth/client-metadata.json` | metadata_document | opencode | `{http://127.0.0.1/mcp/oauth/callback}`        |

Choices inside the schema:

- **`client_id` text next to the UUID `id`.** The public identifier has three shapes: a fixed word
  (`katalog-cli`), a UUID string for dynamic clients (the row's own `id`, so nothing extra to
  generate), and an https URL for metadata documents. Foreign keys use the UUID `id`, so a client
  row deleted cascades to its grants and codes.
- **`text[]` columns** for redirect URIs and scopes: small, always read whole, never joined.
  GORM has no built-in mapping for PostgreSQL arrays, so `models.go` defines one small type
  `stringList []string`: `Scan` delegates to pgx's own array codec
  (`pgtype.NewMap().SQLScanner((*[]string)(l)).Scan(src)`; pgx is already a direct dependency since
  identity) and `Value` writes a quoted array literal (`{"katalog","git:read"}`, escaping `"` and
  `\`). Rejected: `github.com/lib/pq`'s `pq.StringArray` (a second PostgreSQL driver as a
  dependency for one type); a join table per array (one row per scope) for data never queried by
  element; JSONB (loses the `cardinality` checks and reads worse in `psql`).
- **`resource` nullable.** NULL means "issued without a resource indicator" and is accepted by every
  Katalog resource (see "Resource indicators"). PATs have no resource column at all: they are
  always valid at every resource.
- **Codes keep `used_at` and `grant_id`** instead of being deleted on use, so a second redemption
  of the same code can be recognised and the grant it produced revoked (OAuth 2.1 §4.1.3 asks for
  this). Expired codes are swept.
- **Access and refresh tokens in one table** with `kind`: same shape, same lookup, both die with
  the grant. A refresh token's `used_at` marks it as rotated.
- **No `client_secret` column**: every client is public.
- **The built-in CLI row is inserted by the migration** with a fixed UUIDv7-shaped literal. It is
  data the code depends on (like an enum), so it belongs with the schema, not with startup seeding.

### Token format and storage

Every secret is 32 bytes from `crypto/rand`, base64url without padding (43 characters), behind a
prefix that says what it is:

| Kind              | Example                                              | Lifetime |
|-------------------|------------------------------------------------------|----------|
| access token      | `katalog_at_q8XrT0…` (54 chars)                      | `KATALOG_OAUTH_ACCESS_TOKEN_TTL`, default `1h` |
| refresh token     | `katalog_rt_M2kd9w…`                                 | `KATALOG_OAUTH_REFRESH_TOKEN_TTL`, default `720h`, renewed on each rotation |
| PAT               | `katalog_pat_Hc71Lp…`                                | chosen at creation, 1–366 days, default 90 |
| authorization code| `Vb3m…` (no prefix: it never leaves a redirect URL)  | 60 s, single use |

The database stores only `sha256(token)` (`bytea`), like identity's sessions; 256 random bits leave
nothing to guess, so a fast hash is right. The prefix (1) lets the bearer middleware pick the table
without trying both, (2) lets secret scanners (GitHub's push protection, gitleaks) recognise a
leaked Katalog token by pattern, (3) makes a token pasted into a chat recognisable to a human.

`secret.go`:

```go
const (prefixAccess = "katalog_at_"; prefixRefresh = "katalog_rt_"; prefixPAT = "katalog_pat_")
func newSecret(prefix string) (token string, hash []byte)
func hashSecret(token string) []byte
```

Rejected: **JWT access tokens** (signed, self-contained). They spare the database lookup but cannot
be revoked before expiry, need a signing key to configure and rotate, and our only resource servers
(api, mcp, git) all reach the api anyway. Rejected: argon2 for token hashes (needless cost; it
defends low-entropy inputs).

### Scopes

| Scope       | Grants                                                                 |
|-------------|------------------------------------------------------------------------|
| `katalog`   | use `/api/v1` (and so MCP) as the user, except session-only endpoints  |
| `git:read`  | clone and fetch repositories the user may read (enforced by L1)        |
| `git:write` | also push; implies `git:read`                                          |

Three, because three things are actually distinguishable today: the api, reading git, writing git.
A PAT for a CI job that only clones gets `git:read`; one for a laptop's git gets `git:write`; MCP
clients get `katalog`. Finer api scopes (`katas:write`, `profile:read`) were rejected: nothing would
use them yet, every new endpoint would have to pick one, and the consent screen gets longer. Adding
a scope later is backwards compatible.

Parsing (`parseScopes(s string) []string`): split on spaces, drop unknown scopes silently, drop
duplicates, keep a canonical order (`katalog`, `git:read`, `git:write`); an empty result becomes
`["katalog"]`. *Silently dropping* is deliberate: VS Code and others sometimes request `openid
profile` or `offline_access` out of habit, and RFC 6749 §3.3 allows the AS to issue fewer scopes
than asked (it then reports the issued `scope` in the token response, which we always do).
Rejected: `invalid_scope` for unknown scopes, which would break such clients for no security gain.
PAT creation, a JSON API we own, *does* reject unknown scopes (400 `invalid_scope`), because there
a typo should be visible.

`offline_access` is not a scope here: every grant gets a refresh token.

### Clients: built-in, dynamic, metadata document

`resolveClient(ctx, clientID string) (*Client, error)`:

- `client_id` starting with `https://` → metadata document (below).
- otherwise → look up `oauth_clients.client_id`; unknown → error.

**Dynamic registration** `POST /oauth/register` (RFC 7591). Request JSON, max 16 KiB, unknown
fields *ignored* (RFC 7591 lets clients send `logo_uri`, `software_id`, `scope`, `contacts`, …).
Rules:

- `redirect_uris`: required, 1–10 entries, each valid per "Redirect URIs" below; else 400
  `{"error":"invalid_redirect_uri","error_description":"…"}`.
- `client_name`: optional, trimmed, control characters removed, cut to 100; default "Unnamed
  application".
- `grant_types`, if given, must include `authorization_code` (may include `refresh_token`);
  `response_types`, if given, must be `["code"]`; else 400 `invalid_client_metadata`.
- `token_endpoint_auth_method`: whatever is asked, we register `none` and say so in the response.
  RFC 7591 §3.2.1 lets the server replace requested values; a client asking for
  `client_secret_basic` learns from the response that it has no secret. (All MCP clients we know
  ask for `none`.)
- Response 201 with `client_id` (the row's UUID), `client_id_issued_at`, and the registered
  metadata. No `registration_access_token`: clients cannot update or delete their registration
  (RFC 7592 is optional and no MCP client uses it).

No authentication: anyone can register, as the MCP specification expects. Registration creates no
power by itself: a client can only get tokens through a user's consent, and the consent screen
warns that its name is unverified. Abuse (millions of registrations) is bounded by a sweep: each
registration deletes `dynamic` clients older than 7 days that have no grant
(`// ponytail:` unindexed sweep on each registration; upgrade path: periodic job).

**Client ID metadata documents** (`cimd.go`, IETF draft-ietf-oauth-client-id-metadata-document, as
adopted by MCP 2025-11-25). When `client_id` is an https URL:

1. The URL must be `https`, have a non-empty path other than `/`, no fragment, no userinfo, no
   `.`/`..` segments; else the authorize request fails with the error page.
2. If `oauth_clients` has a fresh row for it (`metadata_fetched_at` within 24 h), use it.
3. Otherwise fetch it with the *metadata client*: timeout 5 s, no redirects followed, body at most
   10 KiB, `Accept: application/json`, status must be 200.
4. **SSRF guard.** *Server-side request forgery* is tricking a server into requesting a URL of the
   attacker's choosing, typically an internal one (`http://169.254.169.254/` cloud metadata,
   `https://postgres:5432`, the admin interface on localhost). Here anyone can make us fetch any
   https URL by putting it in `client_id`. So the metadata client's `net.Dialer.Control` rejects
   every resolved address that is not public: loopback, private (RFC 1918, `fc00::/7`), link-local,
   CGNAT `100.64.0.0/10`, unspecified, multicast (`netip.Addr` methods plus one prefix check).
   Checking in `Control` (after DNS resolution, per connection) rather than resolving the host
   ourselves first defeats DNS rebinding (a name that resolves to a public IP for the check and to
   `127.0.0.1` for the fetch). Tests replace `Server.MetadataClient` with a plain client pointed at
   an `httptest.NewTLSServer`.
5. The document must parse as JSON with `client_id` equal to the URL (exactly), `redirect_uris`
   valid as for registration, `token_endpoint_auth_method` absent or `none` (we support no other),
   `grant_types` as for registration. `client_name` as for registration, default: the URL's host.
6. Upsert the `oauth_clients` row (`kind='metadata_document'`, `metadata_fetched_at=now`).

A fetch or validation failure renders the authorize error page "Katalog could not load the
application's metadata from <url>" (logged with detail). A stale cached row is not used when the
refetch fails: metadata documents are how a client revokes a compromised redirect URI.

`// ponytail:` 24 h fixed cache instead of honouring `Cache-Control`; upgrade path: parse
`max-age` and clamp it to [5 min, 24 h].

Why support both: the MCP specification says clients and servers SHOULD support metadata documents
and keeps dynamic registration as a MAY for backwards compatibility. Today Codex, opencode, Cursor
and Gemini CLI register dynamically; newer Claude Code and VS Code versions prefer metadata
documents when the AS advertises them. Rejected: dynamic registration only (works today, but the
specification is moving away from it, and metadata documents give the consent screen a verified
domain to show); metadata documents only (locks out most current clients); pre-registration only
(every self-hoster would have to register every AI tool by hand).

### Redirect URIs

Allowed at registration or in a metadata document (`validRedirectURI`):

- `https://…` with a host;
- `http://` only with host `localhost`, `127.0.0.1` or `[::1]` (*loopback*: the client listens on
  the user's own machine);
- a *private-use scheme* (RFC 8252 §7.1) such as `cursor://anysphere.cursor-mcp/oauth/callback`:
  any scheme other than `http`, `https`, `javascript`, `data`, `file`, `vbscript`, `about`, `blob`;
- never a fragment (`#…`).

Matching an authorize request's `redirect_uri` against the client's registered ones
(`matchRedirectURI`): exact string comparison, with one exception from RFC 8252 §7.3: when both are
`http` loopback URIs with the same host, the port is ignored. So with the built-in CLI's
`http://127.0.0.1/callback` registered:

| requested                               | matches? | why |
|-----------------------------------------|----------|-----|
| `http://127.0.0.1:49731/callback`       | yes      | loopback, port ignored |
| `http://localhost:49731/callback`       | no       | different host (`localhost` ≠ `127.0.0.1`) |
| `http://127.0.0.1:49731/callback/x`     | no       | path differs |
| `https://127.0.0.1/callback`            | no       | scheme differs |

Rejected: prefix or wildcard matching (the classic open-redirect hole); treating `localhost` and
`127.0.0.1` as equal (RFC 8252 recommends IP literals and clients register exactly what they use).

### Resource indicators and audience

Two resources, derived from `KATALOG_PUBLIC_URL`, never configured separately:

- `<PublicURL>/mcp`: the MCP server (F4). `resource_name` "<instance name> MCP server".
- `<PublicURL>/api`: the HTTP API (CLI, scripts). `resource_name` "<instance name> API".

The `resource` parameter on `/oauth/authorize` is optional. If given, exactly one value, compared
after trimming one trailing `/`, must name one of the two; otherwise the client is redirected back
with `error=invalid_target` (RFC 8707). The token request may repeat it; if it does, it must equal
the code's. The grant, and every token it produces, carries the resource.

Who checks the audience:

- **The api accepts tokens for either resource, and tokens without one.** The MCP server is a thin
  adapter that reaches data only through the api (AGENTS.md), so it calls the api with the very
  token it received. This is not the "token passthrough" the MCP specification forbids: that rule
  is about forwarding a token to an *upstream service it was not issued for*; the api is the issuer
  and the same trust domain, and an MCP token gives no more than the same user's api access
  through MCP would.
- **The MCP server (F4) accepts only tokens whose resource is `<PublicURL>/mcp` or NULL** (and,
  F4's choice, PATs), learning the resource from `GET /api/v1/auth/token`. A token the CLI got for
  `/api` is therefore refused at `/mcp`: that is the audience binding.
- **git (L1)** decides by scope (`git:read`/`git:write`), not resource.

Why NULL is accepted everywhere: MCP clients written against the 2025-03-26 revision of the
specification send no `resource` parameter. Refusing them would break working tools; giving them a
token valid at both our resources gives them nothing they could not get anyway. Rejected: making
`resource` required (breaks those clients); defaulting a missing `resource` to `/api` (F4 would then
refuse their tokens).

### Authorization endpoint and consent

`GET /oauth/authorize` (query) and `POST /oauth/authorize` (form, the consent decision; the hidden
inputs carry the same parameters). Both run behind `cop` and `identity.Authenticate`, like
`/api/v1`. Validation, in this order:

1. `client_id` resolves (built-in, dynamic or metadata document) and `redirect_uri` is present and
   matches. If not, **render the error page and do not redirect** (RFC 6749 §4.1.2.1): redirecting
   to an unverified URI would make us an open redirector.
2. From here, errors redirect to `redirect_uri` with `error`, `error_description`, `state` (if
   sent) and `iss`:
   - `response_type` ≠ `code` → `unsupported_response_type`;
   - `code_challenge` missing or not 43 base64url characters, or `code_challenge_method` ≠ `S256`
     → `invalid_request` ("PKCE with S256 is required"). A missing method is not defaulted to
     `plain` (OAuth 2.1 removes `plain` for us since we support only `S256`);
   - bad `resource` → `invalid_target`;
   - `scope` → `parseScopes` (never an error).
3. No session → the sign-in page (GET) or 401 error page (POST).
4. GET → the consent page. POST with `decision=deny` → redirect with `error=access_denied`. POST
   with `decision=allow` → `issueCode` and redirect with `code`, `state`, `iss`.

The `iss` parameter (RFC 9207) tells the client which AS answered, which defeats *mix-up attacks*
where a client talking to several servers is tricked into sending one server's code to another;
MCP clients talk to many servers, so it is cheap insurance.

**Consent is asked every time**, no "remember this decision". A remembered consent would let
anyone who can start a login for a known `client_id` (for metadata documents the `client_id` is a
public URL; for loopback redirects any local process can listen) obtain a code without the user
noticing. MCP clients log in rarely (refresh tokens last 30 days, renewed on use), so the extra
click costs little.

**The consent page** shows: the client's name; for metadata-document clients "from
**opencode.ai**" (the `client_id` URL's host, which we fetched, so the domain is verified); for
dynamic clients the warning that the name is self-chosen; for the built-in CLI nothing extra; the
scopes as sentences (from `scopes.go`); the resource's name; the redirect target's host and port
("You will be sent back to 127.0.0.1:19876" or "to cursor://anysphere.cursor-mcp"); the signed-in
handle with "Not ruben? Sign out".

**The sign-in page** (no session) shows "Sign in to continue to <client name>", a password form if
`instance_settings.password_auth` is on, and one link per configured OIDC provider to
`/api/v1/auth/oidc/{id}/start?returnTo=<the current /oauth/authorize?… path and query>`. identity's
`returnTo` validation accepts a local path with a query string, and its callback redirects to
`${PublicURL}${returnTo}`. If self-signup is on, a "Create an account" link to
`${PublicURL}/signup` (F5's page). The password form is submitted by `oauth.js` with `fetch` to
`POST /api/v1/auth/login` (JSON), then the page reloads; error codes from identity
(`invalid_credentials`, `email_unverified`, `account_pending`, …) become messages. "Sign out" posts
to `POST /api/v1/auth/logout` the same way.

Pages are `html/template` files in `backend/internal/oauth/web/`, embedded with `embed.FS`, plus
`oauth.css` and `oauth.js` served at `/oauth/assets/…`. Every HTML response carries:

```
Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; frame-ancestors 'none'
X-Frame-Options: DENY
Cache-Control: no-store
Referrer-Policy: no-referrer
```

`frame-ancestors 'none'` and `X-Frame-Options` stop *clickjacking* (our consent page loaded
invisibly in a frame on an attacker's site, with the victim tricked into clicking "Allow"). There
is deliberately no `form-action` directive: browsers apply it to the redirect that follows the
consent POST, and the redirect target (`http://127.0.0.1:…`, `cursor://…`) is not known in advance.
CSRF on the consent POST is stopped by `cop` (a cross-site form post is refused) and by the session
cookie's `SameSite=Lax`.

Rejected: **an Angular consent page with a JSON consent API**. F5 does not exist yet, and L6 (CLI
login) comes before F5 in the order. The server-rendered page is ~150 lines of templates; F5 may
replace it by changing the authorize endpoint to redirect to an Angular route, with the decision
POST staying as it is. Rejected: **a signed or stored "pending authorization request"** between GET
and POST: re-validating the parameters on POST costs nothing and needs no state; a user tampering
with the hidden fields only changes their own request, which is validated identically.
Rejected: **sign-in with a Go form handler** calling identity internals: identity's login logic
would need a second, form-shaped entry point; the 30 lines of `oauth.js` reuse the JSON endpoint
unchanged.

### Grants, codes and the token endpoint

`grants.go`, database logic with no HTTP:

```go
func (s *Server) issueCode(ctx, client *Client, user *identity.User, redirectURI, challenge string, scopes []string, resource *string) (code string, err error)
func (s *Server) redeemCode(ctx, clientID, code, redirectURI, verifier string, resource *string) (TokenPair, error)
func (s *Server) refresh(ctx, clientID, refreshToken string, resource *string, scopes []string) (TokenPair, error)
func (s *Server) revokeGrant(ctx, grantID uuid.UUID) error
type TokenPair struct{ Access, Refresh string; ExpiresIn int; Scopes []string }
```

**redeemCode**, in one transaction:

1. Find the code by hash. Missing or expired → `invalid_grant`.
2. `UPDATE … SET used_at = now() WHERE id = ? AND used_at IS NULL`; zero rows means it was already
   used: delete the grant recorded in `grant_id` (if any) and answer `invalid_grant`. This makes
   double redemption, by a race or by an attacker who intercepted the code, end with nobody holding
   tokens.
3. Client must equal the code's client (`invalid_grant`); `redirect_uri` must equal the code's
   exactly; `resource`, if sent, must equal the code's (`invalid_target`).
4. PKCE: the verifier must be 43–128 characters of `[A-Za-z0-9-._~]` and
   `base64url(sha256(verifier))` must equal the stored challenge (`subtle.ConstantTimeCompare`);
   else `invalid_grant`.
5. The user must be `active` (`invalid_grant`).
6. Create the grant (`last_used_at=now`), set the code's `grant_id`, create one access and one
   refresh token, return them.

**refresh**, in one transaction:

1. Find the refresh token by hash (prefix must be `katalog_rt_`). Missing or expired →
   `invalid_grant`. Its grant's client must equal `client_id` (`invalid_grant`).
2. Burn it: `UPDATE … SET used_at = now() WHERE id = ? AND used_at IS NULL`. Zero rows means
   **reuse**: delete the grant (all its tokens die) and answer `invalid_grant`.
3. `resource`, if sent, must equal the grant's (`invalid_target`); `scope`, if sent, must be a
   subset of the grant's (`invalid_scope`); tokens always carry the grant's full scopes.
4. User still `active` (`invalid_grant`).
5. New access token, new refresh token (expiry `now + refresh TTL`), `last_used_at = now`.

Worked example of reuse detection: Mallory copies `katalog_rt_M2kd…` from Ruben's opencode config.
Case A, Mallory refreshes first: she gets tokens; later opencode presents `katalog_rt_M2kd…`, which
is burned → grant deleted, Mallory's new tokens die with it, Ruben sees opencode ask him to log in
again (and can revoke and investigate). Case B, opencode refreshed first: Mallory's copy is burned →
grant deleted, opencode's current tokens die too, Ruben logs in again, Mallory has nothing.

`// ponytail:` no grace period for refresh races: a client that refreshes twice concurrently with
the same token logs itself out. Upgrade path: accept a just-used refresh token for ~30 s and return
the same new pair.

**`POST /oauth/token`** (`token.go`): `application/x-www-form-urlencoded`, `client_id` in the body
(public clients send no `Authorization` header; one that does is ignored). Unknown `client_id` →
401 `invalid_client`. `grant_type` other than the two → `unsupported_grant_type`. Missing
parameters → `invalid_request`. Responses carry `Cache-Control: no-store` and `Pragma: no-cache`;
errors are RFC 6749 §5.2 JSON, `{"error":"invalid_grant","error_description":"…"}`, status 400
(401 for `invalid_client`). These are *not* our `{"error":{"code","message"}}` envelope: every OAuth
client library parses the RFC shape, and the endpoint lives outside `/api/v1` where our convention
applies. Metadata-document clients are resolved without refetching (the row exists since the
authorize step).

**Sweeping.** Each `issueCode` deletes expired codes; each token issuance deletes the user's
expired tokens and grants whose refresh tokens are all expired. `// ponytail:` sweeps run inline
and only for the user at hand; a global periodic job is the upgrade path if dead rows accumulate.

### Revocation

`POST /oauth/revoke` (RFC 7009), form fields `token`, `token_type_hint` (ignored), `client_id`.
Always 200 with an empty body, also for unknown tokens (RFC 7009 §2.2: the client cannot do
anything useful with an error, and it must not learn whether a token existed).

- `katalog_at_…` / `katalog_rt_…`: if its grant's client is `client_id`, delete the grant. Revoking
  either kind kills the whole grant: a client that logs out wants all of it gone, and RFC 7009 allows
  it.
- `katalog_pat_…`: delete the PAT, whatever `client_id` says. Anyone holding a leaked PAT can
  revoke it, which is the point (GitHub offers the same for leaked tokens).

### Personal access tokens

```
GET    /api/v1/me/tokens          → 200 {"tokens":[{id, name, scopes, createdAt, expiresAt, lastUsedAt}]}
POST   /api/v1/me/tokens          {"name":"laptop git","scopes":["git:write"],"expiresInDays":90}
                                  → 201 {id, name, scopes, createdAt, expiresAt, lastUsedAt:null, "token":"katalog_pat_…"}
DELETE /api/v1/me/tokens/{id}     → 204 (someone else's or unknown id: 404 not_found)
```

- `name`: trimmed, 1–100 characters, no control characters (400 `bad_request`). Not unique.
- `scopes`: non-empty, every entry known (400 `invalid_scope`); stored canonically
  (`git:write` does not add `git:read`; the check "has `git:read`" treats `git:write` as implying
  it).
- `expiresInDays`: 1–366, default 90 (400 `bad_request`). No "never expires": a forgotten token
  on an old laptop should die on its own. Rejected: unlimited tokens (GitHub offers them and warns;
  for a learning platform a yearly renewal is cheap).
- The token is in the 201 body only; it is never shown again.
- Listing sorts newest first and includes expired tokens (so the user sees why git stopped
  working); expired PATs are deleted 30 days after expiry by the sweep on creation.
- `lastUsedAt` updates at most once per hour per token (one write per hour, not per git fetch),
  as identity's sessions do.

`// ponytail:` no per-user limit on the number of PATs; upgrade path: 409 above e.g. 100.

### Connected applications

```
GET    /api/v1/me/applications       → 200 {"applications":[{id, clientId, clientName, clientKind, scopes, resource, createdAt, lastUsedAt}]}
DELETE /api/v1/me/applications/{id}  → 204 (deletes the grant; foreign/unknown id: 404)
```

`id` is the grant id. Each login creates a grant, so logging in with Claude Code on two machines
shows two entries, distinguishable by `createdAt` and `lastUsedAt`. Grants whose refresh tokens are
all expired are not listed (and are swept). This is how a user who lost a laptop disconnects its MCP
client without knowing anything about tokens. Not asked for explicitly, but revocation from the
user's side is the counterpart of revocation from the client's side, and it is ~60 lines.

### Bearer authentication of the api

`bearer.go`:

```go
type Credential struct {
    Kind      string     // "oauth" or "pat"
    TokenID   uuid.UUID  // oauth_tokens.id or personal_access_tokens.id
    Scopes    []string
    Resource  *string    // oauth only; nil = any
    ClientID  string     // oauth only
    ExpiresAt time.Time
}
func (s *Server) Verify(ctx context.Context, token string) (*identity.User, *Credential, error)
func (s *Server) Authenticate(withSession, withoutSession http.Handler) http.Handler
func CredentialFrom(ctx context.Context) (*Credential, bool)
```

`Verify` is the single validation function: by prefix, look up the hash in `oauth_tokens`
(`kind='access'`) or `personal_access_tokens`; reject expired; load the user and reject unless
`active`; for PATs bump `last_used_at` if older than an hour. Refresh tokens are never valid as
bearer tokens. `ErrInvalidToken` for every failure, so callers cannot tell "unknown" from
"expired" from "user disabled".

`Authenticate` wraps the `/api/v1/` tree in `cmd/api`:

```go
inner := … // every /api/v1 route
root.Handle("/api/v1/", cop.Handler(oauthSrv.Authenticate(identity.Authenticate(svc, inner), inner)))
```

- No `Authorization` header → `withSession` (identity's cookie path, unchanged).
- `Authorization: Bearer <token>` (scheme case-insensitive) → `Verify`; on success put the user in
  the context with the new `identity.WithUser(ctx, u)` and the credential with an oauth context
  key, then `withoutSession`. The session cookie is **not** consulted: a request is one principal,
  and the explicit header wins. On failure → 401
  `{"error":{"code":"unauthorized","message":"invalid or expired token"}}` with
  `WWW-Authenticate: Bearer error="invalid_token", resource_metadata="<PublicURL>/.well-known/oauth-protected-resource/api"`,
  so a client knows to refresh.
- Any other `Authorization` scheme (e.g. `Basic`) → 401 `unauthorized`; tokens in query strings
  are never read.

Two rules, applied centrally in `Authenticate` rather than per handler, because they depend only on
the path:

1. **Scope.** A bearer credential without `katalog` gets 403
   `{"error":{"code":"insufficient_scope",…}}` with
   `WWW-Authenticate: Bearer error="insufficient_scope", scope="katalog", resource_metadata="…"` on
   every path except `GET /api/v1/auth/token`. A `git:write` PAT can therefore ask "whose token is
   this?" but cannot read katas through the api.
2. **Session-only paths.** Bearer requests to `/api/v1/me/tokens…`, `/api/v1/me/applications…`,
   `/api/v1/me/password`, `/api/v1/me/identities/…` and `/api/v1/admin/…` get 403
   `session_required`. A stolen token must not be able to mint more tokens, lock the owner out by
   changing the password, unlink identities, or act as admin. `// ponytail:` a prefix list in one
   function; when a later change adds a credential-managing endpoint it adds its prefix there.

`identity.WithUser` is the only change to identity's code: a three-line exported function
`WithUser(ctx, u) context.Context` that stores `principal{user: u}` under identity's private
context key, so `UserFrom`, `RequireUser` and `RequireAdmin` work unchanged for bearer requests.
`currentSessionID` then reports the zero UUID; it is used only by session-only endpoints.

Rejected: **putting the bearer check inside `identity.Authenticate`** (as identity's design
foresaw). identity would have to import the token tables or accept a resolver callback; the wrapper
achieves the same with one exported helper and keeps the dependency one-way. Rejected: **a
`WWW-Authenticate` header on every 401**, including requests without any credentials: that needs a
response-writer wrapper around identity's `RequireUser`, and the only client that discovers
authorization from a 401 is an MCP client, which talks to `/mcp` (F4), not the api.

Cross-site protection: bearer requests come from non-browser clients (no `Sec-Fetch-Site`, no
`Origin`), so `cop` lets them through; a browser page on another origin cannot attach an
`Authorization` header to `/api/v1` without a CORS preflight, which `/api/v1` never allows.

**What happens to tokens when the account changes:** disabling a user makes every token fail
`Verify` immediately (status check), and re-enabling revives them; deleting a user cascades.
Changing or resetting the password does **not** revoke tokens (GitHub does the same): tokens are
separate credentials the user manages on their own; a user who fears a compromise revokes them on
the token and application pages. This is recorded as a trade-off below.

### Token info for other binaries

`GET /api/v1/auth/token`, bearer only (no `Authorization` → 401 `unauthorized`):

```json
{
  "kind": "oauth",
  "user": {"id": "0193a6f2-5c1e-7b3a-9f4d-2e8c1a7b6d05", "handle": "ruben"},
  "scopes": ["katalog"],
  "resource": "https://www.katalog.acmealias.org/mcp",
  "clientId": "0193b0c4-7e21-7d4a-8f3e-5a1c9b2d6e80",
  "expiresAt": "2026-11-24T15:04:05Z"
}
```

For a PAT: `"kind":"pat"`, `"resource":null`, `"clientId":null`, plus `"name":"laptop git"`.

This is the token validation entry point for:

- **git (L1)**: git sends `Authorization: Basic base64(<any username>:<token>)`; the git binary
  takes the password and calls this endpoint with `Authorization: Bearer <token>`, getting the user
  and scopes, then asks the api its own authorization question (L1 defines that).
- **mcp (F4)**: calls it with the client's token, checks `resource` (see "Resource indicators") and
  `katalog` scope, then forwards the same header on each api call.

Inside the api, `Server.Verify` is the same check as a Go function.

Rejected: **RFC 7662 introspection** (`POST /oauth/introspect`). It requires the caller (git, mcp)
to authenticate as a client of its own, i.e. a service secret shared between binaries, for no gain:
the token itself proves the right to know about it. Rejected: having git and mcp read the token
tables directly: AGENTS.md lets only the api touch the database.

### Metadata endpoints and CORS

`metadata.go` builds both documents from `Config.PublicURL` and the instance name (read via
`instance.Get` per request, not cached: it is one indexed row). Paths:

```
GET /.well-known/oauth-authorization-server          the AS document shown in the worked example
GET /.well-known/oauth-protected-resource/mcp         resource <PublicURL>/mcp, scopes ["katalog"]
GET /.well-known/oauth-protected-resource/api         resource <PublicURL>/api, scopes ["katalog","git:read","git:write"]
```

The path-suffixed form is what RFC 9728 §3.1 prescribes for a resource with a path
(`https://www.katalog.acmealias.org/mcp` → `/.well-known/oauth-protected-resource/mcp`), and it is
the second place an MCP client looks when the 401 carries no `resource_metadata`. We do not serve
the root `/.well-known/oauth-protected-resource` (it would describe a resource
`https://www.katalog.acmealias.org`, which is neither of ours). Older clients that find nothing
there fall back to the AS metadata at the origin, which exists, so they still work.

No `/.well-known/openid-configuration`: we are not an OpenID provider, and advertising one would
promise ID tokens. MCP clients try RFC 8414 first.

**CORS.** Browser-based MCP clients (the MCP Inspector, web IDEs) call the metadata, register,
token and revoke endpoints from another origin. `cors.go` wraps exactly these with
`Access-Control-Allow-Origin: *`, `Access-Control-Allow-Methods: GET, POST, OPTIONS`,
`Access-Control-Allow-Headers: Authorization, Content-Type, MCP-Protocol-Version`, and answers
`OPTIONS` preflights with 204. No `Allow-Credentials`: these endpoints never read cookies, so `*`
exposes nothing. `/oauth/authorize` is a browser navigation, not a cross-origin fetch, and gets no
CORS headers. These four endpoints are also *not* behind `cop`: a cross-origin POST from a
browser-based client is legitimate there, and without cookies there is nothing to forge.

### Routes and wiring

`oauth.MountRoot(root *http.ServeMux, s *Server, session func(http.Handler) http.Handler)` registers
on the **root** mux (outside `/api/v1`):

```
GET     /.well-known/oauth-authorization-server         cors
GET     /.well-known/oauth-protected-resource/mcp        cors
GET     /.well-known/oauth-protected-resource/api        cors
OPTIONS (the five cors paths)                            cors preflight
GET     /oauth/authorize                                 session(...)
POST    /oauth/authorize                                 session(...)
POST    /oauth/token                                     cors
POST    /oauth/register                                  cors
POST    /oauth/revoke                                    cors
GET     /oauth/assets/{file}                             static, Cache-Control: max-age=3600
```

`session` is `func(h) http.Handler { return cop.Handler(identity.Authenticate(svc, h)) }` in
`cmd/api`; tests pass a function that injects a user with `identity.WithUser`, so the oauth tests
need no identity session machinery.

`oauth.MountAPI(api *http.ServeMux, s *Server)` registers on the inner `/api/v1` mux:

```
GET    /api/v1/auth/token               RequireUser (bearer only, see above)
GET    /api/v1/me/tokens                RequireUser
POST   /api/v1/me/tokens                RequireUser
DELETE /api/v1/me/tokens/{id}           RequireUser
GET    /api/v1/me/applications          RequireUser
DELETE /api/v1/me/applications/{id}     RequireUser
```

`cmd/api/main.go` builds `oauth.New(gdb, oauth.Config{PublicURL, AccessTTL, RefreshTTL,
Providers: []oauth.Provider{{ID, Name}} from cfg.OIDC})`, calls both `Mount`s, and wraps `/api/v1/`
as shown under "Bearer authentication". `/oauth/…` paths not listed fall through to the root mux's
404.

### Configuration

| Field (config.API)     | Env var                            | Default | Validation |
|------------------------|------------------------------------|---------|------------|
| `OAuthAccessTokenTTL`  | `KATALOG_OAUTH_ACCESS_TOKEN_TTL`   | `1h`    | 1m ≤ d ≤ 24h |
| `OAuthRefreshTokenTTL` | `KATALOG_OAUTH_REFRESH_TOKEN_TTL`  | `720h`  | > access TTL |

Nothing else: the issuer and resource URLs come from `KATALOG_PUBLIC_URL`, the code lifetime
(60 s), PAT bounds and the metadata cache (24 h) are constants. No secrets, so nothing for
`development/.env`.

### Traefik

`development/docker-compose.yml` gains a router on the api service (the existing `katalog-api`
router is unchanged):

```yaml
- "traefik.http.routers.katalog-oauth.rule=Host(`www.${BASE_DOMAIN}`) && (PathPrefix(`/oauth/`) || Path(`/.well-known/oauth-authorization-server`) || PathPrefix(`/.well-known/oauth-protected-resource/`))"
- "traefik.http.routers.katalog-oauth.tls=true"
- "traefik.http.routers.katalog-oauth.service=katalog-api"
```

Only on `www.`: the issuer is `https://www.<domain>`, and RFC 8414 requires the metadata at the
issuer's own origin. Traefik's default priority (rule length) already puts this rule above the
`ui` router's `priority=1` catch-all. The production self-host compose file (uncarried) will need
the same three path rules; `docs/development.md` lists them in its routes table.

### Testing

- Unit: `secret_test.go` (prefix, length, hash), `scopes_test.go` (parsing table, implication),
  redirect URI validation and matching tables (`clients_test.go`), PKCE verifier check.
- `cimd_test.go`: `httptest.NewTLSServer` serving documents, the server's `MetadataClient` replaced
  by the test server's client; valid document upserts; `client_id` mismatch, oversized body, 302,
  non-200, bad redirect URI, `client_secret_basic` all fail; cache used within 24 h and refetched
  after (by backdating `metadata_fetched_at`); the SSRF guard refuses `127.0.0.1` with the real
  guarded client.
- `grants_test.go` (`dbtest`): redeem; second redemption revokes the grant; wrong verifier, wrong
  redirect URI, wrong client, expired code; refresh rotates; reuse deletes the grant; disabled user.
- Handler tests through `MountRoot`/`MountAPI` with `httptest`, the fake `session` injecting a
  user. `routes_test.go` runs the whole worked example: register → authorize GET (consent HTML
  contains the client name) → authorize POST allow → 302 with `code`, `state`, `iss` → token →
  `GET /api/v1/auth/token` with the access token through `Authenticate` → refresh → old refresh
  reused → grant gone → access token now 401.
- PKCE test vector from RFC 7636 Appendix B (`dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk` →
  `E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM`).

## Risks / Trade-offs

- [Open registration endpoint can be spammed] → registrations grant nothing without consent;
  unused dynamic clients are swept after 7 days; rate limiting is uncarried (foundation split) and
  can wrap `/oauth/register` later.
- [Metadata documents make the api fetch attacker-chosen URLs] → https only, public addresses only
  (checked per connection), 5 s, 10 KiB, no redirects; only on an authorize request, which is a
  browser navigation, so the fetch rate is bounded by humans.
- [Dynamic clients can call themselves "Claude Code"] → the consent page labels dynamic client
  names as unverified and always shows where the browser will be sent; metadata-document clients
  show their verified domain.
- [Password change does not revoke tokens] → matches GitHub; users revoke tokens and applications
  explicitly; disabling an account stops all tokens at once. If wanted later, a password change can
  delete grants (one query) without schema changes.
- [Refresh race logs a client out] → recorded `ponytail:`; a 30 s grace window is the upgrade path.
- [Bearer requests skip the session even if a cookie is present] → intended: one principal per
  request; documented in the spec.
- [The sign-in page needs JavaScript for password login] → OIDC sign-in works without; F5 replaces
  the page; the alternative was a second, form-based login entry point in identity.
- [A `resource`-less token works at both resources] → only for clients that send no resource
  indicator; such clients would get equivalent access through MCP anyway.
- [`/oauth/authorize` and `/.well-known/*` are new public paths on `www.`] → reserved handle
  `oauth` already prevents collisions with profile URLs; dotted paths cannot collide with handles.

## Migration Plan

Additive: one migration (`00004_oauth.sql`) creating five tables and one row, one compose label
block. No existing data changes. Rollback: goose down of `00004` drops everything this change
created; the Traefik router can be removed independently. Deploy order on the dev stack: `dev up`
picks up the label change (Traefik reads labels live), the api migrates on restart.

## Open Questions

None blocking. Decided here in the owner's absence (each recorded above with alternatives):
support both dynamic registration and metadata documents; three scopes (`katalog`, `git:read`,
`git:write`) with unknown requested scopes dropped; opaque prefixed tokens hashed with SHA-256;
access 1 h, refresh 30 days with rotation and reuse detection, codes 60 s; PATs must expire (1–366
days, default 90); consent every time; server-rendered sign-in and consent pages with a small
script for password login; a missing `resource` yields a token valid at every Katalog resource;
the api accepts MCP-audience tokens (MCP forwards them); token validation for git and mcp via
`GET /api/v1/auth/token` instead of RFC 7662; credential-managing endpoints are session-only;
connected-applications endpoints included; password changes do not revoke tokens.

## Implementation notes

Deviations and adaptations found while implementing, each with the reason.

- **Failed redemptions and refreshes roll back the burn.** The steps above burn the code or
  refresh token (`used_at = now()`) in step 2 and then check client, redirect URI, resource, scope,
  PKCE and user. In `grants.go` the whole transaction rolls back on every failure *except* the two
  reuse paths (a code redeemed a second time, a refresh token presented again), whose grant
  deletion is committed. Worked example: opencode refreshes `katalog_rt_M2kd…` asking for
  `scope=git:write` on a grant that only has `katalog`; it gets `invalid_scope`, and
  `katalog_rt_M2kd…` still works for the next, correct refresh instead of the client being logged
  out by a request error. The consequence for codes: a code presented with a wrong verifier stays
  redeemable until its 60 s expiry. PKCE still guards it (a 43–128 character verifier cannot be
  guessed in 60 s), and an attacker who tries an intercepted code with a wrong `redirect_uri` no
  longer destroys the legitimate client's login. Rejected: committing the burn on every failure as
  the steps literally read, because it turns any malformed request into a forced logout.
- **`refresh` distinguishes "no scope sent" from an empty one.** The token handler passes `nil`
  when the form has no `scope`; it does not run `parseScopes` (which turns empty into `katalog`),
  since that would wrongly fail a refresh on a grant without `katalog`, e.g. a git-only grant.
- **`Credential` carries the PAT's `Name`.** `GET /api/v1/auth/token` answers `"name"` for a PAT;
  `Verify` already reads the row, so carrying the name saves a second query.
- **The PAT sweep is global.** Creating a PAT deletes PATs of *all* users that expired more than 30
  days ago (one indexed `DELETE`), like identity's session sweep, rather than only the caller's.
- **Non-Bearer schemes** (`Authorization: Basic …`) get 401 `unauthorized` with
  `WWW-Authenticate: Bearer resource_metadata="…/api"` and no `error` parameter: RFC 6750 §3.1 only
  uses `invalid_token` when a bearer token was actually presented.
- **Authorize handler details.** One `Authorize` method serves both `GET` and `POST
  /oauth/authorize`. A `POST` with a `decision` other than `allow`/`deny` redirects back with
  `invalid_request`; an anonymous `POST` gets a 401 error page. The consent page omits the "For: …"
  line when no `resource` was sent. The no-JS fallback of the sign-in form is
  `method="post" action="/api/v1/auth/login"`, so a plain submit never puts the password into the
  query string of a `GET` (identity answers the form body with its JSON error, which is acceptable
  for a page that needs the script anyway). Pages and assets also send
  `X-Content-Type-Options: nosniff`.
- **There is no `cop` in `cmd/api`; identity exports `CrossOrigin`.** The design text above writes
  `cop.Handler(…)` as if `cmd/api` held the cross-origin protection. In the implemented identity
  change it lives inside `identity.Protect(s, inner)` (cop plus a deny handler answering the
  `cross_origin` envelope). This change adds `identity.CrossOrigin(h)` (that cop, same deny handler)
  next to `Protect`, which becomes `CrossOrigin(Authenticate(s, inner))` and is kept for identity's
  own tests. `cmd/api` now builds `/api/v1/` as
  `identity.CrossOrigin(oauthSrv.Authenticate(identity.Authenticate(svc, api), api))` and passes
  `session = func(h) { return identity.CrossOrigin(identity.Authenticate(svc, h)) }` to
  `oauth.MountRoot`. So identity's code changes in two places, `WithUser` and `CrossOrigin`, not
  one. Rejected: building a second cop in `cmd/api`, which would duplicate the deny handler.
