## Why

The owner asked: "the cli should open the editor for actual attempts or katas".

Today the editor opens in exactly one place. `katalog setup` asks the learner which editor to use
(question 4 of guided setup, remembered in the client's `config.json` as `editor`, for example
`"editor": "code"`), and at the end of `setup` and `katalog learn` the CLI starts that editor on the
**workspace**: the folder `~/Katalog/ktlg.dev/bob/workspaces/go-practice/` that holds the coding
agent's instructions (`AGENTS.md`, the skills) and links to `attempts/` and `katas/`.

But the learner does not write code in the workspace. When the agent runs
`katalog start katalog/go-worker-pool`, the CLI clones the **attempt** (one learner's try at one
kata, a git repository of its own) into `~/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1/`
(the "local layout": `<base>/<host>/<owner>/attempts/<name>`). That is where `main.go` and the
learner instructions are. The editor window that setup opened shows the workspace, with the
attempt buried two symlinks deep under `attempts/go-worker-pool-1/`; the learner has to find it,
or open a second window by hand. The same holds for a kata author: `katalog kata create
go-channels` clones the new kata into `~/Katalog/ktlg.dev/bob/katas/go-channels/`, and nothing
opens it.

So the editor should open where the work happens: on the attempt folder when an attempt is cloned
or resumed, and on the kata folder when a kata is created.

## What Changes

- `katalog start` (when it clones), `katalog resume` (when it clones or updates an existing clone)
  and `katalog kata create` (when it clones, not with `--here`) start the **remembered** editor on
  the folder they cloned or updated, the same way setup starts it on the workspace: a graphical
  editor such as VS Code is started detached (`code ~/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1`,
  not waited for); a terminal editor such as `vim` is never started, only named in a line
  `Open it yourself with: vim <path>`.
- Nothing is guessed: without a remembered editor (setup never asked, or the learner answered
  `none`) nothing opens and nothing is printed about editors.
- It works without a terminal and with `--json`, because the command is normally run by the coding
  agent through a pipe. The JSON answer of these three commands gets a field `editorOpened`
  (`true`/`false`).
- A new flag `--no-editor` on the three commands opens nothing for that run.
- An editor that fails to start is a warning on stderr; the exit code is unchanged.
- The workspace skills `katalog-start`, `katalog-resume` and `katalog-create-kata` tell the agent
  that the CLI opens the editor by itself and that it must not open one itself.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cli`: a new requirement "Opening the editor on work" for `start`, `resume` and `kata create`.
- `workspaces`: a new requirement "Editor guidance" for the three skills.

## Impact

- `backend/internal/cli`: `editor.go` (a helper that opens the remembered editor on a work folder
  and reports whether it did), `cmd_attempt.go` (`start`, `resume`, `showStatus` JSON),
  `cmd_kata_create.go`; tests with fake editor binaries.
- `backend/internal/workspaces/core/skills/{katalog-start,katalog-resume,katalog-create-kata}`:
  one paragraph each. The core template set changes, so existing workspaces are reported
  `outdated` until regenerated (as for every template change).
- No api, database, web or MCP change. `config.json` keeps its format; no new key.
