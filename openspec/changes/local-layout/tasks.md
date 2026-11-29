Read `design.md` first. All paths relative to the repository root. Each group ends green with
`development/dev check` and `development/dev test`. Archive after `cli-self-update` if that lands
first (both modify the workspaces "Core template set"; rebase the delta onto its text).

## 1. Client configuration

- [x] 1.1 `backend/internal/cli/config.go`: `config.json` load/save (format 1, instances map keyed by normalised URL, unknown fields kept via `json.RawMessage` passthrough, atomic write like `saveCredentials`, mode 0644, same lock as credentials)
- [x] 1.2 Tests: missing file, unknown field round-trip, bad format version names the file

## 2. Layout

- [x] 2.1 `backend/internal/cli/layout.go`: `hostDir(instance)` (lowercase, strip one `www.`, `_<port>`), `baseFor(instance, guess bool)` with the order of design.md Decision 2 (XDG documents dir parsed from `~/.config/user-dirs.dirs`, not executed), marker `.katalog-base`, paths for workspaces/attempts/katas
- [x] 2.2 `ensureLinks(ws)`: relative symlinks `attempts`, `katas`, targets created first; a non-link entry is left and reported
- [x] 2.3 Tests: host folder table, resolution order (flag, env, this instance, other instance, marker, default), links idempotent, non-link left alone

## 3. Clone targets

- [x] 3.1 `cloneTarget` (`cmd_attempt.go`): layout attempts folder when a base is known (env or remembered only), else today's code; `start`/`resume` call `ensureLinks` when inside a workspace under the base
- [x] 3.2 `cmd_kata_create.go`: layout katas folder of the owner when a base is known
- [x] 3.3 `cmd_setup.go`: keep the positional `<dir>` (the current `install.sh` passes it), add `--dir` as its flag form and `--base-dir`; resolve and remember the base; clone into the layout; `ensureLinks`; report "Base folder: … (remembered …)"
- [x] 3.4 Tests in `setup_test.go`, `workspace_test.go`, `kata_test.go` against the fake api: fresh machine, run again, explicit dir, second instance shares the base, resume finds a clone made from another workspace

## 4. Kata reference clones

- [x] 4.1 `backend/internal/cli/kataref.go`: after the attempt clone in `start`/`resume`: skip when no base or `kata.available` false; own kata: untouched if present, ordinary clone if absent; else init/fetch only `refs/tags/<version>`, clear `remote.origin.fetch`, `katalog.reference=true`, hooks `pre-commit`/`pre-push` exiting 1 with the message of design.md Decision 7, detached checkout only when new or clean and detached at a tag
- [x] 4.2 Every failure is a warning; `start`/`resume` exit codes unchanged
- [x] 4.3 `runStatus`: `Kata reference: <path>` and `kataDir` in `--json` when the folder exists
- [x] 4.4 Tests: first attempt, newer version adds a tag and moves HEAD, dirty reference left, unavailable kata skipped with exit 0, own kata untouched, commit refused by the hook

## 5. Workspace templates

- [x] 5.1 `backend/internal/workspaces/core/files/.gitignore.tmpl`: `/attempts`, `/katas`, `/.katalog/local/`
- [x] 5.2 `AGENTS.md.tmpl` "This workspace": shared linked folders, the kata reference (`katalog status` names it, never commit there)
- [x] 5.3 `render_test.go`: new `.gitignore` content; a symlink named `attempts` is ignored (git check-ignore in a temp repo)

## 6. Verification

- [ ] 6.1 On the dev stack: `katalog setup <me>/<ws> --instance https://www.katalog.acmealias.org` with `KATALOG_CONFIG_DIR` and `HOME` pointed at a temp dir; start an attempt from the workspace; check the tree of design.md's worked example and `git status` clean in the workspace
