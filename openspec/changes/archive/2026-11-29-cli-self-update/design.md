## Context

This change builds on what the archived `one-step-setup` change put in place
(`openspec/changes/archive/2026-11-26-one-step-setup/design.md`, Decisions 11–16). The parts an
implementer needs, with real paths and values:

- **The downloads directory.** The api requires `KATALOG_DOWNLOADS_DIR` and serves from its
  `katalog/` subdirectory:

  ```
  $KATALOG_DOWNLOADS_DIR/katalog/
    current                                one line: the version served, e.g. dev-20261125T101200-a1b2c3d
    dev-20261125T101200-a1b2c3d/
      katalog-linux-amd64  katalog-linux-arm64  katalog-darwin-amd64  katalog-darwin-arm64
      SHA256SUMS                           "<64 hex>  katalog-linux-amd64" per line (sha256sum format)
  ```

  `backend/internal/downloads/store.go` (`Store.Current()`) reads `current` and that version's
  `SHA256SUMS` on every request. `backend/internal/downloads/handler.go` serves `GET /install.sh` and
  `GET /downloads/katalog/{version}/{file}`, where `{version}` must match
  `^[0-9A-Za-z][0-9A-Za-z._+-]{0,63}$` and `{file}` must be one of the four binary names or
  `SHA256SUMS`; every file is served `Cache-Control: public, max-age=31536000, immutable` (a versioned
  URL never changes content). Older version directories are kept (dev keeps three) so a script that
  read `current` a second before a rebuild still finds its binary.
- **The installer** (`backend/internal/downloads/install.sh.tmpl`) has the four SHA-256 sums written
  into it by the api and refuses a binary whose sum differs. It installs to `~/.local/bin/katalog` (or
  `$KATALOG_INSTALL_DIR`) through a temporary file in the same directory and `mv`.
- **Versions.** `backend/internal/cli/cli.go` has `var version string`, stamped with
  `-ldflags "-X gitlab.rand0m.me/share/katalog/backend/internal/cli.version=<v>"`. `buildVersion()`
  returns it, else the module version from `debug.ReadBuildInfo()` (`go install …@v0.3.0`), else
  `dev`. Dev builds are named `dev-<UTC yyyymmddTHHMMSS>-<short commit>[-dirty]`, e.g.
  `dev-20261125T101200-a1b2c3d`; a release uses its tag, e.g. `v0.4.0`.
- **What the instance says it serves.** `GET /api/v1/instance` returns `cliVersion` (the content of
  `katalog/current`, or `null`) and `installScript` (`<public URL>/install.sh`, or `null`).
  `fetchInstanceInfo()` in `cli.go` reads it anonymously with a 3-second timeout; `versionNote()`
  turns a difference into the line `… serves katalog v0.4.0. To update: curl -fsSL …/install.sh | sh`,
  printed by `katalog version --check` and at the end of `katalog setup` (`cmd_setup.go`).
- **The dev stack.** `development/dev downloads` computes the version on the host, cross-compiles the
  four binaries in the `tools` container (working directory `/app/backend`, repository mounted at
  `/app`), runs `sha256sum katalog-* > SHA256SUMS`, writes `current` through `current.tmp` + `mv`
  and keeps the three newest builds. `development/dev cli` builds an unstamped binary into
  `development/data/bin/katalog` (version `dev`). `development/data/` is gitignored as a whole.
- **CLI errors.** `cli.Error` carries a stable `Code` and an exit code: 0 success, 1 failed or
  refused, 2 usage, 3 login needed, 4 instance unreachable or failing (spec "Exit codes"). The codes
  are listed in the comment above `type Error` in `cli.go`.
- **CI scripts.** `backend/scripts/check.sh` (gofmt, `go vet ./...`, `go mod tidy -diff`) and
  `backend/scripts/test.sh` (`go test -race -count=1 ./...`); `development/dev check|test` run
  exactly these.

There is no production image and no release pipeline yet (one-step-setup Decision 15 sketches the
image stage only).

## Goals / Non-Goals

**Goals:**

- An installed CLI can update itself from its instance, and accepts a new binary only if a key it
  already contains vouches for it.
- A compromised instance, mirror or network path cannot make an installed CLI run code the Katalog
  project did not sign, and cannot push it back to an older signed release.
- The live signing private key never exists in the development environment, and dev and live trust
  never mix (owner requirement).
- No new dependency: `crypto/ed25519`, `crypto/sha256`, `encoding/json`, `embed` from the standard
  library.
- Key rotation and loss of a key have a written procedure.

**Non-Goals:**

- Automatic or background updates, or "a new version is available" banners on every command (the
  one-step-setup design rejected those, Decision 13; still true).
- Signature verification in `install.sh` (Decision 14 below says why; noted as later).
- Windows. There is no Windows build yet; replacing a running `.exe` needs a different dance
  (rename the running file away first). Deferred with the Windows installer.
- Online revocation, manifest expiry, or a full update framework such as TUF (Decisions 11, 12).
- The release pipeline itself. Decision 8 describes the signing step it will need.
- Reproducible builds, macOS notarisation, code signing of the binaries themselves.

## Worked example: Bob updates his CLI

Bob installed the CLI in November with the one-liner. His `~/.local/bin/katalog` is the official
build `v0.3.0`; it contains one trusted public key, `katalog-release-1`. In December the project
publishes `v0.4.0`, and the operator of `https://www.katalog.acmealias.org` drops it into the
downloads directory:

```
$KATALOG_DOWNLOADS_DIR/katalog/
  current                         v0.4.0
  v0.3.0/ …
  v0.4.0/
    katalog-linux-amd64           9 830 400 bytes
    katalog-linux-arm64           9 371 648 bytes
    katalog-darwin-amd64          9 953 280 bytes
    katalog-darwin-arm64          9 486 336 bytes
    SHA256SUMS
    manifest.json                 new: what this release consists of
    manifest.json.sig             new: who vouches for it
```

`manifest.json` (exact bytes as signed; whitespace is irrelevant because nobody re-serializes it):

```json
{
  "format": 1,
  "product": "katalog-cli",
  "version": "v0.4.0",
  "published": "2026-12-01T09:00:00Z",
  "files": [
    {"os": "linux",  "arch": "amd64", "name": "katalog-linux-amd64",  "size": 9830400, "sha256": "5f1c…e9a2"},
    {"os": "linux",  "arch": "arm64", "name": "katalog-linux-arm64",  "size": 9371648, "sha256": "a07b…41d0"},
    {"os": "darwin", "arch": "amd64", "name": "katalog-darwin-amd64", "size": 9953280, "sha256": "c3e8…0b7f"},
    {"os": "darwin", "arch": "arm64", "name": "katalog-darwin-arm64", "size": 9486336, "sha256": "19d4…aa63"}
  ]
}
```

`manifest.json.sig`:

```
katalog-release-1 9vQm1kq2…(88 base64 characters)…Lw==
```

Bob runs `katalog version --check` out of curiosity:

```
$ katalog version --check
katalog v0.3.0
https://www.katalog.acmealias.org serves katalog v0.4.0. To update: katalog update
```

and then:

```
$ katalog update
Checking https://www.katalog.acmealias.org ...
katalog v0.3.0 → v0.4.0, signed by katalog-release-1.
Downloading katalog-linux-amd64 (9.4 MB) ... size and SHA-256 match the signed manifest.
Updated /home/bob/.local/bin/katalog to v0.4.0.
```

Behind it, step by step (Decision 13 has the full list of checks):

1. The CLI resolves the instance as every command does (flag, `KATALOG_INSTANCE`, workspace file,
   last login) and reads `GET /api/v1/instance`: `"cliVersion":"v0.4.0"`. This answer is not signed;
   it only says *which* manifest to fetch.
2. `GET /downloads/katalog/v0.4.0/manifest.json` and `GET /downloads/katalog/v0.4.0/manifest.json.sig`.
3. For each line of the signature file: is `katalog-release-1` one of my embedded keys? Yes. Does
   `ed25519.Verify(key, manifestBytes, signature)` hold? Yes. Only now is `manifest.json` parsed.
4. Checks on the parsed manifest: `format` is 1, `product` is `katalog-cli`, `version` is a release
   version (this is an official build), and `v0.4.0` is newer than `v0.3.0`. There is an entry for
   `linux`/`amd64` named `katalog-linux-amd64`.
5. `GET /downloads/katalog/v0.4.0/katalog-linux-amd64`, written to
   `/home/bob/.local/bin/.katalog-update-3816291047` while hashing; reading stops after 9 830 401
   bytes at most. Size 9 830 400 and the SHA-256 equal the signed values.
6. `chmod 0755` (the mode of the file being replaced), `fsync`, run
   `.katalog-update-3816291047 version` and expect `katalog v0.4.0`, `rename` over
   `/home/bob/.local/bin/katalog`, `fsync` the directory. The old process keeps running from the old
   file until it exits; the next `katalog` command is v0.4.0.

**What an attacker who owns the server could have done instead**, and what happens:

| Attack | Result |
|---|---|
| Replace `katalog-linux-amd64` with a backdoored binary and fix up `SHA256SUMS` | Step 5: SHA-256 differs from the signed manifest → `download_mismatch`, nothing replaced |
| Also rewrite `manifest.json` with the new SHA-256 | Step 3: no signature verifies over the new bytes → `signature_invalid` |
| Sign the rewritten manifest with their own key `evil-1` | Step 3: `evil-1` is not an embedded key; the line is ignored; no line verifies → `signature_invalid` |
| Point `current` at the old `v0.2.0` (genuinely signed, with a known hole) | Step 4: `v0.2.0` is older than `v0.3.0` → `downgrade_refused` |
| Keep `current` at `v0.3.0` forever | Bob is told he is up to date. Not prevented (Decision 12) |
| Change `install.sh` to install the backdoor | Bob is not affected: he does not run `install.sh` again. A *new* user is (Decision 14) |

## Worked example: Alice works on the CLI locally

Alice runs the development stack. The first `development/dev downloads` (or `dev cli`) prints:

```
created dev signing key dev-3f9a1c2e in development/data/keys/ (private; never commit it)
built dev-20261201T140512-a1b2c3d (signed by dev-3f9a1c2e)
install  curl -fsSL https://www.katalog.acmealias.org/install.sh | sh
```

and has written:

```
development/data/keys/
  katalog-dev.key        0600  her private dev key (base64 Ed25519 seed); never leaves her machine
  katalog-dev.pub        0644  "dev-3f9a1c2e <base64 public key>"
development/data/downloads/katalog/dev-20261201T140512-a1b2c3d/
  katalog-*  SHA256SUMS  manifest.json  manifest.json.sig     sig line: "dev-3f9a1c2e …"
```

The four binaries were built with `-tags katalogdev` and
`-X gitlab.rand0m.me/share/katalog/backend/internal/cli.devKey=dev-3f9a1c2e:<base64>`. They trust
exactly one key, `dev-3f9a1c2e`, and none of the live keys, and they call themselves `katalog-dev`
(Decision 21). Alice installs one with the one-liner, which writes `~/.local/bin/katalog-dev` next
to her production `~/.local/bin/katalog`, changes some CLI code, runs `development/dev downloads`
again (→ `dev-20261201T153300-a1b2c3d-dirty`) and then `katalog-dev update`: it verifies with her
dev key and updates `~/.local/bin/katalog-dev`. Her production `katalog` and its logins are
untouched throughout.

What she cannot do, by construction:

- Her dev binary run against a production instance serving `v0.4.0`: the manifest is signed by
  `katalog-release-1`, which her dev binary does not trust → `signature_invalid`. (It would also be a
  version of the wrong kind, Decision 10.)
- An official `v0.4.0` binary run against her stack: signed by `dev-3f9a1c2e`, which no official
  binary trusts → `signature_invalid`.
- Bob's dev binary (his own key `dev-71b0e4d9`) against Alice's stack: different dev key →
  `signature_invalid`. Each developer's dev key is their own.
- Sign anything with a live key: there is no live private key on her machine, no file or variable
  `development/dev` reads for one, and no command in the repository that accepts one (Decisions 6–8).

## Decisions

### 1. The Katalog project signs releases; instances only host them (decided by the owner)

Who holds the private key decides what the signature means. With **(a) project signing**, the
signature says "the Katalog project built this binary"; every official CLI embeds the project's
public keys; an instance operator copies a signed release into `KATALOG_DOWNLOADS_DIR` and cannot
alter it without breaking the signature. The owner decided (a) on 2026-11-26.

**Rejected: (b) per-instance signing.** Each instance would hold its own private key, sign the builds
it serves, and the installer would write that instance's public key into the CLI's trusted list (or
the instance would build its own CLIs with its key embedded). Reasons against:

- **It protects against nothing that matters.** The key would live on (or next to) the server it is
  meant to protect against. An attacker who has taken over the instance has the key too and signs
  their backdoor. The signature would only repeat what TLS already says ("this came from the
  instance").
- **The first key would come from the server as well.** The installer that delivers the instance key
  is served by the instance, so the whole trust chain is still trust-on-first-use of that server.
- **One binary, many keys.** A learner with two instances (work and personal) would need per-instance
  trust lists, and a CLI from instance A could be "updated" by instance B to a build B signed.
- **Operators would run key management** (generation, backup, rotation) for no gain.

What (b) would offer is independence: a self-hosted instance could ship its own patched CLI. With
(a) such an operator builds and signs their own fork with their own keys compiled in; their learners
then trust that operator, which is the honest description of the situation.

### 2. Ed25519 from the standard library

Signatures are plain Ed25519 (RFC 8032): 32-byte public key, 64-byte signature, `ed25519.Sign` /
`ed25519.Verify` from `crypto/ed25519`. No options, no pre-hashing (the manifest is a few hundred
bytes; Ed25519 hashes internally with SHA-512).

**Rejected:**
- **RSA or ECDSA**: also in the standard library, but larger keys, more parameters to get wrong
  (padding, curves, nonce reuse for ECDSA), and no advantage here.
- **OpenPGP/GPG signatures**: Go's `golang.org/x/crypto/openpgp` is frozen and deprecated; GPG
  key handling (keyrings, subkeys, expiry inside keys) is far more than we need.
- **Sigstore/cosign** (keyless signing with short-lived certificates tied to a CI identity and a
  public transparency log): strong and auditable, but a large dependency tree and the CLI would need
  to reach the public Sigstore infrastructure, which a self-hosted instance in a closed network
  cannot. A candidate for the release pipeline later, alongside these signatures.
- **TUF** (The Update Framework, `go-tuf`): the thorough answer to update security, with separate
  root/targets/snapshot/timestamp roles, signed expiry and threshold signatures; it addresses the
  freeze attack this design accepts (Decision 12). Too much machinery for one binary and one
  maintainer today; the manifest here is deliberately a small step towards it, not away.

### 3. The signed object is a release manifest, signed as exact bytes

`manifest.json` lives in each version directory. Fields (format 1):

| Field | Example | Meaning |
|---|---|---|
| `format` | `1` | Manifest format; the CLI rejects any other value (`manifest_invalid`) |
| `product` | `"katalog-cli"` | What this is a release of. Keeps a signature over some other future JSON document from ever being taken as a CLI release |
| `version` | `"v0.4.0"` | Must match the version pattern of the downloads store and be of the build's kind (Decision 10) |
| `published` | `"2026-12-01T09:00:00Z"` | RFC 3339 UTC; informational (shown in `--json`), not used for ordering or expiry |
| `files[]` | `{"os","arch","name","size","sha256"}` | One entry per platform; `name` is `katalog-<os>-<arch>`, `size` in bytes, `sha256` lowercase hex |

**Sign the exact bytes, never re-serialize.** The signer signs the bytes of the file as written; the
CLI verifies those bytes as downloaded and only afterwards calls `json.Unmarshal`. Nobody ever
encodes the manifest again for checking, so there are no questions about key order, whitespace or
number formatting (the classic trap of "canonical JSON"). Unknown fields are ignored on parse, so a
format-1 reader can read a later manifest that only adds fields; a breaking change bumps `format`.

The CLI caps the manifest at 64 KiB and the signature file at 4 KiB before verifying, so a hostile
server cannot make it read without end.

**Why a manifest and not a signature per binary.** One signature covers the version and all four
platforms, binds the version string to the bytes (so "v0.4.0" cannot be paired with the v0.3.0
binary), and gives one place for later fields. `SHA256SUMS` stays as it is for `install.sh` and
humans.

**Rejected:**
- **Signing `SHA256SUMS`** (the classic Linux-distribution approach): it carries no product and no
  version inside the signed bytes, so a signed `SHA256SUMS` of v0.2.0 placed in the v0.4.0 directory
  would verify. Adding those lines would make it a manifest in a worse format.
- **Signing each binary separately** (`katalog-linux-amd64.sig`): the version is then not signed
  at all; anti-rollback would have to trust the directory name.
- **A `minimumVersion` field** ("CLIs older than this must update", or "can only update from"): no
  use for it yet; adding a field later is compatible.
- **An `expires` field**: Decision 12.

### 4. The signature file: one line per signature, `<key id> <base64>`

`manifest.json.sig` is UTF-8 text, one signature per line:

```
katalog-release-2 Hq3m…==
katalog-release-1 9vQm…==
```

`<key id>` matches `^[a-z0-9][a-z0-9-]{0,62}$`; the signature is standard base64 of the 64 raw
bytes. Blank lines and lines starting with `#` are ignored. The CLI looks up each line's key id in
its embedded list; lines with unknown ids, malformed lines and lines whose signature does not
verify are skipped; the manifest is accepted when **at least one** line verifies with a trusted key.
The key id only selects which key to try; the verification itself is what counts, so a lying id
gains nothing.

Several lines exist for rotation: a release can be signed by both the old and the new key so that
CLIs trusting either accept it (Decision 9).

**Rejected: the minisign format** (`untrusted comment:` line, base64 of algorithm tag + 8-byte key
id + signature, a signed "trusted comment" line). Being able to check releases with the `minisign`
tool would be pleasant, but minisign's default mode pre-hashes with BLAKE2b (`golang.org/x/crypto/blake2b`,
a dependency for the CLI), its legacy mode is being phased out, and it allows one signature per file,
so rotation would need two files. `openssl pkeyutl -verify -rawin` checks our format just as well
(Decision 8).

### 5. Trusted keys: committed live public keys, embedded

The live public keys are committed as `backend/internal/cli/trustedkeys/live/<key id>.pub`, e.g.
`backend/internal/cli/trustedkeys/live/katalog-release-1.pub`:

```
# Katalog release key 1, created 2026-12-01 by the owner, offline.
v2Xq8sC1v0m1bQ7p8JxJYb0B1c8kR3m5T0kq9Wn1d4E=
```

(Exactly: `#` comment lines, then one line of standard base64 that decodes to the 32 raw key bytes;
not the PEM/DER form `MCowBQYDK2VwAyEA…` that `openssl` prints, which wraps the same 32 bytes in a
12-byte header. The file name without `.pub` is the key id; the id must not start with `dev-`.) A `README.md` in the same
directory says what the files are, that only public keys belong there, and links to the rotation
procedure in `docs/development.md`.

`backend/internal/cli/keys_live.go` (`//go:build !katalogdev`) embeds the directory with
`//go:embed trustedkeys/live` and parses every `*.pub` file into the trusted list at start-up; a
malformed file panics at start (a broken build must not ship). `README.md` is embedded but ignored.

**Until the owner has generated the first live key**, the directory holds only `README.md`, an
official build trusts no key, and `katalog update` fails with `signature_invalid` and the message
"this build trusts no release keys; reinstall with curl -fsSL …/install.sh | sh". Generating it is an
owner task outside the development environment (Decision 8; tasks.md group 0).

**Rejected:**
- **Keys as Go constants in a `.go` file**: works, but a `.pub` file per key makes adding and
  removing a key a file add/delete that is obvious in review, and the same files serve the release
  pipeline's "is this key one we trust?" check.
- **Fetching the key list from the instance or a project URL**: then whoever serves the list decides
  what is trusted, which is the problem we are solving.

### 6. Dev and live never mix (owner requirement)

The owner: "I don't want the live keys in my dev env." This becomes two rules, one per side.

**Signing side: the live private key never exists in the development environment.** It is not in the
repository, not in `development/.env` or `development/traefik.env`, not in any file `development/dev`
reads, not in any dev container, and nothing in the repository can sign with it or asks for it:

- `development/dev` signs only through `katalog-dist devsign`, which reads its key from one fixed
  place, `development/data/keys/katalog-dev.key` (resolved from the module root, i.e.
  `/app/development/data/keys/` in the `tools` container). It takes no key path flag and reads no
  key from the environment.
- `katalog-dist` refuses to use a dev key whose public half equals any committed live key, and
  `devkey` refuses to create a key whose id does not start with `dev-`. (Paranoia against a
  copied-in live key; costs a few lines.)
- Official signing is not code in this repository at all: the release pipeline runs `openssl pkeyutl`
  with the key from its secret store (Decision 8).

**Trust side: each build trusts exactly one key set.**

| Build | How it is built | Trusted keys |
|---|---|---|
| Official ("live") | no build tag; version from the release tag | the committed `trustedkeys/live/*.pub`, nothing else |
| Dev | `-tags katalogdev`, `-X …/internal/cli.devKey=<id>:<base64>` | only the injected dev key, nothing else |

Implementation:

```
backend/internal/cli/keys.go        trusted []release.PublicKey, set by one of the two files below
backend/internal/cli/keys_live.go   //go:build !katalogdev   go:embed trustedkeys/live, parse *.pub
backend/internal/cli/keys_dev.go    //go:build katalogdev    var devKey string; parse "<id>:<base64>"
```

`devKey` is declared **only** in the `katalogdev` file. In an official build the symbol does not
exist; the Go linker silently ignores `-X` for a symbol that does not exist, so even a release
pipeline that mistakenly passed the dev key flag could not make an official binary trust it. In a dev
build the embed directive does not exist, so the live keys are not compiled in at all. A dev build
whose `devKey` is empty (plain `go build -tags katalogdev`) trusts nothing.

**Checks that fail when a side leaks** (Decision 17 for the exact commands):

- `check.sh` builds an official `katalog` binary, passing a dev key via `-X` on purpose, and fails if
  `go tool nm` lists a `cli.devKey` symbol in it.
- A test in the default (official) build asserts that the trusted list is exactly the parsed
  `trustedkeys/live/*.pub` and that no id starts with `dev-`.
- A test in the `katalogdev` build (run by `test.sh` with `-tags katalogdev`) asserts that the
  trusted list contains no key from `trustedkeys/live/*.pub` (read from disk by the test) and that
  every id starts with `dev-`.

**Consequence, stated plainly:** a dev binary never accepts an official release, and an official
binary never accepts a dev build. To go from a dev binary to an official one (or back), run
`install.sh` of the instance that serves the other kind. `katalog update`'s hint says so.

**Rejected:**
- **One shared dev key pair committed to the repository** (convenient: every developer's builds trust
  each other): a private key in a public repository is a key everybody has. If any official build
  ever trusted it (a mistake in the tag logic), anyone could sign "updates". With per-developer keys
  a leak is limited to one person's dev binaries.
- **Trusting both key sets everywhere** (official builds also trust the dev key, or dev builds also
  trust live keys): the first means any developer machine can mint updates for every learner; the
  second is harmless in itself but makes "which keys does this binary trust?" depend on context, and
  the owner wants no live material in dev at all, public keys included in the dev trust list.
- **Selecting the key set by ldflags alone** (no build tag; `devKey` always declared, honoured when
  the stamped version starts with `dev-`): one mistaken flag in a release build would make an official
  binary trust a dev key. With the build tag the variable simply is not there.
- **Selecting by `GOFLAGS` or an environment variable at run time**: anything the runtime environment
  can change, an attacker with a shell on the learner's machine can change; the key set must be fixed
  at build time.

### 7. Dev signing: `katalog-dist` and `development/dev`

`backend/cmd/katalog-dist` is a small development tool (not shipped to learners, not built into any
image), run in the `tools` container from `/app/backend`:

| Command | Does |
|---|---|
| `katalog-dist devkey` | If `../development/data/keys/katalog-dev.key` is missing: generate an Ed25519 key pair with `crypto/rand`, write the seed (base64, mode `0600`) and `katalog-dev.pub` (`<id> <base64 public key>`, `0644`); the id is `dev-` + the first 8 hex digits of SHA-256 of the public key, e.g. `dev-3f9a1c2e`. Print `<id>:<base64 public key>` on stdout (the value for `-X …cli.devKey=`) |
| `katalog-dist manifest <version dir>` | Read the four binaries in `<version dir>`, write `manifest.json` (format 1, product `katalog-cli`, version = directory name, `published` = now UTC) through a temporary file and rename. Uses no key |
| `katalog-dist devsign <version dir>` | Sign the bytes of `<version dir>/manifest.json` with the dev key (failing if there is none: run `devkey`), write `manifest.json.sig` with one line `<dev id> <base64>`, through a temporary file and rename |

`development/dev downloads` becomes: compute the version (unchanged) → `devkey` (creates on first
use, prints the ldflags value) → build the four binaries with `-tags katalogdev` and
`-ldflags "-s -w -X …cli.version=$v -X …cli.devKey=$key"` → `sha256sum` (unchanged) → `manifest` →
`devsign` → switch `current` (unchanged) → prune (unchanged). `development/dev cli` builds with the
same tag and key (version stays unstamped `dev`) into `development/data/bin/katalog-dev` (it was
`…/bin/katalog`; Decision 21), so the quick-build binary can `katalog-dev update` from the local
stack too.

Losing `development/data/keys/` (e.g. `rm -rf development/data`) just creates a new dev key on the next
run; already installed dev binaries then reject newer dev builds (`signature_invalid`, hint: reinstall
with `install.sh`). That is the correct behaviour and costs one curl line.

**Rejected:** generating the dev key with `openssl` in `development/dev` on the host: the host may not
have OpenSSL 3 (`-rawin` is needed for Ed25519 signing), and the Go tool is testable and shares the
manifest code with the CLI (`backend/internal/release`).

### 8. Official signing (brief; no pipeline exists yet)

The live private key is created once by the owner, **outside the development environment** (an
offline machine or the CI secret store's own tooling), never on a machine that runs
`development/dev`:

```sh
openssl genpkey -algorithm ed25519 -out katalog-release-1.pem          # private; goes to the secret store / offline storage
openssl pkey -in katalog-release-1.pem -pubout -outform DER | tail -c 32 | base64
# → v2Xq8sC1…=   committed as backend/internal/cli/trustedkeys/live/katalog-release-1.pub
```

(The DER encoding of an Ed25519 public key is a fixed 12-byte header plus the 32 raw key bytes, hence
`tail -c 32`.)

A release pipeline then, per tag `vX.Y.Z`: builds the four binaries without the `katalogdev` tag and
with `-X …cli.version=vX.Y.Z`; writes `SHA256SUMS`; runs `katalog-dist manifest` (keyless); signs

```sh
openssl pkeyutl -sign -rawin -inkey "$KATALOG_RELEASE_KEY_FILE" -in manifest.json | base64 -w0
```

and writes `katalog-release-1 <that>` into `manifest.json.sig`; checks, with `openssl pkeyutl -verify
-rawin` against the committed `.pub`, that the key used is one of `trustedkeys/live/`; and publishes the
directory (image stage of one-step-setup Decision 15, or an archive operators unpack into
`KATALOG_DOWNLOADS_DIR`). The private key is a protected CI secret available only to tag pipelines
on the protected default branch, or the signing step is done by hand offline and only the `.sig`
uploaded. Which of the two is decided with the pipeline, not here.

### 9. Key rotation

Rotation is an ordinary release, done in two steps so no installed CLI is stranded:

| Release | Embeds (trusts) | Signed by |
|---|---|---|
| v0.6.0 (today) | `katalog-release-1` | `-1` |
| v0.7.0 (introduce) | `-1`, `-2` | `-1` and `-2` (two lines) |
| v0.7.x … v0.9.x (overlap) | `-1`, `-2` | `-1` and `-2` |
| v1.0.0 (retire) | `-2` | `-2` (and `-1` once more, so v0.6.x CLIs can still jump straight here) |
| v1.1.0 | `-2` | `-2` |

- A CLI at v0.6.0 trusts only `-1`; every release up to v1.0.0 carries a `-1` line, so it updates
  directly. From v1.1.0 on it gets `signature_invalid` and the hint to reinstall with `install.sh`.
- The overlap should cover the time most installed CLIs take to update; with explicit `katalog update`
  that is unknown, so keep `-1` signatures for a generous period (say six months) unless `-1` is
  compromised.
- Procedure in `docs/development.md` ("Release keys"): generate `-2` offline (Decision 8), commit
  `-2.pub`, add the second signing line to the pipeline; later delete `-1.pub`, then drop the `-1`
  signing line.

### 10. Version order and anti-rollback

`backend/internal/release/version.go` defines one order, used by `update` and `version --check`:

- **Release versions** `v<major>.<minor>.<patch>[-<pre-release>]` (no build metadata) are ordered as
  Semantic Versioning 2.0 says: `v0.4.0` > `v0.3.10` > `v0.3.9`; `v0.4.0` > `v0.4.0-rc.2` >
  `v0.4.0-rc.1`. About 40 lines of code; **rejected:** adding `golang.org/x/mod/semver` for it (a new
  module for one function, and it also accepts `v1` and `v1.2` short forms we do not want).
- **Dev versions** `dev-<yyyymmddTHHMMSS>-<commit>[-dirty]` are ordered by their timestamp:
  `dev-20261201T153300-a1b2c3d-dirty` > `dev-20261201T140512-a1b2c3d`. Equal timestamps are equal.
- **Kinds do not mix.** An official build accepts only release versions as targets; a dev build only
  dev versions. A target of the other kind is `manifest_invalid` (it could not have verified anyway
  under Decision 6; this is the second fence).
- **The running version may be unparseable** (`dev` from an unstamped `dev cli` build, or a module
  pseudo-version like `v0.0.0-20261201…-abcdef` from `go install …@main`): it ranks below every
  version of its build's kind, so any signed target is an update.

`update` installs only a target **strictly newer** than the running version. Equal: "already up to
date", exit 0. Older: `downgrade_refused`, exit 1, naming both versions.

**There is no `--force` or `--allow-downgrade`.** A flag that disables the one check protecting
against a malicious server would be the first thing a social-engineering attack asks for ("run
`katalog update --force` to fix the error"). Someone who really wants an older version runs
`install.sh` of an instance serving it, which is an explicit act of trusting that instance.

**Rejected: ordering by `published`.** A patch to an old line (`v0.3.11` published after `v0.4.0`)
would then count as newer than `v0.4.0`.

### 11. Revocation: by the next release only

If a live private key is stolen, the response is a rotation release that drops it (v1.0.0 in the
table above, released at once, signed with both keys so that all CLIs accept it) plus a notice.

What an attacker holding a stolen key `katalog-release-1` **can** do: sign a manifest for any
version, e.g. `v99.0.0`, that every CLI still trusting `-1` accepts, *provided* they can get it in
front of the CLI: by controlling an instance the learner uses, or by breaking TLS between them. They
cannot reach a CLI any other way: the CLI only ever fetches from its own instance, and only when the
learner runs `katalog update`.

What they **cannot** do: affect CLIs that have already updated to a release without `-1`; affect dev
binaries; sign as `-2`. And after a learner installed their `v99.0.0`, no later legitimate release
counts as newer for that learner; the backdoored binary owns that machine anyway, and the remedy is
reinstalling with `install.sh` (the notice says so).

**Rejected for now: online revocation** (the CLI fetches a signed list of revoked keys before every
update). It needs a channel independent of the instance, i.e. a project-run URL every CLI can reach,
which self-hosted instances in closed networks cannot, and the list itself needs signing and a
freshness guarantee, which is the TUF timestamp role again (Decision 2). Reconsider if the project
ever runs a central release server.

### 12. No manifest expiry (freeze attacks accepted)

A *freeze attack* is a server that keeps offering an old version so the learner never learns about a
fix. TUF prevents it with signed metadata that expires (the client refuses stale metadata). This
change accepts the risk:

- The instance is the update channel by design, and an instance that wants to keep learners from
  updating can also just answer 503. Expiry would turn a silent freeze into a visible error, nothing
  more.
- Expiry forces the project to re-sign every release periodically, and makes a self-hosted instance
  that stops copying releases (closed network, lazy operator) break `update` outright after the
  expiry date, including for downgrades the learner would never get anyway.
- Dev builds would need the same machinery for no benefit.

`published` is in the manifest so that a future change can add a maximum age without a format bump.

### 13. `katalog update` and `katalog update --check`

`katalog update [--check] [--json] [--instance <url>]`. No login needed (all requests are anonymous).
Steps, each failing with its code before anything is written:

1. **Platform**: `runtime.GOOS`/`GOARCH` must be one of the four (`linux`, `darwin` × `amd64`,
   `arm64`); otherwise `update_unsupported` (exit 1). Windows lands here.
2. **Instance**: resolved as for every command; none → `no_instance` (exit 2).
3. **What it serves**: `fetchInstanceInfo` (existing; transport errors and 5xx → `unreachable`,
   exit 4). `cliVersion` null → `no_cli_build` (exit 1, "… serves no CLI builds"). `cliVersion` equal
   to the running version → "katalog v0.4.0 is up to date (https://…)", exit 0, no further request.
4. **Manifest and signature**: `GET /downloads/katalog/<cliVersion>/manifest.json` and `.sig`. A 404
   on either → `release_unsigned` (exit 1, "… publishes no signed manifest for v0.4.0"; hint:
   `install.sh`). Over the size caps (64 KiB / 4 KiB) → `manifest_invalid`.
5. **Signature** (Decision 4): no line verifies with a trusted key → `signature_invalid` (exit 1).
   The message names the key ids found in the file and the ones this build trusts, e.g.
   "manifest for v0.4.0 is signed by katalog-release-1; this build trusts dev-3f9a1c2e".
6. **Content**: `format` 1, `product` `katalog-cli`, `version` valid and equal to `cliVersion` (the
   unsigned pointer and the signed content must agree), of the build's kind, an entry for this
   platform with `name` `katalog-<os>-<arch>`, `size` > 0, `sha256` 64 hex → else `manifest_invalid`.
7. **Order** (Decision 10): not newer → `downgrade_refused` (exit 1).
8. With `--check`, stop here and report (exit 0).
9. **Target path**: `os.Executable()` then `filepath.EvalSymlinks` (a `katalog` that is a symlink, as
   Homebrew-style installs make it, is updated at the file it points to). Failure → `update_unsupported`.
10. **Download** `GET /downloads/katalog/<v>/<name>` into `os.CreateTemp(dir, ".katalog-update-*")` in
    the target's directory, hashing as it writes, reading at most `size`+1 bytes. Creating the temp file
    fails with a permission or read-only error → `not_writable` (exit 1, Decision 15).
    Size or SHA-256 differ → `download_mismatch` (exit 1). Transport errors → `unreachable` (exit 4).
11. **Replace** (Decision 15).

Error codes added to the list in `cli.go`: `no_cli_build`, `release_unsigned`, `signature_invalid`,
`manifest_invalid`, `downgrade_refused`, `download_mismatch`, `not_writable`, `update_unsupported`
(all exit 1). Every failure leaves the installed binary untouched and removes the temp file.

Human output: progress lines on stderr ("Checking …", "Downloading …"), the result line on stdout
("Updated /home/bob/.local/bin/katalog to v0.4.0."). `--check` prints on stdout:

```
katalog v0.3.0
https://www.katalog.acmealias.org serves v0.4.0, signed by katalog-release-1. Run: katalog update
```

`--json` (one value on stdout, as every command):

```json
{"version":"v0.3.0","instance":"https://www.katalog.acmealias.org","available":"v0.4.0","keyId":"katalog-release-1","published":"2026-12-01T09:00:00Z","updated":false}
```

`updated` is `true` after a successful update (then also `"path":"/home/bob/.local/bin/katalog"`);
`available` is `null` when up to date.

**`--check` exits 0** whether or not an update is available: it is a report; scripts read `available`
from `--json`. **Rejected:** a distinct exit code for "update available" (the exit-code table means
failure kinds; overloading 1 would make a healthy check look like an error).

**Never automatic.** Nothing else ever downloads or replaces the binary. Agents in a workspace run
CLI commands unattended; a binary that changed under them mid-task would be a surprise, and an update
is a trust decision the learner makes.

### 14. `install.sh` stays as it is: trust on first use

The installer still verifies only TLS and the checksums the api writes into it. It does **not** check
the signature:

- On a first install there is no key yet on the machine; the key list would come from the same
  server as the script, so checking it adds nothing against a compromised server.
- A POSIX shell has no dependable Ed25519 tool: `openssl pkeyutl -rawin` needs OpenSSL ≥ 3.0 (macOS
  ships LibreSSL, which lacks it), `minisign`/`signify` are rarely installed, `ssh-keygen -Y verify`
  uses a different signature format. A check that silently runs only on some machines would be
  confusing.

So the model is **trust on first use**: the first install (and every deliberate re-run of
`install.sh`) trusts the instance completely, as one-step-setup Decision 14 says; from then on
`katalog update` trusts only the keys inside the binary. The page's "read it first" path stays the
way to inspect the script.

**Noted as later**: an install script that verifies the manifest signature when `openssl` 3 is
present, with the live public keys written into the script by the api. Useful only together with
publishing the key fingerprints somewhere independent of instances (project website, repository
README), so a careful user can compare. Not in this change.

### 15. Replacing the binary

On Linux and macOS a running executable can be replaced by `rename(2)`: the running process keeps the
old file's inode open; the directory entry now points to the new file. Steps after the download:

1. `chmod` the temp file to the permission bits of the file being replaced (`0755` from the installer);
   when running as root, `chown` it to the old file's owner and group (best effort), so
   `sudo katalog update` does not leave a root-owned binary in a user's directory.
2. `fsync` and close the temp file.
3. **Smoke run**: execute `<temp file> version` with a 10-second timeout and an empty environment
   except `PATH`; its output must be `katalog <target version>`. This catches a binary that cannot run
   here (wrong architecture through a manifest mistake, a `noexec` mount) before it replaces a
   working one. Failure → `download_mismatch` with the output.
4. `os.Rename(temp, target)`; `fsync` the directory (so the rename survives a power loss).

The temp file always lives in the target's directory because `rename` is only atomic within one file
system; a temp file in `/tmp` would fail with `EXDEV` or force a non-atomic copy.

**Not writable.** If the temp file cannot be created (`EACCES`, `EPERM`, `EROFS`), the CLI fails with
`not_writable`:

```
katalog: cannot write to /usr/local/bin (where katalog is installed)
hint: run sudo katalog update --instance https://www.katalog.acmealias.org, or reinstall into your home directory: curl -fsSL https://www.katalog.acmealias.org/install.sh | sh
```

(`--instance` because `sudo` resets the environment and root has no stored login to resolve the
instance from.)

**Windows** (deferred): a running `.exe` cannot be overwritten or renamed over; the usual way is to
rename the running file to `katalog.old.exe` first. Comes with the Windows build.

**Rejected:** writing the new binary next to the old one as `katalog.new` and asking the user to move
it (no reason, `rename` is safe); replacing via `install.sh` from inside the CLI (would drop the
signature check, the point of this change).

### 16. `version --check` and `setup` point to `katalog update`

`versionNote()` in `cli.go` changes its text and uses the version order:

- Instance serves a newer version (same kind): `https://… serves katalog v0.4.0. To update: katalog update`.
- Instance serves an older version: `https://… serves katalog v0.3.0, older than this one.`
- Different kinds (a dev binary against a production instance, or the reverse):
  `https://… serves katalog v0.4.0, a different kind of build; reinstall with: curl -fsSL https://…/install.sh | sh`.

`version --check` does not fetch the manifest (no signature check): it stays one cheap request.
`update --check` is the verified version of the question. `katalog setup` prints the same note at
the end, as it does today. The `--json` output of `version --check` is unchanged.

### 17. Server side and CI scripts

- **`backend/internal/downloads/handler.go`**: `{file}` may also be `manifest.json`
  (`application/json`) and `manifest.json.sig` (`text/plain; charset=utf-8`), with the same immutable
  caching, 404 when absent. The api never parses or verifies them.
- **`store.go` unchanged**: a build without a manifest is still current, so `install.sh` keeps working
  on a stack built before this change; only `update` then reports `release_unsigned`. **Rejected:**
  requiring the manifest for "current": every existing dev stack would answer `/install.sh` with 503
  until rebuilt, for no gain in safety (the api is not the trust root).
- **`GET /api/v1/instance` unchanged**: `cliVersion` is the pointer `update` follows.
  **Rejected:** a moving URL `/downloads/katalog/current/manifest.json` or a manifest endpoint under
  `/api/v1`: one-step-setup rejected moving download URLs (uncacheable, racy with rebuilds), and the
  versioned URL is immutable and cacheable.
- **`backend/scripts/check.sh`** adds, after `go vet ./...`:

  ```sh
  go vet -tags katalogdev ./...
  # An official build must not contain the dev-key variable, even when the flag is passed.
  tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
  go build -o "$tmp/katalog" -ldflags "-X gitlab.rand0m.me/share/katalog/backend/internal/cli.devKey=dev-00000000:AAAA" ./cmd/katalog
  if go tool nm "$tmp/katalog" | grep -q 'internal/cli\.devKey'; then
  	echo "official katalog build contains cli.devKey"; exit 1
  fi
  ```
- **`backend/scripts/test.sh`** runs, after the existing line (which becomes a plain command instead
  of `exec`), `go test -race -count=1 -tags katalogdev ./internal/cli/... ./internal/release/... ./cmd/katalog-dist/...`.

### 18. Testing

- `backend/internal/release`: version order table (release, pre-release, dev, unparseable, kinds);
  signature lines (valid, unknown id, malformed base64, wrong length, comment lines, two lines one
  valid); manifest parse after verify (format 2, wrong product, missing platform, bad sha).
- `backend/internal/cli` with a fake instance (`httptest.Server`, as `fakeapi_test.go`) and test keys
  generated in the test (the `trusted` list is a package variable the test replaces): every scenario
  of the delta: update to newer; up to date; downgrade refused; unsigned; signature by an untrusted
  key; manifest rewritten after signing; binary swapped (`download_mismatch`); `cliVersion` and
  manifest version disagree; not writable (read-only temp directory; skipped as root); `--check`
  makes no binary request; `--json` shapes. The replacement target is a file in `t.TempDir()`
  (the target path is injectable, `os.Executable()` only in the real `Env`); the smoke run executes a
  tiny test binary built once by `TestMain` (`go build` of a helper printing `katalog <version>`), so
  no real CLI is cross-built in tests.
- Key separation tests (Decision 6), one file per build tag.
- `backend/cmd/katalog-dist`: `devkey` creates once and is stable; `manifest` + `devsign` output
  verifies with `release.Verify`; `devsign` refuses a key equal to a live key (test injects a fake
  live set).
- On the stack (tasks.md group 6): `dev downloads`, install with the one-liner, `dev downloads` again,
  `katalog update` succeeds; tamper a binary in the downloads dir → `download_mismatch`.

### 19. Code layout

```
backend/internal/release/
  manifest.go          Manifest, File, Parse(bytes) after verification, Build(dir, version) for katalog-dist
  signature.go         PublicKey{ID, Key}, ParsePublicKeyFile, ParseSigLines, Verify(manifest, sig, keys) (keyID, error), Sign (dev tool only)
  version.go           Kind (release|dev|unknown), Compare
  *_test.go
backend/internal/cli/
  trustedkeys/live/README.md      (later: katalog-release-1.pub, committed by the owner)
  keys.go              var trusted []release.PublicKey; trustedIDs()
  keys_live.go         //go:build !katalogdev  — embed + parse; progName "katalog"
  keys_dev.go          //go:build katalogdev   — var devKey; parse; progName "katalog-dev" (Decision 21)
  keys_live_test.go    //go:build !katalogdev
  keys_dev_test.go     //go:build katalogdev
  cmd_update.go        katalog update [--check]; replaceBinary
  update_test.go
  cli.go               error code list, versionNote
  cmd_setup.go         (only through versionNote)
backend/internal/downloads/handler.go, handler_test.go      two more file names; Name for the scripts
backend/internal/downloads/install.sh.tmpl, uninstall.sh.tmpl   client name katalog / katalog-dev (Decision 21)
backend/cmd/katalog-dist/main.go, main_test.go              devkey, manifest, devsign
backend/scripts/check.sh, test.sh
development/dev                                             downloads, cli
backend/internal/workspaces/core/files/AGENTS.md.tmpl        one line on katalog update (Decision 20)
backend/internal/workspaces/core/skills/katalog-update/SKILL.md.tmpl   CLI part (Decision 20)
docs/development.md                                         dev key, signing, release keys and rotation
```

### 20. The workspace guidance names `katalog update` (after `workspace-guides`)

The change `workspace-guides` (archived before this one) adds a core workspace skill
`katalog-update` (`backend/internal/workspaces/core/skills/katalog-update/SKILL.md.tmpl`, rendered to
e.g. `.claude/skills/katalog-update/SKILL.md`) that keeps the workspace current and checks the CLI.
Its CLI step is written to be true without this change: run `katalog version --check` and offer the
command it prints after "To update:" (today the `curl … | sh` line; after Decision 16 `katalog
update`), running it only on the learner's explicit yes.

What that generic step cannot say is how to treat a *refused* update, and that is the one thing an
agent must get right. An agent that sees

```
katalog: signature_invalid: manifest for v0.4.0 is signed by evil-1; this build trusts katalog-release-1
hint: reinstall with the instance's install script: curl -fsSL https://www.katalog.acmealias.org/install.sh | sh
```

and "helpfully" runs the hint has just installed the binary the signature check refused, which
defeats this change. So this change edits the skill's CLI part to:

```markdown
## CLI

5. `katalog update --check`. If it reports a newer version, tell the user both versions and the key
   that signed it, and on their explicit yes run `katalog update`.
6. If `katalog update` (or `--check`) fails, stop and show the user the message. Never work around
   it: `signature_invalid`, `release_unsigned`, `manifest_invalid`, `download_mismatch` and
   `downgrade_refused` mean the new version could not be verified; do not run the install script or
   download a binary yourself. `not_writable`: show the user the `sudo katalog update --instance …`
   hint and let them run it. `no_cli_build` or `update_unsupported`: nothing to update here.
7. If the CLI does not know `update` (a usage error, exit code 2), it predates self-update: run
   `katalog version --check` and offer the command it prints, on the user's yes.
```

and `AGENTS.md.tmpl`, under "Tools", after the install block: `Update it with katalog update (skill
katalog-update); never reinstall to get around a refused update.` Both are core templates, so every
workspace reports `outdated` once more after this change is deployed (see `workspace-guides`
design.md Decision 8; nothing regenerates by itself).

Claude Code workspaces allow `Bash(katalog:*)` without asking (`.claude/settings.json` of the shipped
`katalog/claude-code` agent), so `katalog update` would not prompt; the explicit-yes step in the
skill is the only gate, as Decision 13 ("Never automatic") intends.

**Archive order.** `workspace-guides` first, then this change: `specs/workspaces/spec.md` here
MODIFIES "Core template set" starting from `workspace-guides`' text and adds only the
`katalog update` parts (the `AGENTS.md` clause "update it with `katalog update`", the last sentence on
refused updates, and the scenario "CLI update guidance"). Archived the other way round,
`workspace-guides` would overwrite these additions. `kata-export` still archives after this change
(it starts from this change's "Command-line client"); `workspace-guides` does not modify that
requirement, so it does not interfere.

**Rejected:**
- *Leaving the skill generic* (follow whatever `version --check` prints): correct for the happy path,
  silent on refusals, which is where an unguided agent does the wrong thing.
- *Having `workspace-guides` describe `katalog update` conditionally*: that change would then specify a
  command that does not exist in its own world.
- *Making the hint of `signature_invalid` less inviting* instead: the install script is the correct
  advice for a *human* who has decided to trust the instance again (Decision 14); the skill is where
  agent behaviour is set.

### 21. Dev builds are a separate client, `katalog-dev` (owner decision)

**Where this comes from.** The shaping proposal `guided-onboarding` (§ 10.3, open question 9) found
that the local stack and production fight over one file: both instances' installers write
`~/.local/bin/katalog`, and both binaries keep their logins in one *configuration directory*
(`~/.config/katalog/` on Linux, `~/Library/Application Support/katalog/` on macOS; the folder that
holds `credentials.json`, see `configDir()` in `backend/internal/cli/credentials.go`). The owner
decided on 2026-11-29 to fold the fix into this change, because this change introduces the
`katalogdev` build tag it hangs on.

**The problem, as a two-instance walkthrough.** Ruben works on Katalog and also uses it:

1. He installs from production: `curl -fsSL https://www.ktlg.dev/install.sh | sh` →
   `~/.local/bin/katalog` is the official `v0.4.0`, trusting `katalog-release-1`.
2. He starts the dev stack and runs its one-liner: `curl -fsSL
   https://www.katalog.acmealias.org/install.sh | sh`. Today that **overwrites**
   `~/.local/bin/katalog` with `dev-20261201T140512-a1b2c3d`.
3. He runs `katalog login --instance https://www.katalog.acmealias.org`. `credentials.json` now
   names the dev stack as *current* (the instance used when neither `--instance`,
   `KATALOG_INSTANCE` nor a workspace file says otherwise), so a plain `katalog whoami` in his home
   directory now answers for the dev stack.
4. With this change's key split it gets worse: the dev binary trusts only his dev key, so
   `katalog update` against production fails with `signature_invalid` (Decision 6), and to get back
   he must rerun production's `install.sh`, which in turn breaks updates from the stack.

**The decision.** The build tag that selects the key set also selects the *program name*, one
constant `progName` declared next to the keys in `keys_live.go` / `keys_dev.go`:

| | Official build (no tag) | Dev build (`-tags katalogdev`) |
|---|---|---|
| installed as | `~/.local/bin/katalog` | `~/.local/bin/katalog-dev` |
| `version` prints | `katalog v0.4.0` | `katalog-dev dev-20261201T140512-a1b2c3d` |
| configuration directory | `~/.config/katalog/` | `~/.config/katalog-dev/` |
| git credential helper written by `setup-git`/`setup` and into clones | `!katalog git-credential` | `!katalog-dev git-credential` |
| usage text | `usage: katalog <command> …` | `usage: katalog-dev <command> …` |
| trusted keys | `trustedkeys/live/*.pub` | the injected dev key |
| smoke run of `update` expects | `katalog v0.5.0` | `katalog-dev dev-…` |

After step 2 Ruben has both binaries, each with its own logins:

```
$ katalog whoami                    → ruben on https://www.ktlg.dev
$ katalog-dev whoami                → ruben on https://www.katalog.acmealias.org
$ git config --global --get-regexp 'credential\..*\.helper'
credential.https://www.ktlg.dev.helper
credential.https://www.ktlg.dev.helper !katalog git-credential
credential.https://www.katalog.acmealias.org.helper
credential.https://www.katalog.acmealias.org.helper !katalog-dev git-credential
```

git picks the helper by origin, so a clone from the dev stack asks `katalog-dev` for its token and
a clone from production asks `katalog`; neither binary ever sees the other's logins.

**`KATALOG_CONFIG_DIR` still overrides both.** It is an explicit choice (tests, a throwaway login,
the uninstaller's `KATALOG_CONFIG_DIR=$cfg katalog logout`), so it wins over the per-name default in
either build. **Rejected:** a second variable `KATALOG_DEV_CONFIG_DIR`: one more name to know, and
a developer who sets `KATALOG_CONFIG_DIR` by hand has said what they want.

**The scripts learn the name from the build the instance serves.** The api renders `install.sh` and
`uninstall.sh` (`backend/internal/downloads/handler.go`) with a value `Name`: `katalog-dev` when the
current version is a dev version (`release.KindOf(v) == release.KindDev`, i.e. it looks like
`dev-20261201T140512-a1b2c3d`), else `katalog`. The binaries on the server keep their names
(`katalog-linux-amd64`, …) and the manifest is unchanged; only the installed file name differs.

- `install.sh` installs to `$bindir/$name`, treats an existing binary as up to date only when it
  prints `$name $version`, warns about another `$name` earlier on `PATH`, and hands over to
  `$bin setup`. A production `katalog` in the same directory is not touched.
- `uninstall.sh` logs out with, removes the helper entries of (`!$name git-credential`), deletes the
  configuration directory of, and removes the binary of **its own name only**. An instance without
  a current build renders `katalog`. The installer's `PATH` line is shared (both binaries live in
  the same directory and the line is byte-identical, so the installer never writes it twice); the
  uninstaller keeps it while the other name is still installed in that directory, and says so.

**Messages.** Texts that tell the reader what to type *for this binary* use `progName`: the version
line, the usage text, the `update` result and hints, and `setup`'s "not on your PATH" warning.
Other messages ("run: katalog login --instance …", the `katalog:` prefix of errors) keep the
product name `katalog`. **Rejected:** threading `progName` through every one of the ~150 message
strings: much churn for a reader (a developer) who knows which binary they ran.

**Workspace texts stay `katalog`.** A workspace generated on the dev stack still tells its agent to
run `katalog start …`. A developer who drives a dev workspace with an agent links `katalog-dev` as
`katalog` inside that environment or tells the agent. **Rejected for now:** rendering the client
name into the core templates (`backend/internal/workspaces/core/`): dozens of places, every
workspace outdated once, and the server would have to know which client a learner runs, which it
does not.

**Rejected:**
- *Shared configuration, separate binaries* (the proposal's first sketch: "credentials and config
  are shared, they are keyed by instance"). Logins are keyed by instance, but the *current*
  instance is one value per file, so step 3 above would still happen; and the uninstaller of the
  dev stack would have to pick only dev entries out of a shared file. The owner chose a directory
  per name.
- *Choosing the name at run time from `argv[0]`* (a binary renamed `katalog-dev` behaves as dev):
  then renaming a file changes which logins and helper it uses, while the trusted keys stay fixed;
  name and trust must come from the same build-time switch.
- *A flag or variable for the installer* (`KATALOG_INSTALL_NAME=katalog-dev`): the developer would
  have to remember it, and forgetting it reintroduces the overwrite. The api already knows what it
  serves.

## Risks / Trade-offs

- [Stolen live key] → rotation release; CLIs that never update stay exposed; no online revocation
  (Decision 11). Keep the key offline or as a protected CI secret only.
- [First install trusts the instance completely] → stated (Decision 14); unchanged from today.
- [Freeze: an instance never offers updates] → accepted (Decision 12).
- [Release pipeline compromise signs a malicious build with the real key] → out of scope; reproducible
  builds and Sigstore are later options.
- [Official builds trust no key until the owner creates the first one] → `update` explains and points
  to `install.sh`; tasks.md group 0.
- [A CLI too old to know the current key after rotation] → overlap period with dual signatures
  (Decision 9); otherwise one `install.sh` run.
- [Lost dev key] → regenerated automatically; reinstall dev binaries once.
- [An agent works around a refused update with the install script] → the workspace skill says to
  stop (Decision 20); guidance, not enforcement.
- [`katalog` installed somewhere unwritable, or by a package manager] → `not_writable` with hints;
  updating a package-managed file is the user's call (`sudo`), as with any self-updating tool.

## Migration Plan

Nothing to migrate in the database or configuration. Existing dev stacks: the next `development/dev
downloads` creates the dev key and signs; until then `update` says `release_unsigned`. CLIs installed
before this change have no `update` command; their `version --check` still prints the `install.sh`
line, and one run of it brings them onto a self-updating version. Rollback: revert; the extra files
in the downloads directory are ignored by older apis (they serve only the five names).
The template edits of Decision 20 make every workspace report `outdated` once after deploy; owners
regenerate when they choose. Archive after `workspace-guides` (Decision 20).
Developers who installed a CLI from the dev stack before this change have a dev binary at
`~/.local/bin/katalog`; the next one-liner from the stack installs `~/.local/bin/katalog-dev` beside
it (Decision 21). They remove the old one (or rerun production's `install.sh` over it) and log in
once with `katalog-dev login`, whose logins live in `~/.config/katalog-dev/`.

## Open Questions

None. The signer question was decided by the owner on 2026-11-26: the Katalog project signs, instances
only host (Decision 1; per-instance signing rejected). The owner's requirement that live keys stay
out of the development environment is Decision 6. The owner folded `guided-onboarding`'s open question 9 (separate dev
and production CLIs) into this change on 2026-11-29: Decision 21.
