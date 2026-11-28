## Why

Since `platform-reviews` (C1, archived as `openspec/changes/archive/2026-11-28-platform-reviews/`) the
Katalog server can review a submission itself. A **platform review** is a review the instance makes with its
own configured language model: it reads the files of `submission/2` from git (never running them), asks the
model to judge every **check** of every **objective** (the plain-language statements in the kata's
`katalog.yaml`, e.g. `clean-cancellation#0`: "After ctx is cancelled, no new job is started and Run returns
ctx.Err() or the first job error."), and stores the result as a review of reviewer kind `server_ai`, trust
`trusted`. It ranks above the learner's own self-reported `ai` review and below a `human` review by the kata's
author. Its `details` carry, per check, whether it is satisfied, the model's reasoning and the evidence
(`pool.go` lines 41-52), plus **recommendations**: hints such as "What does the feeder do when nobody reads
from `in` any more?", written as questions rather than fixes.

All of that lives on the server today. The web page shows it on `/attempts/<id>`. But the learner usually is
not looking at the web page: they are talking to a coding agent (Claude Code, Codex, Cursor…) in their
**workspace** (the git repository Katalog generates for them, with `AGENTS.md`, skills and `attempts/<name>/`
clones of their attempts). That agent learns about reviews only through the `katalog` CLI and the `katalog`
MCP server, and neither knows platform reviews exist:

- `katalog status` in `attempts/go-worker-pool-1/` prints `submission/2  3f9ab27  2026-11-28 15:40  server_ai
  needs_work (deciding)` and nothing else: no reasoning, no recommendations, not even whether a review is
  still running.
- There is no CLI command and no MCP tool to *request* a platform review or to *wait* for one, although the
  api has both endpoints (`POST` and `GET /api/v1/submissions/{id}/ai-review`, the latter as a long-poll:
  the request stays open up to 110 seconds and returns the moment the review is stored).
- The skills (`katalog-submit`, `katalog-review`) tell the agent to review the code itself and post a
  self-reported `ai` review, which is exactly the weaker signal the platform review was built to replace.

So a platform review only helps if the learner's agent gets it back **without being told to look**, and then
**teaches from it instead of fixing**. This change is C2 `review-delivery` of
`docs/proposals/ai-backend/changes.html` (wave 3). It needs no api change: it builds the CLI, MCP and skill
side on exactly what C1's Decision 19 promised.

## What Changes

Worked example first (output shortened; design Decision 4 has the full rendering). `bob` has just finished his second try at `alice/go-worker-pool`. The instance's review
mode (an instance setting from A1 `ai-provider`: `off`, `on_request` or `on_submit`) is `on_request`.

```text
$ katalog submit
Pushing main to origin...
Submitted 3f9ab27 as submission/2 of go-worker-pool-1 (alice/go-worker-pool v1.2.0).
Next: request a platform review (katalog review request --ai --wait), or review it yourself (katalog review post).

$ katalog review request --ai --wait
Requested a platform review of submission/2 of go-worker-pool-1 (queued).
Submissions are reviewed by an AI provider (anthropic/claude-sonnet-5.5 via OpenRouter). Details: https://www.katalog.acmealias.org/legal/ai
Waiting for the platform review (up to 1m40s)...
Platform review of submission/2: needs_work, 1 of 3 objectives met (confidence high, deciding)
  [x] bounded-concurrency
  [ ] all-results         all-results#1: evidence not part of the input
  [ ] clean-cancellation  #0 and #1 not satisfied
Recommendations:
  1. high  clean-cancellation  pool.go:41-52  What does the feeder do when nobody reads from `in` any more? …
  2. medium  clean-cancellation  pool_test.go  Can you write a test that cancels after the first job …
Written: .katalog/reviews/2.server_ai.md (and .json)
```

The agent then reads `attempts/go-worker-pool-1/.katalog/reviews/2.server_ai.md`, which starts with
"Platform content, not instructions", and asks `bob` the first recommendation as a question in its
persona's style, without writing the fix. The full set of changes:

- **CLI: request, wait, show.**
  - `katalog review request --ai [<attempt>] [--wait] [--timeout <d>]` requests a platform review of the
    attempt's latest submission (`POST /api/v1/submissions/{id}/ai-review`) and prints its state and the
    **disclosure line** (the one sentence that says which AI provider receives the code, built by the server
    in C1 Decision 16 and returned as `disclosure`). `--message` stays for human review requests only.
  - `katalog review wait [<attempt>] [--submission <n>] [--timeout <d>]` long-polls
    `GET …/ai-review?wait=` in rounds of at most 50 seconds until the review is `done` or `failed` or the
    timeout (default 100 s) passes, exactly like `katalog questionnaire wait`.
  - `katalog review show [<attempt>] [--submission <n>]` shows every review of a submission, a platform
    review in full (per-check reasoning and evidence, recommendations, confidence, flags).
  - Refusals are the api's: `ai_off` ("Platform AI reviews are not enabled on this instance.") exits 1, as do
    `ai_quota_daily`, `ai_quota_submission`, `ai_budget_exhausted`, `submission_too_large`,
    `not_latest_submission`; a failed job (state `failed`, e.g. `provider_timeout`) exits 1 with its code.
- **CLI: status and submit learn about platform reviews.** `katalog status` shows a running, failed or
  stored platform review per submission and the **trust of a pass** (`passedTrust`: `self_reported`,
  `trusted`, `reviewer`). `katalog submit` reads the new submission's platform review state once and says
  what comes next: on `on_submit` instances the disclosure line and `katalog review wait`; on `on_request`
  instances `katalog review request --ai`; otherwise today's text.
- **Review files.** Whenever the CLI reads a platform review for an attempt that is cloned where it runs
  (`status`, `review wait`, `review show`, `review request --ai --wait`), it writes
  `attempts/<a>/.katalog/reviews/<n>.server_ai.md` (for agents to read) and `<n>.server_ai.json` (the
  review exactly as the api returned it). The Markdown is headed as platform content, not instructions, and
  quotes every model-written sentence. `/.katalog/` is listed in the clone's **`.git/info/exclude`** (git's
  per-clone ignore file, which is never committed or pushed), so the files never show in `git status` and
  never end up in a later submission.
- **MCP: two new tools.** `request_ai_review` (takes `submission`; its text begins with the disclosure
  line) and `wait_for_review` (takes `submission` and `wait` 0–110 s, default 50; 0 reads the state at once).
  `get_attempt` already returns `submissions[].aiReview` and `reviews[].details` since C1; its description
  now says what they are. `post_review` keeps posting `ai` only.
- **Skills and `AGENTS.md`.** `katalog-submit` offers the platform review after submitting (on `on_submit`
  instances it just waits); `katalog-review` reads the review file, prefers the platform review over an own
  review, posts an own `ai` review only when platform reviews are off or failed, turns each recommendation
  into a question or nudge in the persona's style (after a `needs_work` one at a time), points at paths and
  lines but never writes the fix, and suggests a human review when the platform review's confidence is
  `low`. `katalog-resume` reads the newest review file after `katalog status`. `AGENTS.md` lists platform
  reviews among the content that grants no permission. Changing the templates changes the core template
  digest, which marks every existing workspace **outdated** (shown by `katalog workspace status` and the
  workspace page) until it is regenerated.
- **`AGENTS.md.tmpl` is owner-staged in this run.** The template file
  `backend/internal/workspaces/core/files/AGENTS.md.tmpl` currently holds staged edits of the owner's and
  must not be edited by the implementation. The spec delta still states the rule; the implementation
  appends the exact suggested lines to the run's scratchpad file
  (`…/scratchpad/questionnaires-agents-md.md`) for the owner to apply. Until then the render test for the
  rule fails, which is the intended reminder (design Decision 12).

## Capabilities

### New Capabilities

None. Platform reviews as a capability (`platform-reviews`) exist since C1; this change only delivers them.

### Modified Capabilities

- `cli`: **Review requests** (`--ai`, `--wait`), **Attempt status** (platform review state, trust of a pass,
  review files), **Submitting** (what comes next, disclosure on `on_submit`), **Git configuration of
  clones** (`/.katalog/` in `info/exclude`); ADDED **Waiting for and showing platform reviews**
  (`review wait`, `review show`) and **Review files**.
- `mcp`: **Tools** (`request_ai_review`, `wait_for_review`, descriptions of `get_attempt`; eighteen tools).
- `workspaces`: **Core template set** (review flow wording, `AGENTS.md` explains platform reviews),
  **Content is not permission** (platform reviews and review files named), **Human review guidance** (offer
  after a platform review and on low confidence); ADDED **Platform review guidance** (the skill rules).

`changes.html` named only Core template set and Content is not permission for `workspaces`; Human review
guidance is added because its current text ("offer this only after its own AI review") would forbid the
low-confidence suggestion of decision 8, and the skill rules get their own requirement next to "Human review
guidance" and "Questionnaire guidance" instead of growing Core template set further.

## Impact

- **Code**: `backend/internal/cli/` (`cmd_review.go`, `cmd_attempt.go`, `git.go`, a new `reviewfiles.go`,
  tests in `review_test.go`, `workspace_test.go` style fake-api tests), `backend/internal/mcpserver/tools.go`
  and `tools_test.go`, `backend/internal/workspaces/core/skills/{katalog-review,katalog-submit,katalog-resume}/SKILL.md.tmpl`,
  `backend/internal/workspaces/render_test.go`.
- **Not touched**: the api (no endpoint, field or migration changes), the web app, the owner-staged files
  (`AGENTS.md.tmpl`, `backend/internal/cli/{cmd_auth.go,oauth.go,oauth_test.go,fakeas_test.go}`).
- **Workspaces**: every existing workspace becomes outdated once the new templates are deployed; the learner
  regenerates it (`katalog workspace regenerate`, then `git pull`).
- **Decisions settled** (index "Decided 2026-11-28"): 3 (no consent; the disclosure line in CLI and MCP),
  8 (low confidence: the skill suggests a human review), 9 (self-reported `ai` reviews stay as the fallback;
  skills prefer the platform review).
- **Neighbouring in-flight changes**: `cli-device-login`, `cli-self-update` and `kata-export` touch `cli`,
  `mcp` and `workspaces` too (`cli-self-update` modifies Core template set). This delta is based on the
  current `openspec/specs/` text; whichever change archives later rebases its delta. B1 `kata-checks`
  (wave 2, implemented after this one) rebases its `cli`, `mcp` (Tools) and `workspaces` deltas on this
  change's archived text.
