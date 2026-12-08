## MODIFIED Requirements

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
