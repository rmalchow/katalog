## Context

The browser workbench (shaping: `docs/proposals/browser-workbench/index.html` § 10, learner journey: `ux.html`)
boots a Linux machine in the tab with **unkernel** (npm package `unkernel`: the Linux kernel compiled to WebAssembly,
running unmodified aarch64 programs on an emulated CPU). The guest has a network card whose packets end in a
user-mode TCP/IP stack written in JavaScript; that stack hands each TCP connection to a *backend*. In the browser the
only backend that reaches the internet is **Wisp**.

What happens on the wire, with the names used throughout this document:

```
 browser tab (www.katalog.localhost)                       relay container                 elsewhere
 ┌──────────────────────────────────────┐   one WebSocket    ┌───────────────────────┐
 │ guest: claude ──TCP──▶ kwnet ─▶ wisp ├───────────────────▶│ wisp server            ├──TCP──▶ api.anthropic.com:443
 │ guest: git    ──TCP──▶ kwnet ─▶ wisp │ wss://www…/relay/  │  policy, limits        │
 │ guest: katalog──TCP──▶ kwnet ─▶ wisp │   wisp?tunnel=<id> │  bridge (katalog.internal:80)──HTTP──▶ api:8080 / git:8082 / mcp:8081
 └──────────────────────────────────────┘                    └───────────────────────┘
```

- A **tunnel** is one WebSocket from one tab. It carries many **streams**, one per guest TCP connection.
- unkernel's Wisp client (`dist/_chunks/core.mjs`, `wispBackend`) fakes DNS: every name the guest looks up gets a
  placeholder address in `198.18.0.0/15`, and the client sends the *name* in the Wisp `CONNECT`. So the relay sees
  `api.anthropic.com:443`, not an IP, and can decide by name.
- The **bridge** is the part of the relay that answers `katalog.internal:80` itself instead of dialling out.

The spike (outside the repository) ran `@mercuryworkshop/wisp-js` inside a Vite dev server; its bridge forwarded the
learner's session cookie. Measured results are in the proposal § 10.

## Goals / Non-Goals

**Goals**
- A relay that is safe to expose: only signed-in learners, only allowed destinations, bounded resources.
- The guest reaches the api, git and MCP as the learner, with no Katalog credential inside the VM and nothing
  the agent could use to act as the learner's *browser*.
- Runs in the development stack at `https://www.katalog.localhost/relay/…` and in production.

**Non-Goals**
- UDP, Wisp v2 extensions, IPv6 (unkernel's page carries none of them).
- Egress hosts declared per agent definition (deferred; one configured allowlist for now).
- Horizontal scaling: one relay process; limits are in memory.

## Decisions

### Decision 1: A Go binary of our own, not a sidecar or a hosted relay

`backend/cmd/relay` with its code in `backend/internal/relay/`. It reaches data only through the api (like `mcp`),
has no database credentials and **no** `KATALOG_INTERNAL_SECRET`: it is the component that handles arbitrary
guest traffic, so it gets the least.

Rejected:
- *Bridge in the page.* The page could answer `katalog.internal` with `fetch()` (same origin, cookie attached).
  unkernel's `fetchRoutes` only carries GET and HEAD, so `git push` (POST, chunked pack upload), `katalog submit`
  and MCP (POST) would need our own HTTP/1.1 parser in JavaScript over a vsock or a custom backend, which the
  worker-mode kernel does not accept as an object anyway (worker mode takes network *specs*: `direct` or `wisp`).
- *wisp-js as a Node service.* Works (the spike), but a second server runtime in a Go stack, and the bridge's auth
  logic would live in JavaScript next to it.
- *A hosted Wisp relay* (unkernel's default `wss://…`): it sees every learner's traffic metadata, accepts only its
  own origins, and cannot host the bridge.
- *The api serving the WebSocket.* Long-lived egress connections and an internet-facing proxy inside the process
  that holds the database pool and the internal secret.

### Decision 2: Wisp v1, written here (~400 lines), on `github.com/coder/websocket`

The protocol, as unkernel's client speaks it (little-endian, one WebSocket binary message per packet):

```
packet   = type:u8 stream:u32 payload
CONNECT  0x01  payload = streamType:u8 (1 = TCP) port:u16 hostname:utf8      client → server
DATA     0x02  payload = bytes                                                both ways
CONTINUE 0x03  payload = buffer:u32  (packets the client may still send)      server → client
CLOSE    0x04  payload = reason:u8                                            both ways
```

Worked example, Claude Code opening its API connection on stream 7:

```
server → 03 00000000 80000000          CONTINUE on stream 0: initial buffer 128 packets (handshake)
client → 01 07000000 01 bb01 "api.anthropic.com"     CONNECT TCP 443
server → (policy ok, dial ok)
client → 02 07000000 <TLS ClientHello>  …up to 128 DATA packets…
server → 03 07000000 80000000          CONTINUE: buffer refilled after the server drained them
server → 02 07000000 <TLS ServerHello…>
server → 04 07000000 02                CLOSE reason 0x02 (voluntary) when the remote closed
```

Close reasons sent by the relay: `0x02` voluntary, `0x03` network error, `0x42` unreachable, `0x43` connect timeout,
`0x44` refused, `0x48` blocked by policy, `0x49` throttled. unkernel turns `0x44` into `ECONNREFUSED`; the others
surface in the guest as a reset.

Flow control: the server sends `CONTINUE(n)` with `n = 128` at stream open and again whenever it has written the
client's packets to the remote side and the remaining credit drops below half. The server never blocks the
WebSocket reader on one stream: each stream has its own bounded queue (the credit guarantees it never overflows).

Rejected: a Go Wisp library (none maintained that we found); `gorilla/websocket` (works too; `coder/websocket` has
the smaller API, context support and `net.Conn` adapters); writing WebSocket framing ourselves.

### Decision 3: The tunnel is authenticated by the session cookie at the upgrade

`GET /relay/wisp?tunnel=<uuid>` with `Upgrade: websocket`. Before upgrading the relay checks:

1. `Origin` equals the public URL's origin or one of `KATALOG_EXTRA_ORIGINS` (cross-site WebSocket hijacking: a
   foreign page could otherwise open a tunnel with the learner's cookie) → else 403.
2. `tunnel` is a UUID not in use → else 400.
3. The request's cookies obtain a workbench token from the api (Decision 4) → 401 when the api answers 401, 503
   when the api cannot be reached.
4. The user has fewer than 2 open tunnels → else 429.

Then it upgrades. The relay remembers per tunnel: user id, handle, the `Cookie` header (to renew the token), the
token and its expiry.

### Decision 4: The bridge uses a workbench access token, never the session

Two clients, one guest:

```
spike:    guest ─▶ bridge ─▶ api   Cookie: katalog_session=…     (the agent is the learner's browser)
now:      guest ─▶ bridge ─▶ api   Authorization: Bearer katalog_at_…  (the agent is a client of the learner)
```

The oauth spec already makes credential management, the event stream and answering/submitting/declining
questionnaires **session-only**: a bearer request gets `403 session_required`. With the session cookie, a prompt
injection in a kata's README could make the agent `PUT /api/v1/questionnaires/<id>/answers/...` and submit a quiz
in the learner's name, or `POST /api/v1/me/tokens` and exfiltrate a token. With a bearer token it cannot.

The token comes from a new **session-only** endpoint:

```
POST /api/v1/me/workbench/token          (Cookie: katalog_session=…, no body)
201 {"accessToken":"katalog_at_…","expiresAt":"2026-12-07T11:00:00Z","userId":"0193…","handle":"bob"}
```

- Issued to the built-in client **`katalog-workbench`** (no registration, no redirect URIs, no authorization or
  device grant), scopes `katalog git:write`, **no resource** (valid at the api, git and `/mcp`: the MCP binary
  accepts tokens without a resource), lifetime `KATALOG_OAUTH_ACCESS_TOKEN_TTL` (1 h by default), **no refresh
  token**: the relay renews by calling the endpoint again with the cookie when less than 5 minutes are left.
- All tokens hang off one grant per user for that client, created on first use, listed under *Connected
  applications* as "Browser workbench"; deleting it there revokes every workbench token at once.
- A bearer request to the endpoint gets `403 session_required` (a token cannot mint itself a longer life).
- When the tunnel closes the relay revokes its token at `/oauth/revoke` (best effort; it expires within the hour
  anyway).

Rejected: the relay minting a personal access token through `/api/v1/me/tokens` (the spike) — clutters the
learner's token list with a token per session and lives 1 day minimum; an internal endpoint with the internal
secret — gives the internet-facing binary the secret that opens every `/internal/v1/` endpoint.

### Decision 5: What the bridge forwards

Each stream to `katalog.internal` port 80 becomes a `net.Conn` handed to an in-process `http.Server` (a listener fed
by a channel); other ports of `katalog.internal` are refused with `0x44`.

| Guest request | Forwarded to | Auth added |
| --- | --- | --- |
| `/api/…` | `KATALOG_API_INTERNAL_URL` | `Authorization: Bearer <token>` |
| `/git/…` | `KATALOG_GIT_INTERNAL_URL` | `Authorization: Basic base64("katalog:<token>")` |
| `/mcp` and `/mcp/…` | `KATALOG_MCP_INTERNAL_URL` | `Authorization: Bearer <token>` |
| anything else | — | `404` |

`httputil.ReverseProxy` streams both ways (chunked git pushes, `questionnaire wait` long polls of up to 60 s,
SSE). The relay removes guest-sent `Authorization`, `Cookie` and `X-Forwarded-*`, sets `Host` to the public host
and `X-Forwarded-Proto: https`, and never returns `Set-Cookie` to the guest. When the token cannot be renewed
because the session ended, the bridge answers `401` with `{"error":{"code":"session_expired"}}`, and the tunnel
is marked *needs sign-in* (Decision 7).

Worked example: `git push` in `/work/katalog.localhost/bob/attempts/go-worker-pool-1`, whose remote is
`https://www.katalog.localhost/git/bob/go-worker-pool-1.git`, rewritten by the guest's git configuration to
`http://katalog.internal/git/bob/go-worker-pool-1.git` (change `workbench-bridged-cli`). git sends
`POST /git/bob/go-worker-pool-1.git/git-receive-pack` without credentials; the relay adds Basic auth with the
token and forwards to `http://git:8082/git/bob/go-worker-pool-1.git/git-receive-pack`; the git server validates
the token through the api's token description and accepts the push.

### Decision 6: Egress policy

`KATALOG_RELAY_EGRESS` is a comma-separated list of host names, `*.` prefixes allowed for one or more labels. The
default:

```
api.anthropic.com,console.anthropic.com,platform.claude.com,claude.ai,*.claude.ai,claude.com,
proxy.golang.org,sum.golang.org,storage.googleapis.com,dl-cdn.alpinelinux.org,
pypi.org,files.pythonhosted.org,repo.maven.apache.org,repo1.maven.org,registry.npmjs.org
```

(Claude Code's API and its OAuth token exchange; the learner's browser, not the VM, opens the sign-in page. Go
modules and the checksum database; `storage.googleapis.com` serves Go toolchain downloads; the proxy serves module zips itself. Alpine packages for
`apk add`. The package registries, because katas declare dependencies: a Python kata's README has the learner
`pip install pytest` in a venv (index `pypi.org`, files `files.pythonhosted.org`), a Java kata adds a Maven
dependency such as lombok (`repo.maven.apache.org`, older tooling `repo1.maven.org`), a TypeScript kata runs
`npm install` (`registry.npmjs.org`, tarballs included). They are read-only for an anonymous client; publishing
needs credentials the VM does not have. They can carry arbitrary data like any allowlisted host, which the
existing per-user limits (tunnels, streams, bytes per second) bound. Rejected: keeping them out and pre-filling
the layers only: a learner's own dependency would then fail with an unexplained connection refusal.) The workbench sets `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` in the guest, so telemetry and update
hosts are not needed.

A `CONNECT` is allowed when the name matches, the port is 443, and every address the relay resolves for it is
public: not loopback, private (RFC 1918), link-local, CGNAT `100.64.0.0/10`, `198.18.0.0/15`, multicast or
unspecified. The relay dials the address it checked (no second lookup, so a DNS answer cannot change between check
and dial). Refusals close the stream with `0x48` and are logged with user id, host and port.

Rejected: no allowlist (an open proxy for every signed-in account); SNI inspection (the name is already in the
`CONNECT`); per-agent hosts from agent definitions (deferred to a later proposal: today only Claude Code runs).

### Decision 7: Re-attaching a tunnel after sign-in

A Katalog session can end while the machine runs (inactivity, sign-out in another tab). Closing the WebSocket would
reset every guest connection, including Claude Code's streaming request. Instead the tunnel stays open, egress
keeps working (it does not need Katalog), only the bridge answers 401, and the page, after the learner signed in
again in a popup, calls:

```
POST /relay/v1/tunnels/0b6f…/session      (same origin, new cookie)
204   when the new session's user is the tunnel's user: cookie replaced, token renewed
409   when it is another user (the page then stops the machine)
404   unknown tunnel
```

`GET /relay/v1/ping` answers `204` without authentication; the page measures it for the "relay reachable" check and
tells "relay down" apart from "Katalog down" (api) and "offline".

### Decision 8: Limits

| Limit | Value | When reached |
| --- | --- | --- |
| tunnels per user | 2 | upgrade refused 429 |
| streams per tunnel | 64 open at once | `CONNECT` closed `0x49` |
| throughput per tunnel | 4 MiB/s each direction (token bucket, `golang.org/x/time/rate`, already a dependency) | reads paused |
| connect timeout | 10 s | `0x43` |
| idle tunnel (no DATA either way) | 30 min | WebSocket closed |
| tunnel lifetime | 12 h | WebSocket closed |

Values are constants in `internal/relay/limits.go` with tests; they become settings when production use shows a
need. unkernel's client reconnects by itself on the next guest connection after a close.

### Decision 9: Logs

One line per stream at close: tunnel id, user id, host, port, bytes in/out, duration, close reason. Never payload,
never tokens, never cookies. One line per bridge request: method, path without query, status, duration.

### Implementation notes (decisions made while building)

Small decisions taken during implementation, each with the reason, so a reviewer does not have to
reverse-engineer them from the code.

- **The client row is created by the endpoint, not a migration.** `oauth_clients.redirect_uris` has
  `CHECK (cardinality(redirect_uris) BETWEEN 1 AND 10)`, so a client with *no* redirect URIs cannot
  exist. `POST /api/v1/me/workbench/token` inserts the row on first use
  (`INSERT … ON CONFLICT (client_id) DO NOTHING`, fixed id `0193b000-0000-7000-8000-000000000002`) with
  the inert placeholder `urn:katalog:workbench:none`. It is never matched: `lookupClient` treats
  `katalog-workbench` as unknown, so `/oauth/authorize`, `/oauth/device_authorization` and every grant of
  `/oauth/token` answer exactly as for `client_id=nope`. Rejected: a migration relaxing the check for
  built-in clients (a schema change for one row; the change promised none).
- **Revoking a workbench token deletes that token, not the grant.** `/oauth/revoke` normally deletes
  the whole grant. The workbench grant is shared by the user's tunnels (two tabs = two tokens on one
  grant), so closing tab A would have cut tab B's bridge. For `client_id=katalog-workbench` only the
  presented token goes. Disconnecting "Browser workbench" under connected applications still deletes the
  grant and with it every workbench token.
- **The workbench grant survives the refresh sweep, and is listed while it has a live access token.**
  `issueTokens` (every CLI/MCP code redemption or refresh) deletes the user's grants that have no
  unexpired refresh token. The workbench grant never has one, so it is excluded by client; otherwise a
  `katalog` CLI refresh in the guest would have revoked the very token the bridge was using.
  `GET /api/v1/me/applications` lists it while one of its access tokens is unexpired.
- **One grant per user under concurrency**: the endpoint takes a transaction-scoped advisory lock on
  the user (`pg_advisory_xact_lock(hashtextextended('workbench-grant:<user id>', 0))`), so two tabs
  opening at once do not create two grants.
- **Session re-check every minute.** Decision 4 renews only when less than 5 minutes are left, so on its
  own a sign-out in another tab would leave the bridge working for up to an hour, contradicting the "Session
  ended" scenario. Before a bridged request the relay re-checks the tunnel's session at most once a
  minute with `GET /api/v1/me` (cookie only, nothing written). A 401 marks the tunnel *needs sign-in*,
  revokes its token and makes the bridge answer `session_expired`. If the api is unreachable the current
  token is used. Side effect: bridged traffic (and renewal) slides the session's expiry like any browser
  request would, so a running machine that uses Katalog keeps its learner signed in.
- **A sign-out stops the bridge at the next request (UAT round 2).** The one-minute session check let `git push`
  and `katalog whoami` through the bridge succeed for up to a minute after the learner signed out — while the
  page already said they wait for sign-in. Now ending a session (sign-out, "sign out other sessions", a password
  reset, an admin disabling the user) also deletes the user's `katalog-workbench` access tokens in the same
  transaction (`identity.notifySessionsEnded`). The bridge's request then gets a 401 from the api or git, and the
  bridge's transport (`rejectedTransport`) asks the api for a new token with the tunnel's cookie at once:
  refused → the tunnel is signed out and the guest gets the bridge's own `401 session_expired`; granted (the
  session that ended was in another browser) → the new token is used and a request without a body is sent again
  with it, so `git fetch`'s first GET or `whoami` never notice. A request with a body (a push's pack) gets the
  401 once; the next one works. Rejected: tying workbench tokens to the session (a column and a migration for
  what the 401 path already handles); a push channel from the api to the relay (the relay would have to
  subscribe to events, and the request itself already tells).
- **Credit.** The relay sends no per-stream `CONTINUE` at stream open: unkernel's client starts every
  stream with the buffer of the stream-0 handshake. A refill is `CONTINUE(128 − queued)` once the
  client's remaining credit (as the relay counts it) is below 64. Because packets the client sent
  before the refill arrives are still in flight, a stream may hold up to 128 + 64 packets; the queue is 256,
  and a client beyond that is closed `0x49` instead of blocking the tunnel's other streams.
- **Upload throttling pauses the whole tunnel's reader** (the limit is per tunnel anyway); downloads
  are throttled per stream reader against the tunnel's shared bucket. Both buckets have a burst of one
  second's worth.
- **Bridged requests carry `X-Forwarded-For`** set to the browser's address as the relay saw it (last
  hop of Traefik's header), so the api's per-client limits see the learner, not the relay. Paths with
  `..` segments are answered 404 (Go's server does not clean them, and `/git/../oauth/…` must not reach
  the git service with a token).
- **Egress dialling** tries the checked addresses IPv4 first (containers usually have no IPv6 route).
  Besides what Go's `netip` classifies, `0.0.0.0/8`, `192.0.0.0/24`, the documentation ranges,
  `240.0.0.0/4` (including broadcast), NAT64 `64:ff9b::/96`, `2001::/32` (Teredo) and `2002::/16`
  (6to4) count as non-public. `KATALOG_RELAY_EGRESS` entries must be host names or `*.` suffixes of
  at least two labels (`*.ai` is refused at start).
- **Tests.** The Wisp tests run a real `coder/websocket` client against the relay over `httptest`
  rather than a fake over `net.Pipe`, with an in-memory fake api and echo services for git and mcp.
  There were no Go e2e tests to borrow a build tag from; the stack test uses its own tag `relaye2e`
  (`internal/relay/e2e_test.go`, see `docs/development.md`, "Workbench relay").

## Risks / Trade-offs

- [Wisp dialect drift: a future unkernel speaks v2 only] → v2 servers stay compatible with v1 clients by design;
  the e2e task boots the real unkernel against this relay, and `unkernel` is pinned in `frontend/package.json`.
- [The relay holds the session cookie for the tunnel's life] → in memory only, never logged; same trust level as
  Traefik, which sees it on every request.
- [Allowlisted hosts can carry arbitrary data (e.g. `storage.googleapis.com`)] → accepted: sign-in required, per-
  user limits, logs per stream; the list is configuration.
- [One process: limits reset on restart] → acceptable at this scale.

## Migration Plan

New service only; nothing to migrate. Rollback: remove the service and its route; the workbench then reports
"relay down".

## Open Questions

None blocking. Agent-declared egress hosts are deferred (proposal § 10 cut list).
