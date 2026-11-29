## Why

The platform reviewer judges a submission only by reading it: it never runs code, and today it sees one
diff against the version, not the commit history. Its system prompt says "When the material does not let
you decide a check, mark it not satisfied". Checks about things reading cannot show therefore never pass.

A real case on production, attempt `rm/go-dejava-map-copies-1` (kata `katalog/go-dejava-map-copies`),
submissions 1 to 3:

- "go vet ./... reports nothing, gofmt -l . lists no files, and go test ./... passes": `ANSWERS.md`
  pasted `ok … (cached)`. The reviewer rejected it as "no fresh run". `(cached)` is how Go reports a
  passing test it did not have to rerun, and the code is clean.
- "The prediction in ANSWERS.md was written before the fix": the learner had committed the prediction
  alone (`19df533`) before the fix (`c44e24d`) and named both hashes. The reviewer called the order "only
  claimed in the text" and asked for a separate commit, which already existed.

Each review repeated the same two demands, so the learner could only resubmit in a loop. The owner's
call: loosen the review and trust the learner about timing and runs.

The same reviews also showed a second fault. The summaries ended in `}]}]}` and `}]}]}</br>{`: the
model leaked pieces of its JSON envelope into the last string, and the server stored them.

## What Changes

- The reviewer takes the learner's word on what reading cannot show: whether commands ran and with which
  result, and the order in which things were written. A statement or pasted output counts as true. A cached
  test result is a passing run. Hashes or dates the learner names count as the order. Without a statement,
  the check is judged by whether the code plausibly bears the claim out. Such a check is unmet only when
  the material contradicts it (code that cannot compile, unformatted lines, changed test expectations, a
  prediction that already knows the fix) or nothing at all speaks for it. The reviewer never asks for a
  fresh run or a separate commit. The reasoning says when a judgement rests on the learner's word.
- Every other check stays as strict as before: undecidable means not satisfied.
- Prose fields of the answer lose trailing brackets, braces and `<br>` tags before they are stored.
- The prompt version becomes `review/2`. It is part of the input digest, so an unchanged submission is
  reviewed again under the new rule instead of reusing an old review.

## Capabilities

### New Capabilities

### Modified Capabilities
- `platform-reviews`: a new requirement for claims only the learner can know; output normalisation removes
  trailing JSON fragments.

## Impact

- `backend/internal/attempts/aireview/prompt.go`: the system text and `PromptVersion`.
- `backend/internal/ai/tidy/tidy.go`: `StripTrailingJunk`, applied in `Text`, which every prose field
  of every answer kind goes through (platform reviews and kata checks).
- No schema, migration or UI change. Stored reviews stay as they are; a new request reviews again.
