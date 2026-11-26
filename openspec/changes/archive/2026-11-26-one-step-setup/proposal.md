## Why

A learner who has just created a workspace in the web app (`https://www.katalog.acmealias.org/workspaces/<id>`)
today reads a "Next steps" list of five items
(`frontend/projects/www/src/app/pages/workspace/workspace.ts`) and has to run four commands by hand:

```
go install gitlab.rand0m.me/share/katalog/backend/cmd/katalog@latest     # 1. install the CLI
katalog login --instance https://www.katalog.acmealias.org                # 2. log in (browser opens)
katalog setup-git                                                          # 3. let git use the CLI
git clone https://www.katalog.acmealias.org/git/bob/my-go-workspace.git    # 4. clone the workspace
# 5. open the folder in Claude Code
```

Each step is a place to get stuck, and the first one needs Go 1.26, which a beginner (the audience
Katalog explicitly includes) does not have. Step 2 only works when the browser runs on the same
machine as the terminal, because the CLI's login (an OAuth "loopback redirect": the browser hands the
result to a tiny web server the CLI runs on `http://127.0.0.1:<random port>/callback`) cannot reach a
CLI running over SSH, in a container or, often, in WSL. The owner's request:

> for a setup, I don't want 4 steps — I want one single installer script that does everything
> (including initiating the device flow to log in the CLI)

After this change the workspace page shows one line:

```
curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- bob/my-go-workspace
```

and that line installs the CLI binary from the instance itself, logs it in with the **OAuth device
flow** (the terminal shows a short code such as `WDJB-MJHT` and a URL; the learner confirms the code
in any browser, on any device), configures git and clones the workspace. Running it again is safe and
skips what is already done.

The archived `cli` change deferred exactly these pieces and named them as the follow-up
(`openspec/changes/archive/2026-11-25-cli/design.md`, Non-Goals "Packaging", Decision 6 "Rejected:
Device authorization grant … candidate for the packaging or a later auth change", Decision 18 "the
later packaging change … will replace the `KATALOG_CLI_INSTALL` default").

## What Changes

- **OAuth device authorization grant (RFC 8628) in the authorization server** (`backend/internal/oauth`).
  A new endpoint `POST /oauth/device_authorization` hands a device (here: the CLI) a secret
  *device code* it keeps to itself and a short *user code* the person types or confirms in a browser;
  the CLI then polls `POST /oauth/token` with the new grant type
  `urn:ietf:params:oauth:grant-type:device_code` and gets `authorization_pending`, `slow_down`,
  `access_denied`, `expired_token` or, once approved, the usual token pair. Only the built-in public
  client `katalog-cli` may use it. Stored in a new table `oauth_device_authorizations`
  (migration `backend/migrations/00010_device_authorizations.sql`). The metadata document gains
  `device_authorization_endpoint`.
- **Approval api for the browser** (session only): `GET /api/v1/auth/device/{userCode}` describes a
  pending request (client, scopes with their sentences, resource, when it was requested),
  `POST /api/v1/auth/device/{userCode}/approve` and `/deny` decide it. Failed code lookups are
  rate-limited per user.
- **New www page `/device`**: a signed-in user enters the code, or arrives with it prefilled from the
  link the CLI opened (`/device?user_code=WDJB-MJHT`), checks it against the terminal, and approves or
  denies. Signed-out visitors go through `/signin?returnTo=…` as for every signed-in page. Built on the
  shared kit of the `ui-kit` change.
- **CLI** (`backend/internal/cli`): `katalog login --device`; plain `katalog login` chooses the
  device flow by itself when no local browser can complete the loopback login (SSH session, Linux
  without a display, WSL, or no loopback port). A new command **`katalog setup [<owner>/<workspace>
  [<dir>]]`** does login-if-needed, `setup-git` and the workspace clone, idempotently, and prints the
  "open in <agent>" line. `katalog version` reports the build version stamped at build time and, when
  an instance is known, the CLI version that instance serves.
- **CLI binaries served by the instance**: the api serves `GET /install.sh` (a POSIX shell script
  rendered with the instance's public URL, the current CLI version and the SHA-256 of each binary),
  `GET /downloads/katalog/<version>/katalog-<os>-<arch>` for `linux`/`darwin` × `amd64`/`arm64`, and
  `GET /downloads/katalog/<version>/SHA256SUMS`, from a directory named by the new variable
  `KATALOG_DOWNLOADS_DIR`, which the api now requires: every deployment serves the CLI. `GET /api/v1/instance` gains `cliVersion` and `installScript`.
- **The installer script** downloads the binary for the machine, verifies its checksum, installs it to
  `~/.local/bin` (or `$KATALOG_INSTALL_DIR`), offers to put that directory on `PATH`, and with a
  workspace argument hands over to `katalog setup`. It runs nothing until it has been received
  completely, never reads prompts from the pipe it arrived on, and never puts a token on a command
  line or in a URL. Before it downloads or writes anything it checks every tool it uses (`curl` or
  `wget`, `sha256sum` or `shasum`, the file utilities, and `git` ≥ 2.11) and stops with a
  platform-specific hint (`sudo apt install git`, `xcode-select --install`, …) when one is missing;
  the CLI repeats the git check (`git_missing`, `git_too_old`) as a safety net. Windows outside WSL (a PowerShell installer) is explicitly deferred.
- **Go is never assumed on a learner's machine.** `KATALOG_CLI_INSTALL` is kept as an override but
  its default becomes `curl -fsSL <public URL>/install.sh | sh`, always; the old
  `go install …@latest` default and any learner-facing mention of Go disappear (it stays only in
  `docs/development.md` for Katalog developers). It still feeds the generated `AGENTS.md` and
  `cliInstall` of the instance information.
- **Workspace page**: "Next steps" becomes one command with a "What this does" disclosure and, folded
  away, the manual steps as a fallback.
- **Development stack**: `development/dev downloads` cross-compiles the four binaries into
  `development/data/downloads/`, `dev up` does so when none exist, the api container mounts that
  directory, and Traefik routes `/install.sh` and `/downloads/` on `www` to the api. Production
  builds the same layout in an image build stage (described only briefly; there is no production
  image yet).

Not in this change: a Windows-native installer, Homebrew/Scoop/package indexes, signed releases,
self-update of the CLI, a `katalog workspace create` command, any change to how workspaces are
generated.

## Capabilities

### New Capabilities

- `cli-distribution`: how an instance offers the CLI: the downloads directory layout and its
  endpoints, the install script and what it does on the learner's machine, and the install hint
  derived from it.

### Modified Capabilities

- `oauth`: metadata gains the device endpoint and grant type; new requirements for device
  authorization, the device code exchange and the browser approval endpoints; the built-in CLI client
  is the only device client; device codes join the token secrecy rules; the approval endpoints are
  session-only.
- `cli`: command list gains `setup`; browser login falls back to the device flow; new requirements
  for device login and `setup`; distribution and `version` reporting rewritten.
- `web-app`: new `/device` page; the workspace page shows the one-line setup.
- `platform`: the public instance information carries `cliVersion` and `installScript`.

## Impact

- **Backend code**: `backend/internal/oauth/` (new `device.go`, `device_approval.go`, changes to
  `token.go`, `metadata.go`, `routes.go`, `models.go`), new `backend/internal/downloads/` (store,
  handlers, `install.sh.tmpl`), `backend/internal/config/config.go` (`KATALOG_DOWNLOADS_DIR`,
  derived `KATALOG_CLI_INSTALL` default), `backend/internal/instance/instance.go`,
  `backend/cmd/api/main.go`, `backend/internal/cli/` (device login, flow choice, `setup`, `version`,
  browser opener for WSL).
- **Schema**: one migration, `00010_device_authorizations.sql`, additive.
- **Frontend** (late wave, after `ui-kit` lands): `www` gains `pages/device/`, rewrites the "Next
  steps" section of `pages/workspace/`, `shared/models.ts` gains the two instance fields; the www dev
  server sends anti-framing headers.
- **Development**: `development/dev` (`downloads`, `up`), `development/docker-compose.yml` (api env
  and mount, Traefik router), `docs/development.md`.
- **Existing workspaces** are reported `outdated` once, because the CLI install hint (a template
  variable) changes; regenerating rewrites the install line in their `AGENTS.md`.
- **Dependencies**: none new. `golang.org/x/oauth2` (already direct) has device-flow support.
- **Outside the repo**: none for development. Production later needs its image build stage to
  produce the downloads directory and its router to send `/install.sh` and `/downloads/` to the api.
