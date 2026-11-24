## Why

After `kata-catalogue` (L2), a learner can find a kata and read it, but cannot *take* it. Taking a
kata is the whole point of Katalog, and the kata-library proposal
(`docs/proposals/kata-library/index.html`) already decided how it maps onto git:

- An **attempt** (one learner working through one kata, started at one published **version**, e.g.
  `v1.0.0` of `alice/go-worker-pool`) is the learner's own copy of the kata's repository, their
  **fork**, living on the platform's git server next to the kata.
- **Pushing is not submitting.** `git push` to the attempt only saves work (to continue on another
  machine, or in another workspace). Handing work in is an explicit act, a **submission**, which names
  one pushed commit. The server marks it with a tag `submission/1`, `submission/2`, … that the learner
  can neither set, move nor delete.
- A **review** judges exactly one submission: the reviewer (today: the learner's own AI tool, through
  the CLI or MCP server) reports per **objective** (the kata manifest's list of things to learn, each
  with natural-language **checks**) whether it is met, plus a verdict. Several reviews per submission
  are normal (AI first, a human later). How much a review is trusted follows from **who** wrote it,
  the **reviewer kind**, and is never stored separately.
- **Progress** is "2 of 3 objectives met" in the latest reviewed submission, and the dashboard shows
  each attempt as in progress, submitted, needs corrections or passed.

None of this exists. There is no attempt, no submission, no review, no way to start a kata, and
`repos.Policy` (L1's push policy) protects nothing for attempt repositories yet. L4 (search: "what
next for me", excluding passed katas), L5 (workspaces, whose skills start attempts and submit) and L6
(the `katalog` CLI: `start`, `resume`, `submit`, `review post`) all build on this change.

This is change L3 of the kata-library split (`docs/proposals/kata-library/changes.html`). It settles
"who may write human reviews": in the MVP, `ai` reviews are posted by the learner's own token
(self-reported), `human` reviews only by the kata's author (whoever may write the kata repository),
and `server_ai` is reserved for a later server-side reviewer.

## What Changes

- **Starting an attempt**: `POST /api/v1/attempts {"kata":"alice/go-worker-pool"}` (optionally
  `"version":"v1.0.0"`, default the latest) creates a repository of kind `attempt`, owned by the
  learner, named `<kata name>-<n>` (`go-worker-pool-1`, then `go-worker-pool-2` for a second attempt
  at the same kata), visible to signed-in users, whose branch `main` starts at the version's commit
  with the kata's history behind it. The answer carries the clone URL
  `https://www.<domain>/git/bob/go-worker-pool-1.git`.
- **A "fork at commit" operation in the git binary**: `POST /internal/v1/repos/{id}/fetch` copies one
  commit (and its history) from another hosted repository into a new one and creates a branch at it.
  It is generic (L5 can use it to seed workspaces from templates) and keeps L1's rule that only the git
  binary touches repository files.
- **A "create ref" operation in the git binary**: `POST /internal/v1/repos/{id}/refs` creates a branch
  or tag at a commit, create-only, optionally only when the commit is reachable from a given branch.
  Server-side ref creation does not run the push hooks.
- **Submitting**: `POST /api/v1/attempts/{id}/submissions {"commit":"a1b2c3…"}` (full object id,
  learner only). The commit must already be pushed and reachable from the attempt's `main`; the server
  creates the lightweight tag `refs/tags/submission/<n>` on it and records the submission.
- **Protected submission tags**: in attempt repositories, pushes may not create, move or delete
  `refs/tags/submission` or anything under `refs/tags/submission/`. The learner sees
  `remote: katalog: refs/tags/submission/1: submission tags are set by the server; submit with katalog submit`.
- **Reviews**: `POST /api/v1/submissions/{id}/reviews` with reviewer kind (`ai` or `human`), verdict
  (`passed` or `needs_work`), one result per objective of the attempt's version (`id`, `met`,
  optional `comment`) and a summary. `ai`: only the learner. `human`: only users who may write the
  kata, never the learner. `server_ai`: rejected as reserved. `passed` requires every objective met.
  Each review records its reviewer user and kind; its **trust** (`self_reported`, `reviewer`,
  `trusted`) is derived from the kind when shown.
- **Status and progress, derived**: after every submission and review the server recomputes the
  attempt's status (`in_progress` → `submitted` → `needs_corrections` or `passed`), its progress
  (objectives met in the deciding review of the latest reviewed submission) and when it was passed.
- **Reading**: `GET /api/v1/attempts` (my attempts, `?state=open|completed`, with kata, version,
  status, progress, last activity and clone URL, which is all `katalog resume` needs);
  `GET /api/v1/attempts/{id}` (one attempt with objectives, submissions and their reviews, for any
  signed-in user: no spoiler protection); `GET /api/v1/katas/{owner}/{name}/attempts` (counts started
  and passed, plus a paged list, for the author's dashboard).
- **New kata versions** need no server action: the learner merges the newer version tag from the kata
  into their attempt with plain git. The attempt keeps the version it started at; its reviews keep
  judging against that version's objectives.
- **Database**: `backend/migrations/00007_attempts.sql` with `attempts`, `submissions`, `reviews`.

Not in this change: the CLI and MCP tools that call these endpoints (L5, L6); questionnaires;
a human-review UI; server-side AI reviews; abandoning or deleting attempts; moving an attempt to a
newer version; events and scoring; mentor or peer reviewers.

## Capabilities

### New Capabilities

- `attempts`: starting an attempt (fork repository, naming, seeding at the version's commit, branch,
  visibility), push versus submit, submissions and their protected tags, attempt status and progress,
  listing my attempts, attempt detail, a kata's attempts and counts, upstream updates by the learner.
- `reviews`: reviews of one submission, reviewer kinds and who may post each, per-objective results,
  verdict rules, derived trust, which review decides a submission.

### Modified Capabilities

None. `git-hosting` (L1) and `katas` (L2) are not yet archived; this change plugs into L1's
extension points (`Protect`, `AddRule`) and adds two internal endpoints to the git binary, which L1's
requirements already cover ("only the git service reads or writes repository files", "internal
endpoints under `/internal/v1/`"). L2's `kata_versions` rows are referenced, not changed.

## Impact

- **New code**: `backend/internal/attempts/` (models, naming, status derivation, start, submit,
  review, push rule, views, handlers, routes, tests including an end-to-end test with real `git`);
  `backend/internal/gitserver/write.go` (fetch and create-ref endpoints);
  `backend/internal/repos/fork.go` (`Service.Fork`, `Service.CreateRef`).
- **Changed code**: `backend/internal/gitserver/server.go` (two routes),
  `backend/internal/repos/gitclient.go` (two calls), `backend/cmd/api/main.go` (wiring).
- **Database**: `backend/migrations/00007_attempts.sql`.
- **API**: `POST /api/v1/attempts`, `GET /api/v1/attempts`, `GET /api/v1/attempts/{id}`,
  `POST /api/v1/attempts/{id}/submissions`, `POST /api/v1/submissions/{id}/reviews`,
  `GET /api/v1/katas/{owner}/{name}/attempts`.
- **Dependencies**: none new. Requires L1 `git-hosting` and L2 `kata-catalogue` implemented; `git`
  ≥ 2.31 where the git binary and the tests run (as L1).
- **Outside the repo**: none.
