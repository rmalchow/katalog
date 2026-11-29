## ADDED Requirements

### Requirement: Editor guidance
The skills for starting an attempt, resuming an attempt and creating a kata SHALL tell the agent that the CLI opens the learner's editor on the folder by itself, that it reports this as `editorOpened` with `--json`, never to open an editor itself, and to pass on a line naming a terminal editor to the learner.

#### Scenario: Skills name the editor
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-start/SKILL.md`, `katalog-resume` and `katalog-create-kata` name `editorOpened` and `Open it yourself with:` and forbid opening an editor
