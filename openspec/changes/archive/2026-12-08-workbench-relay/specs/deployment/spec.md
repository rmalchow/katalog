## MODIFIED Requirements

### Requirement: Production stack
The production compose file SHALL run the database, the api, the mcp server, the git server, the relay and the web image from prebuilt images without source mounts, SHALL give each service only the environment variables it reads, and SHALL publish ports on a configurable bind address defaulting to loopback. Secrets SHALL come only from untracked files that have committed examples. `KATALOG_SECRETS_KEY` and the `KATALOG_AI_*` overrides SHALL reach the api only, each from an optional untracked file. The api SHALL migrate the database on start. One host SHALL serve the site: the reverse proxy SHALL send the api, OAuth, short-link and download paths to the api, `/mcp` to the mcp server, `/git/` to the git server, `/relay/` to the relay and every other path to the web image, which serves the admin app under `/admin/`.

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
