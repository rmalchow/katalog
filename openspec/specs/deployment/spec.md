# deployment Specification

## Purpose
TBD - created by archiving change production-deployment. Update Purpose after archive.
## Requirements
### Requirement: Production images
One script, `deployment/build.sh`, SHALL build every production image: one image per server binary, one web image serving both Angular apps and the documentation site, and one image serving the workbench VM images built by `vm/build.sh`. Server binaries SHALL be statically linked. The api image SHALL carry, as its downloads directory, the CLI build of the same source with that build's tag as its version, so that the instance serves the installer without further configuration. Images SHALL be tagged with the source commit, marked when the working tree differs from it, and optionally `latest` and further tags, and SHALL be pushed only to the project's own registry. The script SHALL refuse to push when the working tree differs from the commit or its state cannot be determined, unless an explicit override is set, in which case it SHALL warn.

#### Scenario: Installer from a fresh deployment
- **WHEN** the api image built at commit `08aa192` runs with no volume for downloads
- **THEN** `GET /install.sh` answers 200 with a script naming the version of that build

#### Scenario: Uncommitted tree
- **WHEN** `deployment/build.sh` runs on a working tree with uncommitted changes and no `TAG`
- **THEN** the images are tagged `<short sha>-dirty-<UTC time>` and not with the bare short sha

#### Scenario: Push from an uncommitted tree
- **WHEN** `PUSH=1 deployment/build.sh` runs on a working tree with uncommitted changes, with or without `TAG`, and without `ALLOW_DIRTY_PUSH=1`
- **THEN** it exits non-zero before building, lists the changes, and pushes nothing

#### Scenario: VM image
- **WHEN** `deployment/build.sh` runs at commit `08aa192`
- **THEN** it also builds `katalog-vm:08aa192`, which serves `/vm/index.json` of that build

#### Scenario: Documentation in the web image
- **WHEN** the web image built at commit `08aa192` runs
- **THEN** `GET /docs/` answers 200 with the documentation's overview of that commit

### Requirement: Production stack
The production compose file SHALL run the database, the api, the mcp server, the git server, the relay, the VM image server and the web image from prebuilt images without source mounts, SHALL give each service only the environment variables it reads, and SHALL publish ports on a configurable bind address defaulting to loopback. Secrets SHALL come only from untracked files that have committed examples. `KATALOG_SECRETS_KEY` and the `KATALOG_AI_*` overrides SHALL reach the api only, each from an optional untracked file. The api SHALL migrate the database on start. One host SHALL serve the site: the reverse proxy SHALL send the api, OAuth, short-link and download paths to the api, `/mcp` to the mcp server, `/git/` to the git server, `/relay/` to the relay, `/vm/` to the VM image server and every other path to the web image, which serves the admin app under `/admin/`.

#### Scenario: Database password scope
- **WHEN** the stack runs
- **THEN** the database password is in the environment of the database and the api only

#### Scenario: Admin path
- **WHEN** a browser requests `https://www.<domain>/admin/users`
- **THEN** it receives the admin app's index page, whose base href is `/admin/`

#### Scenario: Secrets key scope
- **WHEN** the stack runs with `deployment/secrets-key.env`
- **THEN** `KATALOG_SECRETS_KEY` is in the environment of the api only

#### Scenario: AI off without files
- **WHEN** the stack runs without `deployment/secrets-key.env` and `deployment/ai.env`
- **THEN** the api starts with the AI protocol from its stored settings, `off` on a fresh instance

#### Scenario: Relay without secrets
- **WHEN** the stack runs
- **THEN** the relay's environment holds neither the database password nor `KATALOG_INTERNAL_SECRET`, and `wss://www.<domain>/relay/wisp` reaches it

#### Scenario: VM images path
- **WHEN** a browser requests `https://www.<domain>/vm/index.json`
- **THEN** it receives the index of the deployed VM image build

### Requirement: Continuous integration
Every pipeline SHALL run the repository's check and test scripts, the same ones the local development stack runs, and the strict OpenSpec validation. Only pipelines of the default branch, the integration branch and release tags SHALL publish images, only after every check passed, and only through `deployment/build.sh`, tagged with the pipeline's commit; the default branch SHALL also move `latest`, a release tag SHALL also add its own name. CI SHALL NOT deploy.

#### Scenario: Feature branch
- **WHEN** a branch other than the default branch and `mvp` is pushed
- **THEN** the checks run and no image is pushed

#### Scenario: Integration branch
- **WHEN** commit `08aa192c` on `mvp` passes every check
- **THEN** `harbor.rand0m.me/public/katalog-api:08aa192c` and its siblings are pushed, and `latest` is not moved

#### Scenario: Release tag
- **WHEN** the tag `v1.2.0` is pushed and every check passes
- **THEN** each image is pushed as `:<short sha>` and `:v1.2.0`

#### Scenario: Failing check
- **WHEN** `backend/scripts/test.sh` fails in a pipeline of the default branch
- **THEN** no image is pushed

