## Why

A learner works in two places at once: the terminal, where their agent (Claude Code through the
Katalog MCP server, or the `katalog` CLI) starts attempts, pushes, submits and posts AI reviews; and
the browser (`https://www.katalog.acmealias.org`), where they look at the result. Today the browser
learns what happened only when the learner reloads. A typical half hour:

```
terminal (Bob's agent)                          browser (Bob, /attempts/0b6f2c1e-…)
  git push                                        "last activity 12 min ago"         ← stale
  submit_attempt d4e5f6…                          no submission listed                ← stale
  post_review needs_work, 2 of 3                  "in progress", "0 of 3"             ← stale
                                                  F5 → submission 1, review, "2 of 3"
```

The same happens to Alice, the kata's author, whose `/katas/mine` shows "12 started · 5 passed"
until she reloads, and to an admin whose "Approvals 3" badge in `https://admin.katalog.acmealias.org`
does not move when a fourth person signs up.

This change makes those pages **live**: when something they show changes, they refetch on their own,
within a second, without a reload and without flicker. It is the first of three changes split out of
the shaping proposal `docs/proposals/live-sessions/` (see its `changes.html`): **live-events** →
`questionnaires` → `follow-agent`. The two later changes reuse what this one builds: the
questionnaires change wakes a waiting agent ("long-poll", an HTTP request the server deliberately
holds open until an answer exists) through the same cross-process event hub, and follow-agent sends a
`navigate` event over the same stream.

## What Changes

- **An event stream per browser tab** (new capability `live-events`):
  `GET /api/v1/events` answers with **Server-Sent Events** (SSE: a normal HTTP response of type
  `text/event-stream` that the server keeps open and writes small text records into whenever
  something happens; the browser's built-in `EventSource` reads it). Only a **browser session**
  (the `katalog_session` cookie) may open it; bearer tokens get `403 session_required`. Every
  (re)connect starts with an `event: hello`; a comment line `: ping` every 25 seconds keeps proxies
  from closing the idle connection and re-checks the session; at most 16 streams per user per api
  process (`429 too_many_streams`).
- **Events are invalidations, not state**: `event: review.posted` with
  `data: {"attempt":"0b6f2c1e-…","submission":"e2a1…","kata":"alice/go-worker-pool"}` means "this
  changed, refetch it if you show it". The page then calls the REST endpoint it already uses. First set
  of types: `attempt.updated`, `submission.created`, `review.posted`, `kata.version.published`,
  `workspace.updated`, `admin.users.changed`, `session.ended`, plus `hello`.
- **Cross-process delivery through PostgreSQL `LISTEN`/`NOTIFY`**: every api process keeps one extra,
  dedicated database connection that has run `LISTEN katalog_events`; services publish with
  `pg_notify('katalog_events', …)` inside the transaction that wrote the change, so an event is
  delivered only once the change is committed and a rolled-back write never produces one. A new
  package `backend/internal/events` holds the publisher, the per-process **hub** (user id → open
  subscriptions) and the stream handler; the hub's subscription API is what `questionnaires` and
  `follow-agent` reuse.
- **Emitters** in `attempts` (start, push to an attempt repository, submit, review), `katas`
  (indexing publishes a version), `workspaces` (create, regenerate) and `identity` (sign-up, invite,
  approve, reject, role or status change; sign-out, password change and reset, disabling).
- **Graceful shutdown**: `server.Run` (`backend/internal/server/server.go`) ends open streams when the
  process drains, so `http.Server.Shutdown` is not held up for its whole grace period by connections
  that never finish on their own; browsers reconnect to another process.
- **Frontend**: a shared `Events` service in `frontend/projects/shared/src/events.ts` (next to
  `Session` and `ApiClient`) that opens the stream as soon as a user is signed in (eagerly, at app start, so a page's
  first load never precedes it; never for anonymous visitors), lets pages subscribe by event type and
  resource for their lifetime, coalesces bursts (one refetch per 300 ms per subscription), defers
  refetches in hidden tabs, refetches everything after a reconnect, and reconnects itself with
  backoff, showing a quiet "Reconnecting…" hint (a new kit piece, `kt-connection-hint`) in the top bar
  after 10 seconds without a stream.
- **Live pages**: www `/dashboard`, `/attempts`, `/attempts/:id`, `/katas/mine`, `/workspaces`,
  `/workspaces/:id`; admin's pending-users badge, `/approvals` and `/users`.
- **Docs and checks**: `docs/development.md` explains how to watch the stream with `curl -N` and
  what a self-hoster's reverse proxy needs (no buffering, idle timeout above 30 s); the Traefik setup
  of the development stack is verified to pass `text/event-stream` through unbuffered.
- No migration, no new table, no new binary, no new compose service, no new dependency (`pgx`, already
  in `backend/go.mod` under GORM, provides `LISTEN` and `WaitForNotification`).

## Capabilities

### New Capabilities

- `live-events`: the event stream endpoint, its authentication, event types and recipients,
  cross-process delivery, reconnect semantics (refetch, no replay), heartbeat and session re-check,
  limits, and shutdown behaviour.

### Modified Capabilities

- `web-app`: new requirement "Live updates" (the shared service, coalescing, hidden tabs, reconnect
  and its hint); Dashboard, Attempts page, Attempt page, Own katas page and Workspace pages refresh
  on events.
- `admin-app`: User administration pages keep the pending count, the approvals page and the user
  list current on `admin.users.changed`.
- `oauth`: Bearer scope and session-only endpoints: the event stream is session-only.

## Impact

- Backend: new `backend/internal/events/` (publisher, hub, stream handler, tests against the real
  `postgres-test`); emit calls in `backend/internal/attempts/`, `katas/sync.go`, `workspaces/service.go`,
  `identity/` (auth, admin, me, oidc); two small exported helpers in `identity` (current session and
  a non-sliding session check, active admin ids); `oauth/bearer.go` gains `/api/v1/events` in its
  session-only list; `server.Run` gains an on-shutdown hook; `cmd/api/main.go` wires the hub.
- Frontend: `frontend/projects/shared/src/events.ts` (+ spec with a fake `EventSource`), the kit's
  `kt-connection-hint` and its place in `kt-shell`, the six www pages and three admin places above,
  `/_kit`.
- Database: one more long-lived connection per api process; no schema change.
- Out of the repository: nothing for the hosted instance. Self-hosters behind their own nginx (or
  similar) need response buffering off for `/api/v1/events` (the api already sends
  `X-Accel-Buffering: no`, which nginx honours) and an idle timeout above 30 seconds; documented.
- MCP server, CLI, git server: unchanged. Their writes go through the api and therefore emit events.
