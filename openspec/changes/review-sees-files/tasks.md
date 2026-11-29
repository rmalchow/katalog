## 1. Platform review (`review/4`)

- [ ] 1.1 `aireview/prompt.go`: "What you see" block (subject lines only; no questionnaires, chat, terminal, CI, links, nothing outside the repository and the commit list; only files are evidence); writing rule for recommendations and summary; `PromptVersion` `review/4`
- [ ] 1.2 `aireview/input.go`: commit list heading says `subject lines only`
- [ ] 1.3 `aireview/validate.go`: drop hints mentioning a questionnaire without a file under `answers/` (hint or path), and such summary sentences, before the empty-summary rule
- [ ] 1.4 Tests: prompt contains-assertions, heading, guard (dropped, kept with `answers/`, summary sentence, emptied summary derived), prompt version in the api test

## 2. Kata check (`kata_check/4`)

- [ ] 2.1 `katacheck/prompt.go`: "What a platform reviewer sees" block; checkability rules for invisible evidence (`unjudgeable_check` flag), invisible beside a committed file (advice), `formatVersion: 1` hand-filled files (advice, recommend quizzes); `PromptVersion` `kata_check/4`
- [ ] 2.2 `katacheck/input.go`: `Format version` line in the metadata; `QuizzesNote` says subject lines only
- [ ] 2.3 Tests: prompt contains-assertions, format version line, a `checkability` flag with `unjudgeable_check` on `useful-zero-value#3` is kept and holds for `quality`; a `checkability` advice with that rule loses it

## 3. Checks and archive

- [ ] 3.1 gofmt, `go vet` (with and without `-tags katalogdev`), `backend/scripts/check.sh`, `backend/scripts/test.sh`
- [ ] 3.2 Archive; diff `openspec/specs` against the deltas; `openspec validate --strict --all`
