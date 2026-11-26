All paths are relative to the repository root. Read `design.md` first: invalidations (Decision 1),
the endpoint and its authentication (2), the wire format (3), event types, triggers and recipients
(4), `LISTEN`/`NOTIFY` and `Publish` (5), the hub and its reuse (6), refetch instead of replay (7),
heartbeat, session check, limits, shutdown and write deadlines (8), the browser `Events` service (9),
the live pages and their refetch rules (10), tests (11), dev stack and docs (12) and the file layout
(13). Each group ends green: `development/dev check` and `development/dev test`, and from group 6 on
also `development/dev ui-check`. **No new dependencies, no migration** (`github.com/jackc/pgx/v5` is
already a direct dependency; nothing is added to `frontend/package.json`).

**The frontend groups (6–9) build on the shared kit as it is when they run.** The change
`search-autocomplete` is being implemented concurrently and edits `frontend/projects/shared/src/kit/`
(`kt-combobox`), `models.ts`, the catalogue page and the `/_kit` page
(`frontend/projects/www/src/app/pages/kit/`). Start the frontend groups only once that change's
frontend work has landed (or rebase onto it), use its kit components where they fit, and keep the
edits to `kit.html`/`kit.ts` and `models.ts` additive.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 events: Publish and the hub (opus)
         2 identity session helpers, oauth session-only path, server shutdown hook (sonnet)
wave 2:  3 events: stream handler and api wiring (opus; needs 1, 2)
         4 emitters: attempts and katas (sonnet; needs 1, 2)
         5 emitters: identity and workspaces (sonnet; needs 1, 2)
wave 3 (after search-autocomplete's frontend work has landed):
         6 shared Events service, connection hint, shell, /_kit (opus; needs 3 for the stack check)
         10 docs and Traefik check (sonnet; needs 3)
wave 4:  7 www: attempt page, attempts, dashboard (sonnet; needs 4, 5, 6)
         8 www: own katas, workspaces, workspace page (sonnet; needs 4, 5, 6)
         9 admin: pending count, approvals, users (sonnet; needs 5, 6)
wave 5: 11 verification on the stack (sonnet; needs all)
```

## 1. Events: `Publish` and the hub (opus) — `backend/internal/events/{events.go,hub.go,events_test.go,hub_test.go}`

- [x] 1.1 `events.go`: package doc (invalidations, ids only, recipients never on the wire); `const Channel = "katalog_events"`; `Event{Type, Users, Data}`; `Resync` delivery type; `Publish(ctx, db *gorm.DB, e Event) error` running `SELECT pg_notify(?, ?)` with `{"type","users","data"}` JSON, de-duplicating `Users`, splitting the recipients so each payload stays under 7500 bytes (design.md Decision 5); no-op for an empty recipient list
- [x] 1.2 `hub.go`: `NewHub(databaseURL, log)`, `Run(ctx)` with a dedicated `pgx.Connect` connection, `LISTEN katalog_events`, `WaitForNotification` loop, reconnect with backoff 1 s doubling to 30 s (warning logged per failure), `Resync` to every subscription after a reconnect; malformed payloads logged and skipped
- [x] 1.3 `hub.go`: `Subscribe(user) *Sub` (`C`, `Done`, `Close`), buffer of 64, never blocking the listener: on a full buffer drop the delivery and mark a pending `Resync` delivered once there is room; `Shutdown()` closes every subscription's `Done` and refuses new ones; safe for concurrent use (`go test -race`)
- [x] 1.4 `hub_test.go` against `postgres-test` (`dbtest.New`, design.md Decision 11): committed publish delivered with the browser data; rolled-back publish not delivered; two hubs both deliver; a recipient list needing two payloads arrives complete; non-recipients get nothing; full buffer → `Resync`; `pg_terminate_backend` of the listener → `Resync` on every subscription after reconnect; `Shutdown` closes `Done`. Assert only on the test's own random user ids (shared channel)

## 2. Identity session helpers, oauth session-only path, server shutdown hook (sonnet) — `backend/internal/identity/{session.go,session_test.go}`, `backend/internal/oauth/{bearer.go,bearer_test.go}`, `backend/internal/server/{server.go,server_test.go}`

- [x] 2.1 `identity/session.go`: `(*Service).Current(r) (user, session uuid.UUID, ok bool)` (session-authenticated requests only; false for bearer via `identity.WithUser`, which carries no session id); `(*Service).Alive(ctx, session) (bool, error)`: session exists, `expires_at > now()`, user active; **does not** slide the expiry; `ActiveAdminIDs(ctx, tx *gorm.DB) ([]uuid.UUID, error)`
- [x] 2.2 `identity/session_test.go`: `Alive` true for a live session and unchanged `expires_at`; false after sign-out, expiry, disabling
- [x] 2.3 `oauth/bearer.go`: `/api/v1/events` in `sessionOnly`; `bearer_test.go`: scenario "Token cannot subscribe to events"
- [x] 2.4 `server/server.go`: `Options.OnShutdown func()`, registered with `srv.RegisterOnShutdown` when set; `server_test.go`: a handler that blocks until `OnShutdown` runs lets the drain finish well under the grace period

## 3. Events: stream handler and api wiring (opus) — `backend/internal/events/{stream.go,stream_test.go}`, `backend/cmd/api/main.go`

- [x] 3.1 `stream.go`: `Sessions` interface (design.md Decision 6); `Handler(hub, sessions, opts)` for `GET /api/v1/events`: 401 `unauthorized` without a session (anything bearer-authenticated was already refused by the oauth middleware); 429 `too_many_streams` above 16 streams per user in this process (counter released on return); headers and `retry: 5000` and `hello` `{"stream":"<uuid>"}` (Decision 3); clear the server write deadline and set 10 s per write, `Flush` after each record via `http.ResponseController`
- [x] 3.2 `stream.go`: loop over subscription deliveries, heartbeat ticker (25 s, injectable for tests) writing `: ping` after `Alive`, `session.ended` delivery triggering an immediate `Alive` check, dead session → `event: session.ended` / `data: {}` and return; `Resync` → `hello` with the same stream id; `Done` (shutdown) or request context end → return; event records `event: <type>` / `data: <data>` with no `id:`
- [x] 3.3 `stream_test.go` (`httptest.Server`, fake `Sessions`, real hub on `postgres-test`): every scenario of the `live-events` delta that the handler owns (opening, anonymous, 17th stream, ping, session check, `session.ended` for the dead session only, resync `hello`, shutdown ends the response)
- [x] 3.4 `cmd/api/main.go`: `hub := events.NewHub(cfg.DatabaseURL, slog.Default())`, `go hub.Run(runCtx)`, `api.Handle("GET /api/v1/events", events.Handler(hub, svc, …))`, `server.Options{…, OnShutdown: hub.Shutdown}`; pass the hub nowhere else (emitters only need `events.Publish`)

## 4. Emitters: attempts and katas (sonnet) — `backend/internal/attempts/{start.go,submit.go,review.go,events.go,*_test.go}`, `backend/internal/katas/{sync.go,sync_test.go}`

- [x] 4.1 `attempts/events.go`: recipients helper (learner plus kata writers: the kata repository's owner, or `identity.ActiveAdminIDs` for a platform kata) and `kata` as `<owner>/<name>`; a `repos.Policy.OnPushed` observer registered in `attempts.New` publishing `attempt.updated` for pushes to repositories of kind `attempt` (log on failure)
- [x] 4.2 `start.go`: `attempt.updated` after the attempts row insert (plain connection, log on failure); `submit.go`: `submission.created` inside the transaction; `review.go`: `review.posted` inside the transaction; no extra `attempt.updated` from either (design.md Decision 4)
- [x] 4.3 `katas/sync.go`: when `added > 0`, `kata.version.published` with `kata` and the new latest `version` to the kata's writers (log on failure)
- [x] 4.4 Tests in the existing files: each trigger delivers the expected type and data to learner and writer subscriptions and nothing to a third user; platform kata → admins; a failed submit (bad commit) publishes nothing

## 5. Emitters: identity and workspaces (sonnet) — `backend/internal/identity/{auth.go,admin.go,me.go,oidc.go,*_test.go}`, `backend/internal/workspaces/{service.go,service_test.go}`

- [x] 5.1 `admin.users.changed` (`user` id) to `ActiveAdminIDs`: sign-up that creates a user, OIDC provisioning, invitation (in their transactions); approve and reject (after the update, log on failure); `PatchUser` when something changed (in its transaction)
- [x] 5.2 `session.ended` to the user: `Logout` (when a session was deleted), `ChangePassword` (after deleting the other sessions), `ConfirmPasswordReset` and disabling in `PatchUser` (in their transactions)
- [x] 5.3 `workspaces/service.go`: `workspace.updated` to the owner after `Create` (log on failure) and inside `Regenerate`'s transaction, also when nothing changed
- [x] 5.4 Tests in the existing files: each trigger reaches the expected subscriptions; a non-admin gets no `admin.users.changed`; the password-change scenario (other session's stream ends, own continues) end-to-end with the stream handler

## 6. Shared `Events` service, connection hint, shell, `/_kit` (opus) — `frontend/projects/shared/src/{events.ts,events.spec.ts,index.ts}`, `frontend/projects/shared/src/kit/shell/{connection-hint.ts,shell.ts,shell.html,shell.spec.ts,index.ts}`, `frontend/projects/www/src/app/pages/kit/`

- [x] 6.1 `events.ts`: `LiveEvent`, `EVENT_SOURCE` token, `Events` per design.md Decision 9: eager open as soon as `Session.me()` is a user (no subscription needed; never for anonymous), close on `me` → `null`, `on(types, match, refetch, opts)` bound to the caller's `DestroyRef`, first `hello` runs nothing and later ones run all, 300 ms window per subscription with one follow-up run for events during a running refetch, hidden-tab deferral via `visibilitychange`, `session.ended` → close and `Session.load()`, `CLOSED` → `Session.load()` then backoff 1 s doubling to 60 s with ±20 % jitter reset on `hello`, `reconnecting` signal after 10 s; export from `index.ts`
- [x] 6.2 `events.spec.ts` with a fake `EventSource` and fake timers: every behaviour of 6.1, the web-app "Live updates" scenarios that are the service's (burst coalesced, reconnected, hidden tab, signed out elsewhere, api unavailable, stream opened when signed in without any subscription, no stream when anonymous)
- [x] 6.3 `kit/shell/connection-hint.ts`: `kt-connection-hint` (icon and "Reconnecting…", muted, `role="status"`), exported; `shell.html` shows it in the top bar while `Events.reconnecting()`; `shell.spec.ts`: hint shown and hidden with the signal; the shell instantiates `Events`, so a signed-in app opens its stream at start and an anonymous one does not
- [x] 6.4 `/_kit`: a section showing `kt-connection-hint` (additive edit of the then-current page); the page still makes no api request beyond the shell's (session and, when signed in, the event stream)

## 7. www: attempt page, attempts, dashboard (sonnet) — `frontend/projects/www/src/app/pages/{attempt,attempts,dashboard}/**`

- [x] 7.1 Each page gets a quiet `refresh()` beside `load()` (keeps data, no loading state, keeps data and shows no error on failure) and subscribes per design.md Decision 10: attempt page (three attempt types, `attempt` = id), `/attempts` (three types, current filter), dashboard (attempt sections; katas section on `kata.version.published` and attempt events at a listed kata; workspaces on `workspace.updated`)
- [x] 7.2 Attempt page: submissions rendered with `track` by id so an open review form keeps its input across a refresh
- [x] 7.3 Specs: the web-app delta's scenarios of these pages (review arrives live, author's draft kept, other attempt makes no request, attempt started by the agent, counts follow attempts, status changes live) using a fake `Events` or the fake `EventSource`

## 8. www: own katas, workspaces, workspace page (sonnet) — `frontend/projects/www/src/app/pages/{my-katas,workspaces,workspace}/**`

- [x] 8.1 `/katas/mine`: refresh on `kata.version.published` re-requesting from the start with a `limit` covering the shown rows (≤ 100); counts of one kata on attempt events at it
- [x] 8.2 `/workspaces` on `workspace.updated`; `/workspaces/:id` on `workspace.updated` for its id, keeping regenerate choices and the outcome message
- [x] 8.3 Specs: draft published live, regenerated by the agent, loaded-on-request rows kept

## 9. Admin: pending count, approvals, users (sonnet) — `frontend/projects/admin/src/app/shell/pending-count.ts`, `frontend/projects/admin/src/app/pages/{approvals,users}/**`

- [x] 9.1 `PendingCount` subscribes to `admin.users.changed` for the app's lifetime (root `DestroyRef`), quiet refresh
- [x] 9.2 `/approvals` and `/users` refresh on `admin.users.changed`; `/users` keeps `q`, `status` and the rows loaded on request (limit covering the shown rows, ≤ 100)
- [x] 9.3 Specs: sign-up arrives live (list and badge), another admin decides

## 10. Docs and Traefik check (sonnet) — `docs/development.md`, `development/docker-compose.yml` (only if the check fails)

- [x] 10.1 On the stack: `curl -N --cookie 'katalog_session=…' https://www.katalog.acmealias.org/api/v1/events` shows `hello` at once and `: ping` every 25 s through Traefik, also on `admin.`; confirm no compress or buffering middleware on the api routers
- [x] 10.2 `docs/development.md`: section "Live events" per design.md Decision 12 (watching the stream, triggering an event, the self-host proxy notes, one extra database connection per api process)

## 11. Verification on the stack (sonnet) — no new files except fixes

- [ ] 11.1 (open for the owner: browser check) `development/dev up`; two browser tabs as `alice@example.com` (attempt page and dashboard) and the CLI as the same user: `katalog start`, `git push`, `katalog submit`, `katalog review post`: both tabs update without reload; `/katas/mine` of the kata's owner updates its counts
- [ ] 11.2 (open for the owner: browser check) Admin app open on `/approvals`; sign up a new user in another browser profile: the list and badge update; approve in a second admin tab: the first updates
- [x] 11.3 Sign out in one tab: the other tab switches to signed out; `docker compose restart api` with tabs open: streams end at once, tabs reconnect, "Reconnecting…" only if the api takes over 10 s
- [x] 11.4 `development/dev check`, `development/dev test` and `development/dev ui-check` green; `npx openspec validate live-events --strict`
