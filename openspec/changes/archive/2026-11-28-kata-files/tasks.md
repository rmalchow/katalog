## 1. Backend: tree and file endpoints

- [x] 1.1 Ref resolution in `backend/internal/katas`: version tag via `kata_versions.commit_sha`, `main` via the internal refs endpoint, defaults (latest version, `main` for drafts), anything else 404 (design Decision 2)
- [x] 1.2 `GET /api/v1/katas/{owner}/{name}/tree`: `repos.CanRead` (404 otherwise), flat entries with path, size, kind from the internal tree, ordered by path, cap 5000 with `truncated`, empty `main` → `commit` null (Decisions 1, 4)
- [x] 1.3 `GET /api/v1/katas/{owner}/{name}/files/{path...}`: exact tree lookup, blob read, `content` only for ≤ 1 MiB valid UTF-8 without NUL, else `binary`/`tooLarge`; symlink target as content; submodules and directories 404 (Decisions 1, 3)
- [x] 1.4 Push observer publishing `kata.updated` (`owner/name`) to the kata's writers on pushes to kata repositories (Decision 8)
- [x] 1.5 Tests for every scenario in `specs/katas/spec.md` and the live-events "Push to a kata" scenario, including path traversal attempts (encoded `..`/`/` answered 404; literal ones redirected by the router to the cleaned path, see Decision 1)

## 2. Shared kit

- [x] 2.1 `kt-file-tree` in `kit/data/`: folders built from flat paths, folders first, sizes, expanded along the selected path, WAI-ARIA tree keyboard pattern, links per file (Decision 6)
- [x] 2.2 `kt-file-view`: code-block rendering without the 30-line cap and language from the file name via the tech registry; Markdown rendered with a Rendered/Source segmented control; binary/too-large/truncated notices with the clone command
- [x] 2.3 Component specs (tree building, keyboard, language mapping, binary notice) and examples on the `/kit` demo page; export from `@katalog/shared` with the response types

## 3. Pages

- [x] 3.1 Kata page becomes a parent route with `kt-subnav` tabs Overview/Files; overview content moves to a child route unchanged; `files` child with a `UrlMatcher` for multi-segment paths; `version` query shared, `main (unpublished)` offered on Files (Decision 5)
- [x] 3.2 Files view: tree beside file, README.md default selection, phone disclosure layout, sign-in offer for signed-out visitors without requests
- [x] 3.3 Drafts: clone command and publish hint notice, redirect to the Files tab at `main`, "Nothing pushed yet" for empty drafts (Decision 7)
- [x] 3.4 `/katas/mine` links every row including drafts
- [x] 3.5 Live refresh: tree and open file on `kata.updated` while at `main`, on `kata.version.published` always (Decision 8)
- [x] 3.6 Page specs for the web-app scenarios (browse to a file, linked deep file, Markdown, binary, main, signed out, agent pushes, owner opens a draft, empty draft, draft listed)

## 4. Verification

- [x] 4.1 `development/dev check` and `development/dev test` green; `npx openspec validate kata-files --strict`
- [ ] 4.2 In the browser: a published kata's files at a version and at main, a draft from `/katas/mine`, keyboard through the tree, phone width (owner)
