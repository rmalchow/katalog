## 1. Script and endpoint

- [x] 1.1 `backend/internal/downloads/uninstall.sh.tmpl`: POSIX sh, functions only, `main "$@"` last; logout per instance, git helper entries, marker PATH lines, CLI files in the config directory, checked binaries; `--dry-run`, `--keep-config`, usage on unknown arguments; workspaces note
- [x] 1.2 `handler.go`: `RenderUninstall` (same `instanceRe`), `GET /uninstall.sh` served with or without a build
- [x] 1.3 `install.sh.tmpl`: uninstall line in the header comment

## 2. Routing

- [x] 2.1 `development/docker-compose.yml`: `Path(`/uninstall.sh`)` in the `katalog-downloads` router
- [x] 2.2 `deployment/traefik-katalog.example.yml`, `deployment/README.md`, `deployment/web/nginx.conf` comment
- [ ] 2.3 Owner: add `Path(`/uninstall.sh`)` to the production Traefik file on the host

## 3. Mentions

- [x] 3.1 `katalog help`: uninstall command for the known instance, else `<instance>` (`cli.go`, test in `flags_test.go`)
- [x] 3.2 Workspace page: uninstall command under the one-line setup (`workspace.ts`, `workspace.spec.ts`)
- [x] 3.3 `development/dev downloads` prints the uninstall command
- [ ] 3.4 `docs/development.md`: name `/uninstall.sh` next to `/install.sh` (left out: the file had staged edits of another change)

## 4. Tests and checks

- [x] 4.1 `backend/internal/downloads/uninstall_test.go`: temp HOME, stub `katalog`, temp global git config; full, second run, dry run, keep-config, shared config dir, macOS, XDG, failing logout, truncated, unknown flag; endpoint test
- [x] 4.2 `go build ./...`, `go vet`, gofmt, `go test` of `internal/downloads` and `internal/cli`, `shellcheck -s sh` on the rendered script, `development/dev ui-check`
- [x] 4.3 `npx openspec validate --strict --all`
