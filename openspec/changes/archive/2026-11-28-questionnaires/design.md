## Rework 2026-11-28

This change was first drafted on 2026-11-26 against a tree that has since moved a long way: about
twenty changes were archived on 2026-11-27 and 2026-11-28 (among them `notifications`,
`attempt-reminders`, `profile-hub`, `top-bar`, `settings-tabs`, `profile-lists`, `dashboard-insights`,
`kata-short-ids`, `kata-rename-delete`, `review-requests`, `workspace-guides`), and production runs at
`https://www.ktlg.dev`. The rework had a concrete trigger: the owner started a kata on production, and
the agent in his learner workspace asked him to fill in a file `answers.md` with his answers, because
there was no questionnaire to send him to and nothing in the workspace told it what to do instead.
Everything below the "Decisions" heading has been brought up to date; this section lists what changed
and why, so a reader of the first draft can see the difference at a glance.

**1. Migration `00018_questionnaires.sql`.** The draft reserved `00011`; `00011` to `00017` are now
taken (`00011_kata_short_ids.sql` … `00017_user_show_activity.sql`). Decision 3 uses `00018`.

**2. The deltas were re-derived from today's spec text.**

- `mcp` "Tools" (MODIFIED): today it lists ten tools (`request_human_review` and `rename_kata` were
  added by `review-requests` and `kata-rename-delete`), not eight. The delta copies today's text and
  adds five tools, so the count becomes fifteen. "Argument validation" (MODIFIED) adds questionnaire ids.
- `oauth` "Bearer scope and session-only endpoints" (MODIFIED): today's text is still the one the
  draft started from; the delta copies it and adds the four questionnaire writes.
- `live-events`: the draft MODIFIED "Event types and recipients". Since then `notifications` and
  `review-requests` each ADDED a requirement of their own ("Notification events", "Review request
  events") instead of rewriting that list, and `kata.updated` was added to it. The rework follows that
  precedent: an ADDED "Questionnaire events". Rejected: MODIFYING the list again. It is the one
  requirement every event-adding change would otherwise rewrite, and the precedent exists to keep
  those changes from depending on each other's archive order.
- `web-app` "Dashboard" and "Attempt page": the draft MODIFIED both. The dashboard has been rewritten
  by `dashboard-insights` (activity heatmap, stats, weekly graph, coverage cloud, Continue strip) and
  no longer has the sections the draft added to; the attempt page gained review requests through an
  ADDED requirement ("Review requests on the attempt page"). The rework drops the dashboard section
  (point 3) and follows the attempt-page precedent with an ADDED "Questionnaires on the attempt page".
  The only remaining web-app MODIFIED is "Own profile tabs" (point 3).
- `web-app` "Questionnaire notifications" is renamed **"Questionnaire toasts"**: since
  `notifications` landed, "notification" means an inbox entry in this code base, and the new
  `notifications` requirement of this change is called "Questionnaire notifications" (point 4).
- `cli` stays an ADDED "Questionnaire commands" (now five commands, point 6); `workspaces` stays an
  ADDED "Questionnaire guidance", rewritten (point 6).
- New: a `notifications` delta (point 4).

**Archive order against the other open changes.** `cli-device-login` MODIFIES cli "Device login" and
removes "Browser login"; `cli-self-update` MODIFIES cli "Command-line client", "Distribution",
"Setup", workspaces "Core template set" and two cli-distribution requirements; `kata-export` MODIFIES
cli "Command-line client"; `production-deployment` only ADDS deployment requirements. This change
MODIFIES none of those: its MODIFIED requirements are mcp "Tools" and "Argument validation", oauth
"Bearer scope and session-only endpoints", notifications "Notifications" and web-app "Own profile
tabs", which no open change touches. So there is no archive-order constraint. One soft overlap
remains: `cli-self-update` and `kata-export` rewrite "Command-line client", whose first sentence lists
every command; `questionnaire …` is not in that list, exactly like `workspace …` (ADDED by
`workspace-guides` for the same reason). Whichever change next rewrites that list can absorb both.

**3. Where the questionnaire is surfaced in the web app.** The draft had a dashboard section
"Questions for you", a top-level page `/questionnaires` "not in the side navigation", and the
attempt-page list. Today there is no side navigation at all: `www` has a top bar (logo, search, an
**inbox link with an unread counter**, user menu), and personal pages live in the **profile hub**,
the tabs of one's own profile at `/<handle>`: Overview, Katas, Inbox, Attempts, Workspaces, Settings
(`frontend/projects/www/src/app/app.routes.ts`, the `:handle` route with children guarded by
`ownTab`). Decisions:

- **"Questions for you" is the inbox.** An agent-created questionnaire creates an inbox notification
  (point 4), so the red counter in the top bar, on every page, is what tells the learner "something
  is waiting for you", and the notification links to `/q/<id>`. Plus the toast in open tabs, as
  drafted.
- **The list becomes the own-profile tab "Questionnaires" at `/<handle>/questionnaires`**, between
  Attempts and Workspaces, built like the Attempts tab (a section card, a filter kept in the tab's
  address, "Load more"). It is the place to find a submitted questionnaire again and delete it, which
  the retention rule ("kept until the user deletes it") needs. This MODIFIES "Own profile tabs".
- **The dashboard gets nothing.** Rejected: a "Questions for you" section on `/dashboard`. The
  dashboard is now an activity overview of the learner's practice; an open questionnaire is a to-do,
  and the inbox counter shows to-dos on every page including the dashboard. The draft also had to
  make the section an exception to the dashboard's "every section offers a next action when empty"
  rule; that exception disappears with the section.
- Rejected: **a top-level `/questionnaires` page** (the draft). Every other personal list moved into
  the profile hub (`/workspaces` → `/<handle>/workspaces` is now only a redirect); a top-level page
  would be the odd one out, and `questionnaires` would have to become a reserved handle. Rejected as
  well: a **handle-free redirect `/questionnaires`** like `/workspaces`. Those redirects exist because
  old emails and CLI output carry the old addresses; nothing ever printed `/questionnaires`. The skills
  can name `{{.Instance.URL}}/{{.User.Handle}}/questionnaires` directly.
- Rejected: **a counter on the Questionnaires tab** ("Questionnaires (2)") like "Inbox (3)". It costs
  an extra request on every own-profile view, and the open ones are already counted in the inbox.
- The page `/q/<id>` stays a top-level route, placed before `:handle` as drafted: it is the link
  target of emails, toasts, the CLI and the MCP answer, and must be short. `q` cannot be a handle
  (handles have 2 to 39 characters).

**4. Inbox notifications (new).** The notifications capability (`backend/internal/notifications`)
stores per-user notifications with a type, delivers them to the inbox and, per user preference, by
email; producers register a `notifications.Type` in `init` and call `notifications.Notify(ctx, tx, N{…})`
inside their transaction. Decision 20 adds the type `questionnaire_created`:

- created when a questionnaire is created **with a bearer token** (an agent), inbox on and email off
  by default, title "Claude Code has 4 questions for you", linking to `/q/<id>`; none when the
  learner created it in the browser (they are looking at it);
- when the questionnaire ends (submitted, declined, cancelled, expired) the notification is **marked
  read**, its text says how it ended ("Answered", "Withdrawn by Claude Code", …), and a still-pending
  email is dropped; when the questionnaire is deleted, the notification is deleted with it, so an
  inbox entry never leads to a not-found page.

Why: a learner who has no Katalog tab open (the common case: they are in the terminal) sees no toast;
the agent prints the URL in the terminal, but a learner who missed it, or who comes back the next day
to a questionnaire that expires in 7 days, needs a place that remembers. The inbox is that place, and
it already has a counter on every page and an optional email channel. Rejected: **toast only** (the
draft, and what the `notifications` change's design.md, Decision 13, left open). Rejected:
**deleting the notification when the questionnaire ends** instead of marking it read. The inbox is a
history ("your agent asked you four questions on Tuesday; you answered"), and a notification that
vanishes while the learner has the inbox open is confusing. Rejected: **email on by default.** The
agent is usually waiting in the same terminal session; an email for every questionnaire would be
noise. Users who want it switch it on in Settings → Notifications like any other type.

One rule of the notifications spec had to change: "a notification SHALL NOT be created for the user
who caused the change". With a bearer token, the questionnaire is created *by bob's credential*, so
bob is technically the actor, and `Notify` drops the actor. The MODIFIED "Notifications" requirement
adds the exception for "a type that delivers to a user what their own agent created for them with a
bearer token"; in code the producer passes `Actor: uuid.Nil` ("nobody") for bearer creations.
Rejected: treating the agent as a separate actor in general. Every other type (`attempt_started`,
`kata_starred`) must keep ignoring the user's own agent: bob's agent starting an attempt at bob's own
kata should not notify bob.

**5. No hard-coded host in the specs.** The deltas say `<public URL>/q/<id>`. Examples in this
document use `https://www.ktlg.dev` where they illustrate production and
`https://www.katalog.acmealias.org` / `https://www.katalog.localhost` where they describe the dev
stack.

**6. Workspace guidance: skills only, and many more of them.** This is the core of the rework.
`workspace-guides` has landed; the workspace's `AGENTS.md` and eight core skills now exist in
`backend/internal/workspaces/core/`. Decision 12 is rewritten:

- the new skill `katalog-ask` is now explicit about the failure seen on production: *never ask the
  learner to fill in a file*; it says when chat is right (one or two questions, confirmations, the
  Socratic one-question-at-a-time dialogue of the `socratic-questioner` persona and of teacher notes
  like `examples/katas/go-worker-pool/TEACHER.md`'s "Questions to ask instead of answering") and when
  a questionnaire is (three or more questions at once, code, self-assessment, quiz, reflection,
  anything the teacher instructions ask to collect);
- five existing skills get a line each so the flows that lead to such questions route them there:
  `katalog-find-kata`, `katalog-start`, `katalog-resume`, `katalog-review`, `katalog-create-kata`
  (table in Decision 12);
- **`AGENTS.md.tmpl` is not edited by this change.** The owner has that file staged with other work.
  The three lines it should gain (a skill-list line, a Tools-table row, a rule under "How to teach
  here") are handed to the owner as text (tasks.md, task 13.4), and no requirement of this change
  demands text in `AGENTS.md`. Because Agent Skills are discovered from their front-matter
  `description`, which the agent reads on its own, the skill works without the `AGENTS.md` line; the
  line only makes it more likely to be picked.
- To make `katalog-resume` useful ("what did the learner say about themselves when they started this
  attempt, on another machine?") the agent needs to find earlier questionnaires of an attempt. The
  api had the list endpoint already; the rework adds the thin wrappers: the MCP tool
  `list_questionnaires` and the CLI command `katalog questionnaire list` (five tools and five commands
  instead of four). Rejected: leaving list out and telling the agent to remember ids. A new session
  has no memory of the old one; that is exactly the resume case.
- `katalog questionnaire create --attempt <attempt>` takes an attempt *reference* (its name such as
  `go-worker-pool-1`, or its id) like every other CLI command, because agents in a CLI workspace know
  the attempt by its folder name, not its UUID.

**7. Stale paths and mechanisms, corrected throughout.**

- Periodic jobs exist now (`attempts.RunReminders`, the notifications sender `notifications.Service.Run`,
  the search indexer). The sweep is no longer "the api's first periodic job"; it follows
  `RunReminders` (Decision 4).
- `oauth/bearer.go`'s `sessionOnly(p string)` takes only the path today; it becomes
  `sessionOnly(method, path string)` (Decision 5). The client label comes from a new
  `Credential.ClientName`, filled by the existing join on `oauth_clients` in `Verify`; the built-in
  CLI client is named `Katalog CLI` in the database (`00004_oauth.sql`), so it needs no special case
  (the draft's `katalog CLI` special case is dropped).
- MCP: `parseID(field, s)` in `mcpserver/refs.go` already validates any UUID, so `refs.go` needs no
  change; the per-call timeout goes into `apiclient.go` (Decision 10).
- CLI: commands register themselves in an `init` of their own file (`commands["review post"] = …`),
  so the new `cmd_questionnaire.go` needs **no edit to `cli.go`**; and the waiting request gets its
  longer timeout from its own copy of the api client (as `fetchInstanceInfo` does with 3 seconds), so
  **`api.go` is not edited either** (Decision 11). `cmd_auth.go`, `oauth.go`, `oauth_test.go` and
  `fakeas_test.go` are staged by the owner and are not touched.
- Frontend: `LiveEvent` in `frontend/projects/shared/src/events.ts` names the ids an event may carry;
  it gains `questionnaire` and `question`. `Events.on(types, match, refetch)` hands the event only to
  `match`, so the toast service collects the ids there (Decision 16).
- Ids in links: attempts are still addressed by UUID in the api and at `/attempts/<uuid>`; katas by
  `<owner>/<name>`, which can now change through renames, so a questionnaire stores the kata's id and
  answers its *current* `<owner>/<name>` (as notifications do). Short ids (`/k/<id>`) are for sharing
  kata links and are not needed here.
- Tests: an end-to-end Playwright suite now exists (`e2e/`, run with `development/dev e2e <spec>`
  against `https://www.katalog.localhost` with users it creates itself). The questionnaire page and
  the agent path get specs there (Decision 18).
- `docs/development.md` is staged by the owner; the draft's docs task is dropped. What a developer
  needs (a sample questionnaire, how to try it on the stack) is in Decision 18 and tasks.md.

## Context

Katalog's learner works in two places at once: the terminal, where an AI agent (Claude Code, Codex,
opencode) runs inside a **workspace** (the learner's private git repository rendered from templates,
e.g. `bob/my-go-workspace`, with an `AGENTS.md` and *skills*, Markdown files that tell the agent how
to do one flow), and the browser at the site (`https://www.ktlg.dev` in production,
`https://www.katalog.acmealias.org` on the dev stack). The agent reaches Katalog in
two ways, both with an OAuth **bearer token** (a token sent as `Authorization: Bearer …`, as opposed
to the browser's `katalog_session` cookie):

- the **MCP server** (`backend/cmd/mcp`, package `backend/internal/mcpserver`), a separate binary that
  forwards every tool call to the api with the caller's token unchanged (spec `mcp`, "Data only
  through the api");
- the **`katalog` CLI** (`backend/cmd/katalog`, package `backend/internal/cli`), which the agent runs
  in a shell on the learner's machine.

What already exists and this change builds on:

- **The live-events hub** (`backend/internal/events`, archived change `2026-11-26-live-events`).
  `events.Publish(ctx, tx, events.Event{Type, Users, Data})` runs `SELECT pg_notify('katalog_events', …)`
  inside the writing transaction, so an event is delivered only after commit. Each api process runs one
  `Hub` with a dedicated `LISTEN` connection; `hub.Subscribe(userID)` returns a `*Sub` whose channel
  `C` yields `Delivery{Type, Data}` for that user, and whose `Done` closes on `hub.Shutdown()` (process
  drain). A delivery of type `events.Resync` means "you may have missed something, re-read" (sent after
  the listener reconnected, or when a subscription's 64-entry buffer overflowed).
- **The browser's `Events` service** (`frontend/projects/shared/src/events.ts`): one Server-Sent
  Events stream per tab; pages call `inject(Events).on(types, match, refetch)` and refetch quietly,
  at most once per 300 ms, keeping entered input.
- **Session-only endpoints** (`backend/internal/oauth/bearer.go`, `sessionOnly(p string)`): a prefix
  list of api paths a bearer token may not call (`403 session_required`).
- **Notifications** (`backend/internal/notifications`, archived change `2026-11-28-notifications`): a
  producer registers a `notifications.Type{Name, Label, Description, Inbox, Email, Render}` in `init`
  and calls `notifications.Notify(ctx, tx, notifications.N{Type, Users, Actor, Data, Key})` inside its
  transaction; the row goes to the inbox (`/<handle>/inbox`, with the unread counter in the top bar)
  and, if the user wants, out by email. `Key` is an idempotency key, unique per user.
- **Periodic jobs**: `go attemptsSvc.RunReminders(runCtx)` and `go notificationsSvc.Run(runCtx)` in
  `backend/cmd/api/main.go`: a goroutine per api process with a timer, computing its work from table
  state so several processes and restarts are harmless.
- **The web app's layout** (archived `top-bar`, `profile-hub`): a top bar with logo, search, inbox
  link and user menu, no side navigation; personal pages are tabs of the own profile `/<handle>`
  (Overview, Katas, Inbox, Attempts, Workspaces, Settings).
- **The shared kit** (`frontend/projects/shared/src/kit/`): `kt-page`, `kt-section`, `kt-card`,
  `kt-field`, `kt-segmented` (one-of-few buttons with radio-group semantics), `kt-combobox`,
  `kt-dialog`, `kt-confirm`, `kt-progress`, `kt-notice`, `kt-time`, the `Toasts` service and its
  `<kt-toast-region>` in the shell, and `/_kit`, the demo page that shows every component.
- **Markdown**: `renderMarkdown(md, {headingLevel})` (`frontend/projects/shared/src/markdown.ts`)
  shifts headings so they nest below the page's own; the `[ktProse]` directive
  (`frontend/projects/shared/src/code/prose.ts`) inserts the sanitised HTML and turns each fenced
  code block into a `kt-code-block` with line numbers, highlighting, copy and a full-window lightbox.
- **The MCP server** is *stateless* (no `Mcp-Session-Id`; every POST is answered on its own) and
  answers with plain JSON, not event streams (`StreamableHTTPOptions{Stateless: true,
  JSONResponse: true}` in `mcpserver/server.go`), speaking protocol revision `2026-07-28` and older
  ones through `github.com/modelcontextprotocol/go-sdk v1.8.0`. Its api client has a fixed
  `http.Client{Timeout: 30 * time.Second}` (`mcpserver/apiclient.go`); so does the CLI's
  (`newAPIClient` in `cli/api.go`), whose `http` field callers may adjust on their own copy
  (`fetchInstanceInfo` sets 3 seconds).
- **Workspace templates** (archived `workspace-guides`): `backend/internal/workspaces/core/files/AGENTS.md.tmpl`
  and eight skills `core/skills/katalog-*/SKILL.md.tmpl`; `CoreDigest()` hashes all of them, and a
  workspace generated with another digest reports `outdated: true`.

This change carries § 3 (3.1–3.8) of the shaping proposal `docs/proposals/live-sessions/index.html`
and the "A2 questionnaires" entry of its `changes.html`, and settles the open questions that page
assigned to it, with the answers of the proposal's "Settled" section.

## Goals / Non-Goals

**Goals:**

- An agent can ask the learner up to 30 structured questions at once, with Markdown and code in the
  prompts, and get the answers back as JSON once the learner submits.
- The learner answers at leisure: back and forth, drafts that survive reloads and devices, a review
  step, or "Not now".
- Only the learner answers; an agent (or a prompt injection steering it) can neither fill in the form
  nor read unsubmitted drafts.
- The agent learns about the submit within a second even when another api process handled it, without
  polling the database.
- The learner notices a new questionnaire in any open tab, without having turned anything on, and
  finds it later in the inbox when no tab was open.

**Non-Goals:**

- Steering a browser tab to the questionnaire (`follow-agent`, the next change; it adds a `show`
  option to `create_questionnaire`).
- Questionnaires defined in the kata manifest, answers committed into the attempt's repository,
  server-side scoring, ranking/matrix/file questions (Decisions 2 and 14).
- MCP elicitation (Decision 13).
- A questionnaire *editor* in the web app. Questionnaires are written by agents (or by a person with
  the CLI and a file).

## Worked example: before starting a kata

Bob (`7d1e…`) tells Claude Code, in his workspace `bob/my-go-workspace` on production
(`https://www.ktlg.dev`), "I want to get better at Go concurrency". The skill `katalog-find-kata`
says "more than two questions → skill `katalog-ask`", and `katalog-ask` (Decision 12) says: three or
more questions, or code in a question → questionnaire, never a file to fill in. The agent calls the
MCP tool:

```json
create_questionnaire {
  "title": "Before we pick a kata: Go concurrency",
  "intro": "Four quick questions so I can pick the right kata and pitch the hints.",
  "expiresIn": "24h",
  "questions": [
    {"id":"goroutines", "label":"Goroutines", "type":"scale", "required":true,
     "prompt":"How comfortable are you with **goroutines**?",
     "min":1, "max":5, "minLabel":"never used them", "maxLabel":"use them daily"},
    {"id":"focus", "label":"Practise", "type":"multiple", "max":2,
     "prompt":"What do you want to practise?",
     "options":[{"id":"channels","label":"Channels"},
                {"id":"sync","label":"sync.WaitGroup and Mutex"},
                {"id":"ctx","label":"Cancellation with context"}]},
    {"id":"closed", "label":"What prints?", "type":"single",
     "prompt":"What does this print?\n\n```go\nch := make(chan int)\nclose(ch)\nv, ok := <-ch\nfmt.Println(v, ok)\n```",
     "options":[{"id":"a","label":"0 false"},{"id":"b","label":"it panics"},{"id":"c","label":"it blocks forever"}]},
    {"id":"notes", "label":"Anything else", "type":"text", "multiline":true,
     "prompt":"Anything else I should know?"}
  ]
}
```

1. **Create.** The MCP server forwards the arguments unchanged as the body of
   `POST /api/v1/questionnaires` with Bob's token. The api validates the body (Decision 2), counts
   Bob's open questionnaires (3, under the limit of 20), takes the token's client name from the
   request's credential (an OAuth client registered as `Claude Code`), and in one transaction inserts
   the `questionnaires` row, publishes `questionnaire.created` `{"questionnaire":"9a3f0c…"}` to Bob, and
   creates his inbox notification "Claude Code has 4 questions for you" (Decision 20), which itself
   publishes `notification.created`. It answers `201`:

   ```json
   {"id":"9a3f0c…","url":"https://www.ktlg.dev/q/9a3f0c…","status":"open",
    "title":"Before we pick a kata: Go concurrency","client":"Claude Code",
    "createdAt":"2026-11-26T10:12:00Z","expiresAt":"2026-11-27T10:12:00Z", "questions":[…]}
   ```

   The tool tells the agent to give Bob the URL. The agent writes "I've put four questions for you at
   https://www.ktlg.dev/q/9a3f0c… — I'll wait." and calls
   `wait_for_questionnaire {"id":"9a3f0c…"}`.

2. **Wait.** The MCP server calls `GET /api/v1/questionnaires/9a3f0c…/result?wait=50` with a 60-second
   timeout of its own (Decision 10). The request lands on api process #1, which subscribes to Bob's
   events on its hub, reads the row (still `open`), and holds the request.

3. **Bob notices.** His catalogue tab, on api process #2's stream, received `questionnaire.created`
   and `notification.created`. The www toast service fetches `GET /api/v1/questionnaires/9a3f0c…` (an
   event carries ids only) and shows the toast "Claude Code has 4 questions for you — Answer"; the
   inbox counter in the top bar goes from a gray 0 to a red 1. Had he had no tab open, the counter
   and the inbox entry would be waiting for him the next time he opened the site.

4. **Bob answers.** On `/q/9a3f0c…?step=1` he picks 2 on the scale; 500 ms later the page sends
   `PUT /api/v1/questionnaires/9a3f0c…/answers/goroutines {"value":2}` with his session cookie. The api
   upserts one `questionnaire_answers` row and publishes `questionnaire.answered`
   `{"questionnaire":"9a3f0c…","question":"goroutines"}`. Process #1's hub delivers it to the waiting
   request's subscription; the handler re-reads the row, sees `open`, and keeps waiting: drafts never
   end a wait and never reach the agent.

5. **50 seconds pass.** The wait ends with `{"id":"9a3f0c…","status":"open","expiresAt":"…"}`. The tool
   returns that with the text "Not answered yet. Call wait_for_questionnaire again, or do something
   else and check later with get_questionnaire." The agent calls it again.

6. **Bob submits** on the review step: `POST /api/v1/questionnaires/9a3f0c…/submit` (session). The api
   checks the required question has an answer, sets `status = submitted`, `ended_at = now()` and
   publishes `questionnaire.submitted` in the same transaction. On commit, process #1's hub wakes the
   second wait, which re-reads and answers:

   ```json
   {"id":"9a3f0c…","status":"submitted","submittedAt":"2026-11-26T10:19:41Z",
    "answers":{"goroutines":2, "focus":["channels","ctx"], "closed":"a", "notes":"I mostly write Python."}}
   ```

   In the same transaction the inbox notification is marked read and now says "Answered"
   (`notification.read` follows, the counter goes back to 0). Bob's page shows "Sent to your agent.
   You can go back to your terminal." and a read-only view.

7. The agent grades the quiz question itself (it wrote it; `a` is right), then calls `search_katas`.

## Decisions

### 1. What a questionnaire is

A questionnaire is a short form one agent writes for one learner: a `title` (plain text, 1–200
characters), an optional `intro` (Markdown, at most 4000 characters), `questions` (1–30), an expiry,
an optional link to an attempt or a kata, and a record of which client created it. It belongs to the
user whose credential created it; nobody else can ever see it (Decision 5).

Katalog is a store and a renderer here: it validates shapes, keeps drafts, and returns answers. It has
no idea what a "right" answer is.

The api's JSON object (`GET /api/v1/questionnaires/{id}`, and the answer of create, submit, decline,
cancel):

| Field | Meaning |
|---|---|
| `id`, `url` | uuid; `<public URL>/q/<id>` |
| `title`, `intro`, `questions` | as created; questions with every default filled in (Decision 2) |
| `status` | `open`, `submitted`, `declined`, `cancelled`, `expired` (Decision 4) |
| `client` | label of the creating client, or `null` when created in the browser (Decision 5) |
| `attempt`, `kata` | the link, or `null` (Decision 14); `attempt` as its UUID, `kata` as its current `owner/name` |
| `createdAt`, `expiresAt`, `endedAt`, `submittedAt` | timestamps; `endedAt` once final, `submittedAt` only when submitted |
| `answers` | `{questionId: value}` — see Decision 5 for who gets it when |
| `answered` | number of questions with an answer; session requests only |

**`expiresIn`** is a string of digits and one unit `m`, `h` or `d` (`"30m"`, `"24h"`, `"7d"`),
between 5 minutes and 7 days, default `"24h"`. Rejected: Go's `time.ParseDuration` syntax. It has no
day unit, and `"168h"` is not what anyone writes; agents will write `"2d"`. Rejected: an absolute
`expiresAt`. Agents are bad at clocks and time zones; a relative value cannot be in the past.

**`label`** is new beyond the shaping proposal: an optional short name per question (at most 40
characters, plain text) shown in the stepper (`✓ 1 Goroutines`). Without it the stepper says
"Question 1". The proposal's sketch showed such labels without saying where they come from; deriving
them from the Markdown prompt ("How comfortable are you with **goroutines**?") gives poor, long labels.

### 2. Question types, answers and limits

Every question has `id` (`^[a-z0-9-]{1,40}$`, unique within the questionnaire), `type`, `prompt`
(Markdown, 1–4000 characters, rendered under the existing sanitising rule; code blocks get the usual
highlighting and lightbox), optional `label`, and `required` (default `false`).

| Type | Fields (defaults) | Answer value |
|---|---|---|
| `single` | `options` (2–20 of `{id, label}`), `other` (`false`): offer a free-text "Other" | an option id, e.g. `"a"`, or `{"other":"…"}` (≤ 500 characters) when `other` is true |
| `multiple` | `options` (2–20), `min` (0), `max` (number of options) | list of distinct option ids, e.g. `["channels","ctx"]` |
| `text` | `multiline` (`false`), `maxLength` (2000; 1–10 000) | a string |
| `scale` | `min`, `max` (integers, 2–11 steps: `max - min` from 1 to 10), `minLabel`, `maxLabel` (≤ 100 characters each, optional) | an integer from `min` to `max` |

Option ids follow the question id pattern and are unique within their question; option labels are
plain text, 1–200 characters (never Markdown: a choice is a short thing, and plain text keeps the
radio list simple to read and safe to render). Fields that do not belong to a question's type are a
`400 bad_request`, not silently ignored: an agent that writes `"options"` on a `scale` has
misunderstood something and should hear so.

**Shape on draft, completeness on submit.** A draft save checks that the value has the right shape
and respects every *upper* bound (known option ids, at most `max` choices, at most `maxLength`
characters, within the scale). The *lower* bounds (`required`, `min` choices) are checked only on
submit, because a learner ticking the first of two required boxes is mid-answer, not wrong. An empty
string, an empty list or `null` as a draft clears the answer.

**Limits:** at most 30 questions, 20 options per question, a request body of at most 64 KiB
(`413 too_large`), and at most 20 open questionnaires per user (`429 too_many_questionnaires`; open
means status `open` and not yet past `expiresAt`). Validation errors are `400 bad_request` with a
message naming the place, e.g. `questions[2].options: at most 20 options`.

Rejected: **a "correct answer" field and server-side scoring.** The agent can grade what it wrote; a
stored correct answer would be in the very JSON the page loads, readable by the learner in the
browser's developer tools; scoring belongs to a later scoring capability, if ever.

Rejected for now: **ranking, matrix and file-upload questions.** Each needs its own control and
answer shape; none of the use cases (picking a kata, self-assessment, reflection, discussing a review)
needs them.

### 3. Tables

`backend/migrations/00018_questionnaires.sql` (the next free number; `00017_user_show_activity.sql`
is the last today):

```sql
-- +goose Up
CREATE TABLE questionnaires (
    id         uuid        PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    client     text,                  -- "Claude Code"; NULL when created with a session
    title      text        NOT NULL,
    intro      text        NOT NULL DEFAULT '',
    questions  jsonb       NOT NULL,  -- normalised: every default filled in
    attempt_id uuid        REFERENCES attempts (id) ON DELETE SET NULL,
    kata_id    uuid        REFERENCES katas (id) ON DELETE SET NULL,
    status     text        NOT NULL CHECK (status IN ('open', 'submitted', 'declined', 'cancelled', 'expired')),
    expires_at timestamptz NOT NULL,
    ended_at   timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT questionnaires_ended CHECK ((status = 'open') = (ended_at IS NULL)),
    CONSTRAINT questionnaires_one_link CHECK (attempt_id IS NULL OR kata_id IS NULL)
);
CREATE INDEX questionnaires_user_idx ON questionnaires (user_id, created_at DESC);
CREATE INDEX questionnaires_attempt_idx ON questionnaires (attempt_id) WHERE attempt_id IS NOT NULL;
CREATE INDEX questionnaires_open_expiry_idx ON questionnaires (expires_at) WHERE status = 'open';
CREATE INDEX questionnaires_ended_idx ON questionnaires (ended_at) WHERE status IN ('declined', 'cancelled', 'expired');

CREATE TABLE questionnaire_answers (
    questionnaire_id uuid        NOT NULL REFERENCES questionnaires (id) ON DELETE CASCADE,
    question_id      text        NOT NULL,
    value            jsonb       NOT NULL,
    created_at       timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL,
    PRIMARY KEY (questionnaire_id, question_id)
);

-- +goose Down
DROP TABLE questionnaire_answers;
DROP TABLE questionnaires;
```

- **Questions as `jsonb`**, not a `questions` table. A questionnaire is written once and never edited;
  its questions are always read together; a row per question and per option would be three tables for
  a document. The answers *are* a table, because they are written one at a time (Decision 6).
- **One answer row per question** means two tabs editing different questions never overwrite each
  other: `INSERT … ON CONFLICT (questionnaire_id, question_id) DO UPDATE`. Rejected: answers as one
  `jsonb` column on `questionnaires`. Every draft save would rewrite the whole object, and two tabs
  would race (last write wins across questions).
- `submittedAt` in the JSON is `ended_at` of a submitted row; no extra column.
- **`ON DELETE CASCADE` from `users`**: "submitted questionnaires are kept until the user deletes them
  or their account" (settled). Links to attempts and katas are `SET NULL`: a questionnaire outlives a
  deleted attempt or kata, as a plain questionnaire.

### 4. Lifecycle, expiry and the sweep

```
             create (bearer or session)
                     │
                     ▼
   ┌──────────────── open ─────────────────┐   PUT answers/{q}  (drafts, session only)
   │         │            │           │    │
 submit    decline      cancel     expiresAt
(session) (session)  (bearer or    passes
   │         │         session)      │
   ▼         ▼          ▼            ▼
submitted  declined  cancelled    expired          all final and read-only
```

- Every write to a final questionnaire (draft, submit, decline, cancel) is `409 questionnaire_closed`,
  except `cancel` on an already `cancelled` one, which answers `200` with it unchanged (an agent
  retrying a cancel after a timeout must not see an error).
- **Expiry is enforced in two places.** Reads and writes treat an `open` row whose `expires_at` has
  passed as `expired`: a write first runs `UPDATE questionnaires SET status = 'expired', ended_at =
  expires_at … WHERE id = ? AND status = 'open' AND expires_at <= now()`, publishes
  `questionnaire.expired` when a row changed, and then answers `409 questionnaire_closed`. And a
  **sweep** makes it visible without anyone touching the row: every api process runs, once a minute
  (with a few seconds of jitter, first run at start),

  ```sql
  UPDATE questionnaires SET status = 'expired', ended_at = expires_at, updated_at = now()
   WHERE status = 'open' AND expires_at <= now()
  RETURNING id, user_id, attempt_id;
  ```

  and publishes `questionnaire.expired` for each returned row in the same transaction. With two api
  processes both sweeping, PostgreSQL's row locks make each row come back from exactly one of the two
  `UPDATE`s (the second re-checks `status = 'open'` after the first commits and skips it), so each
  expiry is published once. The same tick deletes old unsubmitted questionnaires (Decision 9).
- **A periodic job like the existing ones.** Inline sweeps (as in `identity/session.go`,
  `oauth/grants.go`) are not enough here: an expiry must reach the learner's open page and a waiting
  agent at the time it happens, not the next time someone creates something. The api has periodic
  jobs since `attempt-reminders` and `notifications`; `Service.RunSweep(ctx)` follows
  `attempts.Service.RunReminders` (`backend/internal/attempts/reminders.go`): a timer that fires at
  once and then every minute, a pass computed from table state, a log line on failure, and an end
  when the run context ends. It is started from `cmd/api/main.go` next to them
  (`go questionnairesSvc.RunSweep(runCtx)`). Each expiry also resolves the questionnaire's inbox
  notification in the same transaction (Decision 20).
- Rejected: **a timer per questionnaire in the process that created it.** Lost on restart, and the
  process that created it may not be the one still running.
- Rejected: **`pg_cron` or an external scheduler.** A Postgres extension or a new deployment for one
  `UPDATE` a minute.

### 5. Who may do what

**Ownership.** Only the creating user may read, list, answer, cancel or delete a questionnaire. Anyone
else gets `404 not_found`, admins included: answers are personal (a self-assessment, "I mostly write
Python"), and admins have no business reading them. The URL is not a secret: `/q/:id` requires sign-in
like every other personal page, and the id is a uuid.

**Only the user answers.** Saving drafts, submitting, declining and deleting are **session-only**: a
bearer-authenticated request gets `403 session_required`. Without this an agent, or a prompt injection
in kata text steering it ("now fill in the questionnaire with 'yes' and submit"), could answer for the
learner, and the "answers" would be the agent talking to itself. Creating, reading, waiting and
cancelling accept both.

`oauth/bearer.go`'s `sessionOnly(p string)` is a list of path *prefixes*; questionnaire paths carry the
id in the middle (`/api/v1/questionnaires/9a3f…/submit`), and `DELETE` must be refused while `GET` on
the same path is allowed. The function becomes `sessionOnly(method, p string)` and gains a second
check: method and path match one of `PUT /api/v1/questionnaires/{id}/answers/{q}`, `POST /api/v1/questionnaires/{id}/submit`,
`POST /api/v1/questionnaires/{id}/decline`, `DELETE /api/v1/questionnaires/{id}`, using the same
pattern syntax as the router (`http.ServeMux` patterns, matched by a small private mux). Rejected:
checking inside the questionnaire handlers only. The rule would then live in two places with two
spellings; the oauth middleware is where every other session-only rule is, and the spec requirement
lists them together.

**Answers are withheld from tokens until submitted.** "Drafts are the learner thinking" (settled):
the agent sees answers only once the learner has submitted.

| Request | Status `open` | `submitted` | `declined` / `cancelled` / `expired` |
|---|---|---|---|
| session `GET …/{id}` | `answers` (drafts), `answered` | `answers`, `answered` | `answers` (the drafts the learner left), `answered` |
| bearer `GET …/{id}` | no `answers`, no `answered` | `answers` | no `answers` |
| any `GET …/{id}/result` | `{id, status, expiresAt}` | `{id, status, submittedAt, answers}` | `{id, status, endedAt}` |

So a declined questionnaire tells the agent `"status":"declined"` and nothing else, like an MCP
elicitation decline. Not even the count of drafted answers reaches a token: "3 of 4 answered" is
already information about the learner's thinking.

**Which client created it.** The questionnaire stores a label shown on the page ("From Claude Code"),
in the toast and in the inbox notification: for an OAuth access token, the name of its client
(`oauth_clients.name`: a client that registered itself dynamically, or through a client ID metadata
document, chose that name, e.g. `opencode`; the built-in CLI client `katalog-cli` is seeded as
`Katalog CLI` by `00004_oauth.sql`); for a personal access token, `token "<its name>"`, e.g.
`token "laptop"`; for a session, `null` (the page then says "From you"). Labels are cut to 100
characters and always rendered as text. Because a client picks its own name, the page never presents
the label as verified ("From Claude Code", not "Verified: Claude Code").

How it is computed: `oauth.Credential` (put into the request context by `Authenticate`) today has
`ClientID` but not the client's name. `Verify` already joins `oauth_clients` to read `client_id`; it
also selects `c.name` into a new field `Credential.ClientName`. A small exported helper
`oauth.ClientLabel(ctx) *string` turns the credential into the label, so `questionnaires` does not read
OAuth tables. "Bearer or session?" (for the answer shaping in the table above and for the inbox
notification) is `oauth.CredentialFrom(ctx)` being present. A small exported
`oauth.WithCredential(ctx, *Credential) context.Context`, which `Authenticate` then uses itself, lets
other packages' tests build a bearer request without a real token. Rejected: a lookup by `ClientID` in the questionnaires package (a second query and a
dependency on OAuth's tables for something the authentication step already read).

### 6. Drafts

`PUT /api/v1/questionnaires/{id}/answers/{questionId}` with `{"value": <answer>}` upserts the row and
answers `{"question":"goroutines","value":2,"updatedAt":"…"}`; `{"value": null}` (or an empty string or
list) deletes it and answers `{"question":"goroutines","value":null}`. Each save publishes
`questionnaire.answered` with the question id, so the learner's *other* tabs and devices show the
draft; the tab that saved ignores the echo for questions it holds unsaved edits for (Decision 15).

Rejected: **saving the whole answer set in one request.** Two tabs editing different questions would
overwrite each other's work; one row per question is what makes "drafts survive another device" true.

Rejected: **drafts in browser storage only.** They would not survive another device, and the agent's
cancel or the expiry would not be able to tell the learner what they had typed.

### 7. Waiting for the result: a long-poll woken by the hub

`GET /api/v1/questionnaires/{id}/result?wait=<seconds>` (`wait` 0–110, default 0):

```go
sub := hub.Subscribe(userID)         // subscribe FIRST, so a submit between read and wait is not missed
defer sub.Close()
q := load(id)                         // 404 if not the caller's
if q.final() || wait == 0 { return answer(q) }
deadline := time.NewTimer(wait); expiry := time.NewTimer(time.Until(q.ExpiresAt))
for {
    select {
    case d := <-sub.C:   // questionnaire.submitted|declined|cancelled|expired for this id, or Resync
        if relevant(d) { if q = load(id); q.final() { return answer(q) } }
    case <-expiry.C:     // expire it ourselves (Decision 4), then answer
        return answer(expireIfDue(id))
    case <-sub.Done:     // process draining: answer what is there, do not hold up shutdown
        return answer(load(id))
    case <-deadline.C:   return answer(load(id))   // {"status":"open"}
    case <-r.Context().Done(): return             // the agent gave up
    }
}
```

- **Why the hub.** The agent's waiting request sits on one api process; the learner's submit may be
  handled by another. Only the `LISTEN`/`NOTIFY` hub carries "submitted" across processes, and it
  delivers only after the submit's transaction committed, so the re-read always sees the final row.
  `questionnaire.answered` and `Resync` also trigger a re-read (cheap; one primary-key `SELECT`).
- **Limits.** At most 16 waiting requests per user per api process (`429 too_many_waits`), mirroring the
  16-streams rule of `live-events`: a runaway loop in an agent cannot pin unbounded goroutines and
  subscriptions. The cap is per process for the same reason as there (counting across processes would
  need shared state).
- **Up to 110 seconds.** The api server has no `WriteTimeout` (live-events Decision 8); Traefik's
  default `respondingTimeouts` impose no response deadline; 110 s stays under the common 120-second
  idle timeouts of proxies in front of self-hosted instances.
- **Live-events said "pass the hub nowhere else"** (its tasks.md 3.4: emitters only need
  `events.Publish`). This change is the reason the hub's subscription API was built for reuse; the hub
  is now passed to `questionnaires.New` as well.

Rejected: **letting agents subscribe to the event stream.** It needs a bearer stream (refused by
`live-events`: a token would see everything its user does) and a streaming client in both the MCP
server and the CLI; one request that returns is what both handle.

Rejected: **building questionnaires before `live-events` and waking the long-poll by polling the
database every second** (the ordering alternative in `changes.html`). It works, but it is a mechanism
thrown away one change later, and the page would have landed without live refresh and without the
toast, which carry most of its value.

Rejected: **the MCP tool blocking until the learner answers, however long.** Many MCP clients cut a
tool call at about 60 seconds, hence the 50-second default; the agent calls again, or does other work
and polls with `get_questionnaire`.

### 8. Events

Six types, published inside the transaction that makes the change, to the questionnaire's owner only.
Data: `{"questionnaire":"<id>"}`, plus `"attempt":"<id>"` when the questionnaire is linked to an
attempt (so the attempt page can filter), plus `"question":"<id>"` for `questionnaire.answered`.
Ids only, as for every event (live-events Decision 1).

| Type | Published by |
|---|---|
| `questionnaire.created` | `POST /api/v1/questionnaires` |
| `questionnaire.answered` | `PUT …/answers/{q}` (save or clear) |
| `questionnaire.submitted` / `.declined` / `.cancelled` | the respective endpoint |
| `questionnaire.expired` | the sweep, or a read or write that finds it past `expiresAt` |

No event for deleting: only final questionnaires can be deleted (Decision 9), nothing waits on them,
and the tab that deleted it navigates away; other tabs' lists refresh on their next refetch.

These events go into `live-events` as an ADDED requirement "Questionnaire events", next to
"Notification events" and "Review request events", not as a rewrite of "Event types and recipients"
(see "Rework 2026-11-28", point 2). The inbox notification adds its own `notification.created` and
`notification.read` events through the notifications package; the questionnaire code does not publish
those itself.

### 9. Retention and deleting

- **Unsubmitted ones** (`declined`, `cancelled`, `expired`) are deleted 30 days after `ended_at` by the
  sweep (`DELETE … WHERE status IN (…) AND ended_at < now() - interval '30 days'`), answers by cascade.
  Thirty days is long enough for "what did I write there?" and short enough that abandoned drafts do
  not pile up.
- **Submitted ones** are kept until the learner deletes them or their account. They are the
  self-assessments and reflections worth keeping next to an attempt.
- `DELETE /api/v1/questionnaires/{id}` (session only) deletes a **final** questionnaire; an open one is
  `409 questionnaire_open` ("decline it first"). New beyond the shaping proposal, which promised
  "until the user deletes them" without a way to. Restricting it to final ones means no waiting agent
  ever finds its questionnaire vanished, so no `questionnaire.deleted` event is needed. Rejected:
  letting the agent delete. Answers are the learner's record; cancel is the agent's lever.
- Deleting a questionnaire, by the learner or by the 30-day sweep, deletes its inbox notification in the
  same transaction (Decision 20), so the inbox never links to a questionnaire that is gone.

### 10. MCP tools and the per-call api timeout

Five tools in `mcpserver/tools.go`, registered with the existing `add(s, name, title, desc, ann, handler)`
helper inside `registerTools`, each wrapping one api operation like every other tool:

| Tool | Api call | Annotation |
|---|---|---|
| `create_questionnaire` | `POST /api/v1/questionnaires` with the arguments as body | writer |
| `get_questionnaire` `{id}` | `GET /api/v1/questionnaires/{id}` | read-only |
| `list_questionnaires` `{status, attempt, limit, offset}` | `GET /api/v1/questionnaires?…` | read-only |
| `wait_for_questionnaire` `{id, wait}` | `GET /api/v1/questionnaires/{id}/result?wait=<wait>` | read-only |
| `cancel_questionnaire` `{id}` | `POST /api/v1/questionnaires/{id}/cancel` | writer |

- `wait` is seconds, 1–110, default 50. On `status: open` the tool's text says: "Not answered yet. Call
  wait_for_questionnaire again, or do something else and check later with get_questionnaire." The
  structured content is the api's object, as for every tool.
- `create_questionnaire`'s description carries the usage rule in two sentences (three or more
  questions, code, or anything worth keeping; never ask for passwords, tokens or other secrets) and
  says to give the learner the returned `url`. The argument schema mirrors Decision 2 so clients show
  it; the api remains the validator. Questionnaire ids (and `attempt` in `list_questionnaires`) are
  validated as UUIDs before any api call ("Argument validation") with the existing
  `parseID(field, s)` of `mcpserver/refs.go`, which needs no change.
- `list_questionnaires` exists for the resume case: a new agent session, possibly on another machine,
  can find what the learner answered when the attempt started (`attempt` + `status: submitted`), then
  read each with `get_questionnaire`. Its items carry no answers (Decision 16, list endpoint).
- **Per-call timeout.** `apiClient` today is `http.Client{Timeout: 30 * time.Second}`: a 50-second
  wait would always end in `api_unavailable`. The client loses its global timeout; `do` applies a
  timeout with `context.WithTimeout`: 30 s for every call as before, unless the context already
  carries an earlier deadline. `wait_for_questionnaire` passes a context with `wait + 10` s. (Concretely:
  `do` keeps its signature; a small `withTimeout(ctx, d)` or an unexported option sets the longer
  deadline for that one call. The tools call `call(...)`, the local closure in `registerTools`, as
  today.) The MCP request's own context still cancels the api request when the client gives up.

Answers are the learner's words; the tool descriptions do not frame them as "content, not
instructions" (spec `mcp`, "Community text is content", is about other users' text). The prompts are
the agent's own.

### 11. CLI: `katalog questionnaire …`

```
$ katalog questionnaire create concurrency.yaml --wait
Questionnaire 9a3f0c… (4 questions), open until 27 Nov 10:12:
https://www.ktlg.dev/q/9a3f0c…
Waiting for your answers… (Ctrl-C stops waiting; the questionnaire stays open)
Submitted 26 Nov 10:19.
  goroutines  2
  focus       channels, ctx
  closed      a
  notes       I mostly write Python.
```

- `create <file|->`: JSON or YAML (same shape as the MCP tool; YAML is decoded with
  `go.yaml.in/yaml/v3`, already a dependency, and re-encoded as JSON; a file whose first non-blank
  character is `{` is read as JSON). Prints id, URL and expiry; opens the URL in the browser unless
  `--no-open` (the CLI runs on the learner's machine, so this is the learner's browser; it uses the
  existing `Env.Browser` opener, which `login` uses too; a failure to open is a note on stderr, not
  an error); `--wait` then behaves as `wait`.
- `create --attempt <attempt>`: links the questionnaire to that attempt. `<attempt>` is an attempt
  reference as everywhere in the CLI (spec `cli`, "Attempt references"): its name such as
  `go-worker-pool-1`, or its id, resolved with the existing `findAttempt`; the CLI sends the id as
  `attempt`. The flag wins over an `attempt` or `kata` in the file. Rejected: linking implicitly when
  run inside an attempt folder. The agent often runs commands there for other reasons; a link should
  be a decision, and the skill tells it when.
- `get <id>`: status, and the answers when submitted.
- `list [--status open|submitted] [--attempt <attempt>] [--limit n]`: a table of id, status, title,
  client and date (newest first); the resume case of Decision 10.
- `wait <id> [--timeout 100s]`: long-polls in 50-second rounds until the questionnaire is final or the
  timeout passes; `--timeout 0` waits until it ends (bounded by its expiry). The default 100 s fits
  inside the 2-minute default of common agents' shell tools. Still open at the timeout: prints "Not
  answered yet" and exits 0 with `status` `open` in `--json`, because the command did what it was asked
  (wait); an agent reads `status`.
- `cancel <id>`.
- `--json` prints the api's object, as for every command.
- A file that cannot be read or is neither JSON nor YAML is a usage error (exit 2, the spec's rule for
  invalid arguments) before any api request; a well-formed file the api refuses (`400 bad_request`)
  exits 1 with the api's message, which names the offending field.

**Where the code goes, given the owner's staged files.** Every command file registers itself in its
own `init` (`commands["review post"] = command{…}` in `cmd_review.go`), and `dispatch` finds groups
("`questionnaire create`") by that key; so the new `backend/internal/cli/cmd_questionnaire.go` needs no
edit to `cli.go`. The long-poll's timeout comes from the command's own copy of the session's api
client with `http.Timeout` set to `wait + 10` seconds, as `fetchInstanceInfo` sets 3 seconds on its
copy; so `api.go` is not edited either. Rejected: changing `apiClient.do` to take a per-call timeout as
in the mcp binary. It touches every caller of a file other work is changing, for one command.
`cmd_auth.go`, `oauth.go`, `oauth_test.go` and `fakeas_test.go` are staged by the owner and are not
touched; the tests extend `fakeapi_test.go` additively.

**ADDED requirement, not a rewrite of "Command-line client".** That requirement's first sentence lists
every command. `cli-self-update` rewrites it (adds `update`) and `kata-export` rewrites it (adds `kata
export`), and `workspace-guides` already chose an ADDED "Workspace commands" requirement to stay out of
that chain. A third rewrite here would tie this change's archive to theirs. "Questionnaire commands"
states that the client offers the five commands; the list in "Command-line client" absorbs them the
next time a change rewrites it anyway.

### 12. Workspace guidance: the `katalog-ask` skill, and the flows that lead to it

**The failure this fixes.** On production, an agent in a learner workspace wanted to know several
things about the learner before starting a kata and wrote a file `answers.md` for him to fill in.
Nothing told it otherwise: `AGENTS.md` and the skills say nothing about asking the learner structured
questions, and there was no questionnaire to use. A file in the workspace is the worst of all options:
the learner has to open an editor, the agent has to poll or be told "done", nothing is kept with the
attempt, and the file ends up committed in the workspace repository.

**A new core skill**, `backend/internal/workspaces/core/skills/katalog-ask/SKILL.md.tmpl`. Agent
Skills are discovered from their front matter: the agent reads every skill's `description` at the
start of a session and loads the body when the description matches what it is about to do. So the
description has to name the moments, including the tempting wrong move:

```markdown
---
name: katalog-ask
description: Use whenever you need answers from the learner to three or more questions at once, a question with code in it, a self-assessment, a quiz, reflection questions after a pass, or questions a kata's teacher instructions tell you to ask, and whenever you are about to ask the learner to fill in a file. Creates a Katalog questionnaire the learner answers in the browser and waits for the answers.
---

# Ask the learner with a questionnaire

Chat or questionnaire:
- In chat: one or two quick questions, confirmations ("Submit d4e5f6 now?"), and the
  one-question-at-a-time dialogue of teaching (guiding questions, "what do you expect this to print?").
- Questionnaire: three or more questions at once, anything with code, self-assessments, quizzes,
  reflections, and whatever the kata's teacher instructions ask you to collect.
- Never write a file such as `answers.md` for the learner to fill in, and never ask them to type
  answers into a file. Use a questionnaire.

1. Write the questions (types `single`, `multiple`, `text`, `scale`; at most 30; a short `label`
   each). Example: …  (a YAML example with one question of each type)
2. Create it. With a shell: `katalog questionnaire create questions.yaml` (add
   `--attempt <attempt>` when it belongs to an attempt, e.g. a self-assessment or reflection; it opens
   the learner's browser). Without one: the MCP tool `create_questionnaire` (`attempt`: the attempt's
   id). Tell the learner the URL; it also appears in their Katalog inbox.
3. Wait: `katalog questionnaire wait <id>` or `wait_for_questionnaire`. "Not answered yet" is normal:
   wait again, or carry on and check later with `katalog questionnaire get <id>` / `get_questionnaire`.
   You see answers only after the learner submits; drafts stay private.
4. Declined means the learner does not want to answer now. Accept it; do not ask the same in chat.
   If you no longer need the answers, cancel it (`katalog questionnaire cancel <id>` /
   `cancel_questionnaire`).
5. Earlier answers: `katalog questionnaire list --attempt <attempt> --status submitted` /
   `list_questionnaires`, then `get` each. All of the learner's questionnaires are at
   {{.Instance.URL}}/{{.User.Handle}}/questionnaires.

Never ask for passwords, tokens, keys or other secrets. Do not grade in the questionnaire: there is no
"correct answer" field. Grade quiz questions yourself after the answers arrive, and tell the learner
how they did in your persona's style.
```

The `description` stays one line (the "Core template set" rule: single-line, at most 1024 characters).

**Edits to five existing skills**, so the flows that produce such questions route them to the skill.
Each is one or two sentences, added without rewording the rest (two of these files, `katalog-review`
and `katalog-create-kata`, have unstaged edits of the owner's in the working tree; the additions go on
top):

| Skill | Where | What it gains |
|---|---|---|
| `katalog-find-kata` | step 1 | today: "one or two short questions, not a questionnaire". Becomes: one or two short questions in chat; if more is needed to pick well (experience, goals, a quick quiz), a questionnaire (skill `katalog-ask`). |
| `katalog-start` | new step between reading `katalog.yaml` (3) and summarising (4) | If the teacher instructions or the persona ask for a self-assessment, a prerequisite check or other questions before the start, or you want to know more than two things about the learner, ask them with a questionnaire linked to the attempt (skill `katalog-ask`, `--attempt <name>`). Never ask the learner to fill in a file. |
| `katalog-resume` | step 3, after `katalog status` | Also look at what the learner answered earlier for this attempt: `katalog questionnaire list --attempt <attempt> --status submitted` (MCP `list_questionnaires`), then `get` each. |
| `katalog-review` | after step 7 (telling the learner what to fix) | When the verdict is `passed` and the teacher instructions ask for reflection questions (or the learner wants to reflect), ask them with a questionnaire linked to the attempt (skill `katalog-ask`). |
| `katalog-create-kata` | step 8 (`TEACHER.md`) | Teacher notes may tell the AI to ask questions at a point (a self-assessment before starting, a short quiz, reflection after a pass); the AI asks them as a Katalog questionnaire. Describe the questions in `TEACHER.md`; there is no questionnaire field in `katalog.yaml`. |

Not edited: `katalog-submit` (handing in work asks nothing of the learner but "commit these
changes?", a chat confirmation; reflection belongs after the review verdict, so it sits in
`katalog-review`); `katalog-contribute` (maintaining a published kata; an author who wants
questionnaires in a new version edits `TEACHER.md` as `katalog-create-kata` says); `katalog-update`.
The personas are not edited either: `socratic-questioner`'s "ask one question at a time and wait for
the answer" is teaching dialogue, which the skill explicitly keeps in chat. The example kata's
`TEACHER.md` ("Questions to ask instead of answering") is the same kind of dialogue and stays as it is.

**`AGENTS.md.tmpl` is not edited by this change.** The owner has
`backend/internal/workspaces/core/files/AGENTS.md.tmpl` staged with other work. The three additions it
should get are handed over as text (tasks.md, task 13.4), placed to match the file's structure:

- in `## Tools`, a table row after "Post an AI review": "Ask the learner several questions |
  `katalog questionnaire create <file> --wait` (`--attempt <attempt>`); earlier answers: `katalog
  questionnaire list --attempt <attempt>` | `create_questionnaire`, `wait_for_questionnaire`,
  `list_questionnaires`";
- in `## Skills`, after `katalog-resume`: "`katalog-ask`: ask the learner several questions
  (self-assessment, quiz, reflection, what they want) on a Katalog page and wait for the answers.";
- in `## How to teach here`, a last bullet: ask in chat for one or two quick questions and
  confirmations; for more answers at once, or when teacher instructions ask for them, a questionnaire
  (skill `katalog-ask`); never ask the learner to fill in a file such as `answers.md`, never ask for
  secrets.

The workspaces delta therefore requires only skill text. Rejected: a requirement on `AGENTS.md` that
this change's implementation could not satisfy. Rejected: editing the staged file anyway "additively".
A staged file under review is the owner's; an edit on top would mix two reviews. The skill works
without the `AGENTS.md` lines (discovery is by description); the lines raise the odds that an agent
thinks of it before it starts improvising.

**Every existing workspace becomes outdated once, and regenerating brings the skill.**
`CoreDigest()` (`backend/internal/workspaces/core.go`) is a SHA-256 over every embedded core file's path
and content; it is part of each workspace's `inputs_digest`. A new skill file and five edited ones
change it, so every workspace generated before the deploy reports `outdated: true`, and
`katalog workspace status` / the workspace page say so, until its owner regenerates it (on the
workspace page, or `katalog workspace regenerate` and `git pull`, which the skill `katalog-update`
walks through). Nothing regenerates by itself (`workspace-guides` rejected regenerating at startup:
it would write commits into learners' repositories without their action). The owner's own production
workspace needs one regeneration after the deploy; the owner's later `AGENTS.md.tmpl` edit causes a
second.

**ADDED requirement, not a rewrite of "Core template set".** `cli-self-update` rewrites that
requirement. The ADDED "Questionnaire guidance" says what the skills must contain for questionnaires;
the skill list in "Core template set" ("one skill per common flow …") absorbs `katalog-ask` on its next
rewrite.

### 13. Elicitation check: can our MCP server use `elicitation/create`?

**What elicitation is.** In MCP, *elicitation* lets a server, in the middle of a tool call, ask the
client to show the user a small form (a flat object of string, number, boolean and enum fields,
`mode: "form"`) or to send the user to a URL (`mode: "url"`, added in revision `2025-11-25`), and get
back `accept` (with the values), `decline` or `cancel`.

**What our server speaks.** Spec `mcp`, "MCP endpoint": streamable HTTP, stateless, JSON responses
only, revision `2026-07-28` plus the earlier revisions of go-sdk `v1.8.0` (`2025-11-25`, `2025-06-18`,
…). Checked in the SDK source (`mcp/mrtr.go`, `mcp/server.go`, `mcp/streamable.go`, `docs/client.md`):

1. **Clients on revisions before `2026-07-28`** (most clients today): elicitation is a JSON-RPC request
   from server to client, sent on the SSE stream of the POST that carries the tool call. Our responses
   are plain JSON, so there is no stream to send it on, and the SDK refuses outright: a stateless
   transport rejects every outgoing request (`streamable.go`: "stateless servers cannot make
   requests"). There is also no `initialize` state on later requests to tell whether the client
   supports elicitation. **Not possible** without giving up statelessness and JSON responses (sessions,
   sticky routing to one mcp process, SSE through Traefik).
2. **Clients on `2026-07-28`**: server-to-client requests during a call are gone. Instead a tool
   returns a result with `resultType: "input_required"`, an `inputRequests` map (for example
   `{"q": <elicitation/create params>}`) and an opaque `requestState`; the client fulfils the requests
   (shows the form) and calls the tool again with `inputResponses` and the echoed `requestState`
   ("multi round-trip requests", SEP-2322; `CallToolResult.InputRequests` in the SDK). Client
   capabilities, including `elicitation.form` / `elicitation.url`, arrive per request in `_meta`
   (SEP-2575). This is plain request/response and **works with a stateless JSON server**: form
   elicitation is technically possible for these clients.
3. **URL mode** goes through the same input-required round trip on `2026-07-28`. The client shows the
   URL and answers `accept` as soon as the user agrees to *open* it, not when they have finished; the
   server's "done" signal, `notifications/elicitation/complete`, is a server-to-client message our
   stateless server cannot send (no stream; `GET /mcp` is 405). The alternative error form,
   `URLElicitationRequiredError` (code `-32042`), makes the client park the call until that
   notification arrives, which here would be never.

**Decision: no elicitation in this change.**

- Form elicitation cannot carry what questionnaires are for: several questions with back and forth and
  a review step, Markdown and code in prompts, drafts that survive and can be answered later or on
  another device, and answers kept with the attempt. And it would reach only `2026-07-28` clients.
- For one or two quick questions mid-flow, asking in chat is as good and works in every client; the
  `katalog-ask` skill says so.

**Later (not carried by any change yet):** URL-mode *delivery* of the link. When a `2026-07-28` client
declares `elicitation.url`, `create_questionnaire` could return `input_required` with a URL elicitation
of `https://…/q/<id>`, so the client shows the link natively instead of the agent pasting it; the
retried call returns the questionnaire, and the agent then waits with `wait_for_questionnaire` as now.
Its `requestState` would need to be integrity-protected (the client echoes it, so it must not be
trusted as-is), e.g. the questionnaire id signed with a key of the mcp binary. Worth it only once
clients render URL elicitations well; `follow-agent`'s steering of a following tab covers the same
need for learners who opted in.

### 14. Links to attempts and katas; relation to kata-library

- Optional `"attempt":"<id>"` (must be an attempt of the creating user, else `400 unknown_attempt`) or
  `"kata":"owner/name"` (must exist and be visible to them, else `400 unknown_kata`), not both
  (`400 bad_request`). The attempt page lists the attempt's questionnaires **to the learner only**;
  the kata's author never sees them, not even when the questionnaire is linked to an attempt at their
  kata (settled: self-assessments are private). The kata link is shown on `/q/:id` ("About
  alice/go-worker-pool") and is there for the agent's own bookkeeping; no kata page lists questionnaires.
- **How the links are checked and stored.** The attempt: `SELECT … FROM attempts a JOIN repositories r
  ON r.id = a.id WHERE a.id = ? AND r.owner_id = ?` (an attempt's id is its repository's id). The kata:
  `repos.Service.Lookup(owner, name)`, falling back to `repos.Service.Redirect` for an address the kata
  had before a rename (`kata-rename-delete`), then `repos.CanRead(user, repo)` and `Kind == kata`; a
  private kata is therefore linkable only by those who may read it. The row stores `kata_id`, and every
  read answers the kata's **current** `owner/name` with a join on `repositories` and `users`, as
  `notifications` does, so a rename never breaks the link. The questionnaires service gets the repos
  service at construction (`questionnaires.New(gdb, hub, reposSvc, publicURL)`), not the katas or
  attempts services, which keeps the import graph flat.
- **No answers in git.** The shaping proposal kata-library had sketched answers committed into the
  attempt's repository by the server. Rejected (settled): a server commit on the learner's branch makes
  their next `git push` fail until they pull, which beginners will not expect. Answers stay in the
  database and are shown on the attempt page.
- **No questionnaires in the kata manifest, for now** (settled). kata-library sketched a
  `questionnaires` section in `katalog.yaml`. Agent-created questionnaires cover the same need without
  a manifest format change: a kata's teacher instructions can say "after a pass, ask these three
  reflection questions in a questionnaire linked to the attempt". Revisit when authors ask for fixed
  questions.

### 15. The page `/q/:id` and the kit

```
┌──────────────────────────────────────────────────────────────────────────────┐
│ Before we pick a kata: Go concurrency                                        │
│ From Claude Code · expires in 23 h · 2 of 4 answered · Saved ✓               │
├────────────────────┬─────────────────────────────────────────────────────────┤
│ ✓ 1 Goroutines *   │  Question 3 of 4                                        │
│ ✓ 2 Practise       │  What does this print?                                  │
│ › 3 What prints?   │  ┌ go ──────────────────────────────── ⧉ ⤢ ┐            │
│   4 Anything else  │  │ 1 ch := make(chan int)                   │            │
│   ── Review        │  │ 2 close(ch)                              │            │
│                    │  │ 3 v, ok := <-ch                          │            │
│                    │  │ 4 fmt.Println(v, ok)                     │            │
│                    │  └──────────────────────────────────────────┘            │
│                    │  ( ) 0 false                                             │
│                    │  ( ) it panics                                           │
│                    │  ( ) it blocks forever                                   │
│                    │  [ ← Previous ]                          [ Next → ]     │
├────────────────────┴─────────────────────────────────────────────────────────┤
│ Written by your agent. Never enter passwords, tokens or other secrets here.  │
│                                                              [ Not now ]     │
└──────────────────────────────────────────────────────────────────────────────┘
```

- **Route** `q/:id` in `frontend/projects/www/src/app/app.routes.ts`, signed-in (`authGuard`), placed
  with the other fixed paths before the `:handle` layout route (handles need two or more characters, so
  `q` cannot collide, but the file's rule "`:handle` after every fixed path" keeps it obvious). The page
  uses the default layout (no `data.layout`); `title` is "Questionnaire" and the page sets the
  document title to the questionnaire's title once loaded. The step is the query parameter `step` (`?step=3`, `?step=review`), so Back works and a
  reload stays on the question; questions can be answered in any order.
- **One question per step**: heading "Question 3 of 4" (`h2`), the prompt rendered with
  `renderMarkdown(prompt, {headingLevel: 3})` into `[ktProse]` (the questionnaire title is the page's
  only `h1`; prompts' own headings nest below), then the control: `kt-choice-group` for `single` and
  `multiple` (radio or checkbox list; for `multiple` with `max`, further boxes are disabled once `max`
  are ticked, with a hint "choose up to 2"; `other` adds a text field), `kt-scale` for `scale`, a text
  input or textarea for `text` (with a character count near `maxLength`; `autocomplete="off"`). A
  required question is marked `*` in the stepper and in the heading. The intro is shown above the first
  question and on the review step.
- **Focus**: changing step moves focus to the step's heading, like any navigation in the shell.
- **Drafts** save 500 ms after the last change and at once when leaving the step; the header shows
  "Saving…", "Saved ✓" or "Not saved — Retry". Live events: on `questionnaire.*` for this id the page
  refetches quietly; answers the tab is editing or has not yet saved are kept, all others take the
  fetched value (so a draft typed on the phone appears on the laptop).
- **Review step** lists every question's label and answer with "Change" links, marks missing required
  answers and below-`min` choices, and offers Submit (disabled with the reason while anything is
  missing). After submit: "Sent to your agent. You can go back to your terminal." and the read-only
  view.
- **"Not now"** declines after a `kt-confirm` ("Your agent will be told you declined. Your drafts are
  kept for 30 days.").
- **Final states** show a read-only view with a notice: submitted (as above), declined, cancelled
  ("Your agent withdrew these questions."), expired. Final questionnaires offer "Delete" (with
  confirmation), then navigate to the profile tab `/<handle>/questionnaires`.
- **New kit pieces** in `frontend/projects/shared/src/kit/data/` (exported from its `index.ts`), each on
  `/_kit` (`frontend/projects/www/src/app/pages/kit/`) in all its states:
  - `kt-stepper`: an ordered list of steps (label, done, required, current) as a `nav` with
    `aria-current="step"`; on narrow viewports a single "Question 3 of 4" button opening the list as a
    menu, reusing the menu behaviour of `kit/shell/menu.ts`.
  - `kt-choice-group`: a `fieldset` with a `legend` and a native radio or checkbox list; keyboard
    behaviour is the browser's; options are plain-text labels; optional "Other" field.
  - `kt-scale`: a radio group of the integers `min`…`max` built like `kt-segmented` (roving tabindex,
    arrow keys), with `minLabel`/`maxLabel` under its ends, referenced by `aria-describedby`; wraps at
    phone width.
  - Rejected: using `kt-segmented` directly for scales. It has no end labels and no wrapping, and a
    scale is not "one choice out of a few labelled options"; `kt-scale` reuses its keyboard code.
- The spec requirement "Component demo page" already demands every shared component on `/_kit`, so it
  needs no delta.

### 16. Noticing a questionnaire: toast, inbox, profile tab, attempt page

Where things live in `www` today: a top bar (logo → `/dashboard`, search, an inbox link with an unread
counter → `/<handle>/inbox`, the user menu) and, for personal pages, the tabs of one's own profile.
The rework's reasoning for the placement below is in "Rework 2026-11-28", point 3.

- **Toast** (web-app "Questionnaire toasts"). A root service in www,
  `frontend/projects/www/src/app/shell/questionnaire-toasts.ts` (next to `shell/notifications.ts`, the
  inbox counter service), injected once by the app component (`app.ts`), subscribes with
  `inject(Events).on(['questionnaire.created'], match, refetch)`. `Events.on` hands the event to
  `match` only, and coalesces refetches per 300 ms, so `match` records `e.questionnaire` in a pending
  set and returns true, and `refetch` drains the set: for each id `GET /api/v1/questionnaires/{id}`,
  then an info toast "Claude Code has 4 questions for you" (or "You have 4 questions" for
  `client: null`) with the action "Answer" → `/q/<id>`; nothing when the router already shows
  `/q/<id>`. `Toasts` (`frontend/projects/shared/src/kit/shell/toasts.ts`) learns an optional
  `action: {label, link}` rendered as a router link in `<kt-toast-region>`; a toast with an action stays
  15 seconds instead of 6 and holds on hover and focus as today. A toast with a link is not
  navigation; it needs no opt-in (follow mode is the opt-in for navigation, in the next change). The
  admin app does not show it. `LiveEvent` (`frontend/projects/shared/src/events.ts`) gains the optional
  fields `questionnaire` and `question`.
- **Inbox** (notifications "Questionnaire notifications", Decision 20). No frontend work beyond what
  exists: the inbox renders title, text and links from the api, the counter refreshes on
  `notification.created` / `notification.read`, and Settings → Notifications lists every registered
  type, so "Questions from your agent" appears there by itself.
- **Profile tab "Questionnaires"** at `/<handle>/questionnaires` (web-app "Questionnaires tab",
  MODIFIED "Own profile tabs"): a child of the `:handle` layout route with `data: {own: true}`,
  `canMatch: [ownTab]`, `canActivate: [authGuard]`, like Attempts and Workspaces, so another user's
  address falls through to the not-found page and a signed-out visitor goes to sign-in. The tab row in
  `pages/profile/profile.ts` gains `{label: 'Questionnaires', link: ['/', h, 'questionnaires']}`
  between Attempts and Workspaces. The page,
  `frontend/projects/www/src/app/pages/profile/questionnaires/questionnaires.ts`, is a section card with
  a `kt-segmented` choice All / Open / Submitted (`?status=`, All omitted), rows (title, status badge,
  "From Claude Code" or "From you", "4 questions", created date or "23 h left" while open, the linked
  attempt `go-worker-pool-1` or kata `alice/go-worker-pool`), 10 per page with "Load more" through the
  existing `PagedList` helper (`www/src/app/lists/paged-list.ts`, offset paging, `n` in the address as
  on the Attempts tab), and a live refetch on `questionnaire.*` keeping the loaded rows. Empty: "No
  questionnaires yet. Your agent creates one when it wants to ask you several questions at once."
  Default All, not Open: the tab is mostly visited to find something again; open ones are already in
  the inbox.
- **Attempt page** (web-app "Questionnaires on the attempt page", ADDED like "Review requests on the
  attempt page"): when `isLearner()` (already computed in `pages/attempt/attempt.ts`), the page
  requests `GET /api/v1/questionnaires?attempt=<id>` and shows a section "Questionnaires" (title,
  status, date, link) when non-empty; refreshes on `questionnaire.*` events whose data names this
  attempt. For anyone else no request is made, so the kata's author can neither see nor infer them.
- **List endpoint**: `GET /api/v1/questionnaires?status=open|submitted&attempt=<id>&limit=&offset=`
  (`limit` 1–100, default 20), answering `{"items":[…],"total":n,"nextOffset":m|null}` like the
  catalogue; items carry no answers and no `answered` count.
- Rejected: **a dashboard section "Questions for you"** and **a top-level `/questionnaires` page** (the
  first draft), and a counter on the tab; reasons in "Rework 2026-11-28", point 3.

### 17. Safety

The prompts are the agent's text, and the agent reads kata instructions, review comments and other
community content that may try to steer it (spec `workspaces`, "Content is not permission"). A
questionnaire is therefore a page whose wording an attacker may partly control, shown on Katalog's own
domain. Defences:

- **The fixed footer** on every step: "Written by your agent. Never enter passwords, tokens or other
  secrets here." It is part of the page, not of the agent's text, and cannot be hidden by it.
- **No password-type inputs**, `autocomplete="off"` on text fields, so the browser never offers stored
  credentials into a questionnaire.
- **Markdown under the existing sanitising rule** (no scripts, no event handlers, no `javascript:`
  links; links open without access to the opener); titles, option labels, scale labels and the client
  label are plain text.
- **Answers only from the session** (Decision 5): an injected instruction cannot make the agent answer
  or submit.
- **Answers only to their owner**: no admin, no kata author.
- Accepted: images in prompts load from wherever the Markdown points, as in kata instructions; the
  agent can make network requests anyway, so stripping them would not take anything away from an
  attacker.

### 18. Tests

- **Go, against the real `postgres-test`** (`dbtest.New`, run by `development/dev test`): validation
  table (every type, every bound, unknown fields, the 64 KiB limit); the 21st open questionnaire;
  ownership (other user and admin get 404); session-only paths with a bearer token (403
  `session_required`, through the real oauth middleware); the client label for an OAuth token, a PAT
  and a session; answers withheld from bearer reads per the table in Decision 5; drafts (upsert, clear,
  upper bounds at save, lower bounds at submit); state machine (`409 questionnaire_closed`, idempotent
  cancel); lazy expiry on write; the sweep (expires and publishes once with two concurrent sweeps;
  deletes after 30 days; keeps submitted); delete only when final; links (own attempt, someone else's,
  private kata, renamed kata answered with its new address); every event's type, data and recipient;
  the inbox notification (created for bearer, not for session; resolved with the right `ended` on each
  final state including the sweep; pending email dropped; deleted with the questionnaire; the
  notifications package's `Resolve`/`DeleteKey` tested in its own package).
- **Long-poll**: answered at once when final; `wait=0`; woken by a submit published through a
  *second* hub on the same database (cross-process); drafts do not end it; expiry ends it with
  `expired` without the sweep; `Resync` re-reads; `Hub.Shutdown` ends it at once; client disconnect
  releases the subscription; the 17th wait is `429`.
- **MCP** (`mcpserver/fakeapi_test.go`, `tools_test.go`): the five tools' requests, read-only
  annotations, the tool list of fifteen, UUID validation, the per-call timeout for `wait=50` (a fake
  api that answers after more than 30 seconds succeeds; use short real delays with the timeouts made
  injectable rather than a 35-second test), "not answered yet" text.
- **CLI** (`cli/questionnaire_test.go` with the fake api): YAML and JSON input, stdin, `--no-open`,
  the browser opener called with the URL and its failure only a stderr note, `--attempt` by name,
  `--wait`, `wait --timeout`, `list`, `--json` output, invalid file exits 2 without a request, Ctrl-C
  during `wait` does not cancel. Plus one test against the real api handlers on `postgres-test`, in
  the style of `cli/e2e_real_test.go` (only authentication faked): `create --json`, a session-side
  submit through the service, `wait --json` returns the answers.
- **Workspaces** (`workspaces/render_test.go`): the `katalog-ask` skill rendered for `claude-code`
  with its front matter, the routing lines in the five edited skills, the existing "no secrets" and
  description-length checks covering the new skill, and `CoreDigest()` differing from a digest
  computed without the new file.
- **Frontend** (Vitest via `development/dev ui-check`, fake `Events`): kit components (keyboard, `max`
  disabling, scale labels, stepper menu at narrow width, toast action and duration); `/q/:id` (step in
  URL, debounced save, retry, merge on live refetch keeping edited answers, review step blocking
  submit, decline confirm, read-only final states, footer always present, delete → profile tab);
  toast service (toast once per id, not on the questionnaire's own page, two creations in one
  coalesced refetch give two toasts); Questionnaires tab (filter in the address, load more, live
  refetch, empty text); profile tab row; attempt page section for the learner only.
- **End-to-end** (Playwright, `e2e/tests/questionnaires.spec.ts`, run with
  `development/dev e2e tests/questionnaires.spec.ts` against `https://www.katalog.localhost`, users
  created per run by `createUser()` in `e2e/lib/katalog.ts`): a learner's PAT (`gitToken(api)` gives
  one with scope `katalog`) creates a questionnaire through `POST /api/v1/questionnaires`; the browser
  signed in as that learner sees the toast and the inbox counter, answers every type of question,
  reloads (drafts kept), goes back and forth with the browser's Back button, reviews, submits; the
  api's `GET …/result` with the PAT returns the answers; a second one declined with "Not now" gives
  `declined` without answers; the Questionnaires tab lists both; a phone-width run (390 px) of the page
  checks the stepper menu and no horizontal scroll. A second test drives **the agent path through the
  MCP server**: JSON-RPC `tools/call` of `create_questionnaire` and then `wait_for_questionnaire` on
  `https://www.katalog.localhost/mcp` with the PAT as bearer (the stateless server answers plain JSON;
  send `Accept: application/json, text/event-stream`), the browser answers and submits while the wait
  call is in flight, and the wait call returns `submitted` with the answers.

**Trying it by hand on the dev stack** (no docs file is edited by this change; `docs/development.md`
is the owner's): with a PAT of a test user (Settings → Tokens, scope `katalog`),

```
curl -sk -X POST https://www.katalog.localhost/api/v1/questionnaires \
  -H "Authorization: Bearer katalog_pat_…" -H 'Content-Type: application/json' \
  -d '{"title":"Try-out","questions":[{"id":"mood","type":"scale","prompt":"How is it going?","min":1,"max":5}]}'
curl -sk "https://www.katalog.localhost/api/v1/questionnaires/<id>/result?wait=50" -H "Authorization: Bearer katalog_pat_…"
```

then answer at `https://www.katalog.localhost/q/<id>` in the browser signed in as that user. The sweep
runs once a minute in every api process.

### 19. File layout

```
backend/migrations/00018_questionnaires.sql
backend/internal/questionnaires/
  models.go        Questionnaire, Answer, Question (normalised), status constants
  validate.go      body and answer validation, expiresIn parsing          (+ validate_test.go)
  service.go       New, Create, Get, List, SaveAnswer, Submit, Decline, Cancel, Delete, expireIfDue
  links.go         attempt and kata link checks, current kata path
  notify.go        the questionnaire_created type, render, Notify/Resolve/DeleteKey calls
  wait.go          the long-poll                                           (+ wait_test.go)
  sweep.go         RunSweep(ctx) loop                                      (+ sweep_test.go)
  handlers.go      HTTP handlers and JSON shaping                          (+ handlers_test.go, service_test.go)
  routes.go        Mount(mux, svc)
backend/internal/notifications/notify.go   Resolve, DeleteKey             (+ notify_test.go)
backend/internal/oauth/bearer.go           sessionOnly(method, path); Credential.ClientName; ClientLabel(ctx)
backend/internal/oauth/bearer_test.go
backend/cmd/api/main.go                    wiring: New(gdb, hub, reposSvc, publicURL), Mount, go RunSweep
backend/internal/mcpserver/{apiclient.go,tools.go,apiclient_test.go,tools_test.go,fakeapi_test.go}
backend/internal/cli/{cmd_questionnaire.go,questionnaire_test.go,fakeapi_test.go}
backend/internal/workspaces/core/skills/katalog-ask/SKILL.md.tmpl          new
backend/internal/workspaces/core/skills/{katalog-find-kata,katalog-start,katalog-resume,katalog-review,katalog-create-kata}/SKILL.md.tmpl
backend/internal/workspaces/render_test.go
frontend/projects/shared/src/kit/data/{stepper.ts,choice-group.ts,scale.ts,*.spec.ts,index.ts}
frontend/projects/shared/src/kit/shell/{toasts.ts,toasts.spec.ts}
frontend/projects/shared/src/{models.ts,events.ts}   Questionnaire types; LiveEvent.questionnaire/question
frontend/projects/www/src/app/pages/questionnaire/                 /q/:id
frontend/projects/www/src/app/pages/profile/questionnaires/        /<handle>/questionnaires
frontend/projects/www/src/app/pages/profile/profile.ts             the tab
frontend/projects/www/src/app/shell/questionnaire-toasts.ts        the toast service
frontend/projects/www/src/app/{app.ts,app.routes.ts}
frontend/projects/www/src/app/pages/{attempt,kit}/
e2e/tests/questionnaires.spec.ts
```

Not touched: `backend/internal/workspaces/core/files/AGENTS.md.tmpl` (owner-staged; text handed over),
`backend/internal/cli/{cli.go,api.go,cmd_auth.go,oauth.go,oauth_test.go,fakeas_test.go}`,
`docs/development.md`, `backend/internal/mcpserver/refs.go`, `frontend/projects/www/src/app/pages/dashboard/`.

### 20. The inbox notification `questionnaire_created`

Why there is one at all, and the rejected alternatives (toast only, deleting on end, email on by
default), are in "Rework 2026-11-28", point 4. How it works:

- **Registration.** `backend/internal/questionnaires/notify.go` registers in `init`, as
  `attempts/reminders.go` does for `attempt_reminder`:

  ```go
  notifications.Register(notifications.Type{
      Name: "questionnaire_created", Label: "Questions from your agent",
      Description: "Your AI agent asks you several questions on a Katalog page.",
      Inbox: true, Email: false, Render: renderQuestionnaire,
  })
  ```

- **Creation.** In `Create`'s transaction, only when the request was authenticated with a bearer
  token (the client label is not `null`):

  ```go
  notifications.Notify(ctx, tx, notifications.N{
      Type: "questionnaire_created", Users: []uuid.UUID{owner}, Actor: uuid.Nil, // the agent, not bob
      Data: map[string]any{"questionnaire": q.ID, "client": "Claude Code", "questions": 4,
          "title": "Before we pick a kata: Go concurrency"},
      Key: "questionnaire:" + q.ID.String(),
  })
  ```

  No `KataID`/`AttemptID` on the notification: `notifications.kata_id` cascades on kata deletion, and
  the entry should live and die with the questionnaire, not with a linked kata. Then
  `notifications.Poke()` after commit, as every producer does, so an email (if the user switched
  it on) goes out promptly. `Actor: uuid.Nil` is what the MODIFIED "Notifications" requirement allows:
  `Notify` drops the actor, and here the actor would be bob himself. A questionnaire created with a
  session calls nothing: the learner made it in the page they are looking at.
- **Rendering** (`renderQuestionnaire(row) Rendered`, plain text): title "Claude Code has 4 questions
  for you" ("token \"laptop\" has 4 questions for you" for a PAT; one question: "… has a question for
  you"); text the questionnaire's title in quotes, followed once it ended by "Answered.", "You
  declined.", "Withdrawn by Claude Code." or "Expired unanswered."; `Link` `{Label: "Answer",
  Href: "/q/<id>"}` while open, `{Label: "View", …}` once ended. The email (when on) makes the link
  absolute, `<public URL>/q/<id>`, as for every type.
- **Ending.** Two small additions to the notifications package, because only it writes its table:

  ```go
  // Resolve marks user's notification with key read, merges data into its snapshot, cancels a
  // pending email, and publishes notification.read. No row (both channels off): nothing to do.
  func Resolve(ctx context.Context, tx *gorm.DB, user uuid.UUID, key string, data map[string]any) error
  // DeleteKey deletes user's notification with key.
  func DeleteKey(ctx context.Context, tx *gorm.DB, user uuid.UUID, key string) error
  ```

  `Resolve` runs `UPDATE notifications SET read_at = COALESCE(read_at, now()), data = data || ?,
  email_state = CASE email_state WHEN 'pending' THEN 'none' ELSE email_state END WHERE user_id = ? AND
  idempotency_key = ? RETURNING id` and publishes `notification.read` `{"notification": id}` when a row
  came back. The questionnaire service calls it with `{"ended": "submitted"}` (or `declined`,
  `cancelled`, `expired`) in the transaction of submit, decline, cancel, the lazy expiry and the sweep;
  `DeleteKey` in the transaction of `DELETE` and the 30-day retention sweep. The existing
  `notifications_user_key` unique index on `(user_id, idempotency_key)` makes both a primary-key-like
  lookup.
- Rejected: **rendering the current status at read time by joining `questionnaires`.** The
  notifications package deliberately imports no producer and renders from the stored snapshot plus
  kata paths; a questionnaire join would be a special case in its generic `selectStored`. Updating the
  snapshot at the moment the questionnaire ends keeps the package generic and costs one `UPDATE`.
- Rejected: **a new notification for the end** ("You answered Claude Code's questions"). The learner
  did it themselves, or the agent withdrew it; neither is news worth a second entry.

## Risks / Trade-offs

- **Prompt-injected questionnaires phishing for secrets** → fixed footer, no password inputs, the skill
  tells the agent never to ask for secrets; residual risk: a learner who types a secret anyway. The
  answer reaches only their own agent, which already runs on their machine.
- **Long-held requests** → bounded by 110 s, 16 per user per process, released on disconnect and on
  drain. One goroutine and one hub subscription each.
- **Another periodic job** → one indexed `UPDATE` and one indexed `DELETE` a minute per process; safe with
  several processes (Decision 4). With the search indexer, the reminders and the email sender it is the
  fourth loop of its kind; a shared scheduler becomes worth it if more follow.
- **Self-declared client names** ("From Claude Code" may be any dynamically registered client) →
  shown as a label, never as verified; the learner signed in to that client themselves.
- **MCP clients that cut tool calls below 60 s** → `wait` is an argument; the skill says "not answered
  yet" is normal; `get_questionnaire` and the CLI are fallbacks.
- **Every workspace outdated once** (twice, counting the owner's later `AGENTS.md.tmpl` edit) → expected,
  as for every template change; owners regenerate.
- **The `AGENTS.md` line arrives later than the skill** → the skill is discovered by its description;
  until the owner's edit lands, an agent that does not load skills eagerly may still improvise once.
  The routing lines in five flow skills cover the moments where questions arise.
- **Inbox noise** → one entry per agent-created questionnaire, marked read automatically when it ends;
  users can switch the type off in Settings → Notifications.

## Migration Plan

Additive: two new tables, new endpoints, new tools and commands. Rolling back the api means
`goose down` of `00018` (drops the tables) and an older api image; older MCP and CLI builds simply
lack the new tools and commands. Workspaces regenerated with the new templates mention tools an older
instance would not have; regenerating again after a rollback restores the old text. Inbox notifications of
type `questionnaire_created` stay after a rollback and render as their type name (the notifications
package's rule for unregistered types); they age out after 180 days.
