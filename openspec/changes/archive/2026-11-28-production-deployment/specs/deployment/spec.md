## ADDED Requirements

### Requirement: Production images
One script, `deployment/build.sh`, SHALL build every production image: one image per server binary and one web image serving both Angular apps. Server binaries SHALL be statically linked. The api image SHALL carry, as its downloads directory, the CLI build of the same source with that build's tag as its version, so that the instance serves the installer without further configuration. Images SHALL be tagged with the source commit, marked when the working tree differs from it, and optionally `latest`, and SHALL be pushed only to the project's own registry.

#### Scenario: Installer from a fresh deployment
- **WHEN** the api image built at commit `08aa192` runs with no volume for downloads
- **THEN** `GET /install.sh` answers 200 with a script naming the version of that build

#### Scenario: Uncommitted tree
- **WHEN** `deployment/build.sh` runs on a working tree with uncommitted changes and no `TAG`
- **THEN** the images are tagged `<short sha>-dirty-<UTC time>` and not with the bare short sha

### Requirement: Production stack
The production compose file SHALL run the database, the api, the mcp server, the git server and the web image from prebuilt images without source mounts, SHALL give each service only the environment variables it reads, and SHALL publish ports on a configurable bind address defaulting to loopback. Secrets SHALL come only from untracked files that have committed examples. The api SHALL migrate the database on start. One host SHALL serve the site: the reverse proxy SHALL send the api, OAuth, short-link and download paths to the api, `/mcp` to the mcp server, `/git/` to the git server and every other path to the web image, which serves the admin app under `/admin/`.

#### Scenario: Database password scope
- **WHEN** the stack runs
- **THEN** the database password is in the environment of the database and the api only

#### Scenario: Admin path
- **WHEN** a browser requests `https://www.<domain>/admin/users`
- **THEN** it receives the admin app's index page, whose base href is `/admin/`
