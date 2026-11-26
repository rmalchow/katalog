All paths are relative to the repository root. Read `design.md` first: the three skills (Decision 1),
`katas/` (2), publishing as the author's decision (3), version numbers (4), feedback (5), CLI first
(6), the workspace commands (7), every workspace outdated once (8), the CLI-update coupling with
`cli-self-update` (9), lean `AGENTS.md` (10), the skill drafts (11) and Testing. Each group ends
green: `development/dev check` and `development/dev test`.
**No new dependencies, no migration, no api, MCP or frontend change.**

**Other work in flight:** `catalogue-paging` is being implemented in `backend/internal/search/`,
`backend/internal/cli/` (`cmd_attempt.go`, `e2e_test.go`, `fakeapi_test.go`),
`backend/internal/mcpserver/` and `frontend/`. Group 1 touches none of those files and can start at
once; group 2 edits `backend/internal/cli/fakeapi_test.go` and starts only after `catalogue-paging`
is committed. **Archive this change before `cli-self-update`**: its MODIFIED "Core template set"
starts from this change's text (design.md Decision 9).

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 core templates: three skills, AGENTS.md, .gitignore, render tests (sonnet)
         2 CLI: katalog workspace status|regenerate (sonnet; after catalogue-paging is committed)
wave 2:  3 verification on the stack (sonnet; needs 1, 2)
```

## 1. Core templates (sonnet) — `backend/internal/workspaces/core/{files/AGENTS.md.tmpl,files/.gitignore.tmpl,skills/katalog-create-kata/SKILL.md.tmpl,skills/katalog-contribute/SKILL.md.tmpl,skills/katalog-update/SKILL.md.tmpl}`, `backend/internal/workspaces/{render_test.go,service_test.go}`

- [x] 1.1 The three `SKILL.md.tmpl` files from the drafts in design.md Decision 11: front matter exactly `---\nname: <dir>\ndescription: <one line, ≤ 1024 chars>\n---`; only variables of `Data` (`.Instance.URL`, `.GitURL`); the stops of Decision 3 (licence, publishing, discarding local changes, installing software) kept as explicit "ask the user" steps; the CLI step says `katalog version --check` and the command it prints, never names `katalog update` (Decision 9)
- [x] 1.2 `.gitignore.tmpl`: `/attempts/` and `/katas/`, one per line, trailing newline
- [x] 1.3 `AGENTS.md.tmpl` per Decision 10: the `katas/` bullet and the reworded `git pull` bullet in "This workspace"; three rows in the tools table; three skill lines in "Skills"; "Human reviews come later." replaced. Nothing else changes; the content framing stays before the persona section
- [x] 1.4 `render_test.go`: `skills` in `TestRenderDefaults` and the paths in `TestCore` with the three new skills in lexical order; `.gitignore` expectation `"/attempts/\n/katas/\n"`; new check over every core skill: description present, single line, ≤ 1024 characters; `AGENTS.md` contains the name of every core skill directory (derived from `CorePaths`, not a literal list)
- [x] 1.5 `service_test.go`: scenario "Templates changed": generate a workspace, replace `CoreDigest` with a function returning another value (restore with `t.Cleanup`), the workspace reads `outdated` true; regenerate → `outdated` false (`changed` false: the rendered files are identical, only the digest is refreshed)

## 2. CLI: workspace commands (sonnet) — `backend/internal/cli/{cmd_workspace.go,workspace_test.go,cli.go,fakeapi_test.go}`

- [x] 2.1 `cmd_workspace.go`: register `workspace status` (`usage: "\tshow whether this workspace is up to date"`) and `workspace regenerate` (`usage: "\tregenerate this workspace on the server (then: git pull)"`, flags `--persona <ref>`, `--agent <ref>`); steps 1–6 of design.md Decision 7: `findWorkspace(c.Dir)` → `not_in_workspace`; split `owner/name` (malformed → `bad_workspace` as `findWorkspace` reports other file errors); `c.session(true)`; owner ≠ handle → `wrong_account` with hint `katalog logout` before any workspace request; `GET /api/v1/workspaces` name match (reuse `workspaceItem` from `cmd_setup.go`, extended with `id`, `persona`, `agent`, `generatedCommit`, `generatedAt`, `outdated` or decoded separately) → `not_found`; human output as in design.md's Bob example; `--json` prints the api object (`json.RawMessage`) unchanged
- [x] 2.2 `cli.go`: add `not_in_workspace` to the exit-1 codes in the comment above `type Error`
- [x] 2.3 `fakeapi_test.go`: `POST /api/v1/workspaces/{id}/regenerate` (authed): record the body, answer the stored workspace with `changed` true the first time and false afterwards, and set `outdated` false; workspace entries from `addWorkspace` get an `id` if they lack one
- [x] 2.4 `workspace_test.go`: every scenario of "Workspace commands" in `specs/cli/spec.md` (status outdated human + exit 0; regenerate changed with `git pull --ff-only` in the output and the clone's `HEAD` unchanged; unchanged; `--persona` body and `--json` with `changed`; outside a workspace; other account with no regenerate request recorded); plus not logged in → exit 3 and unknown name → `not_found`

## 3. Verification on the stack (sonnet) — no new files except fixes

- [x] 3.1 `development/dev up`; an existing workspace from before the deploy is listed with `outdated` true on `/workspaces`; `development/dev cli workspace status` inside a clone of it says outdated; `workspace regenerate` then `git pull --ff-only` brings `.claude/skills/katalog-{create-kata,contribute,update}/SKILL.md`, the new `.gitignore` and `AGENTS.md`; a personal `notes.md` committed before is still there; `workspace status` now says up to date
- [x] 3.2 In that workspace: `mkdir -p katas && cd katas && katalog kata create wg-check`, `katalog kata init --license MIT`, validate, commit, push `main`; `git status` at the workspace root is clean; push `v1.0.0` with a broken manifest first (rejected, lines as in the skill), then fixed (accepted, kata page `https://www.<domain>/katas/<handle>/wg-check` shows it); the test kata stays on the dev stack (versions cannot be deleted)
- [x] 3.3 Read the three rendered skills as an agent would (Claude Code workspace): every command in them exists with the flags shown (`katalog <cmd> --help`); `development/dev check`, `development/dev test` green; `npx openspec validate workspace-guides --strict`
