## Why

A learner using Katalog works in two places at once: the **terminal**, where their agent (Claude Code,
Codex, opencode … in the learner's *workspace*, the git repository with an `AGENTS.md` and skills that
Katalog generates) talks to Katalog through the MCP server at `<public URL>/mcp` or the `katalog` CLI;
and the **browser**, where `www` shows the dashboard, the attempt page with its reviews, the
questionnaire page `/q/<id>` and so on.

Two earlier changes made the browser keep up with the terminal:

- `live-events` (archived) gave every signed-in tab one *event stream*: a long-lived
  `GET /api/v1/events` response in the Server-Sent Events format, over which the api says "attempt
  `0b6f…` changed, refetch it if you show it". Pages now refresh on their own when the agent submits or
  posts a review.
- `questionnaires` (archived) let the agent ask the learner several structured questions on a page
  (`/q/9a3f0c…`) and wait for the answers.

What is still missing is the agent **showing** the learner something. When Bob's agent has posted its
review of `go-worker-pool-1`, it can only print a URL into the chat:

```
Review posted: needs work (2 of 3 objectives). See https://www.katalog.acmealias.org/attempts/0b6f2c1e-…
```

Bob then has to find his browser, find the right tab, paste the URL. With a questionnaire it is worse:
the agent creates it, prints the link, and waits up to 50 seconds per round while Bob has not even
noticed. The agent cannot open a browser itself: the MCP server runs on the Katalog instance, not on
Bob's laptop, and the CLI's "open the browser" opens a *new* tab every time, not the one Bob is
looking at. The owner put it as: "follow-agent is very nice, and that with the questionnaires — in one
cohesive session — would be a great win."

## What Changes

This change adds **follow mode**: Bob hands one browser tab over to his agent, and the agent can then
steer that tab to a Katalog page, and nothing else.

- **Opt-in per tab.** The user menu in `www`'s top bar gets an item "Follow your agent". Turned on, the
  tab reopens its event stream as `GET /api/v1/events?follow=1` and the top bar shows a pill
  "● Following your agent ✕" in the warm *ember* accent until it is turned off. The choice is
  remembered for this tab only (`sessionStorage`), so a reload keeps it but a new tab, another
  browser or another device never follows by itself.
- **`POST /api/v1/navigate`** (bearer token or session): the agent names a *target* from a closed list,
  never a URL, e.g. `{"target":"attempt","id":"0b6f2c1e-…"}`. The api checks that the thing exists and
  that the user may see it, builds the path (`/attempts/0b6f2c1e-…`), sends a `navigate` event to the
  user's *following* streams only, and answers `{"url":"https://…/attempts/0b6f…","path":…,"label":…,
  "shown":true,"tabs":1}`. With `shown:false` (no tab follows) the agent prints the URL instead.
  Targets: `dashboard`, `katas` (optional search text), `kata` (optional tab Overview, Files or
  Reviews), `my-katas`, `attempts`, `attempt`, `workspaces`, `workspace`, `questionnaires`,
  `questionnaire`, `profile`. At most 10 requests per minute per user.
- **Presence** in a new table `follow_streams`: one row per following stream, refreshed at each
  25-second heartbeat, so any api process can answer `shown` and `tabs` truthfully.
- **In the tab**: the `navigate` event's path is checked again against the same list of shapes,
  then the tab navigates and a notice at the top of the page says "Opened by your agent (Claude Code)"
  with "Go back". When the current page holds unsaved input (a half-written human review, a token
  name, profile edits), the tab does not navigate; it shows a toast "Your agent wants to show
  Attempt go-worker-pool-1 — Open" instead.
- **MCP**: a new tool `show_in_browser` with the target fields; `create_questionnaire` gains `show`
  (default true): a following tab jumps to the new questionnaire, and the result says whether it did.
- **CLI**: `katalog open [target] [ref]`, e.g. `katalog open attempt go-worker-pool-1`,
  `katalog open` alone for the dashboard. When no tab follows, the CLI opens the local browser (it
  runs on the learner's machine) or with `--print` only prints the URL. `katalog questionnaire create`
  now shows the questionnaire in a following tab and opens a new browser tab only when none follows.
- **Workspace skills** learn when to show a page: after starting or resuming an attempt, after
  posting a review, when creating a questionnaire; and that a tab only follows when the learner chose
  so.

It is the third and last change split out of the shaping proposal `docs/proposals/live-sessions/`
(`changes.html`, "A3 follow-agent"). With it archived, that proposal is fully carried
(by `live-events`, `questionnaires` and `follow-agent`) and moves to `docs/proposals/archive/`.

## Capabilities

### New Capabilities
- `agent-navigation`: the navigate endpoint, its closed set of targets and what may never be one,
  existence and visibility checks, presence and the answer, delivery to following streams only, the
  rate limit.

### Modified Capabilities
- `live-events`: the stream accepts `follow=1`, says so in `hello`, keeps presence and carries
  `navigate` only when following.
- `mcp`: Tools: the exact list grows by `show_in_browser`; `create_questionnaire` gains `show`.
- `cli`: Command-line client: `open` joins the command list; Questionnaire commands: a following tab
  first; new requirement "Opening pages".
- `web-app`: Application layout: the follow item in the user menu and the pill in the top bar; new
  requirement "Following the agent".
- `workspaces`: new requirement "Show-in-browser guidance" for the core skills.

## Impact

- **api** (`backend/cmd/api`): new package `backend/internal/navigate` (handler, targets, rate
  limit); `backend/internal/events/stream.go` learns `follow=1` and presence; migration
  `backend/migrations/00019_follow_streams.sql`.
- **mcp** (`backend/internal/mcpserver`): `show_in_browser`, `create_questionnaire` `show`.
- **cli** (`backend/internal/cli`): `cmd_open.go`, `questionnaire create` uses navigate first.
- **www** (`frontend/projects/www`) and shared (`frontend/projects/shared`): `Events` gets a follow
  mode and navigate callbacks; a `FollowAgent` service, the pill (kit), the notice, an
  `UnsavedInput` registry that the review form, the review-request message, kata settings, profile
  settings, tokens and the new-workspace form register with.
- **Workspace templates**: skills `katalog-start`, `katalog-resume`, `katalog-review`, `katalog-ask`;
  existing workspaces become outdated and are regenerated by their owners as usual. The owner's
  `AGENTS.md.tmpl` is not touched here (it carries staged work); a suggested paragraph is handed over
  separately.
- **No new deployment**, no new dependency, no secrets. Admin app untouched (it never follows).
