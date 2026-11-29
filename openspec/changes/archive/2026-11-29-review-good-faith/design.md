## Context

The platform reviewer is a model call with a fixed system text (`aireview.System`) and the submission as
untrusted input. The server derives the verdict from the per-check answers (`derive.go`). A check counts
only with evidence: a path sent in full and line numbers that exist in it. Nothing runs; that was an owner
decision and stays.

## Decisions

### 1. Good faith is a prompt rule, not a new outcome

The change `review-evidence` (MR !9, not built yet) plans a third outcome, "can't be verified", plus run
output captured by the CLI and push times from the git server. That is the durable answer. Until it is
built, the owner wants the review loosened now. So the rule goes into the system text: trust the learner
on runs and order, unless the material contradicts it.

Evidence still works as before. The reviewer cites the learner's statement (e.g. `ANSWERS.md:38-39`, the
pasted `ok … (cached)`) or the code that bears the claim out (`bins/bins.go:44-55`, `bins/bins_test.go`
unchanged). So `derive.go` and its rule "satisfied needs valid evidence" stay as they are.

*Rejected:* deriving such checks as satisfied in code whatever the model says. The server cannot tell
which checks are about runs or order. Only the model reading the check text can.

*Rejected:* adding the commit log to the input now. It would help with order. But commit dates are set by
the learner's machine, and `review-evidence` brings server-side push times. With good faith, the
learner's statement of the hashes is enough until then.

### 2. Where trust ends

"Trust the learner" does not mean "pass anything". A check is still unmet when:

- the material contradicts the claim. Examples: the code cannot compile, lines are visibly unformatted,
  a test expectation in `bins_test.go` was changed, or the "prediction" already describes the fix in
  detail;
- nothing at all speaks for the claim: no statement, and code that does not plausibly bear it out.

The reasoning names the learner's word as the basis, so a human reviewer and the learner can see which
judgements rest on trust.

### 3. Trailing JSON fragments are stripped, not repaired

`}]}]}</br>{` at the end of a summary is envelope debris. A repair call would cost money for a cosmetic
fault. `tidy.StripTrailingJunk` removes trailing runs of `[ ] { }` and `<br>` tags (with surrounding
space) from every prose field. Prose never legitimately ends in those. Code ends inside a fence or inline
backticks, which are kept: "Use `map[string]Bin{}`" stays intact.

### 4. Prompt version `review/2`

`PromptVersion` is part of the input digest. A review request on an unchanged submission is answered from
the last review with the same digest. Bumping the version makes the next request run under the new rule.
`review-evidence` will move to `review/3`.

## Risks

- A learner could simply claim a passing run. That is accepted. The run never happened on the server
  either way, and a false claim harms only the learner's own learning. Human reviews still outrank
  platform reviews.
