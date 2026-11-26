All paths are relative to the repository root. Read `design.md` first: what a questionnaire is and
its JSON (Decision 1), question types, answers and limits (2), the tables (3), lifecycle, expiry and
the sweep (4), who may do what and when answers reach a token (5), drafts (6), the long-poll on the
hub (7), events (8), retention and deleting (9), MCP tools and the per-call timeout (10), the CLI (11),
the `katalog-ask` skill (12), the elicitation check (13, nothing to build), links (14), the page and
the kit (15), toast, dashboard, list and attempt page (16), safety (17), tests (18) and the file
layout (19). Each group ends green: `development/dev check` and `development/dev test`, and for the
frontend groups also `development/dev ui-check`. **No new dependency** (`go.yaml.in/yaml/v3` and
`github.com/jackc/pgx/v5` are already in `backend/go.mod`; nothing is added to
`frontend/package.json`). **One migration**: `backend/migrations/00011_questionnaires.sql`; check
before starting that `00011` is still the next free number and renumber if another change took it.

**Work in flight.** `workspace-guides` (uncommitted in the working tree: `backend/internal/cli/`,
`backend/internal/workspaces/core/`), `cli-self-update` and `kata-export` touch some of the same files
(`backend/internal/cli/cli.go`, `api.go`, `fakeapi_test.go`, `core/files/AGENTS.md.tmpl`,
`backend/cmd/api/main.go`). Start group 5 (CLI) and group 9 (templates) only after `workspace-guides`'
work is committed, and keep every edit to shared files additive (new command case, new route block,
new template lines). The spec deltas need no archive order against those changes (proposal.md,
Impact).

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 migration, model, validation (opus)
         6 kit: stepper, choice group, scale, toast action, /_kit (opus)
         9 workspace templates: katalog-ask skill, AGENTS.md (sonnet; after workspace-guides is committed)
wave 2:  2 service, handlers, events, oauth session-only rules, client label (opus; needs 1)
wave 3:  3 long-poll, sweep, api wiring (opus; needs 2)
         4 MCP tools and per-call timeout (sonnet; needs 2 for the api contract)
         5 CLI questionnaire commands (sonnet; needs 2; after workspace-guides is committed)
         7 www: the questionnaire page /q/:id (opus; needs 2, 6)
wave 4:  8 www: notifier, dashboard section, /questionnaires, attempt page (sonnet; needs 3, 7)
wave 5: 10 docs and verification on the stack (sonnet; needs all)
```

## 1. Migration, model, validation (opus) — `backend/migrations/00011_questionnaires.sql`, `backend/internal/questionnaires/{models.go,validate.go,validate_test.go}`

- [ ] 1.1 `00011_questionnaires.sql` exactly as design.md Decision 3 (both tables, constraints, four indexes, `Down`)
- [ ] 1.2 `models.go`: package doc (agent-written forms, owner-only, answers withheld from tokens until submitted); GORM models `Questionnaire`, `Answer`; status constants; `Question`/`Option` structs with every field of Decision 2 and JSON tags as the api spells them
- [ ] 1.3 `validate.go`: `ParseCreate(body) (normalised, error)` with every rule and default of Decisions 1–2 (`expiresIn` `^\d+[mhd]$` within 5 m–7 d, ids, lengths, per-type fields, fields of another type refused, 30 questions, 20 options, one link at most); errors name the place (`questions[2].options: at most 20 options`); `CheckDraft(q, value)` (shape and upper bounds; empty → clear); `CheckComplete(questions, answers)` (required, `min`)
- [ ] 1.4 `validate_test.go`: a table covering every rule and default, both answer checks, and the scenarios of the `questionnaires` delta that are pure validation

## 2. Service, handlers, events, oauth rules, client label (opus) — `backend/internal/questionnaires/{service.go,handlers.go,routes.go,service_test.go,handlers_test.go}`, `backend/internal/oauth/{bearer.go,bearer_test.go}`

- [ ] 2.1 `oauth/bearer.go`: `sessionOnly(method, path)` also matches the four questionnaire patterns of design.md Decision 5 (a private `http.ServeMux` used only for matching); `ClientLabel(ctx) *string` (OAuth client name, `katalog CLI` for `katalog-cli`, `token "<name>"` for a PAT, nil for a session; cut to 100 characters); `bearer_test.go`: the two `oauth` delta scenarios
- [ ] 2.2 `service.go`: `New(db, hub, publicURL)`; `Create` (limit of 20 open, link checks `unknown_attempt`/`unknown_kata` through small interfaces satisfied by `attempts` and `katas`, insert and `questionnaire.created` in one transaction); `Get`, `List` (filters, offset paging); `SaveAnswer` (upsert or delete, `questionnaire.answered`); `Submit` (`answers_incomplete`), `Decline`, `Cancel` (idempotent), `Delete` (final only, `questionnaire_open`); `expireIfDue` used by every read and write (Decision 4); all state changes publish in their transaction with the data of Decision 8; ownership → `not_found`
- [ ] 2.3 `handlers.go` + `routes.go`: the endpoints of design.md Decisions 1, 5, 6, 9 and 16 (`result` left to group 3); JSON shaping per the table in Decision 5 (answers and `answered` by credential kind and status); body limit 64 KiB → `413 too_large`; error codes as the `questionnaires` delta
- [ ] 2.4 Tests on `postgres-test`: every `questionnaires` delta scenario not covered by group 1 or 3 (ownership incl. admin, lifecycle, answering, withheld answers, links incl. "Nothing committed", deletion), the two `live-events` delta scenarios, and that each state change publishes exactly one event to the owner only

## 3. Long-poll, sweep, api wiring (opus) — `backend/internal/questionnaires/{wait.go,wait_test.go,sweep.go,sweep_test.go}`, `backend/cmd/api/main.go`

- [ ] 3.1 `wait.go`: `GET /api/v1/questionnaires/{id}/result?wait=` per design.md Decision 7 (subscribe before reading; re-read on relevant deliveries and `Resync`; expiry timer; `Done` and request end; `wait` 0–110 else `400`; 16 per user per process → `429 too_many_waits`, released on return)
- [ ] 3.2 `sweep.go`: `Sweep(ctx, interval)` loop (first run at start, ~60 s with jitter) running the expiry `UPDATE … RETURNING` with one `questionnaire.expired` per row in the same transaction, and the 30-day `DELETE`; log failures and continue
- [ ] 3.3 `cmd/api/main.go`: `questionnaires.New(gdb, hub, cfg.PublicURL)`, routes registered with the other `/api/v1/` routes, `go questionnaires.Sweep(runCtx, time.Minute)`
- [ ] 3.4 Tests: the "Waiting for the result" scenarios (cross-process with a second hub on the same database, draft does not end the wait, expiry during the wait, `wait=120`), `wait=0`, `Resync`, `Hub.Shutdown` ends a wait at once, client disconnect releases the slot, the 17th wait; sweep: expires and publishes once with two concurrent sweeps, the retention scenarios, submitted kept

## 4. MCP tools and per-call timeout (sonnet) — `backend/internal/mcpserver/{apiclient.go,tools.go,refs.go,*_test.go}`

- [ ] 4.1 `apiclient.go`: no global `http.Client` timeout; `do` applies a per-call timeout through the context (30 s default); the caller's context still cancels
- [ ] 4.2 `tools.go`: `create_questionnaire` (argument struct mirroring design.md Decision 2 with `jsonschema` descriptions; description per Decision 10), `get_questionnaire`, `wait_for_questionnaire` (`wait` 1–110, default 50, api timeout `wait + 10` s, "not answered yet" text on `open`), `cancel_questionnaire`; annotations per Decision 10; questionnaire ids validated as UUIDs in `refs.go`
- [ ] 4.3 Tests with the fake api: every `mcp` delta scenario (tool list of twelve, create, wait by default with a 55-second fake answer using an injectable clock or short real delays, still open, wait too long, questionnaire id validation)

## 5. CLI questionnaire commands (sonnet) — `backend/internal/cli/{cmd_questionnaire.go,questionnaire_test.go,api.go,cli.go,fakeapi_test.go}`

- [ ] 5.1 `api.go`: per-call timeout as in 4.1 (30 s default)
- [ ] 5.2 `cmd_questionnaire.go`: `questionnaire create <file|->` (JSON or YAML → JSON; `--no-open`, `--wait`), `get`, `wait` (`--timeout`, default 100 s, rounds of at most 50 s, request timeout `wait + 10` s), `cancel`; human output as design.md Decision 11; `--json` prints the api's object; unreadable or unparsable input is a usage error (exit 2) before any api request; registered in `cli.go`'s command switch and usage (additive)
- [ ] 5.3 `questionnaire_test.go`: the `cli` delta scenarios, the browser opener called with the URL (fake), browser failure is a stderr note only, Ctrl-C (context cancel) during `wait` exits without cancelling the questionnaire

## 6. Kit: stepper, choice group, scale, toast action, `/_kit` (opus) — `frontend/projects/shared/src/kit/data/{stepper.ts,choice-group.ts,scale.ts,*.spec.ts,index.ts}`, `frontend/projects/shared/src/kit/shell/{toasts.ts,toasts.spec.ts}`, `frontend/projects/www/src/app/pages/kit/`

- [ ] 6.1 `kt-stepper` per design.md Decision 15 (`nav`, ordered steps with done/required/current, `aria-current="step"`, output `select`; at narrow width a "Question 3 of 4" button opening the list as a menu, reusing the shell's menu behaviour)
- [ ] 6.2 `kt-choice-group` (`fieldset`/`legend`, native radios or checkboxes, `max` disables further boxes with a hint, optional "Other" text field, plain-text labels, `[(value)]`)
- [ ] 6.3 `kt-scale` (radio group of `min`…`max`, keyboard as `kt-segmented`, end labels via `aria-describedby`, wraps at phone width, `[(value)]`)
- [ ] 6.4 `Toasts`: optional `action: {label, link}` rendered as a router link in `<kt-toast-region>`; 15 s for toasts with an action; existing hold behaviour unchanged
- [ ] 6.5 Specs for 6.1–6.4 (keyboard, `max` disabling, describedby, narrow-width menu, toast action link and duration); `/_kit` shows each in its states (additive edit)

## 7. www: the questionnaire page `/q/:id` (opus) — `frontend/projects/www/src/app/pages/questionnaire/**`, `frontend/projects/www/src/app/app.routes.ts`, `frontend/projects/shared/src/models.ts`

- [ ] 7.1 `models.ts`: `Questionnaire`, `Question`, `QuestionOption`, `QuestionnaireList`, answer value types (additive)
- [ ] 7.2 `app.routes.ts`: `q/:id` (signed-in, title from the questionnaire) and `questionnaires` (page in group 8; a stub until then), both before `:handle`
- [ ] 7.3 Page per design.md Decision 15 and the web-app "Questionnaire page" requirement: header line, intro, stepper, `?step=` (`1`…`n`, `review`), focus on step heading, prompt via `renderMarkdown(prompt, {headingLevel: 3})` into `[ktProse]`, controls per type, `autocomplete="off"`, debounced save (500 ms, and on leaving a step) with Saving/Saved/Not saved — Retry, review step with Change links and blocked submit, submit, "Not now" with `kt-confirm`, fixed secrets footer, read-only final states with their notices and Delete (confirm, then `/questionnaires`), not-found state
- [ ] 7.4 Live: `Events.on(['questionnaire.answered', 'questionnaire.submitted', 'questionnaire.declined', 'questionnaire.cancelled', 'questionnaire.expired'], e => e.questionnaire === id, refresh)`, merging fetched answers except those being edited or unsaved
- [ ] 7.5 `questionnaire.spec.ts`: every scenario of the web-app "Questionnaire page" requirement with a fake api and fake `Events`

## 8. www: notifier, dashboard section, `/questionnaires`, attempt page (sonnet) — `frontend/projects/www/src/app/{questionnaire-notifier.ts,questionnaire-notifier.spec.ts,app.ts}`, `frontend/projects/www/src/app/pages/{dashboard,questionnaires,attempt}/**`

- [ ] 8.1 `QuestionnaireNotifier` (root service started by the app component): on `questionnaire.created` fetch and toast "<client> has N questions for you" / "You have N questions" with action "Answer" → `/q/<id>`, not when the router shows that page; spec: both "Questionnaire notifications" scenarios
- [ ] 8.2 Dashboard: "Questions for you" section first, per design.md Decision 16 (shown only when the user has any questionnaire: `GET /api/v1/questionnaires?limit=1` for existence plus `?status=open`), loading and failing independently, refresh on `questionnaire.*`; spec: the three new Dashboard scenarios
- [ ] 8.3 `/questionnaires`: list with `kt-segmented` filter (`?status=`), rows, "Load more" with offset paging, refresh on `questionnaire.*` keeping loaded rows; spec: "Submitted filter"
- [ ] 8.4 Attempt page: for the learner only, `GET /api/v1/questionnaires?attempt=<id>` and a "Questionnaires" section when non-empty, refresh on `questionnaire.*` with `e.attempt === id`; no request for other viewers; spec: the two new Attempt page scenarios

## 9. Workspace templates (sonnet) — `backend/internal/workspaces/core/skills/katalog-ask/SKILL.md.tmpl`, `backend/internal/workspaces/core/files/AGENTS.md.tmpl`, `backend/internal/workspaces/{render_test.go,service_test.go}`

- [ ] 9.1 `katalog-ask/SKILL.md.tmpl` from design.md Decision 12's sketch, with a short YAML example of a questionnaire and the `--json` result shape; single-line `description`
- [ ] 9.2 `AGENTS.md.tmpl`: one skill-list line and one Tools-table row (additive; keep `workspace-guides`' and `cli-self-update`'s text)
- [ ] 9.3 Tests: the two `workspaces` delta scenarios; the existing "no secrets" test covers the new skill

## 10. Docs and verification on the stack (sonnet) — `docs/development.md`, no other new files except fixes

- [ ] 10.1 `docs/development.md`: a short "Questionnaires" section: create one with `katalog questionnaire create` from a sample YAML, answer it at `/q/<id>`, watch `katalog questionnaire wait`; the sweep runs once a minute per api process
- [ ] 10.2 On the stack: a 110-second `result?wait=110` through Traefik (`https://www.katalog.acmealias.org/api/v1/…` with a personal access token) and through the mcp binary's internal api URL completes without a proxy timeout
- [ ] 10.3 (open for the owner: browser check) `development/dev up`; as `alice@example.com` with the dashboard open in one tab and `/katas` in another: `katalog questionnaire create sample.yaml --wait`; both tabs show the toast; answer on a phone-width window and on the laptop (drafts appear on the other), review, submit; the CLI prints the answers; a second questionnaire declined with "Not now" yields `status` `declined` and no answers in `katalog questionnaire get --json`
- [ ] 10.4 `development/dev check`, `development/dev test` and `development/dev ui-check` green; `npx openspec validate questionnaires --strict`
