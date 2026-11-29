## Why

After `local-layout`, `katalog setup bob/go-practice` logs in, configures git and clones the workspace
into `~/Katalog/ktlg.dev/bob/workspaces/go-practice`. Then it stops with:

```
Done. Open /home/bob/Katalog/ktlg.dev/bob/workspaces/go-practice in Claude Code and say: "start a kata".
```

and the learner is on their own:

- They must already have a workspace, created on the web page, and know its name.
- They must know which *harness* to open. A **harness** is the coding agent program the learner talks
  to in the terminal: Claude Code (`claude`), Codex (`codex`) or opencode (`opencode`). The workspace
  was generated for one of them (its *agent*, e.g. `katalog/claude-code`, which decides whether
  `CLAUDE.md` and `.claude/settings.json` or `.codex/config.toml` are in the repository).
- The harness then asks: "Do you trust the files in this folder?", and for every `git status`,
  `git diff` and `git commit` the skills run: "Allow this command?". A beginner does not know what to
  answer, and the first five minutes go to permission dialogs.

The owner's request (2026-11-29):

> ask which workspace to check out (or create), which editor to use, which harness to start, write the
> "normal" permission entries, start the harness. so a user can run the script, then go through a
> couple of questions, then be plopped right into a working workspace without any prompts or other
> decisions to do

and his decisions on the shaping questions: `setup` grows the questions (no separate `onboard`
command); a fixed first message to the harness; Claude Code's folder trust written directly into
`~/.claude.json`, minimally; the permission entries include `git commit` and `git push origin main`;
the daily command is `katalog learn`, with `katalog work` as a synonym.

## What Changes

- **`katalog setup` asks, on a terminal, five questions** and remembers every answer per instance in
  `config.json` (introduced by `local-layout`), so a re-run asks nothing new:

  ```
  Where should Katalog keep your work?              [~/Katalog]
  Which coding agent?   1) Claude Code (claude)   2) Codex (not installed)   [1]
  You have no workspace yet. Name for a new one?    [my-workspace] go-practice
    Teaching style?  1) Beginner coach  2) Socratic questioner  3) Senior reviewer   [1]
    What do you want to achieve? (optional)
  Which editor should open the workspace?  1) VS Code (code)  2) vim  3) none   [1]
  Let Claude Code run these without asking, in this workspace only: …   [Y/n]
  ```

  Each has a flag (`--base-dir`, `--harness`, `--workspace`, `--create`, `--persona`, `--objective`,
  `--editor`, `--grant`/`--no-grant`); `--yes` takes every default; without a terminal nothing is
  asked and a missing answer fails with code `needs_answer` naming the flag.

- **Harness table built into the CLI**, for the three platform agents in
  `backend/internal/workspaces/defaults/agents/`: how to detect each (`claude`, `codex`, `opencode` on
  `PATH`), how to start it in a workspace, and which local files grant it permissions. The table is
  never read from the server, so an instance cannot make the CLI execute a program of its choosing.

- **Permission entries, written locally, after one yes.** The fixed list (katalog, read-only git,
  `git add`, `git commit`, `git pull --ff-only`, `git push origin main`, and the instance's folder of
  the base as an extra directory) goes into files that are not in the workspace repository and that
  regeneration never overwrites: `.claude/settings.local.json` for Claude Code,
  `.katalog/local/opencode.json` for opencode. Entries are merged, never removed.

- **Folder trust, so the harness asks nothing at start.** Claude Code: the CLI sets
  `projects["<workspace path>"].hasTrustDialogAccepted` to `true` in `~/.claude.json` and touches
  nothing else in that file. Codex: a marked `[projects."<workspace path>"] trust_level = "trusted"`
  entry in `~/.codex/config.toml`.

- **Start.** The CLI opens the chosen editor on the workspace (GUI editors only, detached), then
  replaces itself with the harness in the workspace, passing a fixed first message ("I just set up this
  Katalog workspace. Help me find my first kata." or "Let's continue my attempt go-worker-pool-1.").
  `--no-start` stops before this step.

- **New command `katalog learn [<workspace>]`, synonym `katalog work`**: the daily way in. It does
  only the last steps: make sure the clone, links, permissions and trust are in place, open the
  editor, start the harness. No login, no questions.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cli`: "Setup" asks and remembers, and ends in the harness; "Command-line client" lists `learn` and
  `work`; new requirements for the harness table, permission entries and trust, and the `learn`
  command.

## Impact

- **Code**: `backend/internal/cli/` (new `prompt.go`, `harness.go`, `editor.go`, `grants.go`,
  `cmd_learn.go`; `cmd_setup.go` reworked), tests with a fake terminal and fake harness binaries on
  `PATH`.
- **Files outside the repository the CLI now writes**, each only after the learner's yes or `--yes`:
  `~/.claude.json` (one key per workspace), `~/.codex/config.toml` (one marked table per workspace).
  The uninstall script learns to remove the Codex entries in `installer-hands-over`.
- **No server change.** The api already offers what the questions need (`GET /api/v1/workspaces`,
  personas and agents listings, `POST /api/v1/workspaces`).
- **Depends on** `local-layout` (layout, `config.json`, links) and `cli-device-login` (the one login
  flow). `cli-self-update` and `kata-export` also modify "Command-line client": whichever archives
  later rebases onto the other's command list.
