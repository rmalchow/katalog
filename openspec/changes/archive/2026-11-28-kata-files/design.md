## Context

A kata is a git repository. `examples/katas/go-worker-pool` holds:

```
katalog.yaml   the manifest: title, classification, objectives (indexed on publish)
README.md      learner instructions (indexed, shown on the kata page)
TEACHER.md     teacher instructions (indexed, shown on the kata page)
go.mod         starting code: never shown in the web app today
pool.go
```

Two kinds of ref matter:

- **Version tags** (`v1.0.0`, `v1.1.0`): pushed by the author, validated and *indexed* on push. Indexing
  copies the manifest and the two instruction files into `kata_versions`, recording the tag's
  `commit_sha`. Tags are protected (git-hosting "Protected refs"), so a version's files never change.
- **`main`**: the branch the author works on. It may be ahead of the latest tag (unpublished edits), and
  for a **draft** (a kata with no published version) it is the only thing there is.

Everything on the kata page comes from `kata_versions`. A draft has no row there, so its page would show a
name and a "Draft" badge and nothing else. That is why `/katas/mine` currently gives drafts no link
(`frontend/projects/www/src/app/pages/my-katas/my-katas.ts:35`). It was never a permission question:
`GET /api/v1/katas/alice/rust-lifetimes` already answers `alice` with her draft.

The git service already exposes, on its internal port only, what is needed to read files
(`backend/internal/gitserver/read.go`; the api calls them through `backend/internal/repos/gitclient.go`):

| Internal endpoint                                  | Does                                                             |
|----------------------------------------------------|------------------------------------------------------------------|
| `GET /internal/v1/repos/{id}/refs?prefix=refs/heads/` | `for-each-ref`: ref names and their object ids                 |
| `GET /internal/v1/repos/{id}/tree?rev=<sha>`       | `ls-tree -r -l`: every entry with path, mode, object id and size  |
| `GET /internal/v1/repos/{id}/blobs/{object}`       | `cat-file blob`, capped at 1 MiB + 1 byte                         |

Owner decisions (2026-11-28): tree **and** viewing a file; **all readable katas, at any version and
`main`**; a **Files tab** on the kata page; attempt repositories later; a change of its own.

## Goals / Non-Goals

**Goals:**

- Any signed-in user can browse what they could already `git clone`: the files of a kata at a version or at
  `main`, linkable down to a single file.
- Drafts get a useful page and become clickable in `/katas/mine`.
- No new permission rule: the file view follows `repos.CanRead` exactly.

**Non-Goals:**

- Attempt repositories (later change, same components).
- History, blame, diffs between versions, downloading files or archives (`kata-export` covers archives).
- Image previews. A binary file shows its size and the clone command (Decision 3 explains why not inline).
- Editing files in the browser.

## Decisions

### Decision 1: Two endpoints on the kata, `tree` and `files/{path}`

```
GET /api/v1/katas/alice/go-worker-pool/tree?ref=v1.0.0
{
  "ref": "v1.0.0",
  "commit": "3f1c…e9",
  "entries": [
    { "path": "README.md",    "size": 1840, "kind": "file" },
    { "path": "TEACHER.md",   "size": 2210, "kind": "file" },
    { "path": "go.mod",       "size": 52,   "kind": "file" },
    { "path": "katalog.yaml", "size": 1312, "kind": "file" },
    { "path": "pool.go",      "size": 734,  "kind": "file" }
  ]
}

GET /api/v1/katas/alice/go-worker-pool/files/pool.go?ref=v1.0.0
{ "path": "pool.go", "ref": "v1.0.0", "commit": "3f1c…e9", "size": 734, "kind": "file",
  "content": "package pool\n\n// Pool runs jobs on a fixed number of workers.\n…" }

GET …/files/docs/diagram.png
{ "path": "docs/diagram.png", "ref": "v1.0.0", "commit": "3f1c…e9", "size": 48211, "kind": "file",
  "binary": true }
```

- **The tree is flat**: `ls-tree -r` already returns every file with its full path, and a kata repository
  is small (tens of files). The browser builds folders from the paths. One request per ref instead of one
  per folder; the whole tree is known when a deep link like `files/internal/queue/queue.go` opens, so
  the folders on the way can be expanded at once.
- **The file endpoint looks the path up in the tree** to find the blob's object id, then reads the blob.
  That is two internal calls per file. Rejected: `git show <rev>:<path>` as a new internal endpoint. It
  would save a call but change the git service, which this change otherwise leaves alone.
- **Paths are taken from `{path...}`** (Go's trailing wildcard pattern) and compared exactly with tree
  entries, so `..`, `./` or a leading `/` simply match nothing and give 404; no path is ever handed to a
  shell or the filesystem. One nuance found while implementing: Go's `ServeMux` cleans the request path
  *before* any handler runs, so a literal `files/../x` or `files//x` is answered with a 307 redirect to the
  cleaned address (which then resolves or 404s like any other path); only the percent-encoded forms
  (`..%2F`, `%2E%2E`, `%2F…`) reach the handler and get 404. Rejected: wrapping the api router to turn
  those redirects into 404s, because it would change routing for every endpoint to gain nothing (browsers
  clean such paths themselves before sending).
- **Directories give 404**, not a listing: the tree already lists them.
- **Mounted in `backend/internal/katas`**, next to `GET /api/v1/katas/{owner}/{name}/versions/{version}`,
  behind `identity.RequireUser` like the other signed-in content (katas spec "Signed-in content").

### Decision 2: Refs and defaults

`ref` is either a version tag or the literal `main`. Nothing else is accepted (other branches, raw commit
ids), which keeps the public surface to two things the product talks about.

| Request                                      | Resolved through                                   |
|----------------------------------------------|----------------------------------------------------|
| `ref=v1.0.0`                                 | `kata_versions.commit_sha` for that version (database, no git call) |
| `ref=main`                                   | internal `refs?prefix=refs/heads/main`             |
| no `ref`, published kata                     | the latest version, like `versions/latest`         |
| no `ref`, draft                              | `main`                                             |
| `main` with no commits (fresh draft)         | `{ "ref": "main", "commit": null, "entries": [] }` |

The default is a version, not `main`, for published katas, so the Files tab shows the same version as the
Overview tab unless the user switches. A version tag resolved from the database cannot drift: tags are
protected, and the stored `commit_sha` is what was validated.

### Decision 3: Content as text inside JSON, with clear limits

A file's `content` is present only when the blob is at most 1 MiB, contains no NUL byte and is valid
UTF-8 (`utf8.Valid`). Otherwise the response carries `binary: true` or `tooLarge: true`. The 1 MiB limit is
the git service's existing blob cap (`maxBlobRead` is 1 MiB + 1 byte, so a read of that size means "larger").

- **Rejected: serving the raw file** (`Content-Type` from the extension) and pointing an `<img>` or
  `<iframe>` at it. Kata repositories are written by any registered user. An `index.html` or an `.svg`
  with a `<script>` served from `www.katalog…` would run with the site's origin and its session cookie,
  a stored cross-site-scripting hole. JSON is never rendered by the browser as a page; the frontend
  only ever puts `content` into text nodes (code view) or through the existing sanitising Markdown
  renderer. That is also why images are not previewed in this change: doing it safely needs a separate
  origin or `Content-Security-Policy: sandbox` plus a strict media-type allow-list, which is its own design.
- **Symlinks** (mode `120000`): `kind: "symlink"`, `content` = the target path (that is the blob's content).
  Not followed.
- **Submodules** (mode `160000`): `kind: "submodule"`, listed in the tree, size 0; the file endpoint
  answers 404 for them, since there is no blob to read.

### Decision 4: Permission is the repository's read permission

The handler loads the kata's repository and asks `repos.CanRead(user, repo)`. Consequences, by example:

| Kata                         | `alice` (owner) | `bob` (signed in) | anonymous |
|------------------------------|-----------------|-------------------|-----------|
| published `go-worker-pool`   | versions + main | versions + main   | 401       |
| draft `rust-lifetimes`       | main            | 404               | 401       |

This is exactly what `git clone` allows (git-hosting "Repository permissions": a kata's repository becomes
`signed_in` on its first publish). Owner decision: `main` is not hidden from other users of a published
kata, since they can clone it anyway, and hiding it in the web app only would suggest a protection that
does not exist.

Anonymous visitors get 401 even for published katas. The catalogue's public metadata is for everyone,
but file contents count as content (katas spec "Signed-in content"), like the instructions.

### Decision 5: Page structure: a parent route with two tabs

```
/katas/:owner/:name                 Overview (today's kata page)
/katas/:owner/:name/files           Files, README.md selected when present
/katas/:owner/:name/files/<path…>   Files, <path> selected
        ?version=v1.0.0 | main      shared by both tabs; the version control adds "main" on Files
```

- The current `KataPage` becomes a parent that loads the kata once and renders the heading, badges, the
  version control and a `kt-subnav` ("Overview", "Files", the same tab-styled links `/account` uses);
  the overview content and the new files view are child routes. Tabs are links, so they work with the
  browser's back button and can be shared.
- `<path…>` with slashes needs an Angular `UrlMatcher` (a `**` route cannot capture a parameter); the
  matcher consumes every remaining segment and joins them.
- **Layout**: tree on the left (about 18rem), file on the right; at phone width the tree becomes a
  disclosure ("Files ▸ pool.go") above the file, closed after a file is chosen.

```
┌─ alice/go-worker-pool ─────────────────── [v1.1.0 ▾] ─┐
│  Overview   Files                                      │
├──────────────────┬─────────────────────────────────────┤
│ ▾ internal/      │ pool.go · 734 B          [⧉] [⤢]   │
│   ▸ queue/       │  1  package pool                    │
│ README.md        │  2                                  │
│ TEACHER.md       │  3  // Pool runs jobs on a fixed …  │
│ go.mod           │  …                                  │
│ katalog.yaml     │                                     │
│ pool.go  ◀       │                                     │
└──────────────────┴─────────────────────────────────────┘
```

### Decision 6: Shared components `kt-file-tree` and `kt-file-view`

Both live in `frontend/projects/shared/src/kit/data/` so attempt repositories (later) and the admin app
can reuse them.

- **`kt-file-tree`**: inputs `entries` (the flat list), `selected` (path), `link` (path → router link).
  Folders first, then files, each alphabetically; sizes in the same human format everywhere ("734 B",
  "47 KB"). Keyboard follows the WAI-ARIA tree pattern (`role="tree"`, one tab stop, Up/Down move,
  Right opens or enters a folder, Left closes or goes to the parent, Enter opens a file). Rejected: a
  GitHub-style one-folder-at-a-time listing with breadcrumbs. It needs a page per folder and loses the
  overview that the owner asked for ("file tree").
- **`kt-file-view`**: input the file response. Text goes through the existing code-block component
  (web-app "Code blocks"), with the language derived from the file name through the tech registry's
  aliases (`pool.go` → `go`, `Dockerfile` → `docker`, `katalog.yaml` → `yaml`), **without** the
  30-line cap the Markdown blocks use. A file is the main content here, not an excerpt. Markdown files
  (`.md`) are rendered with the existing renderer, with a "Rendered | Source" segmented control.
  Binary and too-large files show name, size, a sentence why, and the clone command.

### Decision 7: Drafts

- `/katas/mine` links every row (`my-katas.ts:35`), drafts included.
- A draft's kata page: "Draft" badge (exists), a notice with the clone command and "Publish the first
  version by pushing a tag: `git tag v1.0.0 && git push origin v1.0.0`", no "Start attempt" (already
  hidden for drafts), and it **opens on the Files tab** (`/katas/alice/rust-lifetimes` redirects to
  `…/files`), since the Overview has nothing to show before indexing.
- An empty draft (`commit: null`) shows "Nothing pushed yet" with the clone command in place of the tree.

### Decision 8: Live refresh with a new `kata.updated` event

Version tags are already covered by `kata.version.published`. Pushes to `main` emit nothing today, so an
author watching their draft would not see their agent's push. The api already observes every push
(git-hosting "Push notification" records `pushed_at` and calls registered observers; `attempt.updated`
is published from such an observer). A second observer publishes `kata.updated` with the kata's
`owner/name` when the pushed repository is a kata, to the kata's writers, the same recipients as
`kata.version.published`.

- Other signed-in users viewing a published kata's `main` don't receive it. Broadcasting every kata push
  to every user was rejected. They see the new state on their next navigation, on a reconnect (`hello`
  refetches everything, web-app "Live updates") or a reload.
- The files view refetches the tree, and the open file, on `kata.updated` only while showing `main`;
  version views never change (tags are immutable) and refresh only on `kata.version.published`, which
  can make a new version appear in the control.

## Risks / Trade-offs

- [Huge repositories (vendored dependencies, generated data)] → the tree is flat and unpaged. The
  frontend renders folders collapsed, so thousands of entries cost little DOM; the api caps the list at
  5000 entries and sets `truncated: true` beyond that, and the page then says to clone for the rest.
- [Two internal calls per file view] → both are local, sub-millisecond `git` invocations on small repos.
- [`main` of a published kata may contain unfinished or broken work] → it is labelled "main (unpublished)"
  in the version control; the default view is the latest version.
- [Teacher notes are readable in the file view] → they already are on the Overview tab and by cloning;
  the platform has no spoiler protection by design (attempts spec "Attempt detail").

## Migration Plan

No data migration and no git service change. Rollback = revert the commit; the new event type is
ignored by older frontends.

## Open Questions

None. Product questions settled by the owner on 2026-11-28 (Context).
