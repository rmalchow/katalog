All paths are relative to the repository root. Read `design.md` first: the signer (Decision 1),
Ed25519 (2), the manifest and exact-bytes signing (3), the signature file (4), trusted keys (5), the
dev/live separation and its checks (6), dev signing with `katalog-dist` (7), official signing (8),
rotation (9), version order and anti-rollback (10), revocation (11), no expiry (12), `katalog update`
step by step with its codes and output (13), `install.sh` unchanged (14), replacing the binary (15),
`version --check`/`setup` messages (16), server side and CI scripts (17), tests (18), the file
layout (19), the workspace guidance (20) and the separate dev client `katalog-dev` (21). Each group ends green: `development/dev check` and `development/dev test`.
**No new dependencies, no migration, no new environment variable** (`crypto/ed25519`,
`crypto/sha256`, `embed` from the standard library).

**The live private key must never enter the development environment** (design.md Decision 6). No
task generates, reads, asks for or stores a live private key; no test or script may accept a signing
key from a flag or an environment variable. Tests generate throwaway keys in memory.

**Other work and order:** `live-events` has landed. This change depends on `workspace-guides`:
group 8 edits the skill `katalog-update` that change creates, so implement group 8 only after
`workspace-guides` is implemented, and **archive this change after `workspace-guides`** (its
MODIFIED "Core template set" in `specs/workspaces/spec.md` starts from that change's text; design.md
Decision 20). `kata-export` archives after this change (its MODIFIED "Command-line client" starts
from this change's text). Apart from group 8 this change touches no file under
`backend/internal/workspaces/`.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 release package: manifest, signature lines, version order (opus)
         2 downloads: serve manifest.json and manifest.json.sig (sonnet)
wave 2:  3 CLI: trusted keys split by build tag, separation tests (sonnet; needs 1)
         4 katalog-dist: devkey, manifest, devsign (sonnet; needs 1)
wave 3:  5 CLI: katalog update, --check, replacement, messages (opus; needs 3)
         6 CI scripts, dev stack, docs (sonnet; needs 3, 4)
         8 workspace templates: katalog update in the skill and AGENTS.md (sonnet; needs workspace-guides implemented)
         9 katalog-dev: program name, config dir, git helper, install/uninstall scripts (sonnet; needs 3)
wave 4:  7 verification on the stack (sonnet; needs all)
owner:   0 first live release key, outside the development environment (no wave; blocks nothing)
```

## 0. First live release key (owner, outside the development environment) — `backend/internal/cli/trustedkeys/live/katalog-release-1.pub`

- [ ] 0.1 On a machine that never runs `development/dev` (offline, or the future CI secret store): `openssl genpkey -algorithm ed25519 -out katalog-release-1.pem`; store the `.pem` offline / as a protected secret; it never enters the repository or the dev stack
- [ ] 0.2 `openssl pkey -in katalog-release-1.pem -pubout -outform DER | tail -c 32 | base64` → commit as `backend/internal/cli/trustedkeys/live/katalog-release-1.pub` (a `#` comment line naming key and date, then the base64 line). Until done, official builds trust no key and `katalog update` says so (design.md Decision 5)

## 1. Release package (opus) — `backend/internal/release/{manifest.go,signature.go,version.go,*_test.go}`

- [x] 1.1 `version.go`: `Kind` (`KindRelease`, `KindDev`, `KindUnknown`), `KindOf(v)`, `Compare(a, b) (int, error)` per design.md Decision 10: SemVer 2.0 for `v<maj>.<min>.<patch>[-<pre>]` (numeric identifiers numerically, pre-release below release, no build metadata), dev by the `yyyymmddTHHMMSS` part; comparing different kinds is an error; an unknown running version ranks below every target of the build's kind (helper `Newer(running, target string, kind Kind) (bool, error)`)
- [x] 1.2 `signature.go`: `PublicKey{ID string; Key ed25519.PublicKey}`, key id pattern `^[a-z0-9][a-z0-9-]{0,62}$`; `ParsePublicKeyFile(id string, b []byte)` (`#` comments, one base64 line decoding to 32 bytes); `ParseDevKey("<id>:<base64>")`; `Verify(manifest, sig []byte, trusted []PublicKey) (keyID string, err error)` per Decision 4 (size caps 64 KiB / 4 KiB, skip unknown/malformed lines, first verifying line wins, error lists ids found and ids trusted); `SignLine(id string, priv ed25519.PrivateKey, manifest []byte) string` with a doc comment that only `katalog-dist devsign` and tests call it
- [x] 1.3 `manifest.go`: `Manifest{Format, Product, Version, Published, Files}`, `File{OS, Arch, Name, Size, SHA256}`; `Parse(b []byte) (*Manifest, error)` (to be called only after `Verify`; checks format 1, product `katalog-cli`, version pattern of `downloads`, names `katalog-<os>-<arch>`, sha 64 lowercase hex, size > 0); `(*Manifest).For(goos, goarch) (File, bool)`; `Build(dir, version string, now time.Time) ([]byte, error)` reading the four binaries (names as `downloads.Binaries`, duplicated as a constant list here to avoid importing `downloads`), JSON indented, trailing newline
- [x] 1.4 Tests: version table (Decision 10 examples, `v0.3.10` < `v0.4.0`, rc ordering, dev timestamps, `-dirty`, kind mismatch, `dev` and a pseudo-version as running versions); signature (valid; unknown id only; tampered manifest byte; bad base64; 63-byte signature; comment and blank lines; two lines where only the second verifies; over-size inputs); manifest (`Build` → `Verify` → `Parse` round trip; format 2; product `other`; missing platform)

## 2. Downloads: serve the manifest files (sonnet) — `backend/internal/downloads/{handler.go,handler_test.go,store.go}`

- [x] 2.1 `handler.go` `serveFile`: also allow `manifest.json` (`application/json`) and `manifest.json.sig` (`text/plain; charset=utf-8`); same headers and immutable caching; 404 when absent; update the package doc comment in `store.go` with the two files (no logic change in `store.go`: a build without a manifest stays current)
- [x] 2.2 `handler_test.go`: scenarios "Manifest download" (exact bytes, content type) and 404 for a missing `.sig`; `/install.sh` still 200 for a build without manifest ("Build without manifest")

## 3. CLI: trusted keys by build tag (sonnet) — `backend/internal/cli/{keys.go,keys_live.go,keys_dev.go,keys_live_test.go,keys_dev_test.go,trustedkeys/live/README.md}`

- [x] 3.1 `trustedkeys/live/README.md`: what the files are (live public keys only, `<id>.pub`, format), that private keys never go here or anywhere in the repository or dev stack, pointer to `docs/development.md` "Release keys"
- [x] 3.2 `keys.go`: `var trusted []release.PublicKey` (set in `init` by the tag file; tests may replace it), `trustedIDs() []string`; `keys_live.go` (`//go:build !katalogdev`): `//go:embed trustedkeys/live`, parse every `*.pub` (id = file name stem, must not start with `dev-`), panic on a malformed file, ignore other files; `keys_dev.go` (`//go:build katalogdev`): `var devKey string` (set by `-X …/internal/cli.devKey=<id>:<base64>`), parsed with `release.ParseDevKey`, id must start with `dev-`, empty → no keys; `const buildKind` per file (`release.KindRelease` / `release.KindDev`)
- [x] 3.3 `keys_live_test.go` (`!katalogdev`): `trusted` equals the parsed `trustedkeys/live/*.pub` read from disk, no id starts with `dev-`, `buildKind` is release; `keys_dev_test.go` (`katalogdev`): no trusted key equals a key from `trustedkeys/live/*.pub` (read from disk), every id starts with `dev-`, `buildKind` is dev; with `devKey` empty nothing is trusted
- [x] 3.4 `go vet -tags katalogdev ./internal/cli/` and `go test -tags katalogdev ./internal/cli/` pass (the whole package must build and pass under both tags)

## 4. `katalog-dist` (sonnet) — `backend/cmd/katalog-dist/{main.go,main_test.go}`

- [x] 4.1 `main.go`: sub-commands `devkey`, `manifest <version dir>`, `devsign <version dir>` exactly as design.md Decision 7; the key directory is fixed as `<module root>/../development/data/keys` (module root = nearest ancestor of the working directory holding `go.mod`), with no flag or environment variable to change it; key file `katalog-dev.key` mode `0600` (base64 seed), `katalog-dev.pub` `<id> <base64>`; id `dev-` + 8 hex of SHA-256 of the public key; every write through a temp file and rename
- [x] 4.2 Refusals: `devsign` without a key (message: run `devkey`); a dev key whose public half equals any `backend/internal/cli/trustedkeys/live/*.pub` (read from `<module root>/internal/cli/trustedkeys/live/`); an id not starting with `dev-`; `manifest` on a directory missing a binary
- [x] 4.3 `main_test.go` (run in a temp module-root layout via an injectable root): `devkey` creates once and prints the same value twice; `manifest` + `devsign` output passes `release.Verify` with the printed key and `release.Parse`; a planted "live" `.pub` equal to the dev key makes `devsign` fail

## 5. CLI: `katalog update` (opus) — `backend/internal/cli/{cmd_update.go,update_test.go,cli.go,cmd_setup.go}`, test helpers in `fakeapi_test.go` if needed

- [x] 5.1 `cmd_update.go`: register `update` (`usage: "\tupdate the CLI from the instance (--check: only report)"`), flags `--check`; steps 1–8 of design.md Decision 13 with the listed codes and exit codes, messages and hints (`release_unsigned`/`signature_invalid` hint: the instance's install script; `signature_invalid` names ids found and trusted); human output on stderr/stdout and the `--json` shape of Decision 13
- [x] 5.2 `cmd_update.go`: download and replacement (steps 9–11, Decision 15): target from an injectable func (default `os.Executable` + `filepath.EvalSymlinks`), temp file `.katalog-update-*` in the target's directory, `LimitReader(size+1)` with hashing, `not_writable` on `EACCES`/`EPERM`/`EROFS` with the `sudo katalog update --instance <inst>` and install-script hint, chmod to the old mode, best-effort chown when euid 0, fsync, smoke run `<temp> version` (10 s, env only `PATH`, expect `katalog <version>`), rename, fsync dir, temp removed on every failure path
- [x] 5.3 `cli.go`: add the eight codes to the comment above `type Error`; `versionNote` per Decision 16 using `release.Newer` and `buildKind` (newer → `To update: katalog update`; older → `…, older than this one.`; other kind → install-script line); `version --check` JSON unchanged; `cmd_setup.go` keeps calling `versionNote` (no other change)
- [x] 5.4 `update_test.go` with a fake instance (`httptest.Server` serving `/api/v1/instance`, manifest, sig and binary) and in-memory test keys assigned to `trusted`; the target is a file in `t.TempDir()`; the "binary" is a helper built once in `TestMain` that prints `katalog <version>` (version via `-ldflags -X`): every `Self-update` scenario of the cli delta (newer, up to date with no manifest request, downgrade, untrusted signer, manifest altered, binary swapped with temp file gone, no `.sig`, not writable (skip as root), dev-vs-live kind, `--check --json` with no binary request); permission bits kept; `cliVersion` ≠ manifest version → `manifest_invalid` — done with a `#!/bin/sh` stand-in that prints `<progName> <version>` instead of a Go helper built in `TestMain` (same check, no build step); also covers a failing smoke run
- [x] 5.5 Tests for `versionNote`: scenarios "Newer version served", "Other kind served", setup's "Newer CLI served". `backend/internal/cli/setup_test.go:73` asserts `… serves katalog v9.9.9. To update: curl -fsSL …/install.sh | sh`: it must now expect `To update: katalog update` in the official build and the install-script line under `-tags katalogdev` (v9.9.9 is the other kind there), since the package's tests run under both tags

## 6. CI scripts, dev stack, docs (sonnet) — `backend/scripts/{check.sh,test.sh}`, `development/dev`, `docs/development.md`

- [x] 6.1 `backend/scripts/check.sh`: after `go vet ./...`, `go vet -tags katalogdev ./...` and the official-build `go tool nm` check of design.md Decision 17 (temp dir, trap, fails when `internal/cli.devKey` is present)
- [x] 6.2 `backend/scripts/test.sh`: run the existing `go test -race -count=1 ./... "$@"` without `exec`, then `go test -race -count=1 -tags katalogdev ./internal/cli/... ./internal/release/... ./cmd/katalog-dist/...`
- [x] 6.3 `development/dev`: helper `devkey()` (`compose --profile tools run --rm --no-deps tools go run ./cmd/katalog-dist devkey`, stdout only; print "created dev signing key …" the first time, i.e. when `development/data/keys/katalog-dev.key` did not exist before); `downloads`: build with `-tags katalogdev` and `-X …cli.devKey=$key`, then `katalog-dist manifest` and `devsign` on the version dir before switching `current`; print the signing key id; `cli`: build with the same tag and key into `development/data/bin/katalog-dev` (Decision 21) and run that; `usage` mentions that builds are signed with the local dev key. Nothing in `development/dev` reads a key from `.env`, the environment or a flag
- [x] 6.4 `docs/development.md`: in "CLI downloads and the installer": the two new files, the dev key under `development/data/keys/` (per developer, never committed, regenerated if lost, then reinstall dev binaries), `katalog-dev update` against the stack, why dev and official binaries never accept each other, that the stack installs `katalog-dev` next to the production `katalog` with its own config directory and git helper (Decision 21; the "The katalog CLI" section's `development/data/bin/katalog-dev` and symlink line); a new section "Release keys": the live private key never on a dev machine, the official signing commands of design.md Decision 8, the rotation procedure of Decision 9 and the response to a stolen key of Decision 11

## 7. Verification on the stack (sonnet) — no new files except fixes

- [ ] 7.1 With `development/data/keys/` moved away: `development/dev downloads` creates the key (mode `0600` checked), the build's `manifest.json.sig` names it; `curl https://www.<domain>/downloads/katalog/<v>/manifest.json` returns the file as `application/json`
- [ ] 7.2 Install with the one-liner into a temp `KATALOG_INSTALL_DIR` holding an official `katalog`: it installs `katalog-dev` beside it; `katalog-dev update --check` says up to date; `development/dev downloads` again; `katalog-dev version --check` names the new version and `katalog update`; `katalog-dev update` replaces the binary and `katalog-dev version` shows the new version; the official `katalog` is unchanged; the stack's `uninstall.sh` removes only `katalog-dev` and its config dir
- [ ] 7.3 Tamper: append a byte to the served `katalog-linux-amd64` of a newer build → `download_mismatch`, installed binary unchanged, no `.katalog-update-*` left; edit `manifest.json` → `signature_invalid`; point `current` back to an older retained build → `downgrade_refused`; restore afterwards
- [ ] 7.4 An official build (`go build ./cmd/katalog` with `-X …cli.version=v0.0.1`) against the stack → `signature_invalid` naming the dev key id; `development/dev check`, `development/dev test` green; `npx openspec validate cli-self-update --strict`
- [ ] 7.5 A workspace generated before this deploy reads `outdated`; after `katalog workspace regenerate` and `git pull --ff-only`, its `katalog-update` skill names `katalog update` and the stop on refusals

## 8. Workspace templates (sonnet) — `backend/internal/workspaces/core/{files/AGENTS.md.tmpl,skills/katalog-update/SKILL.md.tmpl}`, `backend/internal/workspaces/render_test.go`

- [x] 8.1 `skills/katalog-update/SKILL.md.tmpl`: replace the "CLI" part (the `katalog version --check` step written by `workspace-guides`) with steps 5–7 of design.md Decision 20 verbatim in substance: `katalog update --check`, `katalog update` only on the user's explicit yes, every refusal code a stop with no reinstall by other means, `not_writable` → the user runs the `sudo` hint, a CLI without `update` → the `version --check` fallback. Extend the front matter `description` only if needed, keeping it one line ≤ 1024 characters; the workspace part is unchanged
- [x] 8.2 `files/AGENTS.md.tmpl`: one line after the install block in "Tools": update with `katalog update` (skill `katalog-update`), never reinstall to get around a refused update
- [x] 8.3 `render_test.go`: scenario "CLI update guidance": the rendered `katalog-update` skill contains `katalog update` and `signature_invalid`, the rendered `AGENTS.md` contains `katalog update`; the existing core-set checks of `workspace-guides` still pass

## 9. `katalog-dev` (sonnet) — `backend/internal/cli/{keys_live.go,keys_dev.go,cli.go,credentials.go,git.go,cmd_setup.go,*_test.go}`, `backend/internal/downloads/{handler.go,install.sh.tmpl,uninstall.sh.tmpl,*_test.go}`

- [x] 9.1 `keys_live.go` / `keys_dev.go`: `const progName` `"katalog"` / `"katalog-dev"` (design.md Decision 21); `version` prints `progName <version>`; usage and help headers name `progName`; `helperValue` is `"!" + progName + " git-credential"`; `configDir` defaults to `os.UserConfigDir()/<progName>` (`KATALOG_CONFIG_DIR` still wins); `setup`'s PATH check looks up `progName`; `update`'s smoke run expects `progName <version>` and its hints name `progName`
- [x] 9.2 Tests that assert those strings use `progName`, so the package passes under both tags; `TestMain` acts as the CLI when started as `progName` (the e2e symlink is named `progName`); a test that the config dir ends in `progName`
- [x] 9.3 `downloads`: `ClientName(version)` (`katalog-dev` for `release.KindDev`, else `katalog`); `Render` and `RenderUninstall` pass `Name` (uninstall: from the current build, `katalog` when there is none); `install.sh.tmpl` installs `$bindir/$name`, compares `$name $version`, warns about another `$name` on `PATH`, prints `$name login`, execs `$bin setup`; `uninstall.sh.tmpl` uses `$name` for the binary, `is_katalog`, the logout, the helper value and the config dir, and keeps the PATH line while the other name remains in the install directory
- [x] 9.4 `install_test.go` / `uninstall_test.go`: a dev build installs `katalog-dev` next to an existing `katalog` and leaves it alone; the dev uninstaller removes only `katalog-dev`, its config dir and its helper entries and keeps the PATH line while `katalog` remains; `sh -n` on both rendered scripts
