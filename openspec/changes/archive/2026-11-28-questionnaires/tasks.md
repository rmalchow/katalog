All paths are relative to the repository root. Read `design.md` first: "Rework 2026-11-28" (what
changed against the first draft and why), then what a questionnaire is and its JSON (Decision 1),
question types, answers and limits (2), the tables (3), lifecycle, expiry and the sweep (4), who may do
what, the client label and when answers reach a token (5), drafts (6), the long-poll on the hub (7),
events (8), retention and deleting (9), MCP tools and the per-call timeout (10), the CLI (11), the
workspace skills (12), the elicitation check (13, nothing to build), links (14), the page and the kit
(15), toast, inbox, profile tab and attempt page (16), safety (17), tests (18), the file layout (19)
and the inbox notification (20).

Each group ends green: `development/dev check` and `development/dev test` (Go against the real
`postgres-test`), and for frontend groups also `development/dev ui-check` (build and Vitest). **No new
dependency** (`go.yaml.in/yaml/v3` and `github.com/jackc/pgx/v5` are already in `backend/go.mod`;
nothing is added to `frontend/package.json`). **One migration**: `backend/migrations/00018_questionnaires.sql`;
check before starting that `00017_user_show_activity.sql` is still the last one and renumber if
another change took `00018`.

**Files not to touch** (owner-staged or out of scope): `backend/internal/workspaces/core/files/AGENTS.md.tmpl`,
`backend/internal/cli/{cli.go,api.go,cmd_auth.go,oauth.go,oauth_test.go,fakeas_test.go}`,
`docs/development.md`. Many other files carry unstaged work of the owner's (`git status`), among them
`backend/cmd/api/main.go`, `backend/internal/mcpserver/tools.go`, `backend/internal/cli/fakeapi_test.go`,
`backend/internal/workspaces/render_test.go`, the skills `katalog-review` and `katalog-create-kata`,
`frontend/projects/shared/src/{events.ts,models.ts}`, `frontend/projects/www/src/app/{app.ts,app.routes.ts}`,
`pages/profile/profile.ts` and `pages/attempt/`: edit those additively (new lines, new blocks), never
reformat or revert what is there. Do not stage or commit; the owner reviews the diff.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 migration, model, validation (opus)
         2 notifications: Resolve, DeleteKey (sonnet)
         3 oauth: session-only patterns, client label, WithCredential (sonnet)
         4 kit: stepper, choice group, scale, toast action, /_kit (opus)
         5 workspace skills: katalog-ask and five routing lines (sonnet)
wave 2:  6 service, links, handlers, events, inbox notification (opus; needs 1, 2, 3)
         7 MCP tools and per-call timeout (sonnet; fake api, contract from design.md)
         8 www: the questionnaire page /q/:id, models, route (opus; needs 4)
wave 3:  9 long-poll, sweep, api wiring (opus; needs 6)
        10 www: toast service, profile tab, attempt page (sonnet; needs 4, 8)
wave 4: 11 CLI questionnaire commands (sonnet; needs 9 for the real-api test)
        12 e2e specs (sonnet; needs 9, 10; stack up)
wave 5: 13 verification on the stack, agent path, hand-over (sonnet; needs all)
```

## 1. Migration, model, validation (opus) — `backend/migrations/00018_questionnaires.sql`, `backend/internal/questionnaires/{models.go,validate.go,validate_test.go}`

- [x] 1.1 `00018_questionnaires.sql` exactly as design.md Decision 3 (both tables, constraints, four indexes, `Down`), with a header comment naming the package; `kata_id` references `katas (id)` as there
- [x] 1.2 `models.go`: package doc (agent-written forms, owner-only, answers withheld from tokens until submitted, Katalog judges nothing); GORM models `Questionnaire`, `Answer`; status constants; `Question`/`Option` structs with every field of Decision 2 and JSON tags as the api spells them
- [x] 1.3 `validate.go`: `ParseCreate(body) (normalised, error)` with every rule and default of Decisions 1–2 (`expiresIn` `^\d+[mhd]$` within 5 m–7 d, ids, lengths, per-type fields, fields of another type refused, unknown fields such as `correct` refused, 30 questions, 20 options, at most one of `attempt`/`kata`); errors name the place (`questions[2].options: at most 20 options`); `CheckDraft(q, value)` (shape and upper bounds; `null`, `""`, `[]` → clear); `CheckComplete(questions, answers)` (required, `min`)
- [x] 1.4 `validate_test.go`: a table covering every rule and default, both answer checks, and the scenarios of the `questionnaires` delta that are pure validation ("Expiry out of range", "Scale with too many steps", "Field of another type", "Correct answer field", "Thirty-one questions", "Unknown option", "Partial multiple choice saved" at the check level)

## 2. Notifications: `Resolve`, `DeleteKey` (sonnet) — `backend/internal/notifications/{notify.go,notify_test.go}`

- [x] 2.1 `Resolve(ctx, tx, user, key, data)`: the `UPDATE … RETURNING id` of design.md Decision 20 (read, `data || ?`, pending email → `none`), then `notification.read` `{"notification": id}` when a row came back; no row is not an error
- [x] 2.2 `DeleteKey(ctx, tx, user, key)`: deletes that user's row with the key; no event
- [x] 2.3 Tests on `postgres-test` with a test-registered type: resolve marks read, merges data, drops a pending email (the sender then sends nothing), publishes once; resolve of a missing key is a no-op; delete removes only that user's row; both roll back with the transaction

## 3. OAuth: session-only patterns, client label, `WithCredential` (sonnet) — `backend/internal/oauth/{bearer.go,bearer_test.go}`

- [x] 3.1 `sessionOnly(method, p string)`: the existing prefix list plus the four method+path patterns of design.md Decision 5 (`PUT /api/v1/questionnaires/{id}/answers/{q}`, `POST …/{id}/submit`, `POST …/{id}/decline`, `DELETE /api/v1/questionnaires/{id}`), matched with a private `http.ServeMux` used only for matching; the call site in `Authenticate` passes `r.Method`
- [x] 3.2 `Credential.ClientName`: `Verify` selects `c.name` in its existing join; `ClientLabel(ctx) *string` (client name for `oauth`, `token "<name>"` for `pat`, nil without a credential; cut to 100 characters on a rune boundary); `WithCredential(ctx, c)` exported and used by `Authenticate`
- [x] 3.3 `bearer_test.go`: the two `oauth` delta scenarios ("Token cannot answer for the user" for `PUT …/answers/…` and `POST …/submit`, also `decline` and `DELETE`; "Token may cancel" reaches the next handler, as do `GET /api/v1/questionnaires/{id}` and `GET …/result`), the existing scenarios unchanged; `ClientLabel` for an OAuth client (`Claude Code`), the seeded `katalog-cli` (`Katalog CLI`), a PAT (`token "laptop"`) and no credential

## 4. Kit: stepper, choice group, scale, toast action, `/_kit` (opus) — `frontend/projects/shared/src/kit/data/{stepper.ts,choice-group.ts,scale.ts,stepper.spec.ts,choice-group.spec.ts,scale.spec.ts,index.ts}`, `frontend/projects/shared/src/kit/shell/{toasts.ts,toasts.spec.ts}`, `frontend/projects/www/src/app/pages/kit/**`

- [x] 4.1 `kt-stepper` per design.md Decision 15 (`nav`, ordered steps with done/required/current, `aria-current="step"`, output `select`; at narrow width a "Question 3 of 4" button opening the list as a menu, reusing `kit/shell/menu.ts`)
- [x] 4.2 `kt-choice-group` (`fieldset`/`legend`, native radios or checkboxes, `max` disables further boxes with a hint "choose up to 2", optional "Other" text field, plain-text labels, `[(value)]`)
- [x] 4.3 `kt-scale` (radio group of `min`…`max`, roving tabindex and arrow keys as `kt-segmented` in `kit/data/segmented.ts`, end labels via `aria-describedby`, wraps at phone width, `[(value)]`)
- [x] 4.4 `Toasts`: optional `action: {label, link}` (e.g. `toasts.info(message, {action})`), rendered as a router link in `<kt-toast-region>`; 15 s for toasts with an action; existing hold behaviour and existing callers unchanged
- [x] 4.5 Specs for 4.1–4.4 (keyboard, `max` disabling, describedby, narrow-width menu, toast action link and duration); `/_kit` shows each component in its states (additive edit); all exported from `kit/data/index.ts`

## 5. Workspace skills (sonnet) — `backend/internal/workspaces/core/skills/katalog-ask/SKILL.md.tmpl` (new), `backend/internal/workspaces/core/skills/{katalog-find-kata,katalog-start,katalog-resume,katalog-review,katalog-create-kata}/SKILL.md.tmpl`, `backend/internal/workspaces/render_test.go`

- [x] 5.1 `katalog-ask/SKILL.md.tmpl` from design.md Decision 12's sketch: single-line `description` naming the moments and "about to ask the learner to fill in a file"; chat vs questionnaire; never a file such as `answers.md`; create (CLI with `--attempt <attempt>`, MCP `create_questionnaire` with `attempt` id), tell the URL (also in the inbox), wait, decline accepted, cancel, earlier answers (`questionnaire list` / `list_questionnaires`), `{{.Instance.URL}}/{{.User.Handle}}/questionnaires`; a short YAML example with one question of each type and the `--json` result shape; no secrets; grade quizzes yourself
- [x] 5.2 The five routing edits of the table in design.md Decision 12, one or two sentences each, nothing else reworded (`katalog-review` and `katalog-create-kata` carry unstaged owner edits: add on top)
- [x] 5.3 `render_test.go` (additive): the `workspaces` delta scenarios ("Skill rendered": `.claude/skills/katalog-ask/SKILL.md` with `name: katalog-ask` naming `katalog questionnaire create`, `create_questionnaire`, `wait_for_questionnaire`; "Flows route to the skill": the four skills name `katalog-ask`, `katalog-start` forbids filling in a file; "Existing workspace": `CoreDigest()` changes, which the existing outdated test already exercises); the existing no-secrets and description-length checks cover the new skill
- [x] 5.4 Do **not** edit `core/files/AGENTS.md.tmpl` (see 13.4)

## 6. Service, links, handlers, events, inbox notification (opus) — `backend/internal/questionnaires/{service.go,links.go,notify.go,handlers.go,routes.go,service_test.go,handlers_test.go}`

- [x] 6.1 `service.go`: `New(db, hub, repos, publicURL)`; `Create` (limit of 20 open, links, insert, `questionnaire.created` and, for a bearer credential, the inbox notification, all in one transaction; `notifications.Poke()` after commit); `Get`, `List` (filters `status`, `attempt`; offset paging, `limit` 1–100 default 20, `total`, `nextOffset`); `SaveAnswer` (upsert or delete, `questionnaire.answered`); `Submit` (`answers_incomplete` naming questions), `Decline`, `Cancel` (idempotent on `cancelled`), `Delete` (final only, `questionnaire_open`; deletes the notification); `expireIfDue` used by every read and write (Decision 4); every final transition publishes its event and calls `notifications.Resolve` with `ended` in its transaction; ownership → `not_found`, admins included
- [x] 6.2 `links.go` per design.md Decision 14: own attempt (`unknown_attempt`), kata by `Lookup` then `Redirect`, `CanRead`, kind kata (`unknown_kata`); reads answer the kata's current `owner/name`
- [x] 6.3 `notify.go` per design.md Decision 20: `init` registers `questionnaire_created` (inbox on, email off); `renderQuestionnaire` (title by client and count, text with title and how it ended, link `/q/<id>` "Answer"/"View"); key `questionnaire:<id>`; `Actor: uuid.Nil`
- [x] 6.4 `handlers.go` + `routes.go` (`Mount(mux, svc)`): the endpoints of design.md Decisions 1, 5, 6, 9 and 16 (`result` left to group 9); bearer vs session from `oauth.CredentialFrom`, client label from `oauth.ClientLabel`; JSON shaping per the table in Decision 5 (answers and `answered` by credential kind and status); body limit 64 KiB → `413 too_large`; error codes as the `questionnaires` delta
- [x] 6.5 Tests on `postgres-test` (bearer requests built with `oauth.WithCredential`): every `questionnaires` delta scenario not covered by group 1 or 9 (creation incl. client labels for OAuth, PAT and session, limits, ownership incl. admin, lifecycle incl. "Submit after expiry", answering, withheld answers, listing, links incl. "Renamed kata" and "Nothing committed", retention "Delete while open"); the three `live-events` delta scenarios and that each state change publishes exactly one event to the owner only; the `notifications` delta scenarios ("Agent's request to its own user", "Questions arrive in the inbox", "Created in the browser", "Answered", "Expired unanswered" via lazy expiry, "Deleted")

## 7. MCP tools and per-call timeout (sonnet) — `backend/internal/mcpserver/{apiclient.go,apiclient_test.go,tools.go,tools_test.go,fakeapi_test.go,server_test.go}`

- [x] 7.1 `apiclient.go`: no global `http.Client` timeout; `do` applies 30 s through the context unless the caller's context has an earlier deadline or a longer one was requested for this call (design.md Decision 10); the MCP request's context still cancels; the timeouts injectable for tests
- [x] 7.2 `tools.go` (additive, inside `registerTools` with `add`): `create_questionnaire` (argument struct mirroring design.md Decision 2 with `jsonschema` descriptions; description per Decision 10: give the user the URL, never ask for secrets), `get_questionnaire`, `list_questionnaires` (`status`, `attempt`, `limit`, `offset`), `wait_for_questionnaire` (`wait` 1–110, default 50, api timeout `wait + 10` s, "Not answered yet. Call wait_for_questionnaire again, or do something else and check later with get_questionnaire." on `open`), `cancel_questionnaire`; read-only annotations for get, list, wait; ids (and `attempt`) through the existing `parseID`
- [x] 7.3 Tests with the fake api: every `mcp` delta scenario (tool list of fifteen with the read-only set, create, "Questionnaires of an attempt", "Wait by default" with an answer later than the default 30 s using shortened injectable timeouts, "Still open", "Wait too long", "Questionnaire id"); existing tool tests unchanged

## 8. www: the questionnaire page `/q/:id` (opus) — `frontend/projects/www/src/app/pages/questionnaire/**`, `frontend/projects/www/src/app/app.routes.ts`, `frontend/projects/shared/src/{models.ts,events.ts}`

- [x] 8.1 `models.ts`: `Questionnaire`, `Question`, `QuestionOption`, `QuestionnairePage` (`items`, `total`, `nextOffset`), answer value types (additive); `events.ts`: `LiveEvent` gains optional `questionnaire` and `question`
- [x] 8.2 `app.routes.ts`: `q/:id` with `authGuard`, title "Questionnaire", among the fixed paths before `:handle` (additive)
- [x] 8.3 Page per design.md Decision 15 and the web-app "Questionnaire page" requirement: header line (From …, time left, answered count, saving state), intro, `kt-stepper`, `?step=` (`1`…`n`, `review`), focus on the step heading, prompt via `renderMarkdown(prompt, {headingLevel: 3})` into `[ktProse]`, controls per type (`kt-choice-group`, `kt-scale`, text input/textarea with `autocomplete="off"` and a count near `maxLength`), debounced save (500 ms, and on leaving a step) with Saving/Saved/Not saved — Retry, review step with Change links and blocked submit, submit, "Not now" with `kt-confirm`, fixed secrets footer, read-only final states with their notices, Delete (confirm, then `/<handle>/questionnaires`), not-found state; document title set to the questionnaire's title
- [x] 8.4 Live: `Events.on(['questionnaire.answered', 'questionnaire.submitted', 'questionnaire.declined', 'questionnaire.cancelled', 'questionnaire.expired'], e => e.questionnaire === id, refresh)`, merging fetched answers except those being edited or unsaved
- [x] 8.5 `questionnaire.spec.ts`: every scenario of the web-app "Questionnaire page" requirement with a fake api and fake `Events`

## 9. Long-poll, sweep, api wiring (opus) — `backend/internal/questionnaires/{wait.go,wait_test.go,sweep.go,sweep_test.go,routes.go}`, `backend/cmd/api/main.go`

- [x] 9.1 `wait.go`: `GET /api/v1/questionnaires/{id}/result?wait=` per design.md Decision 7 (subscribe before reading; re-read on relevant deliveries and `Resync`; expiry timer that expires it itself; `sub.Done` and request end; `wait` 0–110 else `400 bad_request`; 16 per user per process → `429 too_many_waits`, released on return); route added to `routes.go`
- [x] 9.2 `sweep.go`: `RunSweep(ctx)` in the style of `attempts.Service.RunReminders` (timer firing at once, then every minute with a few seconds of jitter): the expiry `UPDATE … RETURNING` with one `questionnaire.expired` and one `notifications.Resolve(…, {"ended":"expired"})` per row in the same transaction, then the 30-day `DELETE` with `notifications.DeleteKey` per deleted row; log failures and continue
- [x] 9.3 `cmd/api/main.go` (additive): `questionnairesSvc := questionnaires.New(gdb, hub, reposSvc, cfg.PublicURL)` after the hub is created, `questionnaires.Mount(api, questionnairesSvc)` with the other mounts before the `/api/v1/` not-found handler, `go questionnairesSvc.RunSweep(runCtx)`
- [x] 9.4 Tests: the "Waiting for the result" scenarios (cross-process with a second `events.Hub` on the same database, draft does not end the wait, expiry during the wait, `wait=120`), `wait=0`, `Resync`, `Hub.Shutdown` ends a wait at once, client disconnect releases the slot, the 17th wait; sweep: expires, resolves the notification and publishes once with two concurrent sweeps ("Expired unseen"), the retention scenarios ("Old declined questionnaire" incl. its notification gone, "Old submitted questionnaire")

## 10. www: toast service, profile tab, attempt page (sonnet) — `frontend/projects/www/src/app/shell/{questionnaire-toasts.ts,questionnaire-toasts.spec.ts}`, `frontend/projects/www/src/app/app.ts`, `frontend/projects/www/src/app/app.routes.ts`, `frontend/projects/www/src/app/pages/profile/{profile.ts,profile.spec.ts}`, `frontend/projects/www/src/app/pages/profile/questionnaires/**`, `frontend/projects/www/src/app/pages/attempt/**`

- [x] 10.1 `QuestionnaireToasts` (root service, injected once in `app.ts`): ids collected in `match`, drained in `refetch` (design.md Decision 16); per id fetch and `toasts.info("<client> has N questions for you" / "You have N questions", {action: {label: 'Answer', link: ['/q', id]}})`, not when the router shows `/q/<id>`; spec: both "Questionnaire toasts" scenarios and two creations coalesced into one refetch giving two toasts
- [x] 10.2 Route `questionnaires` as a child of `:handle` (`data: {own: true}`, `canMatch: [ownTab]`, `canActivate: [authGuard]`, title "Questionnaires"); tab row in `profile.ts` gains Questionnaires between Attempts and Workspaces; `profile.spec.ts`: the MODIFIED "Own profile tabs" scenario "Own tabs" with seven tabs, and another user's `/alice/questionnaires` is not found
- [x] 10.3 `pages/profile/questionnaires/questionnaires.ts`: section card, `kt-segmented` All/Open/Submitted (`?status=`, All omitted), rows per design.md Decision 16, `PagedList` (10 per page, `n` in the address), live refetch on `questionnaire.*` keeping loaded rows, empty text; spec: the three "Questionnaires tab" scenarios
- [x] 10.4 Attempt page: when `isLearner()`, `GET /api/v1/questionnaires?attempt=<id>` and a "Questionnaires" section when non-empty, refresh on `questionnaire.*` with `e.attempt === id`; no request for other viewers; spec: the three "Questionnaires on the attempt page" scenarios

## 11. CLI questionnaire commands (sonnet) — `backend/internal/cli/{cmd_questionnaire.go,questionnaire_test.go,fakeapi_test.go}`

- [x] 11.1 `cmd_questionnaire.go` with its own `init` registering `questionnaire create|get|list|wait|cancel` (no edit to `cli.go`): `create <file|->` (JSON or YAML → JSON; `--attempt <attempt>` through `findAttempt`, sent as `attempt` id and winning over the file's link; `--no-open` else `Env.Browser(url)`, failure a stderr note; `--wait`), `get`, `list` (`--status`, `--attempt`, `--limit`; table), `wait` (`--timeout`, default 100 s, rounds of at most 50 s, each request on a copy of the session's api client with `http.Timeout` = wait + 10 s; no edit to `api.go`), `cancel`; human output as design.md Decision 11; `--json` prints the api's object; unreadable or unparsable input is a usage error (exit 2) before any api request
- [x] 11.2 `questionnaire_test.go` with the fake api (handlers added to `fakeapi_test.go` additively): the `cli` delta scenarios, the browser opener called with the URL (fake), browser failure is a stderr note only, Ctrl-C (context cancel) during `wait` exits without cancelling the questionnaire, `--help` of each sub-command
- [x] 11.3 One test against the real questionnaires handlers on `postgres-test` in the style of `e2e_real_test.go` (only authentication faked): `create - --json --no-open`, a submit through the service as the session user, `wait --json` returns `submitted` with the answers

## 12. End-to-end specs (sonnet) — `e2e/tests/questionnaires.spec.ts`

Run with `development/dev e2e tests/questionnaires.spec.ts` (stack up; only `https://www.katalog.localhost`; users created per run with `createUser()`; never real accounts).

- [x] 12.1 Page: a learner and a PAT (`gitToken(api)`); create through `POST /api/v1/questionnaires` with the PAT (one question of each type, one required, a Go code block in a prompt); the learner's browser on `/katas` shows the toast with "Answer" and the inbox counter `Inbox, 1 unread`; answer every type, reload (drafts kept), Back button between steps, review blocks submit until the required one is answered, submit; `GET …/result` with the PAT returns the answers; the inbox entry is read and says answered; a second questionnaire declined with "Not now" gives `declined` without answers; `/<handle>/questionnaires` lists both, filter Submitted shows one; delete the submitted one from its page → the tab
- [x] 12.2 Phone: the page at 390 px shows the stepper as a "Question 1 of n" menu and does not scroll horizontally
- [x] 12.3 Agent path through MCP: JSON-RPC over `https://www.katalog.localhost/mcp` with the PAT as bearer (`Accept: application/json, text/event-stream`; `initialize` first if the stateless server requires it): `tools/call` `create_questionnaire`, then `wait_for_questionnaire` with `wait` 50 started without awaiting; the browser answers and submits; the pending call resolves with `status` `submitted` and the answers in its structured content

## 13. Verification on the stack, agent path, hand-over (sonnet) — no files except fixes

- [x] 13.1 `development/dev check`, `development/dev test`, `development/dev ui-check` green; `development/dev e2e tests/questionnaires.spec.ts` green, and the whole e2e suite still green (`development/dev e2e`) (2026-11-28: check, test, ui-check and the questionnaires e2e spec green; the full e2e suite was not run, per the targeted-checks cadence)
- [x] 13.2 Long requests through Traefik: `result?wait=110` on `https://www.katalog.localhost/api/v1/…` with an e2e user's PAT completes after about 110 s without a proxy timeout; the same wait through the mcp binary (`wait_for_questionnaire` with `wait` 110) returns `open` without `api_unavailable`
- [x] 13.3 Workspace: with an e2e user, create a workspace for `claude-code`, confirm it renders `.claude/skills/katalog-ask/SKILL.md` and the routing lines; a workspace generated before the new templates reports `outdated: true` (`GET /api/v1/workspaces/{id}`) and regenerating clears it
- [x] 13.4 `AGENTS.md.tmpl` hand-over: **not edited**. The exact lines and their places are in the hand-over file the reworking agent wrote for the owner (`questionnaires-agents-md.md`, also summarised in design.md Decision 12); the owner adds them to the staged file. Report in the final summary that this is open for the owner
- [x] 13.5 `npx openspec validate questionnaires --strict`
- [ ] 13.6 (open for the owner: browser check on the dev host and, after deploy, on production) answer a questionnaire created by a real agent session in a regenerated workspace; check that the agent uses `katalog-ask` instead of a file when asked to "check what I already know before we start"
