## 1. Storage

- [x] 1.1 `backend/migrations/00034_workspace_links.sql`: `attempts.workspace_id`, `questionnaires.workspace_id` (both `REFERENCES workspaces (id) ON DELETE SET NULL`), questionnaire link check `num_nonnulls(attempt_id, kata_id, workspace_id) <= 1`
- [x] 1.2 `repos.Service.OwnWorkspace`: resolve `<owner>/<name>` (renames included) to the caller's own workspace, else `ErrNotFound`

## 2. Attempts api

- [x] 2.1 `POST /api/v1/attempts` takes `workspace`; refused with `unknown_workspace` before the fork
- [x] 2.2 `PUT /api/v1/attempts/{id}/workspace` for the learner's own attempt
- [x] 2.3 `workspace` and `workspaceId` on every attempt read, null for readers other than the learner
- [x] 2.4 Tests: start with/without/foreign workspace, PUT, other reader sees null, workspace deleted

## 3. Questionnaires api

- [x] 3.1 Form: `workspace` field, exclusive with `attempt` and `kata`, refused with `quiz`
- [x] 3.2 Links: `unknown_workspace`; reads carry `workspace` and `workspaceId`
- [x] 3.3 Tests: link, foreign, two links, quiz with workspace

## 4. CLI and MCP

- [x] 4.1 `katalog start` sends the workspace of the clone it runs in; retries without on `unknown_workspace`
- [x] 4.2 `katalog resume` links an unlinked attempt
- [x] 4.3 `katalog questionnaire create --journal` links the questionnaire to the workspace
- [x] 4.4 MCP `start_attempt` and `create_questionnaire` accept `workspace`
- [x] 4.5 Tests for 4.1–4.4

## 5. Web app

- [x] 5.1 Crumb helpers (`pages/crumbs.ts`) and models (`workspace`, `workspaceId`)
- [x] 5.2 Attempt page crumbs (learner with and without a workspace, other viewer)
- [x] 5.3 Questionnaire page crumbs (attempt, workspace, kata/none, fallback)
- [x] 5.4 Profile layout takes crumbs from the workspace and new-workspace pages
- [x] 5.5 Questionnaires tab shows a workspace link
- [x] 5.6 Kit breadcrumb row shortens crumbs instead of overflowing
- [x] 5.7 Unit specs for 5.2–5.5

## 6. Checks and archive

- [x] 6.1 gofmt, go vet (with and without `-tags katalogdev`), `backend/scripts/check.sh`, `backend/scripts/test.sh`, `frontend/scripts/check.sh`
- [x] 6.2 Archive; diff `openspec/specs` against the deltas
