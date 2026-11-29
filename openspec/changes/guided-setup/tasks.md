Read `design.md` first. Implement after `local-layout` is archived and `cli-device-login` is landed.
Archive after `cli-self-update` and `kata-export` if they land first (all modify "Command-line
client"; rebase the command list). Each group ends green with `development/dev check` and
`development/dev test`.

## 1. Terminal questions

- [x] 1.1 `backend/internal/cli/prompt.go`: `interactive()` (stdin and stdout are terminals, via `golang.org/x/term` if already a dependency, else `os.File.Stat` mode char device); numbered choice with default, free text with default, yes/no; all reading from `c.Stdin`, writing to stderr
- [x] 1.2 Tests with a scripted stdin and a forced-interactive flag in the test context

## 2. Harness and editor tables

- [x] 2.1 `harness.go`: the table of design.md Decision 4 (command, detection incl. `~/.claude/local/claude`, install hint, start argv, env), keyed by agent ref; `none`
- [x] 2.2 Verify against current releases: `claude "<prompt>"`, `codex --add-dir <dir> "<prompt>"`, `opencode --prompt`, `OPENCODE_CONFIG` merge semantics, opencode external-directory permission; drop what does not exist and note it in design.md
- [x] 2.3 `editor.go`: candidates of Decision 5, GUI list, macOS `open -a`; detached start (`cmd.Start`, output discarded, no wait)
- [x] 2.4 Tests: fake binaries on a temp `PATH` recording argv and cwd; exec replaced by a test hook

## 3. Grants and trust

- [x] 3.1 `grants.go`: Claude Code `settings.local.json` merge (keep unknown keys and entries, append missing), `.git/info/exclude` line; opencode `.katalog/local/opencode.json`
- [x] 3.2 `~/.claude.json` (honour `CLAUDE_CONFIG_DIR`): raw-message decode at three levels, set only `hasTrustDialogAccepted`, skip when already true, atomic write keeping mode, invalid file → warning and no write
- [x] 3.3 `~/.codex/config.toml` (honour `CODEX_HOME`): append the marked table when no `[projects."<path>"]` line exists
- [x] 3.4 Tests: byte-identical preservation of other keys in `~/.claude.json`, merge keeps `Bash(go test:*)`, tag push not matched, Codex append idempotent

## 4. Setup flow

- [x] 4.1 `cmd_setup.go`: answer resolution (flag → remembered → question → `--yes` default → non-terminal default / `needs_answer`), `--ask`, remembered values in `config.json` (`harness`, `editor`, `workspace`, `grant`)
- [x] 4.2 Workspace question: list from `GET /api/v1/workspaces`, create via `POST /api/v1/workspaces` with persona from `GET /api/v1/personas` and the harness's agent; other-agent workspace: switch harness or confirmed regenerate
- [x] 4.3 End: grants, trust (right before start), editor, `syscall.Exec`; else the final line with `katalog learn`
- [x] 4.4 Tests (fake api, fake terminal): fresh machine, run again asks nothing, workspace from the page, no terminal `needs_answer`, scripted `--create … --harness none --yes`, harness not installed, grant declined writes nothing

## 5. `katalog learn` / `work`

- [x] 5.1 `cmd_learn.go`: workspace resolution, the idempotent last steps, first message from the open attempts; register `work` as a synonym in the command table and the listing
- [x] 5.2 Tests: next morning (nothing written, start called), synonym, expired login exit 3

## 6. Verification

- [ ] 6.1 On the dev stack with a temp `HOME`: `katalog setup --instance https://www.katalog.acmealias.org` on a real terminal with Claude Code installed; confirm no trust dialog and no prompt for `katalog search` or `git status` (owner: needs a real terminal, Claude Code and the dev stack)
- [ ] 6.2 e2e (no terminal): `katalog setup --create e2e-ws --persona katalog/beginner-coach --harness none --yes` in `e2e/` via `development/dev e2e` (owner: needs the running stack; not run by the implementer)
