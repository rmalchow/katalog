## Why

"Open in browser" runs a real Linux machine inside the learner's browser tab: unkernel, the Linux kernel
compiled to WebAssembly, running an aarch64 Alpine userland (see `docs/proposals/browser-workbench/`). That
machine has a network card, but a browser cannot open raw TCP sockets, so every connection the guest makes (Claude
Code talking to `api.anthropic.com`, `go` fetching modules, `git push` to Katalog) has to leave the tab some other
way. The way unkernel supports is **Wisp**: a small protocol that multiplexes many TCP streams over one WebSocket.
The page opens one WebSocket to a *Wisp server* (we call it the **relay**), and the relay opens the real TCP
connections on the guest's behalf.

The same relay is the natural place for the **auth bridge**: inside the guest, the `katalog` CLI, `git` and the
agent's MCP client talk to `http://katalog.internal`, and the relay answers that name itself, forwarding to the
api, the git server and the MCP server with the learner's credentials added. The spike (2026-12-05) proved this
shape: clone, push and api calls from the VM worked while no token ever entered the VM.

Today none of this exists in the repository: the spike's relay was a Vite plugin around `wisp-js`, it forwarded the
learner's **session cookie** (which would let the agent in the VM answer the learner's questionnaires, mint
personal access tokens and approve device logins), allowed every destination including private addresses, and
had no limits. This change builds the production version.

## What Changes

- New Go binary `backend/cmd/relay` (one binary per `cmd/`, like `mcp` and `git`), served at
  `wss://www.<domain>/relay/wisp` through Traefik on the www host, so the browser sends the session cookie with the
  WebSocket upgrade.
- Our own **Wisp v1 server** (TCP streams only), the dialect unkernel's client speaks; WebSocket through the new
  dependency `github.com/coder/websocket`.
- **Egress policy**: only host names on an allowlist (`KATALOG_RELAY_EGRESS`, defaulting to Anthropic's hosts for
  Claude Code, the Go module proxy and Alpine's package mirror), port 443 only, resolved addresses that are private,
  loopback, link-local or shared refused.
- **Limits**: a signed-in session is required to open a tunnel; at most 2 tunnels per user, 64 streams per tunnel,
  4 MiB/s per tunnel in each direction, idle tunnels closed after 30 minutes, every tunnel after 12 hours.
- **Auth bridge** for `katalog.internal` port 80 inside the relay: paths `/api/`, `/git/` and `/mcp` forwarded to
  the internal services with a bearer token (git: HTTP Basic with the token as password); every other path 404;
  guest-sent `Authorization` and `Cookie` headers dropped.
- New session-only api endpoint `POST /api/v1/me/workbench/token` that issues a short-lived OAuth access token
  (scopes `katalog` and `git:write`, no resource) to a new built-in client `katalog-workbench`. The relay calls it
  with the cookie from the upgrade, keeps the token in memory only, renews it before expiry and revokes it when the
  tunnel closes.
- **Re-attaching** a tunnel after the learner signed in again: `POST /relay/v1/tunnels/{id}/session`, so an expired
  Katalog session does not cost the machine its connections. `GET /relay/v1/ping` for the page's health dot.
- Development stack: a `relay` service built by air with a Traefik route for `/relay/` on the www hosts.
  Production stack: a `relay` service and its route.

## Capabilities

### New Capabilities
- `workbench-relay`: the relay binary, its Wisp tunnels, egress policy, limits, the auth bridge and the
  workbench token endpoint.

### Modified Capabilities
- `oauth`: a second built-in client, `katalog-workbench`, which only the workbench token endpoint issues tokens to.
- `deployment`: the production stack runs the relay and routes `/relay/` to it.

## Impact

- New: `backend/cmd/relay/`, `backend/internal/relay/` (wisp, policy, limits, bridge, token client),
  `backend/internal/oauth/workbench.go`, `development/air/relay.toml`.
- Changed: `backend/internal/oauth/clients.go` (the client), `backend/internal/oauth/routes.go`,
  `development/docker-compose.yml`, `deployment/docker-compose.yml`, `deployment/traefik-katalog.example.yml`,
  `deployment/build.sh` picks the new `cmd` up as every server binary, `backend/go.mod` (`github.com/coder/websocket`).
- New environment variables, relay only: `KATALOG_PUBLIC_URL`, `KATALOG_EXTRA_ORIGINS`,
  `KATALOG_API_INTERNAL_URL`, `KATALOG_GIT_INTERNAL_URL`, `KATALOG_MCP_INTERNAL_URL`, `KATALOG_RELAY_EGRESS`.
  The relay does **not** get the database URL or `KATALOG_INTERNAL_SECRET`.
- Handles `relay`, `vm` and `workbench` become reserved (top-level paths of this feature).
- No migration: the grant and its tokens use the existing OAuth tables.
