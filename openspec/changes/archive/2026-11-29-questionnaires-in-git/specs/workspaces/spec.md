## MODIFIED Requirements

### Requirement: Questionnaire guidance
The core template set SHALL render a skill `katalog-ask`, in the same format and location as the other core skills, that tells the agent to ask in chat for one or two quick questions, confirmations and the back-and-forth of teaching, and to use a questionnaire for three or more questions at once, questions with code, self-assessments, quizzes, reflections and whenever a kata's teacher instructions ask for one; how to create one, link it to an attempt, wait for it and read earlier answers with the CLI and with the MCP tools; that answers arrive only after the learner submits and that a decline is to be accepted; never to ask the learner to fill in a file instead; and never to ask for passwords, tokens or other secrets. It SHALL tell the agent to send a kata quiz with `katalog questionnaire create --from answers/<quiz>.yaml` or `create_questionnaire` with `quiz`, to have the answers written into that file and committed before any further work, and without the CLI to write them in the answer file format and commit only that file; to journal ad-hoc questionnaires with `--journal` and topics in the workspace, never in an attempt; never to copy answers into other files; and that a learner who prefers the editor fills in `answers/<quiz>.yaml`, which `katalog status` checks. The skills for starting and resuming an attempt SHALL tell the agent to send every `before_work` quiz whose file is not answered and to show task code only after its answers are committed; the skill for submitting SHALL tell it to send `before_submit` quizzes before the first submission and `after_pass` quizzes after a pass, and to read the quiz warnings of `katalog submit`; the skills for finding a kata, starting and resuming an attempt SHALL tell it to read the learner's earlier journal entries on the topic. `AGENTS.md` SHALL explain `answers/` in attempts, public with the attempt, and `journal/` in the workspace, private. The skills for finding a kata, starting an attempt, resuming an attempt and reviewing a submission SHALL route such questions to `katalog-ask`, and the skill for creating a kata SHALL tell authors that teacher instructions may ask the agent for a questionnaire, to define questions the kata asks at a fixed moment as quizzes under `quizzes/` in format version 2, to refer to their answers as `answers/<quiz>.yaml` in checks, to keep expected answers in the teacher instructions, never to ship `answers/`, and never to ask learners to fill in a file such as `ANSWERS.md` by hand.

#### Scenario: Skill rendered
- **WHEN** a workspace is generated for `claude-code`
- **THEN** it contains `.claude/skills/katalog-ask/SKILL.md` whose front matter has `name: katalog-ask` and whose text names `katalog questionnaire create`, `create_questionnaire` and `wait_for_questionnaire`

#### Scenario: Flows route to the skill
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-start/SKILL.md`, `katalog-resume`, `katalog-find-kata` and `katalog-review` name `katalog-ask`, and `katalog-start` forbids asking the learner to fill in a file

#### Scenario: Quiz guidance
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-ask/SKILL.md` names `--from answers/`, `quiz`, `--journal` and `journal/`, `katalog-start` and `katalog-resume` name `before_work` and require the answers to be committed before task code is shown, and `katalog-submit` names `before_submit` and `after_pass`

#### Scenario: Authoring guidance
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-create-kata/SKILL.md` names `quizzes:`, `formatVersion: 2` and `answers/`, and forbids asking learners to fill in `ANSWERS.md`

#### Scenario: Folders explained
- **WHEN** a workspace's `AGENTS.md` is generated
- **THEN** it explains `answers/` in attempts as readable by signed-in users and `journal/` as private to the workspace

#### Scenario: Existing workspace
- **WHEN** the api starts with this template set and a workspace was generated before it
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated
