## Why

Katalog's library is a set of **katas**: small lessons, each stored as one git repository on the
platform's own git server (`git-hosting`, L1). An author writes a kata with their usual tools, edits a
**manifest** (`katalog.yaml` at the repo root, defined by `kata-manifest`, K1: title, summary,
licence, languages, objectives with natural-language checks, learner and teacher instructions) and
pushes. What is missing is everything between "a repo exists" and "a learner can find and take the
kata":

- Nobody can create a kata. The only way to get a repo today is `POST /api/v1/admin/repositories`,
  which only admins may call.
- There is no notion of a **version** (a published, frozen state of a kata that attempts and reviews
  can point at). The kata-library proposal decided that a version is a git tag, that a version tag
  with an invalid manifest is rejected on push, and that published versions never change. None of
  this is enforced.
- Nothing reads the manifests, so there is no catalogue: no list of katas, no kata page, no way for
  an agent to fetch a kata's instructions.

Everything after this change needs it: L3 (attempts and reviews) starts an attempt *at a version*
and reports progress per objective of that version; L4 (search) indexes the catalogue this change
fills; L5 (workspaces) and L6 (CLI) hand kata content to the learner's AI tool.

This is change L2 of the kata-library split (`docs/proposals/kata-library/changes.html`). It
settles two open questions of that proposal: **licence** (required, taken from the manifest, no
default) and **unlisted katas** (a kata without a published version is a private draft; deliberately
unlisted or private published katas are deferred).

## What Changes

- **Authors create katas themselves**: `POST /api/v1/katas {"name":"go-worker-pool"}` creates a
  repository of kind `kata` owned by the caller and answers with its clone URL,
  `https://www.<domain>/git/alice/go-worker-pool.git`. Admins can create **platform katas** (owned by
  `katalog`, the platform's owner name in URLs) with `"owner":"katalog"`.
- **A new kata is a draft**: its repository is `private` (only the author can clone it) and it
  appears in no listing except the author's own. Publishing the first version flips the repository
  to `signed_in` (any signed-in user can clone it) and makes the kata public in the catalogue.
- **Versions are tags named `vMAJOR.MINOR.PATCH`** (semantic-versioning numbers, e.g. `v1.2.0`,
  no pre-release suffixes). An author publishes by pushing such a tag: `git tag v1.0.0 && git push
  origin v1.0.0`. Tags that start with `v` and a digit but are not in that form (`v1.0`, `v1.0.0-rc1`,
  `v01.0.0`) are rejected; other tags and all branches are left alone.
- **Validation on push**: before git accepts a new version tag, the api validates the manifest at the
  tagged commit with K1's validator (`backend/internal/manifest`). Every problem comes back in the
  author's `git push` output, one `remote: katalog: …` line each, with file, line, field path and
  message, and the push is refused. The licence is part of that validation: a manifest without a
  valid SPDX licence identifier (`MIT`, `CC-BY-SA-4.0`, …) cannot be published.
- **The api reads the tagged tree through the git binary**, which is the only process allowed to
  touch the repository files. Because git keeps a push's new objects in a temporary **quarantine**
  directory until the pre-receive hook says yes, the hook passes that directory's name along, and
  the git binary's new read endpoints (`refs`, `tree`, `blob` under `/internal/v1/repos/{id}/`) can
  look inside it.
- **Published versions are immutable**: version tags become protected refs for kind `kata` (they can
  be created, never moved or deleted), and the indexed version (manifest, instructions, search text)
  is stored once and never rewritten.
- **Indexing after the push**: when git has accepted a push to a kata, the api lists the repo's
  version tags and indexes every one it has not indexed yet into the new table `kata_versions`
  (migration `00006_katas.sql`, with a small `katas` table pointing at the latest version). Because
  it compares with the repo's tags instead of trusting the single notification, a lost notification
  heals on the next push, or with `POST /api/v1/katas/{owner}/{name}/sync`.
- **Latest version** is the highest version number, not the most recently pushed tag, so publishing
  a `v1.0.1` fix after `v2.0.0` does not demote `v2.0.0`.
- **Public metadata, gated content**: anyone, signed in or not, can list katas
  (`GET /api/v1/katas` with simple filters and paging), read a kata's metadata
  (`GET /api/v1/katas/{owner}/{name}`) and its version list. The **content** (learner and teacher
  instructions, the objectives' checks, authors' email addresses, and the files themselves via git
  clone) needs a signed-in user: `GET /api/v1/katas/{owner}/{name}/versions/{version}` (with
  `latest` as an alias) returns a version with its content.
- **The example kata is seeded in development**: `development/dev seed` creates the platform kata
  `katalog/go-worker-pool` from `examples/katas/go-worker-pool/` and publishes `v1.0.0` through the
  real API and a real `git push`, using an admin's personal access token from `development/.env`.

Not in this change: rich search (L4), attempts and reviews (L3), deleting, renaming or transferring
katas, unlisted or private published katas, moderation (hiding a kata), forks and change requests,
an API for browsing files (the files are read by cloning).

## Capabilities

### New Capabilities

- `katas`: creating katas, drafts, version tags and their validation on push, immutable versions,
  indexing and the latest version, public metadata versus signed-in content, the catalogue listing,
  re-synchronisation, and the licence rule.

### Modified Capabilities

None. `git-hosting` (L1, not yet archived) already provides what this change plugs into: the
protected-ref registry, push rules and push observers, and internal endpoints under
`/internal/v1/`. This change adds an optional field to the hook's request body and three read
endpoints to the git binary; both are additive and covered by L1's requirements as written ("only
the git service reads repository files", "internal endpoints under `/internal/v1/`").

## Impact

- **New code**: `backend/internal/katas/` (models, version parsing, publish rule, indexing, HTTP
  handlers, an end-to-end test with the real `git` client); `backend/internal/repos/tree.go` (a
  repository tree at a commit as an `fs.FS`, read through the git binary);
  `backend/internal/gitserver/read.go` (the three read endpoints).
- **Changed code**: `backend/internal/gitserver/hook.go` (sends the quarantine directory name),
  `backend/internal/repos/` (the `quarantine` field on a push, read calls in the git client,
  `SetVisibility`), `backend/cmd/api/main.go` (wiring).
- **Database**: `backend/migrations/00006_katas.sql` (tables `katas`, `kata_versions`).
- **API**: `POST /api/v1/katas`, `GET /api/v1/katas`, `GET /api/v1/katas/{owner}/{name}`,
  `GET …/versions`, `GET …/versions/{version}`, `POST …/sync`.
- **Dev stack**: `development/dev seed`, `DEV_ADMIN_PAT` in `development/.env.example`, a section in
  `docs/development.md`.
- **Dependencies**: none new. Requires L1 `git-hosting` and K1 `kata-manifest` implemented.
