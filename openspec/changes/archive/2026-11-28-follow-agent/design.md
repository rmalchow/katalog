## Context

Vocabulary used below, each explained once:

- **Event stream**: since `live-events`, every signed-in `www` tab holds one `GET /api/v1/events`
  response open. The api writes small text records into it (`event: review.posted` +
  `data: {"attempt":"0b6f…"}`), the browser's `EventSource` parses them. Every stream begins with
  `event: hello` carrying a random stream id. Events are *invalidations*: they say what changed, not
  what it changed to. The shared Angular service `Events` (`frontend/projects/shared/src/events.ts`)
  opens it and lets pages subscribe by event type.
- **Hub**: each api process keeps one PostgreSQL connection that runs `LISTEN katalog_events`; services
  publish with `events.Publish(tx, …)`, which runs `SELECT pg_notify('katalog_events', '{…}')` inside
  the writing transaction. The hub hands each notification to the local streams of its recipients
  (`backend/internal/events/hub.go`). So an event published on api process #1 reaches a stream held by
  process #2.
- **Heartbeat**: every 25 s a stream writes `: ping` and re-checks its session.
- **Bearer vs session**: the agent calls the api with an OAuth access token or personal access token
  (`Authorization: Bearer …`, "bearer"); the browser calls it with the `katalog_session` cookie
  ("session"). Some endpoints are session-only (`403 session_required` for a bearer), e.g. the event
  stream itself and answering questionnaires.
- **Client label**: `oauth.ClientLabel(ctx)` names what a bearer request came from ("Claude Code" for
  an OAuth client, `token "laptop"` for a PAT), nil for a session. Questionnaires already show it.
- **Target**: in this change, the name of a kind of Katalog page (`attempt`, `kata`, …) plus the
  fields that pick the instance (`id`, `kata`, …). The api turns a target into a path.
- **Following stream / following tab**: a stream opened with `?follow=1`, i.e. a tab whose user turned
  on "Follow your agent".

Today's `www` (relevant parts): a top bar only (logo, search, inbox link with counter, user menu),
no side navigation; the user menu holds Profile, Account, Admin (admins), the theme choices and Sign
out (`frontend/projects/shared/src/kit/shell/user-menu.ts`, the app's items from
`frontend/projects/www/src/app/shell/nav.ts`). Routes: `/dashboard`, `/katas`, `/katas/mine`,
`/katas/attempts`, `/katas/<owner>/<name>[/files/…|/reviews|/settings]`, `/attempts/<id>`, `/q/<id>`,
`/<handle>` with own-only tabs `/<handle>/{inbox,attempts,questionnaires,workspaces,settings}` and
`/<handle>/workspaces/<id>`. The visual-identity work (`colour-accents`) added the warm second accent
*ember* (`--color-ember`, `--color-ember-subtle`, `--color-on-ember`) for "starting, your own
attempts, the streak".

## Goals / Non-Goals

**Goals**

- The agent can show the learner one Katalog page in a tab the learner handed over, and learns whether
  it did.
- Nothing the agent says (or a prompt injection makes it say) can move a tab to anything but a
  read-only Katalog page the user could open anyway.
- Questionnaires and follow mode work as one flow: create → the following tab shows it → the learner
  answers → the agent's wait returns.

**Non-Goals**

- Steering anything outside `www`: the admin app, other sites, other users' browsers.
- Remote control beyond navigation: scrolling, clicking, filling forms.
- Following on by default, or for all tabs of a user.
- A desktop notification or sound. A toast or the pill is enough.

## Worked example: one cohesive session

Bob has `/dashboard` open in one tab. He opens the user menu and picks **Follow your agent**. The
tab's `Events` service closes its stream and reopens it as `/api/v1/events?follow=1`:

```
HTTP/2 200
content-type: text/event-stream

retry: 5000

event: hello
data: {"stream":"5c1d9a0e-…","follow":true}
```

On open, the api inserts the stream's presence row:

```
follow_streams
 id (stream)   user_id     opened_at              seen_at
 5c1d9a0e-…    7d1e…(bob)  2026-11-28 10:00:00    2026-11-28 10:00:00
```

The top bar now shows `( ● Following your agent  ✕ )` between the search box and the inbox link, and
`sessionStorage["katalog.follow"]` is `"1"`.

In the terminal Bob says "let's do the worker-pool kata". His agent (Claude Code, skill
`katalog-start`) runs `katalog start katalog/go-worker-pool`, then `katalog open attempt
go-worker-pool-1`. The CLI resolves the name to the attempt's id and sends:

```
POST /api/v1/navigate
Authorization: Bearer kat_…
{"target":"attempt","id":"0b6f2c1e-…"}
```

The api (any process):

1. counts the request against Bob's limit (10 per minute; this is the first),
2. checks `attempts` has `0b6f2c1e-…` (any signed-in user may read an attempt) and builds the path
   `/attempts/0b6f2c1e-…` and the label `Attempt go-worker-pool-1` from the attempt's repository name,
3. counts Bob's following streams: `SELECT count(*) FROM follow_streams WHERE user_id = bob AND
   seen_at > now() - interval '50 seconds'` → 1,
4. publishes `navigate` to Bob with data `{"path":"/attempts/0b6f2c1e-…","label":"Attempt
   go-worker-pool-1","client":"katalog CLI"}`,
5. answers:

```json
{"url":"https://www.katalog.acmealias.org/attempts/0b6f2c1e-…","path":"/attempts/0b6f2c1e-…",
 "label":"Attempt go-worker-pool-1","shown":true,"tabs":1}
```

The CLI prints `Shown in your following tab: Attempt go-worker-pool-1`. In the browser, the hub
delivers `navigate` to every stream of Bob, but only streams opened with `follow=1` write it out; his
second tab, which does not follow, never sees it. The following tab's `FollowAgent` service checks
the path against its own list of shapes (`/attempts/<uuid>` is one), sees no unsaved input, and calls
`router.navigateByUrl('/attempts/0b6f2c1e-…')`. Focus moves to the page's `<h1>` as after any
navigation, and above it:

```
┌───────────────────────────────────────────────────────────────────────┐
│ ↗ Opened by your agent (katalog CLI).            ← Go back        ✕  │
└───────────────────────────────────────────────────────────────────────┘
```

Later the agent wants a self-assessment. It calls the MCP tool `create_questionnaire` (with `show`
left at its default, true). The tool creates the questionnaire, then asks
`POST /api/v1/navigate {"target":"questionnaire","id":"9a3f0c…"}`, and returns the questionnaire
object plus `"shown":true,"tabs":1`. Bob's tab is on `/q/9a3f0c…` before the agent's first
`wait_for_questionnaire` round has started. He answers, submits, and the wait returns the answers.

Then Bob starts writing a human review request message on the attempt page, and the agent posts its
AI review and calls `show_in_browser {"target":"attempt","id":"0b6f…"}`. The tab is already there,
but the page has unsaved input (the request message textarea is not empty), so the tab does not
navigate; it shows a toast "Your agent wants to show Attempt go-worker-pool-1 — Open". The live
update of `live-events` refreshes the reviews underneath anyway.

## Decisions

### 1. Opt-in per tab, remembered in `sessionStorage`

The user menu gets one item: "Follow your agent" while off, "Stop following your agent" while on.
While on, the top bar shows the pill, whose ✕ also turns it off. The state lives in
`sessionStorage["katalog.follow"]`: it survives a reload of this tab, is not copied to new tabs
(a tab opened with "open link in new tab" starts empty in every current browser except when
duplicated, which we accept), and is off when storage throws (private modes, blocked storage).
Signing out turns it off.

- **Rejected: a per-user setting** ("all my tabs follow"). Every forgotten tab on every device would
  jump, including the laptop in the meeting room.
- **Rejected: the toggle as its own top-bar button.** The `top-bar` change settled the bar to logo,
  search, inbox and user menu, and every button there costs space on a 390 px phone. A setting you
  turn on once per session belongs in the menu; only the *state* (following) needs to be visible all
  the time, which is the pill's job. The pill shows only while following, so a user who never uses
  follow mode never sees anything new in the bar.
- **Rejected: a `menuitemcheckbox` with a tick.** The kit menu renders plain items and radio groups;
  a changing label ("Follow …"/"Stop following …") says the same without a new item kind.

### 2. The stream: `?follow=1`, presence in `follow_streams`

`GET /api/v1/events?follow=1` opens a *following* stream. Any other value or none opens a normal one.
`hello` carries `"follow":true|false` so the client can see which kind it got.

To answer `shown`, the api must know whether a following stream exists **on any process**: the
agent's request may land on process #1 while the tab's stream is held by #2. In-memory counts cannot
see across processes, so a following stream keeps a row:

```sql
CREATE TABLE follow_streams (
    id        uuid        PRIMARY KEY,                -- the stream id from hello
    user_id   uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    opened_at timestamptz NOT NULL,
    seen_at   timestamptz NOT NULL
);
CREATE INDEX follow_streams_user_idx ON follow_streams (user_id, seen_at);
```

- inserted when the stream opens (after `hello` is written),
- `seen_at` refreshed at every heartbeat (25 s),
- deleted when the stream ends (client gone, session ended, shutdown),
- counted only when `seen_at` is younger than two heartbeats (50 s), so a row left behind by a
  crashed process stops counting within a minute,
- rows older than an hour are deleted whenever a following stream opens (housekeeping without a
  sweeper; the table holds a handful of rows per active user).

A failing presence write is logged and ignored: the stream itself still works, `shown` may be wrong
for a minute.

Delivery does not use the table: the hub delivers `navigate` to every stream of the user, and the
stream handler writes it only when it is following. The table only answers "is anyone there?".

- **Rejected: always returning the URL and never saying whether a tab moved.** Simpler (no table),
  but then the agent prints a URL the learner is already looking at, every time, and the CLI would
  open a second browser tab next to the following one.
- **Rejected: a presence round-trip over NOTIFY** ("who follows bob?" → processes answer). Needs a
  reply channel and a timeout on every navigate; the table is one indexed query.

### 3. `POST /api/v1/navigate`: typed targets, not URLs

Body: `target` plus the fields that target takes. Bearer or session, `katalog` scope. The answer
(200) is `{url, path, label, shown, tabs}`.

| target | fields | path | label | check |
|---|---|---|---|---|
| `dashboard` | – | `/dashboard` | Dashboard | – |
| `katas` | `q` (optional, ≤ 200 chars) | `/katas` or `/katas?q=<q>` | Katas, or Katas matching “q” | – |
| `kata` | `kata` (`owner/name`), `tab` (optional: `overview`, `files`, `reviews`) | `/katas/<owner>/<name>[/files\|/reviews]` | `<owner>/<name>` | the kata exists and the user may see it (published and not private, or the user may write it); an old name of a renamed kata resolves to the current one |
| `my-katas` | – | `/katas/mine` | My katas | – |
| `attempts` | – | `/katas/attempts` | My attempts | – |
| `attempt` | `id` | `/attempts/<id>` | Attempt `<name>` | the attempt exists (any signed-in user may read attempts) |
| `workspaces` | – | `/<me>/workspaces` | Workspaces | – |
| `workspace` | `id` | `/<me>/workspaces/<id>` | Workspace `<name>` | the workspace is the user's |
| `questionnaires` | – | `/<me>/questionnaires` | Questionnaires | – |
| `questionnaire` | `id` | `/q/<id>` | the questionnaire's title | the questionnaire is the user's |
| `profile` | `handle` (optional, default own) | `/<handle>` | `@<handle>` | the profile exists and the user may see it |

`<me>` is the token's user's handle. A failed check answers `404 not_found`, exactly like the
resource's own endpoint, so the tab never lands on a not-found page and the answer reveals nothing
the user could not learn otherwise. An unknown target, a missing or malformed field, or a field the
target does not take answers `400 bad_request`.

Compared with the proposal's list, `attempts` now goes to `/katas/attempts` (the old `/attempts`
redirects there since `kata-lists`), `workspaces`/`workspace` go below `/<handle>` (since
`profile-hub`), and two targets were added for pages that appeared since: `questionnaires` (the
profile tab from `questionnaires`) and the `tab` of `kata` (Overview, Files, Reviews from
`kata-files`/`kata-reviews`; Reviews is where review requests are). A separate `review-requests`
target was considered and dropped: there is no review-request page, only the kata's Reviews tab and
the attempt page, which `kata` + `tab: reviews` and `attempt` already reach.

**What is never a target**, deliberately: `/device` (the device-login approval page: an injected agent
could steer Bob to `/device?user_code=WDJB-MJHT` of an attacker's CLI login and hope he presses
Approve), everything under `/<handle>/settings` (tokens, applications, password), `/account/**`,
sign-in/up and email-link pages, `/<handle>/workspaces/new?…` (a pre-filled form), the kata's
Settings tab (rename, visibility, delete), `/<handle>/inbox`, and the whole admin app. None of these
is in the table, so none can be asked for.

The label is built by the api from stored data, never taken from the request: the notice and the
toast must not show agent-chosen text beyond what the page itself would show (the questionnaire's
title is shown on its page anyway).

- **Rejected: a raw URL checked against an allow-list of route patterns.** URL parsing has sharp
  edges (`//evil.example`, `/%2e%2e/`, encoded slashes, query parameters that pages act on such as
  `/device?user_code=`); a closed set of targets has none of them and documents itself.
- **Rejected: agent-supplied labels** ("Here is your review!"). That is exactly the text an injection
  would like to put into the learner's browser chrome.

### 4. Delivery: `navigate` only to following streams of the token's user

The api publishes `navigate` with `Users: [the request's user]` and data `{"path", "label",
"client"}`, where `client` is the client label (null for a session). It publishes only when `tabs`
is above 0 (nobody would receive it otherwise). The stream handler skips `navigate` on non-following
streams. A `navigate` missed while a tab was reconnecting is gone on purpose: steering a tab seconds
later would surprise the user (there is no replay in `live-events` anyway).

### 5. Rate limit: 10 per minute per user, per api process

Every navigate request (valid or not) counts. The 11th within a rolling 60 s answers
`429 too_many_requests`. The window is kept in memory per api process, like the `live-events`
stream limit: with N processes a runaway agent gets at most 10·N per minute, still far from making a
tab unusable, and the pill's ✕ ends it at once. The CLI and the MCP tool treat 429 as "not shown".

- **Rejected: a shared counter in PostgreSQL.** One write per navigate for a limit whose job is to
  stop a loop, not to meter usage.

### 6. Receiving in the tab: check again, then navigate; never over unsaved input

`Events` (shared) gets:

- `follow: Signal<boolean>` and `setFollow(on)`: changes the stream URL to
  `/api/v1/events?follow=1` or back and reconnects at once when a stream is open or wanted,
- `onNavigate(cb)`: callbacks for `navigate` events (not coalesced, not deferred in hidden tabs, no
  `hello` replay), returns an unsubscribe function.

`FollowAgent` (www, `frontend/projects/www/src/app/shell/follow-agent.ts`, instantiated by `App`)
owns the rest:

1. On start it reads `sessionStorage["katalog.follow"]` (try/catch) and calls `setFollow`. It turns
   follow off when the session becomes signed out.
2. On `navigate` it checks `path` against its own list of shapes (defence in depth; the api already
   only builds these):

   ```ts
   const SHAPES = [
     /^\/dashboard$/, /^\/katas(\?q=[^#]*)?$/, /^\/katas\/(mine|attempts)$/,
     /^\/katas\/[a-z0-9-]+\/[a-z0-9-]+(\/(files|reviews))?$/, /^\/attempts\/[0-9a-f-]{36}$/,
     /^\/q\/[0-9a-f-]{36}$/, /^\/[a-z0-9-]+\/(workspaces|questionnaires)$/,
     /^\/[a-z0-9-]+\/workspaces\/[0-9a-f-]{36}$/, /^\/[a-z0-9-]+$/,
   ];
   ```

   (`/[a-z0-9-]+` matches the profile; `/device`, `/signin`, `/account` and the other fixed
   one-segment routes are excluded by a reserved list mirroring `identity`'s reserved handles in
   `backend/internal/identity/handle.go`, `/dashboard` being its own shape; `workspaces/new` is not a
   UUID.) A path that fails is ignored.
3. When the current URL already equals the path, nothing happens (no notice, no toast).
4. When the page has unsaved input (see below), it shows an info toast
   "Your agent wants to show <label>" with the action Open (a router link to the path; a toast link is
   not navigation and the user clicks it).
5. Otherwise it remembers `{label, client}` as the notice, calls `router.navigateByUrl(path)`. The
   shell moves focus to the new `<h1>` as for any navigation. In a background tab this happens in the
   background; focus inside a hidden document does not bring the window forward.
6. The notice (`<kt-follow-notice>`, rendered by `App` above the `router-outlet`) reads "Opened by
   your agent (<client>)." or "Opened by your agent." with "Go back" (`Location.back()`) and ✕. It
   disappears on the next navigation that was not the agent's, and on ✕.

**Unsaved input** is declared, not guessed: a small registry `UnsavedInput` (shared,
`frontend/projects/shared/src/unsaved-input.ts`) where a page calls
`inject(UnsavedInput).track(() => this.form.dirty && !this.saving())`; the registration ends with
the page's `DestroyRef`. `has()` asks every registered function. Registered: the human review form
(`pages/attempt/review-form.ts`), the review-request message on the attempt page, the kata settings
tab, the profile, security and tokens settings sections, the new-workspace form. The questionnaire
page does **not** register: its drafts are saved as you type, so leaving it loses nothing.

- **Rejected: a DOM heuristic** (any `.ng-dirty` or non-empty `textarea` in `main`). The catalogue's
  search and filter fields are dirty forms too, and following would stop working on the very page
  agents most often replace. Pre-filled fields (Angular sets `value` as a property, not the
  `defaultValue`) make "differs from default" unreliable.
- **Rejected: navigating anyway and relying on Back.** Angular discards component state on
  navigation; a half-written review is lost.

### 7. MCP: `show_in_browser`; `create_questionnaire` gains `show`

`show_in_browser` takes `target`, `id`, `kata`, `tab`, `q`, `handle` and wraps `POST
/api/v1/navigate`. Not read-only (it changes what the user sees), not destructive. Description: shows a
Katalog page in the tabs where the user turned on "Follow your agent"; when `shown` is false, tell the
user the returned `url`; use it after something the learner should look at (a started attempt, a
posted review, a new questionnaire), not for every step. When `shown` is false the result's text
starts with "No browser tab follows you. Give the user this URL: <url>".

`create_questionnaire` gains `show` (boolean, default **true**). After a successful creation the tool
calls navigate with `{"target":"questionnaire","id":…}` and adds `shown` and `tabs` to the result;
a failing navigate (429, network) gives `shown:false` and never fails the creation. This is the one
tool that makes two api requests; the `Tools` requirement says so.

- **Rejected: `show` default false.** A tab only follows because the learner asked it to; a
  questionnaire is exactly what they must look at, and the agent then waits for it. Defaulting to
  false would make the most valuable case depend on the agent remembering a flag.
- **Rejected: `show` as a field of `POST /api/v1/questionnaires`.** It would tie the questionnaire
  service to navigation and bypass the navigate rate limit; the CLI wants the same two-step flow
  anyway (Decision 8).

### 8. CLI: `katalog open [target] [ref]`; `questionnaire create` follows first

```
katalog open                                  # dashboard
katalog open attempt                          # the attempt of the current folder
katalog open attempt go-worker-pool-1         # by name (or id), as elsewhere in the CLI
katalog open kata alice/go-worker-pool --tab reviews
katalog open katas worker pool                # search text (the remaining words)
katalog open workspace                        # the workspace of the current folder
katalog open questionnaire 9a3f0c…
katalog open profile alice
katalog open my-katas | attempts | workspaces | questionnaires
```

The CLI resolves references (attempt name → id via the attempt list, current folder → attempt via
`origin`, current workspace via `.katalog/workspace.json`) and sends `POST /api/v1/navigate`. Then:

- `shown:true` → prints "Shown in your following tab: <label>" (or "… in N following tabs").
- `shown:false` → opens `url` in the local browser (the CLI runs on the learner's machine, unlike the
  MCP server) and prints it; when that fails, prints it with a note. `--print` only prints.
- `--json` prints the api's object; it still opens the browser when nothing was shown, unless `--print`.
- 429 → fails with code `too_many_requests` (exit 1) like any api error: the answer carries no URL, and
  rebuilding paths in the CLI would duplicate the api's target table. `questionnaire create` already
  has the questionnaire's URL, so there a refused navigate simply falls back to opening the browser.

`katalog questionnaire create` (without `--no-open`) now calls navigate with the new questionnaire
first and opens the local browser only when no tab follows, so a following learner never gets a
second tab. `--no-open` does neither.

### 9. The pill and where it sits

The pill is a kit component `<kt-follow-pill>` (`frontend/projects/shared/src/kit/shell/follow-pill.ts`)
so `/_kit` can show it: a rounded chip in `--color-ember-subtle` with `--color-ember` text and a
dot, the text "Following your agent" and an ✕ button named "Stop following your agent". It is placed
in the top bar's `[topbar]` slot before the inbox link, i.e. between the search box and the inbox.
The dot pulses gently, not with `prefers-reduced-motion: reduce`. On viewports below 30 rem the text
is visually hidden (kept as the pill's accessible name), leaving dot and ✕, so the phone top bar does
not overflow. The pill has `role="status"`, so turning follow on is announced.

The top-bar logo styling (`.mark` without tile in `shell.scss`) is left exactly as it is.

### 10. Workspace guidance

The core skills learn when to show (each a sentence or two):

- `katalog-start`: after starting, `katalog open attempt <name>` / `show_in_browser`, so a following
  tab shows the new attempt.
- `katalog-resume`: the same for the resumed attempt.
- `katalog-review`: after posting the review, show the attempt page.
- `katalog-ask`: `create_questionnaire` shows the questionnaire in a following tab by itself
  (`show`), the CLI's `questionnaire create` too; tell the learner the URL only when `shown` is false.

Common rule, in `katalog-ask` and repeated briefly where used: only the learner can make a tab
follow (user menu → "Follow your agent"); when nothing is shown, give the URL once; don't show pages
for every small step; never ask the learner to turn on following more than once.

The owner's `AGENTS.md.tmpl` carries staged work and is not edited here; a suggested paragraph for it
is handed over separately.

### 11. Tests (written, run in the consolidated pass)

- Go: `navigate` package (targets → paths and labels, 400/404 cases, rate limit, `shown`/`tabs` with
  and without a fresh presence row, `navigate` published only with tabs); `events` stream (`follow=1`
  in `hello`, `navigate` skipped on a normal stream and written on a following one, presence
  open/touch/close through a fake); `mcpserver` (`show_in_browser` request and "No browser tab"
  note, `create_questionnaire` with default `show` calling navigate, `show:false` not calling it,
  tool list of sixteen); `cli` (`open` for attempt by name, folder, kata with tab, `--print`, browser
  opened only when not shown; `questionnaire create` not opening the browser when shown).
- Frontend (Vitest): `Events.setFollow` reconnects with `?follow=1`, `onNavigate`; `FollowAgent`
  (storage restore, shape check, unsaved input → toast, same URL → nothing, navigate → notice);
  `UnsavedInput`; `FollowPill`.
- e2e (`e2e/`): `follow-agent.spec.ts`: turn on follow, call `POST /api/v1/navigate` with a PAT of the
  e2e user, the tab lands on the attempt with the notice; Go back returns.

## Risks / Trade-offs

- **A duplicated tab follows too** (browsers copy `sessionStorage` on "Duplicate tab"). Both then
  navigate; `tabs` says 2. Acceptable, and the pill shows on both.
- **Per-process rate limit** lets N processes allow 10·N per minute. Documented; production runs one
  api process today.
- **Presence lag**: a tab closed without a clean disconnect counts for up to 50 s; the agent may say
  "shown" for a tab that just closed. Harmless.
- **Agent text in the label** only via the questionnaire's title, which its page shows anyway.

## Migration Plan

One migration `backend/migrations/00019_follow_streams.sql` (new table, nothing to backfill). Rolling
back drops the table; the stream then ignores presence errors. Existing workspaces become outdated
(templates changed) and are regenerated by their owners.
