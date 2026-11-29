Read `design.md` first. Paths relative to `backend/`. No real editor may start in a test: every
test that remembers an editor uses `setupFixture`'s PATH (only `katalog`, `git` and fakes from
`fakeBin`) and a temp `KATALOG_CONFIG_DIR`.

## 1. CLI

- [x] 1.1 `internal/cli/editor.go`: `openEditor` reports whether it started the editor; `openWork(s, dir, no)` reads the instance's remembered editor, starts a graphical one (text line `Opening <title> on <rel>.`), names a terminal one (`Open it yourself with: <editor> <dir>`), does nothing without one, with `none` or with `--no-editor`; returns `editorOpened`
- [x] 1.2 `internal/cli/cmd_attempt.go`: `--no-editor` on `start` and `resume`; `start` opens after the clone, answer files and kata reference, before `Next:`; `resume` opens before the status; `editorOpened` in both JSON answers (`showStatus` takes the extra fields)
- [x] 1.3 `internal/cli/cmd_kata_create.go`: `--no-editor`; open after cloning (not with `--here`); `editorOpened` in JSON
- [x] 1.4 Tests (`internal/cli/editor_work_test.go`): start, resume and kata create open a fake `code` on the right folder, text and JSON; nothing remembered; `none`; terminal editor named not started; `--no-editor`; `--no-clone`; missing editor is a warning with exit 0

## 2. Workspace skills

- [x] 2.1 `internal/workspaces/core/skills/{katalog-start,katalog-resume,katalog-create-kata}/SKILL.md.tmpl`: the CLI opens the editor (`editorOpened`), never open one yourself, pass on `Open it yourself with:`
- [x] 2.2 `internal/workspaces/render_test.go`: the three skills name `editorOpened` and `Open it yourself with:`

## 3. Checks and archive

- [x] 3.1 gofmt, `go vet` with and without `-tags katalogdev`, `scripts/check.sh`, `scripts/test.sh`
- [x] 3.2 Archive; spec diff shows only the two added requirements
