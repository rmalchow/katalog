## Context

Three pieces already exist and this change only connects them.

**The remembered editor.** `katalog setup` asks "Which editor should open the workspace?" and
stores the answer per instance in the client's `config.json` (in `~/.config/katalog/` on Linux):

```json
{"formatVersion": 1, "instances": {"https://www.ktlg.dev": {
  "baseDir": "/home/bob/Katalog", "harness": "katalog/claude-code", "editor": "code",
  "workspace": "go-practice", "grant": true}}}
```

The value is a command name (`code`, `zed`, `vim`), `open -a <App>` for a macOS application found
in `/Applications` (`open -a Cursor`), or `none`. Only an answer the learner actually gave is
remembered: by the question on a terminal, by `--editor`, or by `--yes` (accept every default).
Setup run by a script without a terminal and without `--yes` uses its default for that run and
remembers nothing (guided-setup, "Answers given by a flag, a question or `--yes` SHALL be
remembered").

**The editor table.** `backend/internal/cli/editor.go` knows which editors are graphical:
`code`, `cursor`, `windsurf`, `zed`, `subl`, `idea`, `goland`, `pycharm`, `webstorm` and any
`open -a …`. Every other command is a *terminal editor* (`vim`, `nvim`, `emacs`, whatever
`$EDITOR` names). `openEditor(e, dir)` starts a graphical editor as `e dir` with `dir` as working
directory, output discarded, **detached**: the CLI does not wait for the editor to exit, it just
starts the process and goes on. A terminal editor is never started, because it would need the
terminal the CLI is running in.

**The local layout.** With a base folder (`/home/bob/Katalog`), clones live at
`<base>/<host>/<owner>/{workspaces,attempts,katas}/<name>`. `start` and `resume` put an attempt at
`/home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1`, `kata create` puts a new kata at
`/home/bob/Katalog/ktlg.dev/bob/katas/go-channels`. Without a base, attempts go to
`attempts/<name>` of the workspace containing the current directory, or `./<name>`, and katas to
`./<name>`.

Who runs these commands matters for everything below. `katalog learn` and `katalog setup` are typed
by the learner on a terminal; at the end they *replace* the CLI process with the coding agent
(Claude Code, Codex, opencode). From then on the learner talks to the agent, and the agent runs
`katalog start …`, `katalog resume …` and `katalog kata create …` itself, through its shell tool.
For those commands standard output is a pipe to the agent, not a terminal, and the terminal on the
screen belongs to the agent.

### Worked example

Bob ran `katalog setup` and chose VS Code. He is in Claude Code in his workspace and says "let's do
the worker pool kata". Claude Code runs:

```
$ katalog start katalog/go-worker-pool
Started attempt go-worker-pool-1 at katalog/go-worker-pool v1.2.0.
Cloning into '/home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1'...

Go worker pool: 3 objectives
  bounded   At most n jobs run at once
  results   Run returns one result per job
  cancel    Cancelling the context stops the workers
Kata reference: /home/bob/Katalog/ktlg.dev/katalog/katas/go-worker-pool (v1.2.0, read-only).
Learner instructions: /home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1/README.md
Opening VS Code (code) on /home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1.

Next: cd /home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1
```

(The paths are absolute because the attempt lies outside the workspace the command runs in; the
workspace only links to it. Inside the current directory the CLI prints them relative, as it
already does for `Next: cd`.)

and a VS Code window opens on the attempt, with `README.md` and `main.go` in its explorer. Before
this change the second-to-last line did not exist and nothing opened.

The next day Bob opens Claude Code again; the agent runs `katalog resume go-worker-pool-1`. The
clone exists, so `resume` fast-forwards it and prints the status; it also runs `code` on the folder
again. If yesterday's window is still open, VS Code brings it to the front instead of opening a
second one (Decision 7).

Had Bob chosen `vim` at setup, the line would read
`Open it yourself with: vim /home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1` and nothing
would start. Had he chosen `none`, or never run setup on this machine, there would be no line at
all.

With `--json` (what agents often use) the output is the attempt object as before plus
`"editorOpened": true`.

## Goals / Non-Goals

**Goals:**

- The remembered editor opens on the folder the learner works in, right after the CLI clones or
  updates it, for attempts and for newly created katas.
- Same mechanism and same rules as setup: graphical editors only, detached, never the terminal.
- A per-run way out (`--no-editor`) and a report for the agent (`editorOpened`).

**Non-Goals:**

- Choosing an editor anywhere but in `setup`. This change never asks a question.
- Opening a particular file (`README.md`, `main.go`) or a line. Editors differ in how to do that
  (`code -g file:line`, `idea --line`), and the learner instructions are named in the output anyway.
- Knowing whether the editor is already open (Decision 7).
- Changing what `setup` and `learn` open: they keep opening the workspace.

## Decisions

### 1. Which commands open the editor

Exactly the commands that put a working folder in front of the learner:

| Command | Opens on | When |
|---|---|---|
| `katalog start <kata>` | the new attempt clone | when it cloned (not with `--no-clone`, not when it failed) |
| `katalog resume <attempt>` | the attempt clone | always when it succeeds: after a fresh clone and after updating an existing clone |
| `katalog kata create <name>` | the new kata clone | when it cloned; not with `--here` |

The editor opens after everything else the command does to the folder (clone, answer files under
`answers/`, kata reference), so the window shows the finished state, and before the final output
lines.

There is no other command that clones something for editing: `kata rename` and `kata delete` work
on an existing folder, the kata reference clone (`<base>/<host>/katalog/katas/go-worker-pool`) is
read-only and only for looking things up, and `learn`/`setup` already open the workspace.

Rejected:

- **`kata create --here`.** It adds `origin` to the repository in the current directory. That
  repository already existed before the command and the author is working in it (that is why they
  ran the command there); nothing new appeared on disk to open.
- **`katalog status`.** The agent runs it often, at every step. A window jumping to the front each
  time would be noise.
- **Opening the kata reference as well.** It is for the agent to compare against; the learner
  reaches it through the attempt's status output if they want to.

### 2. Only a remembered editor, never a guess

The editor is the instance's remembered `editor` in `config.json`, and nothing else. No remembered
value (the learner never ran setup on this machine, or ran it without a terminal and without
`--yes`) means nothing opens and nothing is printed. `none` means nothing opens.

Rejected: **falling back to the setup candidates** (`$VISUAL`, `$EDITOR`, `code` on `PATH`, …).
Setup shows its guess and the learner confirms it; here nobody would. A learner who installed
the CLI only to try `katalog start` from a script, or a CI job that happens to have `code` on
`PATH`, would get windows they never asked for.

Rejected: **an `--editor <command>` flag on these commands.** The editor is a setting of the
machine, not of one run, and setup already has `--editor`. `katalog setup --editor zed` (or
`--editor none`) changes it for every later run. A per-run override would be a second way to
say the same thing.

### 3. Graphical editors only, detached; terminal editors only named

The same `openEditor` as setup: a graphical editor starts as `<editor> <folder>` (or
`open -a <App> <folder>`), with the folder as working directory, output discarded, not waited
for. The CLI then finishes normally and the editor keeps running.

A terminal editor (`vim`, `nvim`, `emacs`, anything not in the table) is never started. In text
output the CLI prints one line instead:

```
Open it yourself with: vim /home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1
```

Rejected: **starting a terminal editor.** These commands run inside the coding agent: the terminal
on the screen is the agent's user interface and the CLI's standard input and output are pipes to
the agent. `vim` would either fail without a terminal or, worse, fight the agent for the screen.
The learner opens it in a terminal of their own.

### 4. It opens without a terminal

Setup and `learn` start the editor only on a terminal (no terminal: no editor, no harness, just
the `katalog learn` line). These three commands open it **also without a terminal**, because their
usual caller is the coding agent, whose shell tool gives them a pipe. Requiring a terminal would
mean the editor never opens in the very case the owner asked for.

The guard against unwanted windows is Decision 2 instead: an editor is only remembered when a
human answered the question.

Rejected: **tying it to a terminal like setup**, for the reason above.

### 5. `--no-editor` for one run; no separate "don't open" setting

`start`, `resume` and `kata create` get `--no-editor`: open nothing this time. The text line and
the JSON field behave as if no editor were remembered (`editorOpened: false`).

To stop it for good the learner runs `katalog setup --editor none` (or `setup --ask` and picks
"none"). That also stops the editor at `learn`.

Rejected: **a second remembered answer** such as `"openWork": false` ("open the workspace, but not
attempts"), with its own setup question. It splits one preference into two and adds a sixth
question to setup, for a case nobody has asked for yet. If someone does, it can be added without
breaking anything: an unknown key in `config.json` is already preserved.

Rejected: **an environment variable** (`KATALOG_NO_EDITOR=1`). Scripts and CI do not remember an
editor in the first place (Decision 2), and `--no-editor` covers one-off runs.

### 6. With `--json`: open anyway, report `editorOpened`

`--json` does not change whether the editor opens. Agents are the main callers of these commands
and many of them use `--json`; if JSON meant "no editor", the feature would mostly not work.

The JSON answer gets `editorOpened`: `true` when a graphical editor was started, `false` in every
other case (nothing remembered, `none`, a terminal editor, `--no-editor`, `--no-clone`, `--here`,
start failed). The text line "Opening VS Code (code) on …" or "Open it yourself with: …" is not
printed in JSON mode (stdout holds exactly one JSON value). Examples:

```json
{"id": "…", "name": "go-worker-pool-1", "path": "/home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1",
 "kataDir": "…", "editorOpened": true}
```

`kata create --json` is the api's kata object plus `editorOpened`; `resume --json` is the attempt
plus `path`, `reviewFiles`, `kataDir` and `editorOpened`. The skills tell the agent not to open an
editor itself, and `editorOpened` tells it whether one is open.

Rejected: **no editor with `--json`** (above). Rejected: **a field naming the editor**
(`"editor": "vim"`). The agent has no use for it beyond what the skill says; one boolean is
enough.

### 7. Already open: open again

`resume` runs whenever the learner comes back, often with the editor still open on that folder.
The CLI does not check; it starts the editor again. For the editors in the table this is the
desired behaviour, not a second window:

| Editor | `<editor> <folder>` when a window already has that folder |
|---|---|
| `code`, `cursor`, `windsurf` (VS Code and its forks) | focuses the existing window |
| `zed` | activates the existing workspace window |
| `subl` | focuses the window that has the folder |
| `idea`, `goland`, `pycharm`, `webstorm` (JetBrains) | brings the open project's frame to the front |
| `open -a <App>` (macOS) | activates the app and hands it the folder; the app behaves as above |

This is the editors' documented and long-standing behaviour; the tests cannot verify it (no real
editor may start in a test). So a `resume` also serves as "bring my editor back to the attempt".

Rejected: **remembering that the editor was opened** (a marker file, a PID). An editor window can
be closed at any time without the CLI knowing, so the marker would soon be wrong, and then the
editor would *not* open when it should. Rejected: **asking the editor or the process list**
whether the folder is open: no portable way exists across these editors and platforms.

### 8. Failure is a warning

If the editor cannot be started (the command vanished from `PATH` since setup, `open` fails), the
CLI prints `warning: could not open VS Code (code): …` on stderr and carries on; the exit code is
the command's own and `editorOpened` is `false`. The attempt is started and cloned either way, and
an error there would make the agent retry a command that in fact succeeded. Because the editor
is not waited for, a failure *after* it started (no display on a server) is not seen at all.

### 9. Where the rule is written in the spec

One ADDED cli requirement, "Opening the editor on work", states the rule once for the three
commands, with scenarios. Rejected: **modifying "Starting attempts", "Resuming attempts" and "Kata
creation"** to repeat the same paragraph three times; a spec states the general rule once. Those
requirements keep their text. "Coding agent harnesses" (the editor at setup and `learn`) is
unchanged too.

### 10. The skills say it

`katalog-start`, `katalog-resume` and `katalog-create-kata` get one paragraph: the CLI opens the
learner's editor on the folder by itself (`editorOpened` in `--json`); never open an editor
yourself (no `code …`, `open …`, `xdg-open …`); if the CLI printed `Open it yourself with:`, pass
that line on to the learner. Without it an agent that reads "clone it into attempts/" might also
helpfully run `code attempts/go-worker-pool-1`, opening a second window or a terminal editor in its
own terminal. A new workspaces requirement "Editor guidance" states this; the render test checks
the three skills for it.

## Risks / Trade-offs

- [An editor not in the table opens a second window on every `resume`] → `--no-editor` per run,
  or `setup --editor none`. The table lists only editors known to focus an existing window.
- [A learner runs the CLI over SSH with `code` remembered on the remote machine] → `code` either
  opens in the local VS Code (VS Code Remote's terminal) or fails silently without a display;
  neither changes the result of the command.
- [The agent runs `start` in a loop in tests or demos and windows pile up] → `--no-editor`;
  the skills do not tell the agent to use it, because for a learner the window is the point.
- [Existing workspaces have skills without the new paragraph] → the template set changes, so they
  are reported `outdated` and the `katalog-update` skill regenerates them, as for every template
  change.

## Migration Plan

None. No data or format changes; the new behaviour starts with the next CLI release for learners
who remembered an editor at setup.

## Open Questions

None.
