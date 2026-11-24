## Why

After F2 `identity` a person can sign in to Katalog, but only a *browser* can: the proof of who
they are is the `katalog_session` cookie, which lives in that browser. Three clients that matter more
than the browser for a coding-lessons service cannot use it:

- **AI tools over MCP.** Claude Code, Codex, opencode, Cursor and friends talk to
  `https://www.katalog.acmealias.org/mcp` (F4). The MCP specification fixes how such a tool gets
  permission: it discovers an *OAuth authorization server* (a service that hands out tokens after
  asking the user), sends the user's browser there once, and from then on carries a token in every
  request. A workspace's MCP config (kata-library L5) contains only the URL, no secret, precisely
  because the tool logs in this way.
- **The `katalog` CLI** (L6) needs the same thing on a terminal: `katalog login` opens the browser,
  the user clicks "Allow", the CLI holds a token.
- **git over HTTPS** (L1) asks for a username and password. Nobody should type their account
  password into git; GitHub and GitLab answer this with *personal access tokens* (PATs): long random
  strings a user creates on a settings page, names ("laptop git"), and revokes when the laptop is
  gone.

The owner decided to build the authorization server into the api rather than run Keycloak, Ory
Hydra or similar next to it: one binary and one database for self-hosters, and the users already
live in our `users` table. This is change F3 of the foundation split
(`docs/proposals/foundation/changes.html`); it depends on F2 `identity` and is wave 3, before git
hosting, because tokens for git, the CLI and MCP all come from here.

## What Changes

- **An OAuth 2.1 authorization server inside the api.** OAuth 2.1 is the consolidated current
  version of OAuth 2.0: only the *authorization code* flow (the browser comes back with a one-time
  code that the client swaps for tokens), always with *PKCE* (Proof Key for Code Exchange: the
  client proves at the swap that it is the same program that started the login, so an intercepted
  code is worthless). We allow only the `S256` PKCE method. New endpoints, outside `/api/v1`
  because their formats are fixed by RFCs rather than by our API conventions:
  - `GET /.well-known/oauth-authorization-server`: *authorization server metadata* (RFC 8414), a
    JSON document listing our endpoints and what we support; MCP clients read it first.
  - `GET /.well-known/oauth-protected-resource/mcp` and `…/api`: *protected resource metadata*
    (RFC 9728), one per thing a token can be used at, saying "tokens for me come from
    `https://www.katalog.acmealias.org`".
  - `GET/POST /oauth/authorize`: the page the browser is sent to. If nobody is signed in it shows a
    minimal sign-in (password form and the configured OIDC buttons); then a *consent screen*
    ("opencode wants to use Katalog as ruben: Allow / Deny"). Server-rendered HTML from Go
    templates; the Angular web app (F5) does not exist yet.
  - `POST /oauth/token`: swaps a code for an access token and a refresh token, and a refresh token
    for a new pair (*rotation*: every refresh token works exactly once; presenting a used one
    revokes the whole login, because it means a copy leaked).
  - `POST /oauth/register`: *dynamic client registration* (RFC 7591): an MCP client that has never
    seen this instance registers itself and receives a `client_id`.
  - *Client ID metadata documents*: the newer way, preferred by the current MCP specification
    (2025-11-25): the client uses an https URL as its `client_id`, and we fetch that URL to learn its
    name and redirect URIs. We support both, because today's clients mostly still register
    dynamically.
  - `POST /oauth/revoke`: *token revocation* (RFC 7009), used by clients on logout.
- **Resource indicators and audience binding** (RFC 8707). A client says which resource it wants a
  token for (`resource=https://www.katalog.acmealias.org/mcp`); the token remembers it, and the MCP
  server (F4) refuses tokens minted for a different resource.
- **Three scopes.** `katalog` (use the api and MCP as the user), `git:read`, `git:write`.
- **Personal access tokens** under `/api/v1/me/tokens` (list, create, revoke), usable as
  `Authorization: Bearer` for the api and as the password for git over HTTPS.
- **Connected applications** under `/api/v1/me/applications`: the user lists the MCP clients and
  CLIs they have allowed and disconnects one.
- **Bearer authentication for the api**, next to the session cookie: a request with
  `Authorization: Bearer katalog_at_…` or `katalog_pat_…` is the token's user; existing handlers
  keep calling `identity.UserFrom` and do not care which. Endpoints that manage credentials
  (tokens, password, linked identities, admin) stay session-only.
- **`GET /api/v1/auth/token`**: describes the presented token (user, kind, scopes, resource,
  expiry). The git binary (L1) and the MCP server (F4) validate tokens through it.
- **All tokens opaque and stored hashed**: random strings with a readable prefix
  (`katalog_pat_`, `katalog_at_`, `katalog_rt_`), only their SHA-256 in the database.
- **Routing**: Traefik sends `/oauth` and the two `/.well-known/oauth-*` paths on `www.` to the
  api (today only `/api` and `/mcp` are routed).

## Capabilities

### New Capabilities

- `oauth`: the authorization server (metadata, client registration and metadata documents,
  authorization with sign-in and consent, PKCE, resource indicators, token issuance, refresh
  rotation, revocation), personal access tokens, connected applications, and bearer-token
  authentication of api requests.

### Modified Capabilities

None. `identity` is still an in-flight change (not yet in `openspec/specs/`); this change only adds
one exported helper to its code, no requirement changes. The `platform` API conventions apply to
`/api/v1` and stay untouched: the new `/api/v1` endpoints follow them, and the `/oauth` and
`/.well-known` endpoints answer in the formats their RFCs prescribe.

## Impact

- **New package** `backend/internal/oauth/` (server, clients, metadata documents, grants, token
  endpoint, authorize and consent pages with embedded templates, PATs, bearer middleware).
- **New migration** `backend/migrations/00004_oauth.sql`: tables `oauth_clients`,
  `oauth_authorization_codes`, `oauth_grants`, `oauth_tokens`, `personal_access_tokens`, plus the
  built-in `katalog-cli` client row.
- **Changed**: `backend/internal/config/config.go` (two TTL variables),
  `backend/internal/identity/session.go` (one exported `WithUser`), `backend/cmd/api/main.go`
  (wiring), `development/docker-compose.yml` (a Traefik router for `/oauth` and the well-known
  paths), `docs/development.md`.
- **No new Go dependency**: `crypto/sha256`, `crypto/rand`, `html/template`, `embed`, `net/netip`
  cover everything; no JOSE/JWT library because tokens are opaque.
- **Later changes rely on this**: L1 git-hosting (PATs and `GET /api/v1/auth/token`), L6 cli
  (built-in `katalog-cli` client, loopback redirect), F4 mcp-server (protected resource metadata
  and token validation), F5 web-app (token and application pages over the new JSON endpoints; may
  replace the server-rendered sign-in and consent pages).
