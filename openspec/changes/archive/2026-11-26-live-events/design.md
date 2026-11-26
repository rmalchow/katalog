## Context

Katalog has three ways in: the web app `www` (`https://www.katalog.acmealias.org`, Angular, signed in
with the `katalog_session` cookie), the admin app (`https://admin.katalog.acmealias.org`, same
cookie because `KATALOG_COOKIE_DOMAIN` makes it valid on both hosts), and the learner's agent, which
talks to the api through the MCP server (`backend/cmd/mcp`) or the `katalog` CLI with an OAuth
**bearer token** (a token sent as `Authorization: Bearer …`, as opposed to the browser's cookie). The
git server (`backend/cmd/git`) reports every accepted push to the api
(`POST /internal/v1/git/post-receive`, `backend/internal/repos/internal.go`). So every change of state
goes through the api process, but the browser only sees it when the learner reloads.

What exists today and matters here:

- **One api binary, possibly several processes.** The development stack runs one `api` container,
  but nothing in the design forbids two behind Traefik, and a self-hoster may run two for zero-downtime
  deploys. A request from Bob's agent can land on process #1 while Bob's browser talks to process #2.
- **PostgreSQL through GORM** (`backend/internal/db/db.go`, `gorm.io/driver/postgres`, which uses
  `github.com/jackc/pgx/v5` underneath). `pgx` is already a direct dependency in `backend/go.mod`.
- **Sessions** (`backend/internal/identity/session.go`): a `sessions` row per sign-in, looked up by
  `identity.Authenticate` on every request; `lookup` slides `expires_at` forward at most once an
  hour ("Sessions SHALL expire after the configured lifetime of inactivity"). Sign-out
  (`auth.go` `Logout`), password change (`me.go` `ChangePassword`, other sessions), password reset
  (`auth.go` `ConfirmPasswordReset`, all sessions) and disabling (`admin.go` `PatchUser`) delete rows.
- **Session-only endpoints** (`backend/internal/oauth/bearer.go`, `sessionOnly`): a prefix list of
  paths a bearer token may not use (`403 session_required`).
- **Graceful drain** (`backend/internal/server/server.go`, `Run`): on SIGTERM, `http.Server.Shutdown`
  with `KATALOG_SHUTDOWN_GRACE` (default 5 s). `Shutdown` waits for running handlers to return.
- **Frontend shared code** (`frontend/projects/shared/src/`): `ApiClient` (`api.ts`), `Session`
  (`session.ts`, `me` signal: `undefined` loading, `null` signed out), the kit
  (`kit/`, with the application shell `kit/shell/shell.ts` used by both apps) and pages that each load
  their data in their constructor (`pages/dashboard/dashboard.ts` `loadOpen()`, `loadCompleted()`,
  `loadKatas()`, `loadWorkspaces()`; `pages/attempt/attempt.ts` `load(id)`; admin's
  `shell/pending-count.ts` `PendingCount.refresh()`).

This change is the first of the three split out of the shaping proposal
`docs/proposals/live-sessions/` (`changes.html`, wave 1, "A1 live-events"). It carries § 1 of that
proposal (1.1–1.7) with its rejected alternatives, and settles five of its open questions; the
settled answers are those listed in the proposal's "Settled" section.

## Goals / Non-Goals

**Goals:**

- Pages that show something the agent (or another tab, or another admin) can change refresh on their
  own within about a second: www `/dashboard`, `/attempts`, `/attempts/:id`, `/katas/mine`,
  `/workspaces`, `/workspaces/:id`; admin's pending badge, `/approvals`, `/users`.
- Correct with several api processes, with no new deployment.
- A hub with a subscription API that the next two changes reuse: `questionnaires` (a long-poll woken
  by `questionnaire.submitted` from another process) and `follow-agent` (`navigate` to following
  streams).
- A stream never outlives the session it was opened with, never keeps a session alive, and never
  holds up a shutdown.

**Non-Goals:**

- Questionnaires, follow mode, `navigate`, `follow_streams` (the later changes).
- Live updates for pages not listed (catalogue, kata page, profiles, account pages, admin settings,
  definitions, repositories). They keep loading on navigation.
- The `outdated` flag of workspaces flipping when a persona or agent definition is pushed (it could
  touch every workspace of the instance); pages show it on their next refetch.
- Replay of missed events (Decision 7), streams for bearer tokens (Decision 2), WebSockets
  (Decision 5).

## Worked example: Bob submits, Alice reviews

Bob (`7d1e…`) is doing `go-worker-pool-1`, his attempt `0b6f2c1e-…` at Alice's kata
`alice/go-worker-pool`. He has two tabs open: the attempt page and the dashboard. Alice (`a90c…`)
has `/katas/mine` open. Two api processes run.

1. **Both of Bob's tabs open their stream.** Each tab's `Events` service (Decision 9) runs
   `new EventSource('/api/v1/events')`. Traefik routes the attempt tab's request to api #2, the
   dashboard tab's to api #1. Each process authenticates the cookie, registers the stream in its hub
   under `7d1e…` and writes:

   ```
   HTTP/2 200
   content-type: text/event-stream
   cache-control: no-store
   x-accel-buffering: no

   retry: 5000

   event: hello
   data: {"stream":"5c1d9a0e-…"}

   ```

   It is the first `hello` each tab has seen, so nothing refetches: the pages have just loaded.

2. **Bob's agent submits.** Claude Code calls the MCP tool `submit_attempt`; the MCP server posts
   `POST /api/v1/attempts/0b6f2c1e-…/submissions {"commit":"d4e5f6…"}` with Bob's bearer token, and
   that request lands on api #1. `attempts.Service.Submit` (`backend/internal/attempts/submit.go`)
   runs one transaction: lock the attempt, tag `submission/1`, insert the `submissions` row,
   recompute the attempt's status, and, new, before returning:

   ```go
   events.Publish(ctx, tx, events.Event{
       Type:  "submission.created",
       Users: recipients,            // Bob (learner) and Alice (may write the kata)
       Data:  map[string]any{"attempt": "0b6f2c1e-…", "submission": "e2a1…", "kata": "alice/go-worker-pool"},
   })
   ```

   which executes `SELECT pg_notify('katalog_events', $1)` on the same transaction with

   ```json
   {"type":"submission.created","users":["7d1e…","a90c…"],
    "data":{"attempt":"0b6f2c1e-…","submission":"e2a1…","kata":"alice/go-worker-pool"}}
   ```

   PostgreSQL holds the notification until `COMMIT`. Had the tag creation failed and the
   transaction rolled back, no one would ever hear of it.

3. **Both processes hear it.** Each api process has one connection that ran `LISTEN katalog_events`.
   On commit, PostgreSQL delivers the payload to both. Each hub looks up the listed users among its
   own subscriptions: api #1 finds Bob's dashboard stream; api #2 finds Bob's attempt stream; neither
   finds Alice's tab here, but a third process, or one of these, will have hers. Each matching stream
   writes only the browser's part:

   ```
   event: submission.created
   data: {"attempt":"0b6f2c1e-…","submission":"e2a1…","kata":"alice/go-worker-pool"}

   ```

   The `users` list never leaves the server.

4. **The pages refetch what they show.** The attempt page subscribed with

   ```ts
   inject(Events).on(['attempt.updated', 'submission.created', 'review.posted'],
                     (e) => e.attempt === this.id(),
                     () => this.refresh());
   ```

   so it starts a 300 ms window and then calls `GET /api/v1/attempts/0b6f2c1e-…` once, keeping the
   current content on screen until the answer arrives. The dashboard's open-attempts section calls
   `GET /api/v1/attempts?state=open`. Alice's `/katas/mine` refetches the counts of
   `alice/go-worker-pool`.

5. **An AI review follows 200 ms later.** The agent calls `post_review`; `PostReview`
   (`attempts/review.go`) publishes `review.posted` in its transaction. It arrives inside the attempt
   page's 300 ms window, so the two events cost one refetch, and it shows submission 1, its review and
   "2 of 3".

6. **Bob's laptop sleeps for ten minutes.** The TCP connection dies; on wake `EventSource` reconnects
   by itself (the `retry: 5000` line sets its delay to 5 s). The new stream starts with `hello`
   again. This is the tab's second `hello`, so the `Events` service runs every subscription's refetch
   once: whatever happened while asleep is now on screen. No event was replayed; none needed to be.

7. **Bob signs out in the dashboard tab.** `POST /api/v1/auth/logout` deletes the session and
   publishes `session.ended` for Bob. Every hub with a stream of Bob's re-checks that stream's session
   at once; the attempt tab's session is gone, so its stream writes `event: session.ended` and ends.
   The attempt tab switches to its signed-out state (the existing "Signed-in routes" rule) and does
   not reconnect.

## Decisions

### 1. Events are invalidations, not state

An event says "this thing changed; if you show it, refetch it", never what it changed to. The data
carries ids only: `attempt` (uuid), `submission` (uuid), `kata` (`owner/name`, the form every page
and the CLI already use), `version` (`v1.2.0`), `workspace` (uuid), `user` (uuid). Pages call the same
REST endpoints they already call, so authorisation (may Alice see Bob's attempt?), field shaping
(`camelCase`, which fields the learner sees) and error handling stay in exactly one place.

Rejected: **events carrying the new state** (the full attempt JSON in `review.posted`). Each payload
would need the authorisation and shaping of `GET /api/v1/attempts/{id}` a second time, in a code path
that drifts from the first; two events arriving out of order would overwrite newer data with older;
every new field would be a change of the event format; and payloads would approach PostgreSQL's
8000-byte `NOTIFY` limit (Decision 5).

### 2. One stream per tab, per user; session cookie only

`GET /api/v1/events`, behind the same middleware as every other `/api/v1/` route
(`identity.CrossOrigin(oauthSrv.Authenticate(identity.Authenticate(…)))` in `cmd/api/main.go`).
Each tab opens one stream and every page in that tab shares it through the `Events` service. The
admin app opens it on `https://admin.katalog.acmealias.org/api/v1/events`: Traefik routes `/api` on
both hosts to the api, and the cookie is valid on both.

- **Anonymous**: `401 unauthorized` (an envelope, before any stream header is written).
- **Bearer token**: `403 session_required`, by adding `/api/v1/events` to the `sessionOnly` prefix
  list in `oauth/bearer.go`. An agent holding a token would otherwise receive a firehose of
  everything its user does in every tab; agents wait for one specific thing with a request that
  returns (the questionnaires change's long-poll). The CLI has no use for a stream. Bearer requests
  still **cause** events: every api write emits, whoever makes it.
- Cross-site requests: `EventSource` sends a plain `GET`; the existing cross-origin protection
  (`http.CrossOriginProtection`) lets safe methods through, and the stream changes nothing. A
  cross-site page cannot read the response (no CORS headers on `/api/v1/`).

Rejected: **per-resource streams** (`/api/v1/attempts/{id}/events`). Several connections per tab, and
the dashboard would need one per section.

Rejected for now: **one connection shared by all tabs** (a leader tab elected via
`BroadcastChannel`, or a `SharedWorker`). Behind Traefik the browser speaks HTTP/2, where all streams
to a host share one TCP connection and the HTTP/1.1 limit of six connections per host does not apply;
the follow-agent change makes follow mode per tab anyway. The cost of the simple choice is one
hub subscription per tab, bounded by Decision 8's limit.

### 3. Wire format

Response headers: `Content-Type: text/event-stream`, `Cache-Control: no-store`,
`X-Accel-Buffering: no` (tells nginx in front of a self-hosted instance not to buffer). Then, in
SSE syntax (a field per line, a blank line ends a record, a line starting with `:` is a comment the
browser ignores):

```
retry: 5000                         once, first: EventSource's reconnect delay after network errors

event: hello                        first record of every stream, and again after a hub resync (Decision 6)
data: {"stream":"5c1d9a0e-…"}

event: review.posted                one record per delivered event: type and the event's data
data: {"attempt":"0b6f2c1e-…","submission":"e2a1…","kata":"alice/go-worker-pool"}

: ping                              every 25 s (Decision 8)

event: session.ended                last record when the session is gone, then the response ends
data: {}
```

- **No `id:` lines.** Without them the browser sends no `Last-Event-ID` on reconnect, which is
  correct: there is nothing to replay (Decision 7).
- **`hello` data** carries the stream's random id (a fresh uuid per stream, never stored). This change
  does not use it; the follow-agent change adds `"follow"` to the same object and uses the id to tell
  the tab which stream it is. Decided here, beyond the shaping proposal (which showed
  `{"stream":…,"follow":false}`): the `follow` field belongs to the change that gives it meaning,
  so this change sends `{"stream":…}` only.
- Event type names are `<noun>.<verb in past tense>`; `data` is always one JSON object on one line.

### 4. Event types, triggers and recipients

| Type | Published when (code) | Recipients | Data |
|---|---|---|---|
| `attempt.updated` | an attempt is started (`attempts/start.go` `Start`, after the row insert); a push to an attempt repository is recorded (a new `repos.Policy.OnPushed` observer in `attempts`, for repositories of kind `attempt`) | learner; users who may write the kata | `attempt`, `kata` |
| `submission.created` | a submission is recorded (`attempts/submit.go`, in the transaction) | learner; kata writers | `attempt`, `submission`, `kata` |
| `review.posted` | a review is posted (`attempts/review.go`, in the transaction) | learner; kata writers | `attempt`, `submission`, `kata` |
| `kata.version.published` | indexing adds at least one version (`katas/sync.go` `Sync`, where `versionsAdded` fires today) | kata writers | `kata`, `version` (the new latest) |
| `workspace.updated` | a workspace is created or regenerated (`workspaces/service.go` `Create`, `Regenerate`) | owner | `workspace` |
| `admin.users.changed` | a user is created (sign-up, OIDC provisioning, invitation), approved, rejected, or their role or status changes | all active admins | `user` |
| `session.ended` | sign-out, password change (other sessions), password reset, disabling | the user whose sessions were deleted | none |

`hello` is written by the stream itself (Decision 3) and is not published.

**"Kata writers"** means the users `repos.CanWrite` lets write the kata repository: its owner for a
user's kata (`alice/go-worker-pool` → Alice), all active admins for a platform kata
(`katalog/…`). They receive attempt events because their `/katas/mine` and dashboard counts change
and because they may be reviewing that attempt (the attempt page offers them the human review form).
Settled in the proposal: "Do kata owners get events about attempts at their katas? Yes, invalidations
only." Invalidations reveal nothing a writer cannot already read: attempts are readable to every
signed-in user (`signed_in` visibility).

Details decided here:

- **Submit and review do not also publish `attempt.updated`**, although both recompute the attempt's
  status. Every page that cares about the status subscribes to all three attempt types, so a second
  event would only cost a second (coalesced) notification.
- **`admin.users.changed` folds the proposal's suggested `approvals.pending`** into one type: the
  badge, `/approvals` and `/users` refetch on the same signal. Admin recipients are expanded when
  publishing (`identity.ActiveAdminIDs(ctx, tx)`, a few user ids).
- **Not in the first set**: a newly created draft kata (`katas.Service.Create`, via `katalog kata
  create`). `/katas/mine` shows it on its next load; adding `kata.created` later is one emit and one
  subscription. Kept out because the shaping proposal's table does not have it and nothing asked for it.
- **Where a write is not in a transaction** (`Start`'s insert, `Sync`, `workspaces.Create`,
  `ApproveUser`, `RejectUser`, the push observer), `Publish` runs on the plain connection right after
  the write succeeded (PostgreSQL then sends it immediately, as its own autocommitted statement). A
  failure there is logged, not returned: the write is done and must not report an error because of a
  lost refresh.
- Inside a transaction a `Publish` failure fails the transaction like any other statement. It can only
  fail on an oversized payload (prevented, Decision 5) or a full notification queue (8 GB by default),
  i.e. a server in trouble anyway.

### 5. Fan-out across api processes: PostgreSQL `LISTEN`/`NOTIFY`

`NOTIFY channel, 'payload'` (or the function form `pg_notify(channel, payload)`) sends a short text
message to every database connection, in any process, that has run `LISTEN channel`. Notifications
sent inside a transaction are delivered only when it commits, in commit order, and dropped on
rollback. That is exactly the guarantee the worked example relies on: the refetch triggered by an
event always sees the committed row.

- **Channel** `katalog_events`. **Payload** `{"type","users","data"}` as JSON. The `users` list
  stays server-side (Decision 3).
- **`events.Publish(ctx, tx *gorm.DB, e Event) error`** runs `SELECT pg_notify('katalog_events', $1)`
  on whatever `*gorm.DB` it is given: a transaction, or the plain pool.
- **Size**: PostgreSQL refuses payloads of 8000 bytes or more. Data holds ids only; the recipient list
  is the only part that grows (all admins). `Publish` splits the recipients into as many
  notifications as needed to keep each payload under 7500 bytes (about 180 user ids each), so no
  instance size can make an emit fail.
- **Listening**: each api process opens one plain `pgx` connection (`pgx.Connect` with
  `KATALOG_DATABASE_URL`, beside GORM's pool, because a pooled connection could be handed to another
  query mid-wait) and loops on `conn.WaitForNotification(ctx)`.
- **When that connection drops** the hub reconnects with backoff (1 s doubling to 30 s) and, once
  listening again, resyncs every local subscription (Decision 6): notifications sent while it was not
  listening are lost, and the resync makes every page refetch.
- `/readyz` does **not** depend on the listener: a process without it still answers every REST request
  correctly, its streams are only late, and they catch up on the resync. A warning is logged on every
  failed reconnect.

Rejected: **an in-process hub only** (no database involved). It works with one api process and
fails silently with two: the agent's request lands on one, the browser's stream on the other, and the
page simply never updates.

Rejected: **Redis or NATS pub/sub.** A new deployment and a new failure mode for something PostgreSQL
already does, and not transactional: an event published before commit can announce a write that then
rolls back; one published after commit is lost if the process dies in between.

Rejected: **an outbox table** (events inserted as rows, each process polling for new ones). Durable,
but durability is only needed for replay, which Decision 7 drops; it adds a table, a retention job and
a polling interval.

Rejected: **WebSockets.** Two-way communication is not needed: the browser already talks to the api
with normal requests. A cookie-authenticated WebSocket endpoint needs its own `Origin` check against
cross-site WebSocket hijacking (browsers do not apply CORS to the upgrade), and proxies need upgrade
handling. SSE is an ordinary `GET` under the existing rules.

Rejected: **polling** every few seconds from every page. Load from every idle tab, and still seconds of
lag.

### 6. The hub: subscriptions, resync, reuse

`backend/internal/events` is a leaf package (it imports neither `identity` nor any service, so every
service can import it). Its surface:

```go
type Event struct {
    Type  string         // "review.posted"
    Users []uuid.UUID    // recipients; never sent to browsers
    Data  map[string]any // ids only
}
func Publish(ctx context.Context, db *gorm.DB, e Event) error

type Hub struct{ … }
func NewHub(databaseURL string, log *slog.Logger) *Hub
func (h *Hub) Run(ctx context.Context)          // LISTEN loop with reconnect; returns when ctx ends
func (h *Hub) Subscribe(user uuid.UUID) *Sub     // any number per user
func (h *Hub) Shutdown()                         // ends every subscription (Decision 8)

type Sub struct{ C <-chan Delivery; Done <-chan struct{} }
func (s *Sub) Close()
type Delivery struct {
    Type string          // an event type, or events.Resync
    Data json.RawMessage
}
```

- **A subscription is not a stream.** The SSE handler is one subscriber; the questionnaires change's
  `GET /api/v1/questionnaires/{id}/result?wait=50` will be another (subscribe to the user, wait for a
  `questionnaire.*` delivery with its id or for the timeout, close). The follow-agent change delivers
  `navigate` through the same `Subscribe`. This is the "hub that later changes reuse" of
  `changes.html`.
- **Resync** (`events.Resync`, a delivery type that never appears on the wire) means "you may have
  missed something; catch up". The hub sends it to all subscriptions after the listener reconnects,
  and to one subscription whose buffer overflowed. The stream handler turns it into a `hello`; a
  long-poll re-reads the database.
- **Never blocks.** Each subscription has a buffer of 64 deliveries. The listener goroutine never
  waits for a slow consumer: when a buffer is full, the hub empties it and puts a single `Resync` in
  its place (Resync already means "refetch everything", so it subsumes what was dropped). One stuck
  browser cannot delay everyone else's events. Decided during implementation, replacing "drop the new
  delivery and deliver a pending Resync once there is room": a pending Resync would only go out when a
  further delivery for that user arrived, so a subscriber whose burst ended exactly at the overflow
  would never learn it missed something. A long-poll that overflows sees `Resync` instead of the
  delivery it waited for and re-reads the database, as above.
- **Resync on every successful `LISTEN`**, the first one at startup included: at startup there are
  normally no subscriptions, and streams opened while the first connect was still failing need it.
- **Sessions without importing `identity`**: the stream handler takes an interface the identity
  service implements:

  ```go
  type Sessions interface {
      // Current returns the user and session of a session-authenticated request.
      Current(r *http.Request) (user, session uuid.UUID, ok bool)
      // Alive reports whether the session exists, is unexpired and its user active,
      // without sliding its expiry.
      Alive(ctx context.Context, session uuid.UUID) (bool, error)
  }
  ```

### 7. Reconnecting: refetch, no replay

SSE can resume: the server numbers events (`id:` lines), the browser sends the last number it saw in
a `Last-Event-ID` header on reconnect, and the server replays what came after. That needs a durable,
per-user, cross-process event log; `NOTIFY` is not durable.

Instead, every connect starts with `hello`, and the `Events` service treats every `hello` after the
first one it has seen as "refetch everything you show". Because events are invalidations
(Decision 1), a refetch of every live section is a complete catch-up: it shows the current state, which
is all a missed event would have told the page to go and get.

Rejected: **`Last-Event-ID` with an event log** (an outbox table with retention and per-user sequence
numbers). It replays, at the cost of a table and a cleanup job, what a refetch gives for free.

### 8. Keeping streams honest

- **Heartbeat**: a comment line `: ping` every 25 seconds, below the 30–60 s idle timeouts common in
  proxies and load balancers (nginx's `proxy_read_timeout`, for one, defaults to 60 s).
- **Session re-check** at each heartbeat, through `Sessions.Alive`: an expired or deleted session, or
  a user who is no longer active, ends the stream with `event: session.ended`. `Alive` does not slide
  `expires_at`, so an open stream does not count as activity and a forgotten tab does not keep a
  session alive forever (settled: "streams do not extend the session"). The request that opens the
  stream passes through `identity.Authenticate` like any request and may slide it, once.
- **`session.ended` published by sign-out, password change and reset, and disabling** makes every hub
  with a subscription of that user re-check those streams at once instead of at the next heartbeat.
  The published event names only the user, not sessions: the stream with the surviving session (the
  one that changed the password) re-checks, finds it alive and carries on; `session.ended` never
  reaches a browser whose session still exists.
- **A failed session check counts as alive** (decided during implementation): when `Alive` returns a
  database error the stream logs a warning and carries on. Ending every stream on a database blip would
  send every tab through `Session.load()` at once; the next heartbeat checks again.
- **Event data is compacted to one line** before it is written (`json.Compact`, `{}` if it is not
  JSON). `Publish` already sends compact JSON; this protects the SSE framing from a hand-written
  `psql -c "NOTIFY katalog_events, '…'"` with pretty-printed data. The handler is
  `events.Handler(hub, sessions, heartbeat time.Duration)`; `main.go` passes `events.Heartbeat`
  (25 s), tests a shorter one.
- **Limit**: at most 16 streams per user per api process; the 17th answers `429 too_many_streams`
  before any stream header. Counting across processes would need shared state; per process is
  enough to stop a runaway reconnect loop or a script, and 16 tabs of one user on one process is
  generous.
- **Shutdown**: `http.Server.Shutdown` waits for handlers to return, and a stream handler never
  returns on its own, so without help every drain would last the full `KATALOG_SHUTDOWN_GRACE` and
  then cut the connections hard. `server.Options` gains `OnShutdown func()`, registered with
  `srv.RegisterOnShutdown`; the api passes `hub.Shutdown`, which ends every subscription; stream
  handlers return, `Shutdown` completes, and the browsers' `EventSource` reconnects (to another
  process, or to this one after restart) and gets a `hello`, i.e. a refetch.
- **Write deadlines**: the api server sets no `WriteTimeout` today. Should one be added, it would
  kill every stream after that long; the handler therefore clears the server deadline and instead
  sets its own per write (10 s, via `http.ResponseController.SetWriteDeadline`) so a client that stops
  reading is dropped instead of pinning a goroutine. `ResponseController.Flush` sends each record
  immediately. The existing middleware (`CrossOrigin`, `Authenticate`, bearer) passes the
  `ResponseWriter` through unwrapped, so both work.
- **Proxies**: Traefik streams `text/event-stream` responses without buffering, and no `compress`
  middleware sits on the api router (`development/docker-compose.yml`; verified in tasks). The
  Angular dev server is not in the path: Traefik routes `/api` straight to the `api` container.

### 9. In the browser: the `Events` service

`frontend/projects/shared/src/events.ts`, exported from `@katalog/shared`, `providedIn: 'root'`. It is
a service like `Session` and `ApiClient`, not a kit component.

```ts
export type LiveEvent = { type: string; attempt?: string; submission?: string; kata?: string;
                          version?: string; workspace?: string; user?: string };

@Injectable({ providedIn: 'root' })
export class Events {
  /** True after 10 s without an open stream while one is wanted; drives the "Reconnecting…" hint. */
  readonly reconnecting: Signal<boolean>;
  /** Subscribe for the lifetime of the calling injection context (or `opts.destroyRef`). */
  on(types: readonly string[], match: (e: LiveEvent) => boolean, refetch: () => unknown,
     opts?: { destroyRef?: DestroyRef }): () => void;
}
```

- **Eager for a signed-in user** (decided by the coordinator when implementation started, replacing
  the lazy opening the change was written with): the stream opens as soon as `Session.me()` is a
  user, at app start, whether or not a page has subscribed yet; it closes when `me` becomes `null`
  and opens again after the next sign-in. Anonymous visitors never open one. The service is
  instantiated at app start by `kt-shell` (both apps render every page inside it, and the shell reads
  `reconnecting()` for its hint), so no page has to remember to start it. Why: with a lazy stream
  the first page of a tab fetched its data *before* the stream existed (the stream only opened when
  that page subscribed), so an event committed between that read and the stream's first `hello` was
  lost until the next event or reconnect. Opened eagerly, the stream is connecting while the session
  request is still in flight and is usually open before the routed page loads anything. The first
  `hello` still runs nothing: pages that loaded before it simply have nothing to catch up on, and
  those that load after it are current anyway. Worked example: Bob opens
  `https://www.katalog.acmealias.org/katas` (the catalogue, not a live page); `GET /api/v1/me`
  answers his user, the stream opens and says `hello`. He clicks through to `/dashboard`, which
  subscribes on the already open stream and then fetches its sections: nothing can fall between
  them.
  Rejected: **lazy opening** (stream only while at least one page subscribes). It saves one idle
  connection per signed-in tab on non-live pages, and costs the first-load gap above plus the
  rule "every page must subscribe before it fetches", which is easy to break. Also rejected:
  **refetching everything on the first `hello`** to close the gap: it doubles every first page load.
- **Matching**: an event runs a subscription when its type is listed and `match` returns true.
  A `hello` after the first one the service has seen runs every subscription regardless of `match`.
- **Coalescing**: per subscription, the first matching event starts a 300 ms window; later events in
  the window are absorbed; at its end `refetch` runs once. An event that arrives while that refetch is
  still running schedules one more run after it (the refetch may have read just before the change
  committed). Submit followed by an AI review is two events and one refetch.
- **Hidden tabs** keep the stream (follow mode needs it later, and reconnecting on every tab switch
  would cost more than it saves) but defer refetches: a run that falls due while
  `document.visibilityState` is `hidden` is remembered and runs once on the next `visibilitychange`
  to visible. Settled: "keep the stream, defer refetches until visible."
- **`session.ended`**: the service closes the stream and calls `Session.load()`, which sets `me` to
  `null` on the resulting 401; pages switch to their signed-out state under the existing
  "Signed-in routes" requirement, keeping entered form data.
- **Reconnect**: `EventSource` retries by itself only after network errors (`readyState`
  `CONNECTING`). An HTTP error (`401`, `429`, `502` while the api restarts) closes it for good
  (`readyState` `CLOSED`). On `CLOSED` the service first calls `Session.load()`: signed out → stop,
  no hint. Otherwise it reconnects with backoff: 1 s, doubling to 60 s, ±20 % jitter, reset by the
  next `hello`.
- **Hint**: when a wanted stream has not been open for 10 seconds, `reconnecting()` turns true and
  `kt-shell` shows the kit's `kt-connection-hint` in its top bar: an icon and "Reconnecting…", muted,
  `role="status"` so screen readers announce it once and nothing else. It disappears with the next
  `hello`. Short blips (a deploy, a laptop waking) never show it.
- **Testability**: the service creates streams through an injection token
  `EVENT_SOURCE = new InjectionToken<(url: string) => EventSourceLike>` defaulting to
  `url => new EventSource(url)`. Unit tests provide a fake that the test drives (`open`, `emit`,
  `error`), together with Vitest fake timers for the 300 ms window and the backoff.

- **Decided during implementation**: the default `EVENT_SOURCE` returns `null` where the runtime has
  no `EventSource` (jsdom in unit tests that render `kt-shell` signed in without a fake), and the
  service then simply has no stream and no hint. Only a `Promise` returned by `refetch` is awaited for
  the "event during a running refetch" rule; pages refetch through `ApiClient`, which returns
  Promises. Specs that render the shell signed in and care about the stream provide a fake
  `EVENT_SOURCE`.

Rejected: **refetching only the changed row** (patching one list entry from the event). It would need
state in the event (Decision 1) or a per-row endpoint for every list; refetching the section is
simpler and lists are small (dashboards cap at 50 rows).

### 10. Live pages: what refetches, and how quietly

| Page | Subscribes to | Refetches |
|---|---|---|
| `/dashboard`, open and completed attempts | `attempt.updated`, `submission.created`, `review.posted` | the two attempt sections |
| `/dashboard`, my katas | `kata.version.published`; attempt types whose `kata` is one of the listed katas | the katas section and its counts |
| `/dashboard`, workspaces | `workspace.updated` | the workspaces section |
| `/attempts` | the three attempt types | the list with the current filter |
| `/attempts/:id` | the three attempt types, `attempt` equal to the page's id | the attempt |
| `/katas/mine` | `kata.version.published`; attempt types for a listed kata | the list (on `kata.version.published`), that kata's counts (on attempt types) |
| `/workspaces` | `workspace.updated` | the list |
| `/workspaces/:id` | `workspace.updated`, `workspace` equal to the page's id | the workspace |
| admin pending badge (`PendingCount`) | `admin.users.changed` | the count |
| admin `/approvals`, `/users` | `admin.users.changed` | the list |

The dashboard's attempt sections refetch on any attempt event, including those Alice receives as a
kata writer about Bob's attempts: the event does not say whose attempt it is, and one extra request
for an author is cheaper than another data field.

Rules every live page follows (new requirement "Live updates" in `web-app`; the admin pages under
"User administration pages"):

- **No flicker**: a live refetch keeps the current content on screen and shows no loading state; the
  page swaps the data when the answer arrives. Each page gets a `refresh()` beside its existing
  `load()` for this.
- **A failed live refetch keeps the shown data** and shows no error: it was not something the user
  asked for, and the next event or `hello` tries again.
- **Entered input survives**: a refetch never discards what the user typed (Alice's half-written human
  review on the attempt page; the workspace page's regenerate choices). Lists render with `track` by
  id, so the review form of submission 1 stays the same component instance when the list is replaced.
- **Paged lists** (`/katas/mine`, admin `/users`, which load further pages on request) re-request
  from the start with a `limit` covering the rows already shown (capped at the api's maximum of 100),
  so a refetch neither collapses what the user expanded nor skips rows.
- Outcome messages a page shows after the user's own action (regenerate's "already up to date")
  stay until the user navigates; the tab's own `workspace.updated` refetches the data under them.

### 11. Testing

- **Hub tests against the real `postgres-test`** (`KATALOG_TEST_DATABASE_URL`, `dbtest.New`): `NOTIFY`
  only works on a real server. Cases: publish in a committed transaction reaches a subscriber; a
  rolled-back one does not; two `Hub`s on the same database both deliver (two processes); a recipient
  list larger than one payload arrives complete; a full subscription buffer yields `Resync`, not a
  blocked listener; killing the listener connection (`pg_terminate_backend`) yields `Resync` on
  every subscription after reconnect.
- **Channel sharing in tests**: `dbtest` isolates tests by schema, but `LISTEN`/`NOTIFY` channels are
  per database, so parallel tests share `katalog_events`. They do not interfere because every test
  creates fresh users with random uuids and a hub only delivers to subscribed recipients; a test
  asserts on its own users' deliveries only.
- **Stream handler tests** with `httptest.Server` and a fake `Sessions`: headers, `retry` and
  `hello` first, `: ping` (heartbeat interval injectable), `session.ended` on a dead session, 401
  anonymous, 403 bearer (through the real `oauth` middleware in the existing route test), 429 for the
  17th stream, handler returns on `Hub.Shutdown`.
- **Emitter tests** in each service's existing test files: after the action, a subscription of the
  expected recipients received the expected type and data; others did not.
- **Frontend**: `events.spec.ts` with the fake `EventSource` (first `hello` runs nothing, second runs
  all; coalescing; hidden tab deferral; `CLOSED` → `Session.load()` → backoff; hint after 10 s;
  `session.ended`); one spec per live page that a matching event leads to a refetch without a loading
  state and a non-matching one does not.

### 12. Development stack and docs

- Nothing to add to `development/docker-compose.yml`: `/api` already goes to the `api` container on
  both `www.` and `admin.` hosts. Verify that Traefik passes the stream unbuffered:
  `curl -N --cookie 'katalog_session=…' https://www.katalog.acmealias.org/api/v1/events` shows
  `hello` at once and `: ping` every 25 s.
- `docs/development.md` gains a section "Live events": how to watch the stream with that command (the
  cookie value from the browser's developer tools), how to trigger an event (`katalog submit`,
  or `psql -c "NOTIFY katalog_events, '…'"` on the dev database), and a note for self-hosters: turn
  off response buffering for `/api/v1/events` (nginx honours the `X-Accel-Buffering: no` header the
  api sends; other proxies need configuration), keep idle timeouts above 30 s, add no compression for
  `text/event-stream`, and count one extra database connection per api process.

### 13. Code layout

```
backend/internal/events/
  events.go         Event, Publish (chunking), channel name, Resync
  hub.go            Hub: Run (LISTEN loop, reconnect, resync), Subscribe, Shutdown, buffers
  stream.go         Handler(hub, sessions): GET /api/v1/events; Sessions interface; limits; heartbeat
  *_test.go
backend/internal/identity/
  session.go        + Current(r), Alive(ctx, id) (the Sessions implementation), ActiveAdminIDs
  auth.go, admin.go, me.go, oidc.go   + Publish calls
backend/internal/attempts/  start.go, submit.go, review.go, events.go (publish wrapper, push observer)
backend/internal/katas/sync.go        + Writers(ctx, tx, repo), Ref(ctx, tx, repo): the kata writers and
                                        "<owner>/<name>"; here rather than in attempts because attempts
                                        imports katas and both need them (decided during implementation)
backend/internal/workspaces/service.go
backend/internal/oauth/bearer.go      + "/api/v1/events" in sessionOnly
backend/internal/server/server.go     + Options.OnShutdown
backend/cmd/api/main.go               hub wiring: NewHub, go hub.Run(runCtx), mount, OnShutdown
frontend/projects/shared/src/events.ts (+ spec), index.ts export
frontend/projects/shared/src/kit/shell/connection-hint.ts, shell.ts/html
frontend/projects/www/src/app/pages/{dashboard,attempts,attempt,my-katas,workspaces,workspace,kit}/
frontend/projects/admin/src/app/shell/pending-count.ts, pages/{approvals,users}/
docs/development.md
```

## Risks / Trade-offs

- **One idle stream per signed-in tab**, also on pages that show nothing live (the catalogue, account
  pages), because the stream opens eagerly (Decision 9). It costs one hub subscription and one ping
  every 25 s per tab, bounded by the per-user limit of Decision 8. Accepted in exchange for closing
  the first-page-load gap a lazy stream had (an event committed between a page's first read and the
  stream's first `hello` was missed). A residual gap remains only when a page's very first load
  overtakes the stream's connection on a cold start; it is tens of milliseconds and the next event or
  reconnect corrects it.
- **One extra database connection per api process**, held forever. Negligible against GORM's pool,
  but self-hosters counting `max_connections` should know (documented).
- **Notifications are lost while a listener reconnects**; the resync turns that into one refetch per
  live section. A flapping database connection means repeated refetches, not wrong data.
- **Per-process stream limit** allows 16 × number of processes streams per user. Accepted: the
  limit stops runaway loops; a determined user can only exhaust their own share of one process.
- **Kata writers of popular katas** receive an invalidation per attempt event at their katas. Each
  costs at most one coalesced refetch of counts, only while their pages are open.
- **Kit and catalogue are being changed concurrently** (`search-autocomplete` adds `kt-combobox` and
  edits `/_kit`). This change touches `kit/shell/` and the `/_kit` page only additively; its frontend
  tasks build on whatever the kit is when they run.

## Migration Plan

No schema migration and no configuration. Deploy the api; existing tabs keep working without a
stream until reloaded (the old bundle has no `Events` service); new bundles open streams. Rollback:
deploy the previous api; `GET /api/v1/events` then answers `404`, the `Events` service closes and
retries with backoff (up to once a minute) and shows "Reconnecting…", pages work as before without
live refresh.

## Open Questions

None. The shaping proposal's open questions for this change (bearer tokens on the stream, replay or
refetch, limits and heartbeat, kata owners receiving attempt events, hidden tabs) were settled on
2026-11-26 and are applied above.
