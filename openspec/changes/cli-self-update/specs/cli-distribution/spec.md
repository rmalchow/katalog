## ADDED Requirements

### Requirement: Signed release manifest
A published CLI build SHALL carry, in its version directory, `manifest.json` and `manifest.json.sig`. The manifest SHALL be a JSON object with `format` 1, `product` `katalog-cli`, the build's `version`, the `published` time in RFC 3339 UTC, and in `files` for each platform binary its `os`, `arch`, `name`, `size` in bytes and lowercase hex `sha256`. The signature file SHALL hold one or more lines `<key id> <base64 signature>`, each an Ed25519 signature over the exact bytes of `manifest.json`; verifiers SHALL verify those bytes before parsing them and SHALL ignore lines with unknown key ids. A build without these files SHALL still be current.

#### Scenario: Two signatures
- **WHEN** `manifest.json.sig` holds a line by `katalog-release-2` and a line by `katalog-release-1`
- **THEN** a client trusting only `katalog-release-1` accepts the manifest

#### Scenario: Build without manifest
- **WHEN** `katalog/current` names a complete build without `manifest.json`
- **THEN** `GET /install.sh` still answers 200

### Requirement: Release signing
The private key of a live release key SHALL never be present in the development environment: not in the repository, not in any file or variable the development tooling reads, and not in a development container. The development tooling SHALL sign only with the development key at its fixed place under `development/data/keys/`, SHALL accept no other signing key, and SHALL refuse a development key whose public half equals a live key. Live release keys SHALL be used only by the release process, outside the development environment.

#### Scenario: Development signing
- **WHEN** `development/dev downloads` signs a build
- **THEN** the only signature line names the local development key id

## MODIFIED Requirements

### Requirement: CLI downloads
The api SHALL require `KATALOG_DOWNLOADS_DIR` to name an existing directory at startup and SHALL serve from its `katalog/` subdirectory `GET /downloads/katalog/{version}/{file}`, where `{file}` is `katalog-<os>-<arch>` for `linux` and `darwin` with `amd64` and `arm64`, `SHA256SUMS`, `manifest.json` or `manifest.json.sig`, for every version directory present, as immutable cacheable responses. Any other version or file name, or a named file that does not exist, SHALL be answered with status 404 and no file outside those named SHALL be read. A build SHALL be current when `katalog/current` names a version whose directory holds all four binaries and a `SHA256SUMS` listing each of them.

#### Scenario: Binary download
- **WHEN** `katalog/current` names `dev-20261125T101200-a1b2c3d` and a client requests `GET /downloads/katalog/dev-20261125T101200-a1b2c3d/katalog-linux-amd64`
- **THEN** it receives status 200 with the file and `Cache-Control: public, max-age=31536000, immutable`

#### Scenario: Manifest download
- **WHEN** a client requests `GET /downloads/katalog/v0.4.0/manifest.json` and the file exists
- **THEN** it receives status 200 with `Content-Type: application/json` and the file's exact bytes

#### Scenario: Path traversal
- **WHEN** a client requests `GET /downloads/katalog/..%2F..%2Fetc/passwd`
- **THEN** it receives status 404

#### Scenario: Directory missing
- **WHEN** the api starts with `KATALOG_DOWNLOADS_DIR` naming a path that does not exist
- **THEN** it refuses to start with an error naming `KATALOG_DOWNLOADS_DIR`

#### Scenario: Variable unset
- **WHEN** the api starts without `KATALOG_DOWNLOADS_DIR`
- **THEN** it refuses to start with an error naming `KATALOG_DOWNLOADS_DIR`

### Requirement: Development downloads
`development/dev downloads` SHALL cross-compile the CLI for the four platforms as development builds trusting the local development key, with a version naming the build time and commit stamped in, write them with their `SHA256SUMS`, `manifest.json` and a `manifest.json.sig` signed with the development key into `development/data/downloads/katalog/<version>/`, switch `current` to that version atomically and keep only the three newest versions. The development key pair SHALL be created on first use under `development/data/keys/`, untracked, the private key readable only by its owner. `development/dev up` SHALL run it when no build is current, and the development stack SHALL serve `/install.sh` and `/downloads/` of `https://www.<domain>` from the api.

#### Scenario: Fresh stack
- **WHEN** a developer runs `development/dev up` without `development/data/downloads/katalog/current`
- **THEN** afterwards `curl -fsSL https://www.<domain>/install.sh` returns the script naming the new version

#### Scenario: First signed build
- **WHEN** a developer runs `development/dev downloads` without `development/data/keys/`
- **THEN** a development key pair is created there, the private key with mode `0600`, and the new build's signature verifies with its public key

#### Scenario: Update on the stack
- **WHEN** a development binary installed from the stack runs `katalog update` after a newer `development/dev downloads`
- **THEN** it is replaced by the newer build
