## ADDED Requirements

### Requirement: Kata quiz guidance
The skills for starting and resuming an attempt SHALL tell the agent to create the kata's quizzes due `before_work` before any work and wait for them; the skill for submitting SHALL tell it to create the quizzes due `before_submit` before the first submission and wait for them, and after a pass those due `after_pass`; each with `katalog questionnaire create --from-kata <quiz id>` or the MCP tool `create_questionnaire` with `quiz`, and to accept a decline. The skills for asking, starting an attempt and submitting SHALL forbid writing questionnaire answers into files or commits, and SHALL say that the platform reviewer reads kata-quiz answers directly and of other questionnaires only when they were submitted, so answers meant as evidence belong in a kata quiz. The agent SHALL be told not to show a quiz file's questions before the quiz is due. The skill for creating a kata SHALL tell authors to define questions the learner must answer at a given moment as quizzes under `quiz/` in the manifest, to refer to them by id in checks (for example "the `prediction` quiz was submitted before the first push changing `bins/bins.go`"), to keep expected answers in the teacher instructions, and never to ask for answers in a file such as `ANSWERS.md`.

#### Scenario: Skills rendered
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-start/SKILL.md` and `katalog-submit` name `--from-kata` and the MCP `quiz` argument, `katalog-ask`, `katalog-start` and `katalog-submit` forbid writing answers into files or commits, and `katalog-create-kata` names `quizzes`, `quiz/` and `when`

#### Scenario: Existing workspace
- **WHEN** the api starts with this template set and a workspace was generated before it
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated
