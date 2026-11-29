## Context

Both AI calls are a fixed system text (a Go constant with no user text in it) plus an input built from git
and fenced as untrusted text:

| Call | System text | Input builder | Version constant today |
|---|---|---|---|
| platform review | `aireview.System` (`backend/internal/attempts/aireview/prompt.go`) | `aireview.Build` (`input.go`) | `review/3` |
| kata check | `katacheck.System` (`backend/internal/katas/katacheck/prompt.go`) | `katacheck.Build` (`input.go`) | `kata_check/3` |

The version constant is part of each input digest. A request on an unchanged submission or kata commit is
answered from the last result with the same digest, so bumping it makes the next request run under the
new text.

What the platform reviewer receives since `questionnaires-in-git`, for `bob`'s attempt at
`katalog/go-dejava-zero-values` v2.0.0, submission 1, abridged:

```
# Submission 1 of attempt go-dejava-zero-values-1 (commit c44e24d81f0a)
## Files changed against v2.0.0           added answers/prediction.yaml, modified zero/zero.go (+12 −3)
## Changed files (full text, numbered lines)
## Diff against v2.0.0
## Commits from v2.0.0 to submission 1 (oldest first; …)
   3e1f0a2 2026-11-28T10:02Z Answer quiz prediction [answers/prediction.yaml]
   c44e24d 2026-11-28T10:31Z Make Config usable at its zero value [zero/zero.go]
## Previous review …
## Unchanged files of the version
```

That is everything. The learner's questionnaire screen, the chat between learner and agent, the terminal,
CI and the body of a commit message (everything after its first line) never reach the model.

And the server derives the verdict: a check counts as satisfied only with evidence `path` + `lines` in a
file sent in full (`derive.go`). Even if a commit subject said "explain why the zero value is useful:
because …", the model could not cite it. So anything that is not a committed file can at best
*support* a check (the commit order supports "`answers/prediction.yaml` was committed before the fix",
evidence still in `answers/prediction.yaml`); it can never be the evidence.

## Decisions

### 1. The commit list keeps subject lines only, and the prompt says so

The task left open whether the commit list should carry full commit messages.

*Chosen:* subject lines only, stated both in the system text ("the subject line only, never the rest of a
commit message") and in the heading of the input section: `## Commits from v2.0.0 to submission 1
(oldest first; subject lines only; times and subjects are the learner's)`.

*Rejected:* adding the message bodies. (a) A body can never be evidence under the derived-verdict rule
above, so it would make the reviewer *believe* things it then cannot credit: the same trap as the
incident, one level down. (b) It invites katas to put answers into commit messages, which contradicts the
owner's decision that answers belong in the repository, as files the learner can read back and revise.
(c) It adds learner-written text, 100 commits of it at most, to the untrusted input: more tokens and more
room for prompt injection, for no gain.

### 2. The platform reviewer is told what it does *not* see

A model told "here is the material" fills the gaps with plausible-sounding places where evidence might
live. `review/3` never said questionnaires were absent, and the kata's own README talked about them, so
"put it in the questionnaire" was a reasonable-looking hint. `review/4` opens with a block "What you see":

> You see only this: the files of the learner's repository at the submission (the changed files in full,
> other files while they fit), the diff against the kata version, the list of commits from the version to
> the submission (short id, author time, the subject line only, never the rest of a commit message, and
> the changed paths), the learner instructions, the teacher notes and a previous review. You do not see
> the learner's questionnaires, the chat between the learner and an agent, terminal sessions, CI runs,
> links outside the repository, or anything else outside the repository and the commit list. Only a file
> shown in full can be evidence; the commit list shows order and changed paths, nothing more.

and the writing rules gain:

> recommendations and summary: ask only for what the learner can put into the repository: a change to a
> file, the kata's answer files under answers/, or command output pasted into the file a quiz or check
> names. Never ask the learner to put something into a questionnaire, a commit message or the chat, and
> never suggest that a reviewer reads them. When a check needs an answer you cannot find in the files,
> point to the answer file under answers/ or ask the learner to commit it in a file.

Worked example, the incident under `review/4`: the check `no-ceremony#3` asks for an explanation "in the
questionnaires (or the commit messages)". `answers/` holds no such explanation. The reviewer marks the
check not satisfied and its hint now reads like "Where in the repository does your explanation of why
`Config{}` needs no constructor live? Commit it, e.g. in `answers/reflection.yaml`." It no longer sends
the learner to a place nobody reads. (The kata itself remains wrong; Decision 4 catches it before
publication.)

### 3. Guard: drop hints and summary sentences that send the learner to a questionnaire

The prompt is the real fix; a model can still slip. A cheap, deterministic guard in `NormalizeAnswer`
(runs before validation, never costs a call):

- a recommendation whose hint mentions "questionnaire" (any case) and names no file under `answers/`,
  neither in its text nor in its `path`, is dropped;
- a sentence of the summary (cut at `.`, `!`, `?` followed by white space, and at line breaks) that
  mentions "questionnaire" and does not contain `answers/` is dropped; an emptied summary is derived from
  the checks as before.

| Text | Kept? |
|---|---|
| hint "Put those in the questionnaires or the commit messages so they can be reviewed." | dropped |
| hint "Your prediction questionnaire answer in `answers/prediction.yaml` skips question 2." | kept |
| summary "Two checks are unmet. Answer them in the questionnaire. The code is clean." | "Two checks are unmet. The code is clean." |

*Why "questionnaire" only:* since `questionnaires-in-git` a questionnaire is never review input, so a
hint pointing at one without the file its answers land in is always wrong. The exception for `answers/`
keeps the legitimate case where a hint names the quiz and the file together.

*Rejected:* also matching "commit message" and "chat". A kata about git may legitimately get the hint
"keep the commit subject under 50 characters", and a kata may build a chat server ("the chat handler
leaks a goroutine"). Word matching cannot tell those apart; the prompt rule covers them.

*Rejected:* a repair call or `invalid_output` for such a hint. It would cost a second model call or fail
the whole review over one bad sentence; dropping a hint loses little (hints are optional, at most 8).

*Rejected:* rewriting the hint ("questionnaire" → "answer file"). The sentence around it ("so the
reviewer can see it in the questionnaire") would still be false, and a half-rewritten hint is worse than
none.

*Rejected:* recording dropped hints as a server flag in `details.flags`. Flags are shown to the learner as
reasons to distrust a review; a dropped hint does not make the review less trustworthy.

### 4. The kata check knows what the reviewer sees, and flags checks it cannot judge

`kata_check/4` gets the same "What a platform reviewer sees" block as Decision 2, written from the
author's side, and a rule under checkability:

- **Only invisible evidence can satisfy the check** (questionnaires, chat, terminal sessions, CI runs,
  external links, commit messages beyond the subject line): the existing quality flag
  `unjudgeable_check`, severity `flag`, category `checkability`.
  *Why a flag:* by the derived-verdict rule such a check can never count as satisfied, so every learner
  gets `needs_work` forever. That is exactly the definition of the quality flags: "make the kata not
  achievable". The author can fix it or acknowledge the hold; a version is not stuck.
  *Why reuse `unjudgeable_check` instead of a new rule such as `invisible_evidence`:* the meaning is the
  same ("a reviewer cannot judge this check"), and a new rule would need schema, validation, web app labels
  and a spec rule of its own for no difference in outcome.
- **The check names invisible evidence beside a committed file** ("in `answers/reflection.yaml` or the
  questionnaire"): severity `advice`, no rule. A learner can still pass via the file, but the kata
  misleads them and the reviewer.
- **`formatVersion: 1` kata relying on a hand-filled file** (`ANSWERS.md`, `NOTES.md`): the reviewer reads
  that file, so it is judgeable and not a flag. Severity `advice` (the task's "warning, not a hold"; the
  finding levels are `info`, `advice`, `flag`, and `info` is for optional polish), recommending quizzes in
  `formatVersion: 2`: answers then arrive in `answers/<quiz>.yaml`, committed when given, so the commit
  list can also show *when*.

The recommendation always points to the repository: a quiz in the manifest whose answers arrive in
`answers/<quiz>.yaml`, a check naming that file, or a file the learner commits with output pasted in.

Worked example, the incident under `kata_check/4`: v2.0.0 of `katalog/go-dejava-zero-values` with
`useful-zero-value#3` "The learner explains why the zero value is useful, answered in the attempt's
questionnaires (or the commit messages without one)." The check reports:

```
category checkability, severity flag, kind unjudgeable_check, ref useful-zero-value#3
message: The platform reviewer sees neither questionnaires nor commit message bodies, so no learner can pass this check.
recommendation: Add a quiz (quizzes/reflection.yaml, when after_work) and check "answers/reflection.yaml explains why the zero value of Config is useful."
```

The version's outcome is `flagged`, hold reason `quality`.

To help the model tell format versions apart, the rendered metadata gains a line `Format version: 1`
(the manifest file is sent too, but the metadata block is the one the model reads first). The note after
the quizzes changes "subject" to "subject line only".

*Rejected:* a deterministic pre-check that flags every check text containing "questionnaire". The check
"`answers/prediction.yaml` holds the prediction questionnaire's answers" names a questionnaire and is
perfectly judgeable; only reading the sentence tells the cases apart.

### 5. Prompt versions `review/4` and `kata_check/4`

Both texts change, so both constants change. Stored reviews and checks keep their versions; the
`questionnaires-in-git` numbering (`review/3`, `kata_check/3`) stays the previous step.

## Risks

- A model may still over-flag: a check like "the commit order shows the prediction came first" is
  judgeable (order is in the commit list; evidence is the answer file). The prompt names that case as
  visible. A wrong hold costs the author an acknowledgement, not a lost version.
- A check judged only on commit subjects ("every commit subject is in the imperative") has no file to
  cite and so cannot pass under the derived-verdict rule. Not addressed here; no kata does this today.
