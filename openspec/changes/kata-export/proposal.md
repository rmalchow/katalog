## Why

The owner asked for "an export function for 'my katas'". Today an author's katas live on the
instance and nowhere else, unless the author happens to keep a clone around. Getting a copy out means
knowing git, knowing the clone URL (`https://www.katalog.acmealias.org/git/alice/go-worker-pool.git`),
configuring a token for git (`katalog setup-git`) and cloning each kata one by one. That is fine for
an author who works in git every day; it is a wall for a beginner who wrote one kata through the web
and now wants "my stuff, as a file". And it does nothing for the two most common reasons to export:

- **"Give me the files of v1.2.0."** Someone wants to look at one published version, send it to a
  colleague, or attach it to a ticket. They want a `.zip`, not a repository.
- **"Give me everything I wrote, so I can leave or keep a backup."** They want one download that
  holds every kata they own, drafts included, with full history and every version tag, in a form
  they can turn back into git repositories anywhere: on their laptop, on GitHub, on another Katalog
  instance.

This change adds both, for the browser (`/katas/mine` and the kata page) and for the CLI
(`katalog kata export`).

A note on vocabulary used throughout:

- A **kata** is a git repository of kind `kata` on the instance (`openspec/specs/katas/spec.md`).
  A **version** of it is a git tag `vMAJOR.MINOR.PATCH` that the api has validated and indexed into
  the `kata_versions` table; a kata without any version is a **draft** (its repository has
  visibility `private`, so only its owner sees it).
- A **git bundle** is a single file that contains git objects and a list of refs (branches and
  tags), produced by `git bundle create`. It is git's own "repository in one file" format:
  `git clone go-worker-pool.bundle` turns it back into a normal repository, with every commit, every
  branch and every tag. Nothing Katalog-specific is needed to read it, only git.
- A **zip of a version** is what `git archive --format=zip <commit>` produces: the files of that one
  commit, no `.git` directory, no history. It opens with a double-click on every desktop.

## What Changes

- **Per kata, two downloads** (new capability `kata-export`), both from one api endpoint:
  - `GET /api/v1/katas/alice/go-worker-pool/export?format=zip&version=v1.2.0` → a file
    `alice-go-worker-pool-v1.2.0.zip` whose entries all sit under `go-worker-pool-v1.2.0/`.
    `version` is a published version, `latest` (the default for a published kata) or `main` (the
    branch head; the default, and the only choice, for a draft).
  - `GET /api/v1/katas/alice/go-worker-pool/export?format=bundle` (the default format) → a file
    `alice-go-worker-pool.bundle` with all branches, all tags and `HEAD`.
  - Only users who may **write** the kata may export it: its owner, and admins for platform katas
    (owner `katalog`). Exactly the rule that already decides who may push (`repos.CanWrite` in
    `backend/internal/repos/access.go`). Everybody else gets `403 forbidden` (published kata) or
    `404 not_found` (draft, which must stay invisible).
- **"Export all"**: `GET /api/v1/me/katas/export` → one file
  `katalog-export-alice-20261126T101500Z.tar.gz` holding one `<name>.bundle` per kata the user owns,
  drafts included, a `README.txt` saying how to restore, and an `index.json` describing every kata
  (owner, name, title, visibility, draft flag, creation time, clone URL, every version with tag,
  commit and publication time, and which bundle file holds it, or why there is none).
- **Limits, stated as errors a user can read**: 200 MiB per kata (`413 export_too_large`), 1 GiB for
  "Export all" (katas beyond it are listed in `index.json` as skipped), one export at a time per user
  (`429 export_in_progress`), a stalled client is dropped after 60 seconds without progress, and a
  client that goes away stops the work on the server at once.
- **The git binary produces the files** through two new internal endpoints,
  `GET /internal/v1/repos/{id}/archive` and `GET /internal/v1/repos/{id}/bundle`, protected by the
  existing internal secret. It writes each file to an already-deleted temporary file next to the
  repositories first, so it knows the exact size before the first byte leaves (needed for the
  `.tar.gz`, whose entry headers carry the size, and for a clean `413` instead of a broken download).
  The api never writes a temporary file; it streams from the git binary to the client.
- **One log line per export** (`msg="kata export"` with user, kata, format, version, bytes, duration
  and outcome), as the audit trail.
- **CLI**: `katalog kata export <owner>/<kata> [--format zip|bundle] [--version <v>] [-o <file>]` and
  `katalog kata export --all [-o <file>]`; progress on stderr, the file written as `<file>.part` and
  renamed when complete, `--json` prints a summary with file, size and SHA-256.
- **Web**: an "Export" menu on the kata page (for users who may write it) and on every row of
  `/katas/mine`, with "Download <version> as .zip" and "Download git bundle"; an "Export all" button
  in the header of `/katas/mine`. All are plain links with the `download` attribute: the browser
  sends the session cookie and saves the file itself, so a 1 GiB export never passes through
  JavaScript memory. The shared menu (`kt-menu`) learns a `download` flag on its link items.

Not included (named so nobody looks for it): other learners' attempts at your katas and their
reviews (that is their data, not yours), your own attempts and workspaces (a later idea), MCP tools
for export (an agent has no use for a binary download), import (a bundle is restored with plain
`git`; see `design.md`).

## Capabilities

### New Capabilities

- `kata-export`: who may export, the per-kata zip and bundle, the "export all" archive and its
  index, the limits and their error codes, cancellation, and the audit line.

### Modified Capabilities

- `git-hosting`: ADDED requirement for the git service's export archives (internal endpoints, exact
  size known before sending, size refusal, empty repository, cancellation).
- `cli`: ADDED requirement `Kata export`; MODIFIED `Command-line client` (the command list gains
  `kata export`). That MODIFIED text starts from the version written by the change `cli-self-update`
  (which adds `update`), so **this change must be archived after `cli-self-update`**.
- `web-app`: ADDED requirement `Kata export controls` (kata page, `/katas/mine`). Deliberately an
  ADDED requirement rather than a MODIFIED `Kata page` / `Own katas page`: the change `live-events`,
  in flight, modifies `Own katas page`, and two changes rewriting the same requirement would make the
  second archive silently drop the first one's text.

## Impact

- **Backend, git binary**: `backend/internal/gitserver/export.go` (new), `server.go` (two routes).
- **Backend, api**: `backend/internal/repos/` (client methods for the two streams),
  `backend/internal/katas/` (handlers, limiter, index, routes). No migration, no new table, no new
  environment variable, no new dependency (`archive/tar`, `compress/gzip`, `crypto/sha256` are
  standard library).
- **CLI**: `backend/internal/cli/` (new command, a streaming download helper in the api client).
- **Frontend**: `frontend/projects/shared/src/kit/shell/{nav.ts,menu.ts}` (`download` on menu items),
  `frontend/projects/www/src/app/pages/{kata,my-katas}/`.
- **Outside the repo**: nothing. Traefik already routes `/api/` to the api; its default response
  timeouts in v3 do not limit how long a response may take.
- **Ordering with work in flight**: implemented after `live-events` is archived (both touch
  `my-katas.ts`, the `katas` package and `backend/cmd/api/main.go`); archived after `cli-self-update`
  (see above).
