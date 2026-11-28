## Why

A kata, once created, can neither be renamed nor removed: there is no api endpoint, CLI command, MCP
tool or web control for either. The owner ran into this on 2026-11-28. An agent working in a workspace
created five draft katas for the account `smoke`:

```
smoke/cc-first-session
smoke/sdd-first-change
smoke/sdd-apply-archive
smoke/git-change-branch-flow
smoke/sdd-shaping-to-changes
```

The owner then wanted other names (*slugs*, the URL-safe names such as `cc-first-session` that appear
in every address of the kata). With no way to rename, the agent created five new drafts under the new
slugs and left the old five orphaned, still listed on `/katas/mine` forever.

A *draft* here is a kata without a published version: nobody but its owner can see it and nobody can
have started an attempt at it, so removing it harms no one. A *published* kata is different: learners
have started *attempts* at it (their own copy of the kata's repository at one version, with
submissions and reviews), and every version is immutable (katas spec "Immutable versions"). The owner
settled on 2026-11-28 that published katas are never deleted; instead the owner can **make them
private** and back, which hides them from everyone else without destroying anything.

This is the second of the two changes split out of the shaping proposal
`docs/proposals/kata-lifecycle/`; the first, `kata-short-ids`, gave every kata a link
(`/k/7m3q9xk2`) that survives renames, which this change's CLI and web show after a rename.

## What Changes

- **Rename** (drafts and published katas): `PATCH /api/v1/katas/{owner}/{name}` with
  `{"name":"claude-code-first-session"}`. Repositories are stored on disk by id, not by name (git-hosting
  "Repository storage"), so a rename only changes the `repositories.name` column: no git operation,
  nothing moves on disk.
- **Redirects from the old name**, recorded in a new table `repository_redirects` (owner, old name →
  repository id):
  - the api answers `GET /api/v1/katas/smoke/cc-first-session[/…]` with *302 Found* (an HTTP redirect)
    to `/api/v1/katas/smoke/claude-code-first-session[/…]`;
  - the git service answers the old clone URL `/git/smoke/cc-first-session.git` with a 302 too, so
    existing clones keep fetching and pushing; git follows a redirect on the first request of each
    operation and prints `warning: redirecting to …` (when credentials come from a credential helper,
    git does not apply that redirect, so the git service also serves the follow-up requests under the
    old name; see design Decision 5);
  - a redirect *lapses* (is deleted) when the owner later creates or renames another repository to the
    old name, as on GitHub;
  - **no redirects for handle changes** (settled): when `alice` becomes `alicia`, `/katas/alice/…` keeps
    answering 404 (katas spec scenario "Owner renamed" stands). Redirects are keyed by the owner's user
    id, so a kata rename's redirect still works under the new handle.
- **Delete drafts**: `DELETE /api/v1/katas/{owner}/{name}` removes the record, the repository on disk,
  its redirects and its search entries. For a published kata it answers **409 `kata_published`**.
- **Private katas** (published only): `PATCH … {"visibility":"private"}` and back with
  `{"visibility":"signed_in"}`. These are the two existing values of `repositories.visibility`
  (git-hosting "Repositories"): `signed_in` means every signed-in user may read the repository,
  `private` means only its owner (admins for platform katas). A private kata answers 404 to everyone
  else (kata page, versions, files, clone URL, short link), leaves the catalogue and search, and keeps
  its versions and the attempts learners already started.
  - What learners with attempts then see: their attempts keep working (read, push, submit, review); the
    attempt shows the kata's name and title but as *not available*, without a link; fetching new
    versions from the kata's repository answers 404. Details and the rejected alternative are in
    design.md.
  - Today "draft" is implemented as "repository is private" (`isDraft` in
    `backend/internal/katas/handlers.go`); that shortcut ends: a kata is a draft exactly when it has no
    published version, as the katas spec already says.
- **CLI**: `katalog kata rename [<owner>/<old>] <new>` (in a kata folder it defaults to that kata and
  updates its `origin` remote) and `katalog kata delete <owner>/<name> [--yes]` (asks for the name on a
  terminal, needs `--yes` otherwise).
- **MCP**: a new tool `rename_kata`; no delete tool and no visibility tool (settled).
- **Web**: a *danger zone* (the existing shared component `kt-danger-zone`: a red section at the end of
  an entity page that is unlocked by typing the entity's name) on the owner's kata page with rename,
  make private / readable again, and delete (drafts only). The kata page follows a renamed kata to its
  new address. Private katas are marked on the kata page and `/katas/mine`.
- **Workspace guides**: the `katalog-create-kata` skill tells the agent to rename instead of creating a
  new draft when the user wants another name, and to delete abandoned drafts only with the user's
  consent.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `katas`: new requirements "Renaming katas", "Renamed kata addresses", "Deleting drafts", "Private
  katas"; "Catalogue listing" lists private katas only to their writers and carries `visibility`.
- `git-hosting`: new requirements "Repository redirects" (record, lapse, git endpoint redirect) and
  "Repository deletion".
- `attempts`: new requirement "Attempts at private katas".
- `search`: "Kata search" never returns private katas.
- `cli`: "Command-line client" lists `kata rename` and `kata delete`; new requirements "Kata rename"
  and "Kata deletion".
- `mcp`: "Tools" gains `rename_kata`.
- `web-app`: new requirements "Kata danger zone", "Renamed kata addresses in the web app", "Private
  katas in the web app".

## Impact

- **Database**: one migration `backend/migrations/000NN_repository_redirects.sql` (next free number
  after `kata-short-ids`' migration).
- **Backend api**: `backend/internal/repos` (rename, redirects, deletion, lapse on create),
  `backend/internal/katas` (PATCH, DELETE, redirect in `find`, draft computed from versions, listing),
  `backend/internal/attempts` (start refuses private katas, `available` on the kata reference),
  `backend/internal/search` (already filters `visibility = 'signed_in'` in full text; verify the
  semantic re-check).
- **Git service**: `backend/internal/gitserver` answers 302 for redirected `info/refs`; new internal
  endpoint `DELETE /internal/v1/repos/{id}`. The shaping proposal expected no git service change; that
  holds for rename storage but not for redirects and deletion.
- **CLI** `backend/internal/cli`, **MCP** `backend/internal/mcpserver`.
- **Frontend**: `www` kata page (danger zone, address replacement, private badge), `/katas/mine`,
  attempt page; shared models.
- **Workspaces**: `backend/internal/workspaces/core/skills/katalog-create-kata/SKILL.md.tmpl`; existing
  workspaces become `outdated` and pick it up on regeneration.
- **Not affected**: Traefik, environment variables, deployments.
