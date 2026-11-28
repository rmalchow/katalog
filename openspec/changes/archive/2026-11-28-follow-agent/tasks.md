Read `design.md` first. No testing in this run: build only (`go build ./... && go vet ./...`, `ng build www`,
`ng build admin`) and `npx openspec validate --strict`; write the tests below, they run in the consolidated pass.
Do not touch the owner's staged files (`backend/internal/cli/{cmd_auth.go,oauth.go,oauth_test.go,fakeas_test.go}`,
`backend/internal/workspaces/core/files/AGENTS.md.tmpl`, `docs/development.md`).

## 1. Presence and following streams (api)

- [x] 1.1 Migration `backend/migrations/00019_follow_streams.sql`: table `follow_streams` (Decision 2)
- [x] 1.2 `events.Presence` interface and `events.DBPresence` (open with housekeeping, touch, close, `Following(ctx, user)`)
- [x] 1.3 `events.Handler`: `follow=1`, `hello` with `follow`, presence open/touch/close, `navigate` only on following streams
- [x] 1.4 Tests in `backend/internal/events/stream_test.go` (follow flag, navigate filtering, presence calls)

## 2. Navigate endpoint (api)

- [x] 2.1 Package `backend/internal/navigate`: request parsing, targets → path/label with checks (Decision 3)
- [x] 2.2 Rate limit 10/min per user per process (Decision 5), presence count, publish `navigate` when tabs > 0 (Decision 4)
- [x] 2.3 Mount `POST /api/v1/navigate` in `backend/cmd/api/main.go`; stream handler gets the presence
- [x] 2.4 Tests `backend/internal/navigate/navigate_test.go`

## 3. MCP

- [x] 3.1 `show_in_browser` tool with the "No browser tab follows you" note (Decision 7)
- [x] 3.2 `create_questionnaire` `show` (default true), navigate after creation, `shown`/`tabs` in the result
- [x] 3.3 Tests in `backend/internal/mcpserver/tools_test.go` (tool list of sixteen, show/no-show)

## 4. CLI

- [x] 4.1 `backend/internal/cli/cmd_open.go`: `katalog open [target] [ref]`, `--tab`, `--print` (Decision 8)
- [x] 4.2 `questionnaire create`: navigate first, browser only when not shown
- [x] 4.3 Tests `backend/internal/cli/open_test.go` and a case in `questionnaire_test.go`

## 5. www and shared

- [x] 5.1 `Events`: `follow`, `setFollow`, `onNavigate` (Decision 6); spec cases
- [x] 5.2 `UnsavedInput` registry (shared); registrations in review form, request message, kata settings, settings sections, workspace-new
- [x] 5.3 Kit `<kt-follow-pill>` (Decision 9), shown on `/_kit`
- [x] 5.4 `FollowAgent` service, `<kt-follow-notice>`, user-menu item, pill in the top bar (`App`)
- [x] 5.5 Vitest specs for `FollowAgent`, `UnsavedInput`, `FollowPill`, `Events` follow; e2e `e2e/follow-agent.spec.ts`

## 6. Workspace guidance

- [x] 6.1 Skills `katalog-start`, `katalog-resume`, `katalog-review`, `katalog-ask` (Decision 10)
- [x] 6.2 Suggested `AGENTS.md` paragraph handed to the owner (not edited here)
- [x] 6.3 Render test case for the skills naming `katalog open` and `show_in_browser`

## 7. Close

- [x] 7.1 Builds green; `npx openspec validate --strict`
- [x] 7.2 Archive the change; archive `docs/proposals/live-sessions/` and update `docs/proposals/index.html`
