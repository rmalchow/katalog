## ADDED Requirements

### Requirement: Opening the editor on work
After `start` cloned an attempt, after `resume` cloned or updated one, and after `kata create` cloned a kata, the client SHALL start the editor remembered for the instance on that folder, unless `--no-editor` is given, as it starts the editor on the workspace: a graphical editor without waiting for it, with or without a terminal; a terminal editor SHALL NOT be started and SHALL only be named with the folder in text output. Without a remembered editor, or with `none`, it SHALL start nothing and SHALL NOT choose one. A failure to start the editor SHALL be a warning and SHALL NOT change the exit code. With `--json` the answer SHALL carry `editorOpened`, `true` only when an editor was started.

#### Scenario: Start opens the attempt
- **WHEN** `bob` with editor `code` remembered for `https://www.ktlg.dev` and base `/home/bob/Katalog` runs `katalog start katalog/go-worker-pool --json` through a pipe
- **THEN** `code /home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1` is started and the answer has `"editorOpened":true`

#### Scenario: Resume opens it again
- **WHEN** the attempt's clone exists and `bob` runs `katalog resume go-worker-pool-1`
- **THEN** the clone is fast-forwarded and `code` is started on it

#### Scenario: Kata create opens the kata
- **WHEN** `bob` with editor `code` remembered runs `katalog kata create go-channels`
- **THEN** `code` is started on `/home/bob/Katalog/ktlg.dev/bob/katas/go-channels`

#### Scenario: Nothing remembered
- **WHEN** no editor is remembered for the instance and `code` is on `PATH`
- **THEN** `katalog start katalog/go-worker-pool` starts no editor and its output names none

#### Scenario: Terminal editor
- **WHEN** the remembered editor is `vim`
- **THEN** `vim` is not started and the output has `Open it yourself with: vim ` followed by the attempt's path

#### Scenario: Opted out
- **WHEN** `bob` runs `katalog resume go-worker-pool-1 --no-editor --json`
- **THEN** no editor is started and the answer has `"editorOpened":false`

#### Scenario: Editor missing
- **WHEN** the remembered editor `code` is no longer on `PATH`
- **THEN** `katalog start katalog/go-worker-pool` prints a warning, clones the attempt and exits 0
