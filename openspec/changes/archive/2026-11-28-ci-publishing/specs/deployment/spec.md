## MODIFIED Requirements

### Requirement: Production images
One script, `deployment/build.sh`, SHALL build every production image: one image per server binary and one web image serving both Angular apps. Server binaries SHALL be statically linked. The api image SHALL carry, as its downloads directory, the CLI build of the same source with that build's tag as its version, so that the instance serves the installer without further configuration. Images SHALL be tagged with the source commit, marked when the working tree differs from it, and optionally `latest` and further tags, and SHALL be pushed only to the project's own registry. The script SHALL refuse to push when the working tree differs from the commit or its state cannot be determined, unless an explicit override is set, in which case it SHALL warn.

#### Scenario: Installer from a fresh deployment
- **WHEN** the api image built at commit `08aa192` runs with no volume for downloads
- **THEN** `GET /install.sh` answers 200 with a script naming the version of that build

#### Scenario: Uncommitted tree
- **WHEN** `deployment/build.sh` runs on a working tree with uncommitted changes and no `TAG`
- **THEN** the images are tagged `<short sha>-dirty-<UTC time>` and not with the bare short sha

#### Scenario: Push from an uncommitted tree
- **WHEN** `PUSH=1 deployment/build.sh` runs on a working tree with uncommitted changes, with or without `TAG`, and without `ALLOW_DIRTY_PUSH=1`
- **THEN** it exits non-zero before building, lists the changes, and pushes nothing

## ADDED Requirements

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
