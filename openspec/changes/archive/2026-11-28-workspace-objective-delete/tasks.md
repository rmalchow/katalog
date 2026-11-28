All paths are relative to the repository root. Read `design.md` first (Decision numbers refer to it).
This run builds only (`go build ./... && go vet ./...`, `ng build www`, `ng build admin`, `npx openspec
validate --strict`); the tests below are written but run in the consolidated test pass afterwards.

## 1. Backend: objective

- [x] 1.1 `backend/migrations/00020_workspace_objective.sql`: `workspaces.objective text NOT NULL DEFAULT ''` (Decision 1)
- [x] 1.2 `backend/internal/workspaces/models.go`: `Workspace.Objective`; `render.go`: `WorkspaceData.Objective`, filled in `SampleData`; `service.go` `data()` passes it (Decision 2)
- [x] 1.3 `service.go`: `NormalizeObjective` (trim, ≤ 280 runes, no control characters → `ErrInvalidObjective`); `Create` takes the objective; `SetObjective` locks the row, updates, publishes `workspace.updated` (Decision 4)
- [x] 1.4 `handlers.go` / `routes.go` / `views.go`: `objective` in create body and workspace JSON; `PATCH /api/v1/workspaces/{id}`; `q` matches the objective; `ErrInvalidObjective` → 400 `bad_request`
- [x] 1.5 Core templates: `.katalog/workspace.json.tmpl` gains `"objective"`; skills `katalog-find-kata`, `katalog-start`, `katalog-resume`, `katalog-review`, `katalog-create-kata` read it (Decision 2). `AGENTS.md.tmpl` untouched (Decision 3)

## 2. Backend: delete

- [x] 2.1 `service.go`: `Delete` through `repos.Service.Delete` with `inTx` locking `id AND owner_id` and publishing `workspace.deleted`; `ErrNotFound` for others (Decisions 5, 6)
- [x] 2.2 `handlers.go` / `routes.go`: `DELETE /api/v1/workspaces/{id}` → 204

## 3. CLI

- [x] 3.1 `backend/internal/cli/cmd_workspace.go`: `workspace create`, `workspace edit --objective`, `workspace delete <name> [--yes]`; `status` shows the objective; `not_found` says deleted or never existed, with a hint (Decision 8)

## 4. Frontend

- [x] 4.1 `frontend/projects/shared/src/models.ts`: `Workspace.objective`
- [x] 4.2 `www/.../profile/workspaces/workspace-new.ts`: optional "What do you want to achieve?" input, sent as `objective`
- [x] 4.3 `www/.../profile/workspaces/workspace.ts`: objective under the title and an Objective section to edit it; danger zone with Delete workspace; `workspace.deleted` notice (Decision 7)
- [x] 4.4 `www/.../profile/workspaces/workspaces.ts`: objective in the row's secondary line; refresh on `workspace.deleted`

## 5. Tests (written, not run in this run)

- [x] 5.1 Go `backend/internal/workspaces`: objective normalisation table; create with objective; PATCH sets/clears, makes outdated, does not commit, 404 for others, 400 for missing/invalid; `q` matches objective; DELETE 204 then 404, name free again, 404 for others, 503 when git removal fails; render: `workspace.json` carries the objective, skills mention it
- [x] 5.2 Go `backend/internal/cli`: `workspace create` (body, output, missing flags usage error), `workspace edit` (PATCH body, regenerate hint, missing flag), `workspace delete` (`--yes`, no terminal without `--yes`, unknown name `not_found`), `status` on a deleted workspace
- [x] 5.3 Vitest: `workspace-new` sends `objective`; `workspace` page shows and saves the objective, deletes via the danger zone and navigates to the list, shows the deleted notice on `workspace.deleted`; `workspaces` row shows the objective
- [x] 5.4 e2e `e2e/tests/workspace-objective-delete.spec.ts`: create with objective, edit, outdated shown, delete through the danger zone, list without it

## 6. Wrap-up

- [x] 6.1 Builds: `go build ./... && go vet ./...`, `ng build www`, `ng build admin`; `npx openspec validate --strict`
- [x] 6.2 Suggested `AGENTS.md.tmpl` lines handed to the owner (Decision 3)
