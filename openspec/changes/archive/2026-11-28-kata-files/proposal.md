## Why

A kata *is* a git repository: `katalog.yaml` (the manifest: title, objectives, classification), the
learner's instructions in `README.md`, the teacher's in `TEACHER.md`, and the starting code the learner
works on (for `examples/katas/go-worker-pool`: `go.mod` and `pool.go`). The web app shows only what the
manifest and the two instruction files say. To see the starting code, anyone, the kata's own author
included, has to clone the repository.

That gap is worst for **drafts**. A draft is a kata with no published version yet (no `v1.0.0` tag has
been pushed and indexed). Everything on the kata page comes from indexed versions, so a draft's page would
be empty, and `/katas/mine` therefore shows drafts without a link (`my-katas.ts`: the row gets a link
only when `k.latestVersion` exists). The owner asked (2026-11-28) to see a file tree of their own katas and
why drafts are not clickable.

## What Changes

- **Two new api endpoints** that read a kata repository's files at a *ref*. A ref here is either a
  published version tag (`v1.0.0`) or the branch `main` (the work in progress, which can be ahead of the
  latest version):
  - `GET /api/v1/katas/{owner}/{name}/tree?ref=…`: every file of the repository at that ref, with path,
    size and kind (file, symlink, submodule);
  - `GET /api/v1/katas/{owner}/{name}/files/{path}?ref=…`: one file, as text when it is text and small
    enough, otherwise only its size and why it is not shown.
  - Both are for signed-in users and follow the repository's read permission, which is the rule `git
    clone` already uses. A published kata's files (any version and `main`) are readable by every signed-in
    user; a draft's only by its owner. Nothing becomes visible that could not already be cloned.
- **Kata page gets two tabs, "Overview" and "Files"**, as links: `/katas/alice/go-worker-pool` and
  `/katas/alice/go-worker-pool/files/pool.go?version=v1.0.0`. The Files tab shows an expandable tree
  next to the selected file. Code is shown with the existing code-block rendering (highlighting, line
  numbers, copy, expand); Markdown files are rendered, with a switch to their source.
- **Drafts become clickable.** `/katas/mine` links drafts to their kata page, which for a draft shows the
  Files tab at `main`, the clone command and how to publish the first version. An empty draft (nothing
  pushed yet) says so.
- **A new live event `kata.updated`**: sent to the kata's writers when a push to the kata's repository is
  recorded, so an author watching their draft's files sees their agent's push without a reload.
- Attempt repositories get no file view in this change; the components are written so a later change
  can reuse them there.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `katas`: new requirement "Repository files": the tree and file endpoints, refs, permissions, text and
  size rules.
- `web-app`: "Kata page" gains the Overview/Files tabs and a draft's page; "Own katas page" links drafts.
- `live-events`: "Event types and recipients" gains `kata.updated`.

## Impact

- **Backend**: handlers in `backend/internal/katas` using the existing internal git endpoints through
  `backend/internal/repos/gitclient.go` (`refs`, `tree`, `blob`); a push observer publishing
  `kata.updated`. No migration, no change to the git service.
- **Frontend**: `pages/kata/` split into an overview and a files view under one parent with tabs
  (`kt-subnav`); new shared `kt-file-tree` and `kt-file-view` components; `pages/my-katas/my-katas.ts`
  links every row.
- **CLI, MCP**: none in this change. (`katalog` users already have the files locally.)
- **Security**: file contents are returned inside JSON, never served raw from the app's origin, so an
  `.html` or `.svg` file in a kata cannot run as a page of the site (design Decision 3).
