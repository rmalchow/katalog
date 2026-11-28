## ADDED Requirements

### Requirement: Questionnaire guidance
The core template set SHALL render a skill `katalog-ask`, in the same format and location as the other core skills, that tells the agent to ask in chat for one or two quick questions, confirmations and the back-and-forth of teaching, and to use a questionnaire for three or more questions at once, questions with code, self-assessments, quizzes, reflections and whenever a kata's teacher instructions ask for one; how to create one, link it to an attempt, wait for it and read earlier answers with the CLI and with the MCP tools; that answers arrive only after the learner submits and that a decline is to be accepted; never to ask the learner to fill in a file instead; and never to ask for passwords, tokens or other secrets. The skills for finding a kata, starting an attempt, resuming an attempt and reviewing a submission SHALL route such questions to `katalog-ask`, and the skill for creating a kata SHALL tell authors that teacher instructions may ask the agent for a questionnaire.

#### Scenario: Skill rendered
- **WHEN** a workspace is generated for `claude-code`
- **THEN** it contains `.claude/skills/katalog-ask/SKILL.md` whose front matter has `name: katalog-ask` and whose text names `katalog questionnaire create`, `create_questionnaire` and `wait_for_questionnaire`

#### Scenario: Flows route to the skill
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-start/SKILL.md`, `katalog-resume`, `katalog-find-kata` and `katalog-review` name `katalog-ask`, and `katalog-start` forbids asking the learner to fill in a file

#### Scenario: Existing workspace
- **WHEN** the api starts with this template set and a workspace was generated before it
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated
