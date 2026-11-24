All paths are relative to the repository root. Read `design.md` first; it fixes names, SQL, JSON
shapes, error codes and the route table. Each group ends green: `development/dev check` and
`development/dev test` pass. Requires F2 `identity` to be fully implemented. No new Go
dependencies (`backend/go.mod` stays unchanged).

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 config   2 schema, models, secrets, scopes, Server, identity.WithUser   3 dev stack routing
wave 2:  4 clients: DCR + metadata documents (needs 2)   5 metadata + CORS (needs 2)
         6 grants core (needs 2)   7 bearer, PATs, applications, token info (needs 2)
wave 3:  8 authorize + consent pages (needs 4, 6)   9 token + revoke endpoints (needs 4, 6, 7)
wave 4:  10 wiring, full-flow test, verification (needs all)
```

## 1. Configuration (sonnet) — `backend/internal/config/`

- [x] 1.1 `backend/internal/config/config.go`: `API.OAuthAccessTokenTTL` (`KATALOG_OAUTH_ACCESS_TOKEN_TTL`, default `1h`, must be within 1m–24h) and `API.OAuthRefreshTokenTTL` (`KATALOG_OAUTH_REFRESH_TOKEN_TTL`, default `720h`, must exceed the access TTL; the error names `KATALOG_OAUTH_REFRESH_TOKEN_TTL`)
- [x] 1.2 `backend/internal/config/config_test.go`: defaults; explicit values; access TTL `30s` and `48h` rejected; refresh `30m` with access `1h` rejected naming the refresh variable

## 2. Schema and foundations (sonnet) — `backend/migrations/00004_oauth.sql`, `backend/internal/oauth/` (models, secret, scopes, server, test helpers), `backend/internal/identity/session.go`

- [x] 2.1 `backend/migrations/00004_oauth.sql`: exactly the SQL in design.md "Schema" (five tables, the `katalog-cli` row, down migration)
- [x] 2.2 `backend/internal/oauth/models.go`: `stringList []string` (`Scan` via `pgtype.NewMap().SQLScanner`, `Value` writing a quoted array literal escaping `"` and `\`); `Client` (kinds `builtin`, `dynamic`, `metadata_document`), `AuthorizationCode`, `Grant`, `Token` (kinds `access`, `refresh`), `PersonalAccessToken`, all embedding `db.Model` with explicit `TableName()`; nullable columns as pointers
- [x] 2.3 `backend/internal/oauth/secret.go`: prefixes `katalog_at_`, `katalog_rt_`, `katalog_pat_`; `newSecret(prefix) (token string, hash []byte)` (32 bytes `crypto/rand`, base64url raw); `hashSecret`; `newCode()` (no prefix); `secret_test.go`: prefix and length, hash is sha256 of the whole token, two secrets differ
- [x] 2.4 `backend/internal/oauth/scopes.go`: `ScopeKatalog`, `ScopeGitRead`, `ScopeGitWrite`; `parseScopes(string) []string` (drop unknown and duplicates, canonical order, empty → `katalog`); `validScopes([]string) error` for PATs; `HasScope(scopes, s)` with `git:write` implying `git:read`; `scopeDescription(s)` sentences from design.md; `scopes_test.go`: table for parse, validate, implication
- [x] 2.5 `backend/internal/oauth/server.go`: `Config{PublicURL string; AccessTTL, RefreshTTL time.Duration; Providers []Provider}`, `Provider{ID, Name string}`, `Server{DB *gorm.DB; Cfg Config; MetadataClient *http.Client}`, `New(gdb, cfg)` (MetadataClient left nil here; group 4 sets the guarded default); `issuer()`, `resourceMCP()`, `resourceAPI()`, `normalizeResource(string) (string, bool)` (trims one trailing `/`, must be one of the two); `instanceName(ctx)` via `instance.Get`
- [x] 2.6 `backend/internal/oauth/helpers_test.go`: `newTestServer(t) *Server` (`dbtest.New`, public URL `https://www.katalog.test`, default TTLs), `createUser(t, s, handle, mods...)` inserting an active verified `identity.User`, `asUser(u) func(http.Handler) http.Handler` (injects via `identity.WithUser`), `models_test.go`: `stringList` round trip through the database with a value containing a comma and a quote
- [x] 2.7 `backend/internal/identity/session.go`: exported `WithUser(ctx, u *User) context.Context` storing `principal{user: u}`; `backend/internal/identity/session_test.go`: `UserFrom` returns the user put by `WithUser`, `RequireUser` passes it

## 3. Dev stack routing (sonnet) — `development/docker-compose.yml`, `docs/development.md`

- [x] 3.1 `development/docker-compose.yml`: on the `api` service, router `katalog-oauth` with the rule from design.md "Traefik" (`www.` only: `PathPrefix(/oauth/)`, `Path(/.well-known/oauth-authorization-server)`, `PathPrefix(/.well-known/oauth-protected-resource/)`), `tls=true`, `service=katalog-api`; update the label comment ("/api on both hosts; OAuth paths on www only")
- [x] 3.2 `docs/development.md`: routes table gains the OAuth paths; a short "OAuth and tokens locally" section: AS metadata URL, `claude mcp add --transport http katalog https://www.$BASE_DOMAIN/mcp` once F4 exists, creating a PAT with `curl` and the session cookie, testing a token with `curl -H "Authorization: Bearer …" https://www.$BASE_DOMAIN/api/v1/auth/token`
- [x] 3.3 Check `docker compose config` renders via `development/dev`; after `dev up`, `curl -k https://www.$BASE_DOMAIN/.well-known/oauth-authorization-server` reaches the api (404 envelope or document, depending on whether group 10 has landed)

## 4. Clients: registration and metadata documents (opus) — `backend/internal/oauth/clients.go`, `cimd.go`

- [x] 4.1 `backend/internal/oauth/clients.go`: `validRedirectURI(string) error` and `matchRedirectURI(registered []string, requested string) bool` per design.md "Redirect URIs" (loopback port ignored only for `http` with equal host)
- [x] 4.2 Same file: `Register` handler for `POST /oauth/register` (body ≤ 16 KiB, unknown fields ignored, rules and RFC 7591 response per design.md, errors `invalid_redirect_uri` / `invalid_client_metadata` as `{"error","error_description"}`, sweep of grant-less dynamic clients older than 7 days); `resolveClient(ctx, clientID) (*Client, error)` dispatching https URLs to 4.3
- [x] 4.3 `backend/internal/oauth/cimd.go`: `guardedClient()` (`net.Dialer.Control` refusing non-public addresses incl. `100.64.0.0/10`; 5 s timeout; `CheckRedirect` returning `http.ErrUseLastResponse`), set as default in `New` when `MetadataClient` is nil (edit `server.go` only for that one line); `metadataClient(ctx, url)` (URL shape checks, 24 h cache in `oauth_clients`, fetch ≤ 10 KiB, status 200, document validation, upsert); stale rows not used on failure
- [x] 4.4 `backend/internal/oauth/clients_test.go`: redirect URI validation table (https, loopback variants, `cursor://…`, `javascript:`, `data:`, fragment, `http://evil.example`); matching table from design.md; register success shape; 11 redirect URIs rejected; `client_secret_basic` registered as `none`; sweep deletes an old grant-less dynamic client but keeps one with a grant and the built-in row
- [x] 4.5 `backend/internal/oauth/cimd_test.go`: `httptest.NewTLSServer` documents with `MetadataClient` replaced by `ts.Client()`: valid document upserted with `kind=metadata_document`; mismatched `client_id`, >10 KiB body, 302, 404, invalid redirect URI, `token_endpoint_auth_method=client_secret_basic` each fail; cached within 24 h (server not hit twice), refetched after backdating `metadata_fetched_at`; `guardedClient()` refuses `https://127.0.0.1:<port>/x`; URL without path or with fragment refused before any fetch

## 5. Metadata and CORS (sonnet) — `backend/internal/oauth/metadata.go`, `cors.go`

- [x] 5.1 `backend/internal/oauth/cors.go`: `cors(h http.Handler) http.Handler` adding the headers from design.md and answering `OPTIONS` with 204
- [x] 5.2 `backend/internal/oauth/metadata.go`: `ASMetadata` handler (exact fields of the design.md example, from `issuer()`), `ResourceMetadata(resource string, scopes []string, nameSuffix string)` handler for the two protected resource documents (`resource_name` "<instance name> MCP server" / "<instance name> API")
- [x] 5.3 `backend/internal/oauth/metadata_test.go`: AS document fields and URLs for public URL `https://www.katalog.test`; MCP and API resource documents; CORS headers present on GET; `OPTIONS` → 204 with `Access-Control-Allow-Origin: *` and no `Allow-Credentials`

## 6. Grants core (opus) — `backend/internal/oauth/grants.go`

- [x] 6.1 `backend/internal/oauth/grants.go`: `TokenPair`; OAuth error type `oauthError{Code, Description string; Status int}` with codes `invalid_grant`, `invalid_target`, `invalid_scope`, `invalid_client`, `invalid_request`; `issueCode` (60 s expiry, sweeps expired codes); `verifyPKCE(verifier, challenge) bool` (43–128 unreserved chars, constant-time compare)
- [x] 6.2 Same file: `redeemCode` per design.md steps 1–6 in one transaction (atomic `used_at` update, reuse deletes `grant_id`'s grant), `issueTokens(tx, grant)` creating access + refresh rows, user-scoped sweep of expired tokens and dead grants
- [x] 6.3 Same file: `refresh` per design.md steps 1–5 (atomic burn, reuse deletes the grant, scope subset check, `last_used_at`), `revokeGrant`
- [x] 6.4 `backend/internal/oauth/grants_test.go`: RFC 7636 Appendix B PKCE vector; redeem success (hashes stored, not tokens); second redeem → `invalid_grant` and first pair's rows gone; wrong verifier, wrong redirect URI, other client, expired code (backdated), resource mismatch → `invalid_target`; disabled user; refresh rotates (old burned); reuse deletes the grant; other client; scope beyond grant → `invalid_scope`; narrower scope still yields the grant's scopes

## 7. Bearer authentication, PATs, applications, token info (opus) — `backend/internal/oauth/bearer.go`, `pat.go`, `applications.go`, `tokeninfo.go`

- [x] 7.1 `backend/internal/oauth/bearer.go`: `Credential`, `ErrInvalidToken`, `Verify(ctx, token)` (prefix dispatch, hash lookup, expiry, active user, PAT `last_used_at` at most hourly, refresh tokens rejected), `CredentialFrom(ctx)`
- [x] 7.2 Same file: `Authenticate(withSession, withoutSession http.Handler)` per design.md (no header → session path; Bearer → `identity.WithUser` + credential → `withoutSession`; failures 401 `unauthorized` with `WWW-Authenticate: Bearer error="invalid_token", resource_metadata="…/api"`; other schemes 401; `insufficient_scope` 403 except `GET /api/v1/auth/token`; `session_required` 403 for the prefix list in design.md)
- [x] 7.3 `backend/internal/oauth/pat.go`: `ListTokens`, `CreateToken` (name/scopes/expiresInDays rules, 201 with `token` once, sweep of PATs expired > 30 days), `DeleteToken` (404 for foreign/unknown/malformed id)
- [x] 7.4 `backend/internal/oauth/applications.go`: `ListApplications` (grants with at least one unexpired refresh token, joined with client name/kind/client_id), `DeleteApplication` (404 for foreign/unknown)
- [x] 7.5 `backend/internal/oauth/tokeninfo.go`: `TokenInfo` for `GET /api/v1/auth/token` (JSON per design.md; 401 `unauthorized` without a bearer credential)
- [x] 7.6 `backend/internal/oauth/bearer_test.go`: tokens created directly in the database (grant + access row; PAT row): access token and PAT authenticate (`identity.UserFrom` sees the user); bearer wins over an injected session user; expired, unknown, refresh-as-bearer, disabled user → 401 with `WWW-Authenticate`; `Basic` → 401; git-only PAT → 403 `insufficient_scope` on `/api/v1/me` but 200 on `/api/v1/auth/token`; access token on `/api/v1/me/tokens`, `/api/v1/admin/users` → 403 `session_required`; PAT `last_used_at` written once within an hour
- [x] 7.7 `backend/internal/oauth/pat_test.go` and `applications_test.go`: every Personal access tokens and Connected applications scenario; list has no token values; default expiry 90 days; `expiresInDays` 0 and 367 rejected; deleting an application makes its access token fail `Verify`; expired grants not listed

## 8. Authorize and consent pages (opus) — `backend/internal/oauth/authorize.go`, `backend/internal/oauth/web/`

- [x] 8.1 `backend/internal/oauth/web/`: `signin.html`, `consent.html`, `error.html` (`html/template`, plain semantic HTML, labels on inputs, buttons not links for actions), `oauth.css` (minimal, readable, respects `prefers-color-scheme`), `oauth.js` (password form → `fetch` `POST /api/v1/auth/login` JSON, reload on 204, messages for identity's error codes; sign-out → `POST /api/v1/auth/logout`, reload); `backend/internal/oauth/web.go` with `//go:embed web` and the parsed templates
- [x] 8.2 `backend/internal/oauth/authorize.go`: `authRequest` parsed from query (GET) or form (POST); validation order per design.md (error page without redirect for client/redirect problems, otherwise redirect with `error`, `error_description`, `state`, `iss`); security headers from design.md on every HTML response
- [x] 8.3 Same file: no session → sign-in page (password form only if `instance_settings.password_auth`; one link per `Cfg.Providers` to `/api/v1/auth/oidc/{id}/start?returnTo=<url-encoded path+query>`; signup link if self-signup is on); session → consent page (client name, verified domain for metadata documents, unverified warning for dynamic clients, scope sentences, resource name, redirect host/port or scheme, handle, hidden fields, `decision` buttons); POST deny → `access_denied`; POST allow → `issueCode` → 302 with `code`, `state`, `iss`; `Assets` handler for `/oauth/assets/{file}`
- [x] 8.4 `backend/internal/oauth/authorize_test.go` (handlers wrapped with `asUser` or no user): unknown client and mismatched redirect → 400 HTML, no `Location`; missing challenge, `plain`, wrong `response_type`, foreign `resource` → 302 with the right `error` and `state`; anonymous GET shows the provider link with the encoded `returnTo` and hides the password form when password auth is off; consent HTML contains client name, handle, "not verified" for dynamic clients and the host for a metadata-document client; deny → `access_denied`; allow → code row exists with the request's challenge, scopes and normalized resource; CSP and `X-Frame-Options` headers present

## 9. Token and revocation endpoints (sonnet) — `backend/internal/oauth/token.go`, `revoke.go`

- [x] 9.1 `backend/internal/oauth/token.go`: `Token` handler for `POST /oauth/token` (form parsing, client resolution without metadata refetch → 401 `invalid_client`, `unsupported_grant_type`, `invalid_request` for missing fields, dispatch to `redeemCode` / `refresh`, RFC 6749 JSON success and error bodies, `Cache-Control: no-store`, `Pragma: no-cache`)
- [x] 9.2 `backend/internal/oauth/revoke.go`: `Revoke` handler for `POST /oauth/revoke` per design.md "Revocation" (always 200; grant deleted only when `client_id` matches; PATs deleted regardless)
- [x] 9.3 `backend/internal/oauth/token_test.go` and `revoke_test.go`: codes issued with `issueCode` directly; success body fields and headers; each error code with its status; JSON client sent instead of form → `invalid_request`; refresh via the endpoint; revoke refresh → access token fails `Verify`; revoke with another `client_id` → 200 and nothing deleted; revoke PAT; revoke garbage → 200

## 10. Wiring and verification (sonnet) — `backend/internal/oauth/routes.go`, `backend/cmd/api/main.go`

- [x] 10.1 `backend/internal/oauth/routes.go`: `MountRoot(root, s, session)` and `MountAPI(api, s)` with exactly the route tables of design.md "Routes and wiring" (`cors` on the five non-browser paths incl. `OPTIONS`, `session` on both authorize methods, `identity.RequireUser` on the `/api/v1` routes)
- [x] 10.2 `backend/cmd/api/main.go`: `oauth.New(gdb, oauth.Config{…})` from `cfg.PublicURL`, the two TTLs and `cfg.OIDC` (id, name); `oauth.MountAPI` on the inner mux; `oauth.MountRoot` on the root mux with `session = cop.Handler(identity.Authenticate(svc, h))`; `/api/v1/` becomes `cop.Handler(oauthSrv.Authenticate(identity.Authenticate(svc, inner), inner))`; startup log adds `oauthIssuer`
- [x] 10.3 `backend/internal/oauth/routes_test.go`: the design.md worked example end to end through `MountRoot` + `MountAPI` + `Authenticate` with a fake session: register → GET authorize (consent) → POST allow → token with the RFC 7636 verifier → `GET /api/v1/auth/token` shows `kind=oauth` and resource `…/mcp` → refresh → old refresh reused → `invalid_grant` → new access token now 401; plus the built-in `katalog-cli` with `http://127.0.0.1:49731/callback`; cross-site POST to `/oauth/token` not refused, cross-site POST to `/oauth/authorize` refused with 403
- [x] 10.4 Verify on the dev stack: `development/dev check` and `development/dev test` pass; `curl https://www.$BASE_DOMAIN/.well-known/oauth-authorization-server` and `…/oauth-protected-resource/mcp` return the documents; register a client with `curl`; open the authorize URL in a browser, sign in via Dex as `alice@example.com`, allow, copy `code` from the loopback redirect (nothing listens, read it from the address bar), redeem with `curl`; use the access token on `GET /api/v1/me`; create a PAT with the session cookie and use it on `GET /api/v1/auth/token`; revoke both
