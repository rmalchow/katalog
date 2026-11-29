Read `design.md` first. Implement after `guided-setup` is archived. Each group ends green with
`development/dev check` and `development/dev test`.

## 1. Install script

- [x] 1.1 `backend/internal/downloads/install.sh.tmpl`: parse `--no-setup` anywhere among the arguments (other `--…` still usage error); `KATALOG_INSTALL_SETUP=0`; always end with `exec "$bin" setup --instance "$instance" [workspace] [dir] [--yes]`, stdin `/dev/tty` when `(exec </dev/tty)` works, else `/dev/null`; `--no-setup` prints `Next: katalog setup --instance …`; header comment documents both variables and what `--yes` implies
- [x] 1.2 `install_test.go`: fresh install without arguments runs setup (fake `katalog` recording argv and whether stdin is the tty stand-in), workspace and dir passed, `--no-setup` prints the line, `KATALOG_INSTALL_YES=1` adds `--yes`, checksum mismatch runs no setup

## 2. Uninstall script

- [x] 2.1 `uninstall.sh.tmpl`: read `baseDir` lines of `config.json` before removing it; new step 4 removing marked Codex blocks (marker line through `trust_level` line) via temp file and rename, odd shapes left and reported; `config.json` among the client's files; final line naming the bases as not touched; `--dry-run` prints "Would" for the new steps
- [x] 2.2 `uninstall_test.go`: Codex file with two marked blocks and one user block, `~/.claude.json` unchanged, base named, shared config dir keeps foreign files

## 3. Web

- [x] 3.1 `frontend/projects/www/src/app/pages/profile/workspaces/workspace.ts` (+ spec): disclosure text of design.md Decision 6; individual steps = install hint + `katalog setup <owner>/<name>`
- [x] 3.2 `frontend/projects/www/src/app/pages/dashboard/dashboard.{html,ts,spec.ts}`: Installation section = `curl -fsSL <installScript> | sh` with copy control, explanation, uninstall line; fallback install hint + `katalog setup --instance <origin>`; drop the login and setup-git steps and the "create a workspace" sentence
- [x] 3.3 `development/dev check` (ui-check) green

## 4. Docs and verification

- [x] 4.1 `docs/development.md`: installer ends in the guided setup; `--no-setup`
- [ ] 4.2 On the dev stack in a real terminal with a temp `HOME`: `curl -fsSL https://www.katalog.acmealias.org/install.sh | sh` ends in the chosen harness; `… | sh -s -- --no-setup` only installs; `uninstall.sh --dry-run` names the base (owner: needs a real terminal, a browser login and the running stack)
