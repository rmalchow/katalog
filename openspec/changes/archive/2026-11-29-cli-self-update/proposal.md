## Why

Today the only way to get a newer `katalog` CLI is to run the installer again:

```
$ katalog version --check
katalog v0.3.0
https://www.katalog.acmealias.org serves katalog v0.4.0. To update: curl -fsSL https://www.katalog.acmealias.org/install.sh | sh
```

That works, but every run of `install.sh` is a fresh act of blind trust in the instance. The
installer downloads a binary and compares its SHA-256 *checksum* (a fingerprint of the file's bytes)
with a value written into the very same script by the very same server
(`backend/internal/downloads/install.sh.tmpl`, rendered by `Render()` in
`backend/internal/downloads/handler.go`). The checksum catches a truncated or corrupted download; it
does not catch a server that has been taken over, because whoever can swap the binary can swap the
checksum in the script too. The archived `one-step-setup` change wrote this down
(`openspec/changes/archive/2026-11-26-one-step-setup/design.md`, Decision 14) and named the fix:
"Only a signature checked against a key the learner already has would [protect], and on first
install there is no such key … it becomes meaningful with self-update (a later change), where the
installed CLI can verify the next binary with a key it already contains."

This is that change. The owner's request:

> the CLI should have a list of keys embedded that it can use to verify new copies for self updating

and two follow-up decisions by the owner (2026-11-26):

> The Katalog project signs official releases; instances only host them.

> I don't want the live keys in my dev env.

## What Changes

- **A signed release manifest next to every build.** Each version directory under
  `KATALOG_DOWNLOADS_DIR/katalog/<version>/` gains two files:
  - `manifest.json`: a small JSON document naming the product (`katalog-cli`), the version, when it
    was published, and for each of the four platform binaries its file name, size in bytes and
    SHA-256.
  - `manifest.json.sig`: one or more *Ed25519 signatures* over the exact bytes of `manifest.json`,
    one per line as `<key id> <base64 signature>`. Ed25519 is a public-key signature scheme in Go's
    standard library (`crypto/ed25519`): whoever holds the 32-byte *private key* can produce a
    64-byte signature over some bytes; anybody holding the matching 32-byte *public key* can check
    that the signature was made by that private key over exactly those bytes, and nobody without the
    private key can forge one.

  The api serves both files at `GET /downloads/katalog/{version}/manifest.json` and
  `…/manifest.json.sig`, exactly like the binaries and `SHA256SUMS` today. Nothing else on the
  server changes; the api never signs anything and never holds a private key.

- **A list of trusted public keys compiled into the CLI.** Official ("live") builds embed the
  committed files `backend/internal/cli/trustedkeys/live/<key id>.pub` with Go's `embed`. A manifest
  is accepted when at least one of its signature lines verifies against one of those keys. Key
  rotation (adding a new key, later dropping the old one) is a normal release; the procedure is in
  `design.md`.

- **Dev and live keys never mix.** The live *private* key never exists in the development
  environment: not in the repository, not in `development/.env`, not in any file `development/dev`
  reads, not in a dev container. Dev builds are signed with a per-developer *dev key* that
  `development/dev` generates on first use under `development/data/keys/` (untracked). On the trust
  side the separation is just as strict: a dev build (Go build tag `katalogdev`) trusts **only** the
  local dev public key, injected at build time; a live build trusts **only** the committed live keys.
  So a dev binary never accepts an official release, and an official binary never accepts a dev
  build. Checks in `backend/scripts/` fail the build if either side leaks into the other.

- **New command `katalog update`** (and `katalog update --check`). It asks the instance which version
  it serves, fetches that version's manifest and signature, verifies the signature against the
  embedded keys, refuses to go to an older or the same version (*anti-rollback*: an attacker who
  controls the server must not be able to push you back to an old, genuinely signed release with a
  known hole), downloads the binary for this machine, checks its size and SHA-256 against the
  *signed* manifest, and swaps it in atomically (temporary file in the same directory, `fsync`,
  `rename`). It never runs by itself: `katalog version --check` and `katalog setup` now say
  "To update: katalog update" where they used to print the `curl … | sh` line.

- **Workspace guidance names `katalog update`.** The core workspace skill `katalog-update` (added by
  the change `workspace-guides`, which archives first) learns `katalog update --check`, `katalog
  update`, and above all that a refused update (`signature_invalid`, `release_unsigned`,
  `download_mismatch`, …) is a stop to report to the learner, never a cue to reinstall with the
  install script, which would bypass the check. `AGENTS.md` gets one line on it. Before this, the
  skill only follows whatever `katalog version --check` prints; that is right for the happy path and
  silent on refusals. Every existing workspace reports `outdated` once after deploy (the core
  templates change); nothing regenerates by itself. Details: `design.md` Decision 20.

- **Dev builds install as a separate `katalog-dev` binary** (owner decision 9 of the shaping proposal
  `guided-onboarding`, 2026-11-29). Today both installers, the one of the production instance
  `https://www.ktlg.dev` and the one of the local stack `https://www.katalog.acmealias.org`, write
  `~/.local/bin/katalog`, so installing from the dev stack silently replaces the production CLI, and
  both share `~/.config/katalog/credentials.json`, so the "current instance" (the one used when no
  `--instance` is given) flips with every login. With the dev/live key split above that gets worse: a
  dev binary can never update from production and vice versa, so a developer would have to reinstall
  every time they switch. The fix uses the same build tag: a `katalogdev` build calls itself
  `katalog-dev`. Concretely, on Bob-the-developer's laptop after installing from both instances:

  ```
  ~/.local/bin/katalog         official v0.4.0      config ~/.config/katalog/       git helper "!katalog git-credential"
  ~/.local/bin/katalog-dev     dev-20261201T…       config ~/.config/katalog-dev/   git helper "!katalog-dev git-credential"
  ```

  `katalog-dev version` prints `katalog-dev dev-20261201T140512-a1b2c3d`; `katalog-dev setup-git`
  registers itself as git's credential helper for the dev origin only; each binary has its own
  logins. The api renders `install.sh` and `uninstall.sh` with the name that matches the build it
  serves (a `dev-…` version means `katalog-dev`), so the dev stack's one-liner installs
  `katalog-dev` and its uninstaller removes only `katalog-dev`, its config directory and its git
  helper entries, leaving the production CLI alone. `development/dev cli` builds
  `development/data/bin/katalog-dev`. Details: `design.md` Decision 21.

- **New tool `backend/cmd/katalog-dist`** for the development stack: `manifest` writes
  `manifest.json` for a version directory, `devkey` creates or prints the local dev key, `devsign`
  signs with that dev key. It has no way to accept any other key. `development/dev downloads` and
  `development/dev cli` use it.

- **Release signing** happens only in a release pipeline that does not exist yet, with the live
  private key kept offline or as a CI secret, using `openssl pkeyutl` (the signature format is plain
  Ed25519, so no Katalog code is needed to produce it). `design.md` sketches the step.

- **Unchanged on purpose:** `install.sh` keeps verifying only TLS and the checksums it carries. A POSIX
  shell has no dependable Ed25519 tool, and on a first install there is no key to check against
  anyway. This *trust on first use* split (the first install trusts the instance; every update after
  that trusts only the embedded keys) is recorded in `design.md`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cli`: new command `update` with signature verification, anti-rollback and atomic replacement;
  version ordering; trusted release keys with separated dev and live key sets; `version --check`,
  `setup` and the command list point to `katalog update`; a development build is the separate
  client `katalog-dev` with its own configuration directory and git helper.
- `workspaces`: "Core template set": `AGENTS.md` explains updating the CLI with `katalog update`,
  and the update skill treats a refused update as a stop. **Archive after `workspace-guides`**: this
  delta starts from that change's text of the requirement.
- `cli-distribution`: downloads serve `manifest.json` and `manifest.json.sig`; the signed release
  manifest format; release signing kept out of the development environment; `development/dev
  downloads` signs dev builds with the local dev key; the install and uninstall scripts use the
  client name of the build the instance serves (`katalog-dev` for a development build).

## Impact

- **Code**: new `backend/internal/release/` (manifest, signature lines, version order; shared by CLI
  and tool), `backend/internal/cli/` (trusted keys split by build tag, `cmd_update.go`, messages in
  `cli.go` and `cmd_setup.go`; the program name `katalog`/`katalog-dev` in the same tag files, used
  by `version`, the usage text, the config directory and the git helper),
  `backend/internal/downloads/` (two more file names; `install.sh.tmpl` and `uninstall.sh.tmpl`
  take the client name), new `backend/cmd/katalog-dist/`.
- **Committed key material**: `backend/internal/cli/trustedkeys/live/*.pub` (public only). The first
  live key is generated by the owner outside the development environment; until then an official
  build trusts no key and `katalog update` says so.
- **Developers' machines**: a CLI installed from the dev stack before this change sits at
  `~/.local/bin/katalog` and keeps working; the next install from the stack adds `katalog-dev` next
  to it. Developers remove the old dev binary once (or reinstall the production CLI over it) and
  log in again with `katalog-dev login`, since its logins live in `katalog-dev`'s own directory.
- **Dev stack**: `development/dev` (`downloads`, `cli`), `docs/development.md`;
  `development/data/keys/` holds the dev key pair (already gitignored with `development/data/`).
- **CI scripts**: `backend/scripts/check.sh` and `test.sh` also vet and test the `katalogdev` build and
  check that no official binary contains the dev-key variable.
- **Workspace templates**: `backend/internal/workspaces/core/files/AGENTS.md.tmpl` (one line) and
  `backend/internal/workspaces/core/skills/katalog-update/SKILL.md.tmpl` (the CLI part); every
  workspace reports `outdated` once. Requires `workspace-guides` to be implemented (the skill exists).
- **No new dependency, no migration, no new endpoint beyond two file names, no new environment
  variable.**
- **Outside the repo**: a future release pipeline needs the live private key as a protected secret
  (or an offline signing step). Not built here.
