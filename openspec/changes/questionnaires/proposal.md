## Why

Today an agent working with a learner (Claude Code, Codex or opencode in the learner's workspace,
talking to Katalog through the MCP server at `https://www.katalog.acmealias.org/mcp` or the
`katalog` CLI) can ask the learner something in one way only: by writing a question into the chat
and waiting for a typed reply. That works for "Shall I submit `d4e5f6` now?". It works badly for the
moments where Katalog actually needs to know something about the learner:

- **Before picking a kata.** Bob says "I want to get better at Go concurrency". A good pick depends on
  four or five things: how comfortable he is with goroutines (a 1–5 scale), which of three topics he
  wants (a choice of up to two), whether he can read a short snippet correctly (a quiz question with a
  Go code block), and anything else he wants to say (free text). In chat that is either one wall of
  text he answers in one blob, or five round trips.
- **Self-assessment before and after a kata**, so learner and agent can see what moved.
- **Reflection questions after a pass** ("what would you do differently?"), which are worth keeping
  next to the attempt, not lost in a terminal scrollback.
- **Discussing a review**: "which of these three comments do you disagree with, and why?".

This change adds **questionnaires**: a short form the agent writes for this learner, now, with up to
30 questions of four types (single choice, multiple choice, free text, scale), shown on a Katalog page
`/q/<id>` where the learner answers one question at a time, can go back and forth, has every answer
saved as a draft as they type, reviews everything and submits. The agent **waits** for the answers
with a *long-poll*: a request the api deliberately keeps open (up to 50 seconds by default) until the
learner submits, then gets the answers as JSON. Katalog stores, renders and returns the questions; it
judges nothing (no correct answers, no scoring).

It is the second of three changes split out of the shaping proposal `docs/proposals/live-sessions/`
(`changes.html`, wave 2, "A2 questionnaires"): `live-events` (archived 2026-11-26) → **questionnaires**
→ `follow-agent`. It depends on `live-events` twice: the long-poll is woken through its cross-process
event hub (the learner's submit may be handled by another api process than the one holding the agent's
waiting request), and the page, the dashboard section and the "your agent has questions" toast stay
current through its per-tab event stream. It also takes over the "questionnaires" item that an earlier
shaping proposal (kata-library) left "not carried yet", in a different shape: created by the agent at
runtime rather than defined in the kata manifest (see design.md, Decision 14).

## What Changes

- **New capability `questionnaires`** (api, new package `backend/internal/questionnaires/`, migration
  `backend/migrations/00011_questionnaires.sql` with tables `questionnaires` and
  `questionnaire_answers`):
  - `POST /api/v1/questionnaires` (bearer token or session) creates one from a JSON body: `title`,
    optional Markdown `intro`, `expiresIn` (5 minutes to 7 days, default 24 hours), optional link to an
    `attempt` or a `kata`, and `questions` of type `single`, `multiple`, `text` or `scale`. Answers
    `201` with the questionnaire, including its `url` (`https://www.katalog.acmealias.org/q/<id>`).
  - Limits: at most 30 questions, 20 options per question, 64 KiB per request, 20 open questionnaires
    per user.
  - `GET /api/v1/questionnaires[?status=…&attempt=…]`, `GET /api/v1/questionnaires/{id}`.
  - `GET /api/v1/questionnaires/{id}/result?wait=<seconds>`: answers at once when the questionnaire
    has ended, otherwise holds the request up to `wait` seconds (at most 110) until it ends.
  - `PUT /api/v1/questionnaires/{id}/answers/{questionId}` (draft save),
    `POST /api/v1/questionnaires/{id}/submit`, `POST /api/v1/questionnaires/{id}/decline` and
    `DELETE /api/v1/questionnaires/{id}`: **session only** — an agent's token can never answer for the
    learner.
  - `POST /api/v1/questionnaires/{id}/cancel` (agent or learner).
  - Lifecycle `open` → `submitted` | `declined` | `cancelled` | `expired`, all final. Only the creating
    user ever sees a questionnaire (admins included get `404`). **An agent sees answers only once the
    learner has submitted**; drafts and a declined questionnaire's answers never reach a token.
  - Expiry by a once-a-minute sweep in each api process; unsubmitted questionnaires are deleted 30
    days after they ended; submitted ones are kept until the learner deletes them (or their account).
- **`live-events`**: six new event types, to the questionnaire's owner only:
  `questionnaire.created`, `.answered` (a draft was saved), `.submitted`, `.declined`, `.cancelled`,
  `.expired`.
- **MCP** (`backend/internal/mcpserver/`): four tools, `create_questionnaire`, `get_questionnaire`,
  `wait_for_questionnaire` (waits 50 seconds by default, at most 110) and `cancel_questionnaire`. The
  mcp binary's api client, today a fixed 30-second timeout, gets a per-call timeout so the waiting
  tool's request is not cut off.
- **CLI**: `katalog questionnaire create <file|->` (JSON or YAML, same shape as the MCP tool; opens the
  browser unless `--no-open`; `--wait` waits for the answers), `katalog questionnaire get <id>`,
  `katalog questionnaire wait <id>`, `katalog questionnaire cancel <id>`.
- **www**:
  - The page `/q/:id`: a stepper on the side (a menu on narrow screens), one question per step with
    the step in the URL, drafts saved per question as the learner types, a review step listing every
    answer with "Change" links, Submit, "Not now" (decline), and a fixed footer warning never to enter
    passwords, tokens or other secrets.
  - `/questionnaires`: the learner's questionnaires, to find and delete old ones.
  - Dashboard section "Questions for you"; the attempt page lists the questionnaires linked to the
    attempt (learner only); a toast "Claude Code has 4 questions for you — Answer" in every open tab
    when a questionnaire arrives.
  - Shared kit (`frontend/projects/shared/src/kit/`): new `kt-stepper`, `kt-choice-group` (a radio or
    checkbox list) and `kt-scale`; `Toasts` learns an optional action link. All on `/_kit`.
- **Workspace templates** (`backend/internal/workspaces/core/`): a new core skill `katalog-ask`
  telling the agent when to use a questionnaire instead of asking in chat, and a line for it in
  `AGENTS.md`. Every existing workspace reports `outdated` once and is regenerated by its owner as
  usual.
- **Checked, not built: MCP elicitation.** Elicitation is the MCP feature that lets a server ask the
  client to show the user a form mid-call. design.md, Decision 13, records what protocol revision
  `2026-07-28` and go-sdk `v1.8.0` allow our stateless, JSON-only server: form elicitation would be
  possible for `2026-07-28` clients through "multi round-trip requests", but not for the older
  revisions most clients speak today, and not with the features questionnaires need. Decision: not
  now; URL-mode delivery of the `/q/<id>` link is the candidate for later.

## Capabilities

### New Capabilities

- `questionnaires`: creating, reading and listing questionnaires; question types and their answers;
  limits; ownership and visibility; lifecycle; answering, submitting and declining (session only);
  answers withheld from tokens until submitted; waiting for the result; expiry and retention; links
  to attempts and katas; deleting.

### Modified Capabilities

- `live-events`: "Event types and recipients" gains the six `questionnaire.*` events.
- `mcp`: "Tools" grows from eight to twelve tools; "Argument validation" covers questionnaire ids.
- `oauth`: "Bearer scope and session-only endpoints" adds answering, submitting, declining and
  deleting questionnaires.
- `cli`: new requirement "Questionnaire commands" (ADDED, not a rewrite of "Command-line client";
  design.md, Decision 11).
- `web-app`: new requirements "Questionnaire page", "Questionnaires list page" and "Questionnaire
  notifications"; "Dashboard" and "Attempt page" modified.
- `workspaces`: new requirement "Questionnaire guidance" (ADDED, not a rewrite of "Core template
  set"; design.md, Decision 12).

## Impact

- **Backend**: new package `backend/internal/questionnaires/` (model, validation, service, handlers,
  long-poll, sweep); migration `00011_questionnaires.sql`; `backend/cmd/api/main.go` wires routes, hub
  and sweep; `backend/internal/oauth/bearer.go` gains a session-only rule for questionnaire answer
  paths (they carry an id in the middle, so the prefix list alone does not fit); `mcpserver` gains
  four tools and per-call timeouts; `cli` gains `cmd_questionnaire.go`.
- **Frontend**: three kit components and a `Toasts` extension in `frontend/projects/shared/src/kit/`;
  www pages `pages/questionnaire/` (`/q/:id`) and `pages/questionnaires/`; edits to
  `pages/dashboard/`, `pages/attempt/`, `pages/kit/`, `app.routes.ts` (route `q/:id` before
  `:handle`) and a root-level notifier for the toast.
- **Workspace templates**: `core/skills/katalog-ask/SKILL.md.tmpl` and two lines in
  `core/files/AGENTS.md.tmpl`. Implemented after `workspace-guides`' template edits are committed
  (they touch the same files).
- **Database**: two tables; one sweep query per minute per api process.
- **No new dependency, no new binary, no compose service, no secret.** YAML input for the CLI uses
  `go.yaml.in/yaml/v3`, already in `backend/go.mod`.
- **Archive order**: no fixed order against the changes in flight. Every delta here either touches a
  requirement no other open change touches (`mcp`, `oauth`, `live-events`, `web-app` "Dashboard" and
  "Attempt page") or is ADDED (`cli`, `workspaces`, the new `web-app` requirements), precisely to stay
  out of the "Command-line client" and "Core template set" rewrites that `workspace-guides`,
  `cli-self-update` and `kata-export` chain. `follow-agent` comes after this change and modifies the
  `mcp` "Tools" text written here.
