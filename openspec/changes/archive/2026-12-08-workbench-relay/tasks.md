All paths are relative to the repository root. Read `design.md` first (Decisions 1–9). Each group ends green:
`development/dev check` and `development/dev test`. One new dependency: `github.com/coder/websocket`.
No migration.

Order: 1 → 2 → 3 → 4 → 5 (2 and 3 can run in parallel once 1 is done).

## 1. Api: workbench client and token endpoint — `backend/internal/oauth/`

- [x] 1.1 `clients.go`: built-in client `katalog-workbench` (name "Browser workbench", no redirect URIs); authorization, device authorization and refresh requests naming it refused as for an unknown client
- [x] 1.2 `workbench.go`: `POST /api/v1/me/workbench/token`, session only (bearer → 403 `session_required`, reuse the existing session-only guard): find or create the user's grant for `katalog-workbench` (scopes `katalog git:write`, no resource), issue an access token with the configured TTL and no refresh token, answer 201 `{accessToken, expiresAt, userId, handle}`
- [x] 1.3 `routes.go`: register the route; the grant appears in `GET /api/v1/me/applications` as "Browser workbench" and deleting it revokes its tokens (existing behaviour, test it)
- [x] 1.4 Reserve the handles `relay`, `vm` and `workbench` where reserved handles are listed (identity)
- [x] 1.5 Tests: every scenario of "Workbench token" and "Built-in workbench client"; `/oauth/revoke` with `client_id=katalog-workbench` revokes a workbench token

## 2. Relay: Wisp server, policy, limits — `backend/internal/relay/`

- [x] 2.1 `wisp.go`: packet codec (Decision 2), per-tunnel stream table, CONNECT/DATA/CONTINUE/CLOSE, initial `CONTINUE(128)` on stream 0, credit refill below half, per-stream bounded queue, UDP → close `0x41`; unit tests with a fake client over `net.Pipe`
- [x] 2.2 `policy.go`: allowlist parsing (`KATALOG_RELAY_EGRESS`, `*.` suffixes, default list of Decision 6), port 443 only, resolve then check every address (loopback, RFC 1918, link-local, `100.64.0.0/10`, `198.18.0.0/15`, multicast, unspecified, IPv6 equivalents), dial the checked address; table tests
- [x] 2.3 `limits.go`: tunnels per user (2), streams per tunnel (64 → `0x49`), token bucket 4 MiB/s per direction, connect timeout 10 s (`0x43`), idle 30 min, lifetime 12 h; tests with a fake clock where the code allows it
- [x] 2.4 `tunnel.go`: `GET /relay/wisp` admission of Decision 3 (origin incl. `KATALOG_EXTRA_ORIGINS`, tunnel UUID, token via 3.1, user limit), upgrade with `coder/websocket`, stream logging of Decision 9; `GET /relay/v1/ping` → 204

## 3. Relay: bridge and token lifecycle — `backend/internal/relay/`

- [x] 3.1 `token.go`: client for `POST /api/v1/me/workbench/token` with the tunnel's `Cookie` header (and `Host` = public host); renew when < 5 min left; revoke at `/oauth/revoke` on tunnel close; 401 → tunnel state *needs sign-in*
- [x] 3.2 `bridge.go`: `katalog.internal:80` streams into an in-process `http.Server` (channel listener); routing and header rules of Decision 5 with `httputil.ReverseProxy` (flush immediately); 404 for other paths; `0x44` for other ports; `401 {"error":{"code":"session_expired",…}}` when the token cannot be renewed
- [x] 3.3 `reattach.go`: `POST /relay/v1/tunnels/{id}/session` (origin check, same user → replace cookie and renew → 204; other user 409; unknown 404; no session 401)
- [x] 3.4 Tests with `httptest` fakes of api, git and mcp: every scenario of "Auth bridge" and "Tunnel re-attachment and health", including a chunked POST body of 5 MiB passing through and a 60 s long poll not cut

## 4. Binary and stacks

- [x] 4.1 `backend/cmd/relay/main.go`: configuration (required URLs of "Relay binary", `KATALOG_LISTEN_ADDR` default `:8083`, `KATALOG_EXTRA_ORIGINS`, `KATALOG_RELAY_EGRESS`), `/readyz`, graceful shutdown closing tunnels and revoking tokens
- [x] 4.2 `development/air/relay.toml`; `development/docker-compose.yml`: service `relay` (go-service anchor, only its variables), Traefik router `(Host(www.${BASE_DOMAIN}) || Host(www.katalog.localhost)) && PathPrefix(/relay/)`
- [x] 4.3 `deployment/docker-compose.yml`: service `relay` on `${KATALOG_RELAY_PORT:-3024}`; `deployment/traefik-katalog.example.yml`: route `/relay/`; `deployment/build.sh` builds `katalog-relay` (check it picks up every `cmd/` server binary, add it if it lists them); `deployment/README.md` mentions the egress variable
- [x] 4.4 `docs/development.md`: the relay service, how to watch its log

## 5. Verification on the dev stack

- [x] 5.1 `backend/internal/relay/e2e_test.go` (build tag of the existing e2e tests, real api): open a tunnel with a real session, CONNECT `katalog.internal:80`, `GET /api/v1/me` returns the user; push to an attempt repository through the bridge with real git over a local TCP-to-Wisp adapter in the test
- [x] 5.2 Manually on `https://www.katalog.localhost` with an e2e user (see `e2e/`): `new WebSocket('wss://www.katalog.localhost/relay/wisp?tunnel=' + crypto.randomUUID())` from the signed-in page opens; from a signed-out page it fails with 401; `development/dev logs relay` shows the admission and no cookie or token — done with the Go Wisp client of 5.1 through Traefik (browser `Origin`, real e2e session; signed out: 401), not from a browser page; logs checked: no cookie or token
