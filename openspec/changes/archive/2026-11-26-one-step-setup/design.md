## Context

This change touches four places that already exist. This section names the parts it builds on, with
the paths and values an implementer needs, so nobody has to reread the archived changes first.

- **The authorization server** (`backend/internal/oauth`, spec `openspec/specs/oauth/spec.md`). The
  api is an OAuth 2.1 *authorization server* (AS): the service that asks a person in the browser
  "may this program act as you?" and then hands the program tokens. Its metadata document (RFC 8414,
  a JSON file that tells clients where everything is) is served by `ASMetadata()` in
  `backend/internal/oauth/metadata.go` at `/.well-known/oauth-authorization-server`. Routes are
  registered in `backend/internal/oauth/routes.go`: `MountRoot` puts `/oauth/token`,
  `/oauth/register`, `/oauth/revoke` (with CORS) and `/oauth/authorize` (with the browser session)
  on the root mux; `MountAPI` puts session/bearer routes under `/api/v1`. `Token` in `token.go`
  switches on `grant_type` (`authorization_code`, `refresh_token`, else `unsupported_grant_type`).
  Grants and tokens live in `oauth_grants` and `oauth_tokens` (`backend/migrations/00004_oauth.sql`);
  a *grant* is the row that says "user bob allowed client X these scopes for this resource", and
  every access/refresh token belongs to one grant, so revoking the grant kills all its tokens.
  Secrets (codes, tokens) are random, at least 256 bits, and stored only as SHA-256 hashes
  (`secret.go`). The built-in client row `katalog-cli` (kind `builtin`, name `Katalog CLI`, redirect
  URI `http://127.0.0.1/callback`) is inserted by that migration with id
  `0193b000-0000-7000-8000-000000000001`. Consent today is a server-rendered Go page
  (`backend/internal/oauth/web/consent.html`), with scope sentences from `scopeDescription()` in
  `scopes.go` ("Use Katalog on your behalf: …", "Push to the repositories you can write to …").
- **The CLI** (`backend/internal/cli`, spec `openspec/specs/cli/spec.md`, archived design
  `openspec/changes/archive/2026-11-25-cli/design.md`). `katalog login` runs the authorization code
  flow with PKCE over a *loopback redirect*: the CLI listens on `http://127.0.0.1:<random port>/callback`,
  opens the browser at `/oauth/authorize?client_id=katalog-cli&…&resource=<instance>/api&scope=katalog+git%3Awrite`,
  and the browser is redirected back to that port with a one-time code. This works only when the
  browser runs on the same machine as the CLI. `--with-token` reads a personal access token from
  stdin instead. Tokens are stored in `~/.config/katalog/credentials.json` (mode `0600`). `katalog
  setup-git` writes `credential.https://www.katalog.acmealias.org.helper=!katalog git-credential` into
  `~/.gitconfig`, so plain `git clone`/`git push` get an access token from the CLI. `katalog version`
  prints `katalog <version>` where the version comes from `debug.ReadBuildInfo()` or is `dev`
  (`buildVersion()` in `backend/internal/cli/cli.go`). The CLI design deferred packaging and the
  device grant explicitly (Non-Goals; Decision 6 "Rejected: Device authorization grant"; Decision 18).
- **The install hint** `KATALOG_CLI_INSTALL` (`backend/internal/config/config.go`, default
  `go install gitlab.rand0m.me/share/katalog/backend/cmd/katalog@latest`, one line, ≤ 500 chars). It
  is rendered into every generated workspace's `AGENTS.md` (`{{.CLI.Install}}` in
  `backend/internal/workspaces/core/files/AGENTS.md.tmpl`, "Install it with: …") and returned as
  `cliInstall` by `GET /api/v1/instance` (`backend/internal/instance/instance.go`).
- **The workspace page** (`frontend/projects/www/src/app/pages/workspace/workspace.ts`). Its
  "Next steps" section lists: install (`cliInstall`), `katalog login --instance <origin>`,
  `katalog setup-git`, `git clone <cloneUrl>`, "Open the folder in <agent title>". The `ui-kit` change
  (archived as `openspec/changes/archive/2026-11-25-ui-kit/`; its frontend work may still be landing)
  rewrites every page onto shared components:
  `kt-page` (page head), `kt-section` (titled block), `kt-props` (key–value facts), `kt-copy-command`
  (a command with a copy button), `kt-notice`, `kt-field` (labelled form control), `button[ktAction]`
  (buttons with `tone` `primary|neutral|danger`). This change only names those components; it does
  not depend on their internals.
- **A workspace** is the learner's private generated repository at
  `<public URL>/git/<owner>/<name>.git`, read through `GET /api/v1/workspaces` (own workspaces only;
  each with `id`, `owner`, `name`, `cloneUrl`, `agent{owner,name,title}`, `generatedCommit`, …). Its
  `.katalog/workspace.json` names the instance and `"workspace":"bob/my-go-workspace"`.
- **The development stack** (`development/dev`, `development/docker-compose.yml`). Go runs in the
  `go-dev` image (Alpine: busybox `sh`, `wget`, `sha256sum`, git; no curl). Traefik routes
  `www.<domain>` by path: `/api` and `/oauth/`, `/.well-known/oauth-*` to the api, `/mcp` to mcp,
  `/git/` to git, everything else to the Angular dev server `ui`. The certificate is a real
  Let's Encrypt wildcard, so `curl https://www.katalog.acmealias.org/…` works from the host without
  extra trust setup. `development/data/` is gitignored. `development/dev cli` builds
  `development/data/bin/katalog`. There is no production image yet.

## Goals / Non-Goals

**Goals:**

- One command on the workspace page that takes a learner from "nothing installed" to "workspace
  cloned and CLI logged in", on Linux, macOS and WSL, without Go.
- A login that works wherever the terminal is: local desktop, SSH, container, WSL, by confirming a
  short code in any browser.
- Every instance serves the CLI that matches it, so a self-hosted instance in a private network
  works without reaching the internet.
- Re-running the command is safe and finishes what a previous run left undone.
- No token ever appears on a command line, in a URL, in shell history or in a file other than
  `credentials.json`.

**Non-Goals:**

- A Windows-native installer (PowerShell `irm … | iex`). The page says "on Windows, use WSL". The
  binaries could be built for `windows/amd64` cheaply; the script and PATH handling are the work.
  A later change.
- Homebrew, Scoop, apt/rpm repositories, a package index, signed releases, self-update.
- `katalog workspace create`: workspaces are still created in the web app.
- A production image and deployment. This change fixes the downloads layout contract and the dev
  stack; the production build stage is sketched in Decision 15 only.

## Worked example: Bob sets up his workspace

Bob has just created `my-go-workspace` with the agent "Claude Code" in the web app. He is on a
fresh Ubuntu laptop without Go. The instance is `https://www.katalog.acmealias.org`; the api serves
CLI version `dev-20261125T101200-a1b2c3d` (dev builds are named by time and commit, Decision 13).

**The page.** `https://www.katalog.acmealias.org/workspaces/0193d7a2-…` shows, in the section "Set up
on your computer":

```
Run this in a terminal on the computer you code on (Linux, macOS, or WSL on Windows):

  $ curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- bob/my-go-workspace   [copy]

▸ What this does
▸ Set it up step by step instead
```

`curl -fsSL` downloads the script quietly (`-s`), shows errors (`-S`), fails on an HTTP error
instead of piping an error page into the shell (`-f`) and follows redirects (`-L`). `| sh -s --
bob/my-go-workspace` runs it with `sh`; `-s` tells `sh` to read the script from standard input and
pass the following words to it as arguments, and `--` ends `sh`'s own options.

**The terminal.** Bob pastes the line.

```
$ curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- bob/my-go-workspace
Katalog installer for https://www.katalog.acmealias.org
Downloading katalog dev-20261125T101200-a1b2c3d for linux/amd64...
Checksum verified.
Installed /home/bob/.local/bin/katalog.
/home/bob/.local/bin is not on your PATH. Add it in /home/bob/.bashrc? [Y/n] y
Added to /home/bob/.bashrc (takes effect in new terminals).

To log in, open this page in a browser (on this or any other device):

  https://www.katalog.acmealias.org/device

and check that it shows the code

  WDJB-MJHT

Opened your browser. Waiting for approval (the code expires in 10 minutes; Ctrl-C to cancel)...
```

Behind it, so far:

1. `GET /install.sh` returned a shell script (Decision 12) with four values filled in by the api:
   the instance URL, the version, and the SHA-256 checksum of each of the four binaries.
2. The script saw `uname -s` = `Linux`, `uname -m` = `x86_64` → `linux/amd64`; found `curl`,
   `sha256sum` and `git` (version 2.43, new enough: Decision 20) before touching anything; downloaded
   `https://www.katalog.acmealias.org/downloads/katalog/dev-20261125T101200-a1b2c3d/katalog-linux-amd64`
   to `~/.local/bin/.katalog.Xa81Qd` (a temporary name in the target directory), compared its
   `sha256sum` with the embedded value, made it executable and renamed it to `~/.local/bin/katalog`.
3. `~/.local/bin` was not in `$PATH` (Ubuntu adds it only at the next login, and only if it existed
   then). The script asked on the terminal (`/dev/tty`, not the pipe it came from: Decision 12) and
   appended one marked line to `~/.bashrc`. It also put the directory on its own `PATH`, so
   everything it starts finds `katalog`.
4. The script ran `exec ~/.local/bin/katalog setup --instance https://www.katalog.acmealias.org
   bob/my-go-workspace </dev/null`. From here on everything is the CLI (Decision 1).
5. `katalog setup` found no stored login for the instance and started the device flow (Decision 3):

   ```
   POST /oauth/device_authorization
   client_id=katalog-cli&scope=katalog+git%3Awrite&resource=https%3A%2F%2Fwww.katalog.acmealias.org%2Fapi

   200 {"device_code":"katalog_dc_Qm9vZ…","user_code":"WDJB-MJHT",
        "verification_uri":"https://www.katalog.acmealias.org/device",
        "verification_uri_complete":"https://www.katalog.acmealias.org/device?user_code=WDJB-MJHT",
        "expires_in":600,"interval":5}
   ```

   It printed the URL and the code (to stderr), opened `verification_uri_complete` with `xdg-open`,
   and started polling the token endpoint every 5 seconds:

   ```
   POST /oauth/token
   grant_type=urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Adevice_code&device_code=katalog_dc_Qm9vZ…&client_id=katalog-cli

   400 {"error":"authorization_pending","error_description":"the user has not yet approved the request"}
   ```

**The browser.** The tab opened at `/device?user_code=WDJB-MJHT`. Bob was not signed in, so the www
app sent him to `/signin?returnTo=%2Fdevice%3Fuser_code%3DWDJB-MJHT` (the existing rule for every
signed-in page), he signed in with Dex, and came back. The page called
`GET /api/v1/auth/device/WDJB-MJHT` and showed (Decision 9):

```
┌──────────────────────────────────────────────────────────────────┐
│  Log in a device                                                  │
│                                                                   │
│        W D J B - M J H T                                          │
│  Check that your terminal shows exactly this code.                │
│                                                                   │
│  Application   Katalog CLI (built in)                             │
│  Account       @bob                                               │
│  Access        Use Katalog on your behalf: browse and manage      │
│                katas and your profile (not account security       │
│                settings).                                         │
│                Push to the repositories you can write to          │
│                (includes reading them).                           │
│  For           Katalog (dev) API                                  │
│  Requested     1 minute ago (14:03)                               │
│                                                                   │
│  ⚠ Only approve if you started this yourself, just now, and your  │
│    terminal shows this code. Approving lets that program act as   │
│    you until you disconnect it under Account › Applications.      │
│                                                                   │
│                                   [ Deny ]   [ Approve ]          │
└──────────────────────────────────────────────────────────────────┘
```

He clicked Approve: `POST /api/v1/auth/device/WDJB-MJHT/approve` → 204, and the page said "Your
terminal is logged in. You can close this page."

**Back in the terminal**, the next poll returned the token pair (as for the code flow:
`katalog_at_…`, `katalog_rt_…`, `expires_in` 3600, `scope` `katalog git:write`), and `setup` went on:

```
Logged in to https://www.katalog.acmealias.org as bob.
Configured git to use katalog for https://www.katalog.acmealias.org (in ~/.gitconfig).
Cloning into '/home/bob/my-go-workspace'...
Cloned bob/my-go-workspace into /home/bob/my-go-workspace.

Done. Open /home/bob/my-go-workspace in Claude Code and say: "start a kata".
```

`setup` read `GET /api/v1/workspaces`, found the entry named `my-go-workspace` (owner `bob`, same as
the logged-in handle), cloned its `cloneUrl` into `./my-go-workspace` with the per-repository
credential helper every CLI clone gets, and took "Claude Code" from the entry's `agent.title`.

**The next day** Bob runs the same line again, from the same directory:

```
Katalog installer for https://www.katalog.acmealias.org
katalog dev-20261125T101200-a1b2c3d is already installed in /home/bob/.local/bin.
Already logged in to https://www.katalog.acmealias.org as bob.
git already uses katalog for https://www.katalog.acmealias.org.
/home/bob/my-go-workspace is already a clone of bob/my-go-workspace; skipped (git pull updates it).

Done. Open /home/bob/my-go-workspace in Claude Code and say: "start a kata".
```

**Over SSH.** On a build box Bob runs the same line in an SSH session. The output is the same; no
browser opens there (`xdg-open` is missing and the error is ignored), so he opens
`https://www.katalog.acmealias.org/device` on his phone, types `wdjbmjht` (case and dash do not
matter), approves, and the SSH session continues.

## Decisions

### 1. The script installs; the CLI sets up (`katalog setup`)

The one-liner has two halves with a clean seam:

- **`install.sh`** does only what must happen before the CLI exists: find the platform, download,
  verify, install, fix `PATH`. About 150 lines of POSIX `sh`.
- **`katalog setup [<owner>/<workspace> [<dir>]]`** does everything else: log in if needed (device
  flow), `setup-git`, find and clone the workspace, print the final line. It is Go, so it is unit
  tested with the CLI's existing fakes (`fakeas_test.go`, `fakeapi_test.go`), reuses the existing
  login, credential, clone and git-config code, and behaves identically on every platform.

The script ends with `exec "$bin" setup --instance "$instance" "$workspace" ${dir:+"$dir"} </dev/null`.

Why this seam: shell scripts are hard to test and easy to get subtly wrong across `bash`, `dash`,
busybox `ash` and macOS's `sh`; JSON parsing (the workspace list, the token answer) in `sh` means
`sed` hacks like `development/dev seed` uses. The future Windows installer then only has to download
and call `katalog setup`. And a learner who already has the CLI (from an earlier run of the
script) can run `katalog setup bob/my-go-workspace` directly; the manual steps on the page say so.

**Rejected:**
- **Everything in the script** (`katalog login --device`, `katalog setup-git`, `git clone …` as
  separate script steps): works, but the idempotency checks ("already logged in?" needs a token
  refresh; "already cloned?" needs comparing remotes), the owner check and the agent name would all
  be shell code parsing CLI output. Four places to drift instead of one tested command.
- **The CLI downloading itself** (a tiny bootstrap that fetches the rest): there is nothing to
  bootstrap with; the script *is* that bootstrap.

### 2. The argument is `<owner>/<workspace>`, positional, not a query string

`sh -s -- bob/my-go-workspace [dir]`. `<owner>/<name>` is exactly what the learner sees on the page
and in `.katalog/workspace.json` (`"workspace":"bob/my-go-workspace"`), it reads well in the command
and in shell history, and it lets `setup` say precisely what is wrong when the CLI is logged in as
someone else (Decision 10).

**Rejected:**
- **The workspace id** (`sh -s -- 0193d7a2-5c1e-7a4b-9f00-6b2d1c3e4f50`): stable across handle
  renames, and `GET /api/v1/workspaces/{id}` is one call. But it is opaque in the command and in
  history, and a rename is rare: after one, the page simply shows the new command, and the old one
  fails with "you have no workspace bob/my-go-workspace".
- **A per-workspace script URL** (`curl -fsSL '…/install.sh?workspace=bob/my-go-workspace' | sh`):
  shorter and with no `-s --`, but the `?` is a glob character in zsh (macOS's default shell): unquoted
  it fails with `zsh: no matches found`. Quoting rules are exactly what a beginner gets wrong, and
  a query string also makes the script vary per request, defeating caching.
- **Only the name** (`my-go-workspace`): workspaces are always the caller's own, so the owner is
  redundant for the lookup. Kept because the owner turns a confusing "not found" into "this workspace
  belongs to bob; you are logged in as alice".

### 3. The device authorization grant (RFC 8628)

The *device authorization grant* (also "device flow") is OAuth's answer to devices that cannot run
a browser themselves: a TV, a CLI over SSH. The device asks the AS for two codes: a long secret
**device code** it keeps, and a short **user code** for the person. The person opens a
**verification URI** on any browser, signs in, enters (or confirms) the user code and approves. Meanwhile
the device **polls** the token endpoint with its device code until the answer is tokens, a
refusal, or expiry. Because the person and the device are linked only by the user code, no redirect
to the device is needed.

**Endpoint** `POST /oauth/device_authorization` (form-encoded, like the token endpoint; registered
next to `/oauth/token` in `MountRoot`, `Cache-Control: no-store`). Parameters: `client_id`
(required), `scope`, `resource`. Answers:

| Situation | Status | Body |
|---|---|---|
| ok | 200 | `device_code`, `user_code`, `verification_uri`, `verification_uri_complete`, `expires_in` 600, `interval` 5 |
| unknown `client_id` | 401 | `{"error":"invalid_client"}` |
| a client other than `katalog-cli` (dynamic, metadata document) | 400 | `unauthorized_client` |
| `resource` not one of the two resources | 400 | `invalid_target` |

`scope` follows the existing rule for authorization requests: unknown scopes are dropped, empty
becomes `katalog`. `resource` follows the existing resource indicator rule (one of `<public URL>/api`
or `<public URL>/mcp`, one trailing slash ignored, absent allowed). `verification_uri` is
`<public URL>/device`; `verification_uri_complete` adds `?user_code=WDJB-MJHT`.

**Storage**: migration `backend/migrations/00010_device_authorizations.sql` (00009 is the last one
today):

```sql
-- +goose Up
CREATE TABLE oauth_device_authorizations (
    id               uuid        PRIMARY KEY,
    device_code_hash bytea       NOT NULL UNIQUE,
    user_code        text        NOT NULL UNIQUE CHECK (user_code ~ '^[BCDFGHJKLMNPQRSTVWXZ]{8}$'),
    client_id        uuid        NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    scopes           text[]      NOT NULL,
    resource         text,
    status           text        NOT NULL CHECK (status IN ('pending', 'approved', 'denied', 'redeemed')),
    user_id          uuid        REFERENCES users (id) ON DELETE CASCADE,
    decided_at       timestamptz,
    interval_seconds integer     NOT NULL,
    last_polled_at   timestamptz,
    expires_at       timestamptz NOT NULL,
    grant_id         uuid        REFERENCES oauth_grants (id) ON DELETE SET NULL,
    created_at       timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL
);
CREATE INDEX oauth_device_authorizations_expires_at_idx ON oauth_device_authorizations (expires_at);

-- +goose Down
DROP TABLE oauth_device_authorizations;
```

Bob's row after approval, before the CLI's next poll:

| column | value |
|---|---|
| `device_code_hash` | SHA-256 of `katalog_dc_Qm9vZ…` |
| `user_code` | `WDJBMJHT` (stored normalised: no dash) |
| `client_id` | `0193b000-0000-7000-8000-000000000001` (`katalog-cli`) |
| `scopes` | `{katalog,git:write}` |
| `resource` | `https://www.katalog.acmealias.org/api` |
| `status` | `approved` |
| `user_id` | Bob's id |
| `interval_seconds` | `5` |
| `expires_at` | created + 10 minutes |

The device code follows the existing token secrecy rules (256 random bits, only the hash stored)
and gets the prefix `katalog_dc_`, like `katalog_at_`/`katalog_rt_`/`katalog_pat_`, so secret
scanners and humans recognise it. The user code is stored in plain text: it is not a credential.
Knowing it lets someone *approve* a request with *their own* account; it never yields tokens, which
only the device-code holder can redeem (Decision 5 discusses what a wrong approval could do).

Rows are deleted one hour after `expires_at` by `sweepDeviceAuthorizations` (`device.go`), which
runs inline on each `POST /oauth/device_authorization`, the same way `sweepDynamicClients` runs on
each dynamic registration (there is no periodic job in the oauth server; a `ponytail:` comment names
a periodic job as the upgrade path). The `expires_at` index keeps the delete cheap.

**Rejected:**
- **Reusing `oauth_authorization_codes`** with a nullable redirect URI: the life cycles differ
  (pending/approved/denied/redeemed, polling interval, user unknown at creation), and every query
  on that table would need a "which kind" filter.
- **Keeping device authorizations in memory**: the api is one process today, but a restart between
  "approve" and "poll" would lose a login, and the approval request and the poll can reach
  different processes as soon as there are two.

### 4. User codes: format, entropy, brute force

Format: 8 characters from the 20 consonants `BCDFGHJKLMNPQRSTVWXZ`, shown as `WDJB-MJHT`. This is
the alphabet RFC 8628 §6.1 recommends: no vowels (no accidental words), no digits and no letters that
look alike (`0/O`, `1/I/L`, `5/S` are absent or reduced). 20⁸ = 25,600,000,000 codes, about 34.6 bits.

Input normalisation (in the api, and mirrored in the page for display): upper-case, drop everything
that is not a letter (dashes, spaces), then require exactly 8 letters from the alphabet. So
`wdjb mjht`, `WDJB-MJHT` and `wdjbmjht` are the same code; `WDJB-MJH0` is invalid without a lookup.

Uniqueness: `user_code` is unique in the table; generation retries up to 5 times on a collision
(with at most a few hundred live rows, a collision is about 10⁻⁸ per attempt).

**Brute force.** Guessing a code requires a signed-in session (the lookup endpoint is session-only)
and gets at most **10 failed lookups per user per 15 minutes**; the 11th answers 429
`too_many_attempts` until the window has passed. With 100 codes pending at once (far more than this
instance will see), one guess hits with probability 100 / 25.6·10⁹ ≈ 4·10⁻⁹; one account gets 960
guesses a day, ≈ 4·10⁻⁶ per account-day. And a hit gains little: the guesser approves someone
else's CLI *as the guesser*, so the victim's terminal reports "Logged in as mallory", and `setup`
refuses because the workspace's owner differs. The limit is defence in depth.

The limiter is in memory (a map of user id → count and window start, swept on use):
`ponytail:` with several api replicas each allows 10, and a restart resets it; acceptable at
34.6 bits. Upgrade path: a counter column on `users` or a small table.

**Rejected:**
- **6 digits** (`482 913`): easy on phones, but 20 bits; the rate limit would then carry all the weight.
- **Longer codes** (10–12 letters): more typing for the SSH case, for entropy the rate limit already
  makes unnecessary.
- **Rate limiting by IP**: behind Traefik the api sees the proxy; trusting `X-Forwarded-For` needs a
  trusted-proxy setting this instance does not have. Per user is both simpler and tighter.

### 5. Polling, slow_down, expiry and redemption

The CLI polls `POST /oauth/token` with `grant_type=urn:ietf:params:oauth:grant-type:device_code`,
`device_code` and `client_id`. The token endpoint answers by the row's state, in this order:

| Row state | Answer (status 400 unless 200) |
|---|---|
| no row for the hash, or another client | `invalid_grant` |
| `expires_at` passed | `expired_token` |
| polled again less than `interval_seconds` after `last_polled_at` | `slow_down`, and `interval_seconds` += 5 (at most 60) |
| `pending` | `authorization_pending` |
| `denied` | `access_denied` |
| `approved`, user still active | 200, the token pair; the row becomes `redeemed` with `grant_id` |
| `approved`, user disabled meanwhile | `invalid_grant` |
| `redeemed` | `invalid_grant`, and the grant created by the first redemption is revoked |

`last_polled_at` is updated on every poll. `slow_down` is how RFC 8628 lets a server push back on a
client that polls too fast; the client must add 5 seconds to its interval from then on
(`golang.org/x/oauth2`'s `DeviceAccessToken` does that). The redemption runs in one transaction
with the row locked (`SELECT … FOR UPDATE`), so two simultaneous polls cannot both get tokens.

The reuse rule copies the authorization code rule ("A second use of a code SHALL fail and SHALL
revoke the grant created by its first use"): a second redemption means the device code leaked, so
the safe reaction is to kill what the first redemption produced. Cost: if the CLI loses the
200 response to a network error and polls again, the login fails and must be repeated, the same
trade-off the code flow already makes.

The issued grant is an ordinary grant of `katalog-cli`; it appears under Account › Applications as
"Katalog CLI" like a browser login and is disconnected the same way.

### 6. Only `katalog-cli` may use the device grant

The device authorization endpoint answers `unauthorized_client` for every client except the built-in
`katalog-cli`. Dynamic registration keeps accepting only `authorization_code` and `refresh_token`.

Why: the device flow is the grant most exposed to phishing (Decision 8): the attacker starts it and
only needs a victim to approve. Limiting it to the one client whose name the instance itself
vouches for means the approval page never shows an attacker-chosen name like "Katalog Security
Update". MCP clients (Claude Code, opencode, Cursor) run where a browser is and use the code flow.

**Rejected:** a `device` flag on dynamic clients: no client has asked, and it would bring
unverified names onto the most phishable page.

### 7. Scopes and resource: the same as the browser login

The CLI requests `scope=katalog git:write` and `resource=<instance>/api`, exactly like its loopback
login (archived CLI design, Decision 6): `katalog` to call the api, `git:write` to push attempts, the
resource so a token copied out of `credentials.json` into an MCP configuration is refused at `/mcp`.
A device login is therefore indistinguishable from a browser login once tokens exist; refresh,
revocation and `whoami` need no change.

### 8. Phishing and clickjacking

**Phishing** ("consent phishing"): Mallory runs `katalog login --device` herself, gets
`WDJB-MJHT`, and sends Bob "Katalog: confirm your account at
https://www.katalog.acmealias.org/device?user_code=WDJB-MJHT". If Bob approves, Mallory's terminal
gets tokens for Bob's account (api and git push; not credential or admin endpoints, which are
session-only). Mitigations, all on the approval page:

- the code is shown large with "Check that your terminal shows exactly this code": Bob has no
  terminal showing it;
- "Requested 1 minute ago (14:03)": a request Bob did not just make looks wrong; and requests
  expire after 10 minutes, so a phishing link goes stale fast;
- the warning text "Only approve if you started this yourself, just now …";
- the client is always the verified "Katalog CLI" (Decision 6);
- a prefilled code is never approved without a click on Approve.

After the fact, Bob sees the login under Account › Applications and disconnects it.

**Clickjacking** (a hostile site loads `/device?user_code=…` in an invisible frame and tricks Bob
into clicking where Approve is): the approve call is same-origin from inside the frame, so the
api's cross-origin refusal does not help. The page therefore refuses to show the decision buttons
when it is framed (`window.top !== window.self`: it shows "Open this page directly" instead), and
the www dev server sends `X-Frame-Options: DENY` and `Content-Security-Policy: frame-ancestors 'none'`
(Angular's `serve` option `headers` in `frontend/angular.json`). Production serving of `www` must send
the same two headers; recorded in Decision 15.

**Rejected:**
- **Showing the requesting IP address or location**: some providers do it. Here the api sees
  Traefik's address unless a trusted-proxy setting is added, a location needs a GeoIP database,
  and both are wrong often enough (mobile networks, VPNs, SSH jump hosts) to train people to ignore
  them. The code comparison and the request time carry the same signal reliably.
- **Requiring the code to be typed even when prefilled**: protects against a victim clicking a
  phishing link, but the owner's goal is one step, and the honest user clicked the link their own
  terminal opened. The comparison prompt and request time cover the phishing case.

### 9. The approval api and the `/device` page

**Api** (session only; registered in `MountAPI` with `identity.RequireUser` plus a check that refuses
bearer requests with 403 `session_required`, like the token and application endpoints):

```
GET  /api/v1/auth/device/{userCode}
200 {"userCode":"WDJB-MJHT",
     "client":{"clientId":"katalog-cli","name":"Katalog CLI","kind":"builtin"},
     "scopes":[{"scope":"katalog","description":"Use Katalog on your behalf: …"},
               {"scope":"git:write","description":"Push to the repositories you can write to (includes reading them)."}],
     "resource":"https://www.katalog.acmealias.org/api","resourceName":"Katalog (dev) API",
     "requestedAt":"2026-11-25T14:03:12Z","expiresAt":"2026-11-25T14:13:12Z","status":"pending"}

POST /api/v1/auth/device/{userCode}/approve   → 204
POST /api/v1/auth/device/{userCode}/deny      → 204
```

Errors (envelope `{"error":{"code","message"}}`):

| Code | Status | When |
|---|---|---|
| `invalid_user_code` | 404 | malformed, or no row with this code |
| `expired_user_code` | 410 | the row exists but `expires_at` passed |
| `already_decided` | 409 | approve/deny on a row that is not `pending` (GET still answers 200 with its `status`) |
| `too_many_attempts` | 429 | the user's failed-lookup limit (Decision 4) is reached |

Failed lookups (404 and 410) count toward the limit; successful ones do not. The scope sentences and
the resource name come from the same Go functions the consent page uses (`scopeDescription`, and the
"<instance name> API/MCP server" naming in `consentPage`), so the two pages cannot disagree. The
user code travels in the path: it is not a secret (Decision 3), and putting it in a body would make
the GET a POST.

**The page** `www` `/device` (new folder `frontend/projects/www/src/app/pages/device/`), a signed-in
route behind the existing `authGuard`, so a signed-out visitor goes to
`/signin?returnTo=/device?user_code=WDJB-MJHT` and comes back. Built from the shared kit the `ui-kit`
change provides: a `kt-page` "Log in a device" holding one `kt-section`, in the focused centred
layout ui-kit gives the sign-in pages if that layout can be chosen per route, otherwise the normal
signed-in layout. States:

1. **Enter code** (no `user_code` in the URL, or after an invalid one): a `kt-field` "Code from your
   terminal" with `autocomplete="off"`, `autocapitalize="characters"`, `spellcheck="false"`, a
   primary `ktAction` "Continue". Submitting looks the code up.
2. **Confirm** (lookup answered `pending`): the code large in the mono face, letter-spaced, then
   "Check that your terminal shows exactly this code.", a `kt-props` list (Application, Account,
   Access with one line per scope sentence, For, Requested as relative and absolute time), a warning
   `kt-notice` with the text of Decision 8, and the buttons: neutral "Deny", primary "Approve".
3. **Done**: "Your terminal is logged in. You can close this page." or, after Deny, "Denied. Your
   terminal will report that the login was refused." The `user_code` is removed from the address
   (`history.replaceState`) so a reload does not show a stale request.
4. **Problems**: `expired_user_code` → "This code has expired. Run the command in your terminal
   again."; `already_decided` → "This request was already approved or denied."; `too_many_attempts`
   → "Too many wrong codes. Wait a few minutes and try again."; `invalid_user_code` → field error
   "No login request has this code. Check it against your terminal." These sentences go into the
   shared code → message map (`messages.ts`), like every other api code.
5. **Framed**: only "Open this page directly in your browser." (Decision 8).

With `?user_code=` present the page looks the code up immediately on load (a GET, safe to repeat).

**Rejected:**
- **A server-rendered Go page** at `/oauth/device`, like the consent page: consistent with consent
  and independent of the Angular app. But it would need its own sign-in hand-off and styling, while
  `/device` on www gets the signed-in guard, the session, the error presentation and the kit for free,
  and the short URL `https://www.katalog.acmealias.org/device` is what a person types on a phone.
  The consent page is server-rendered because MCP clients send browsers to `/oauth/authorize`
  directly; the device page is reached by a URL the CLI prints, so www can own it.
- **Approval through the consent page** (`/oauth/authorize?device=…`): mixes two flows in one
  handler whose error rules (redirect vs. error page) do not apply to the device flow.

### 10. CLI: `katalog login --device`, the automatic choice, and `katalog setup`

**Device login** (`backend/internal/cli/oauth.go`, new `deviceLogin`): `golang.org/x/oauth2`
already implements the client side: `oauth2.Config{ClientID: "katalog-cli", Endpoint:
{DeviceAuthURL, TokenURL, AuthStyle: oauth2.AuthStyleInParams}, Scopes: ["katalog","git:write"]}`,
`cfg.DeviceAuth(ctx, oauth2.SetAuthURLParam("resource", instance+"/api"))`, then
`cfg.DeviceAccessToken(ctx, resp)`, which sleeps `interval`, handles `authorization_pending` and
`slow_down` (+5 s) and stops at the response's expiry. The metadata check (issuer equals instance)
is the same as today; the metadata must name `device_authorization_endpoint`, or `--device` fails
with code `device_unsupported` (exit 1). Output on stderr, as in the worked example; with
`--no-browser` nothing is opened. Denied or expired → `login_failed`, exit 3, nothing stored.
Success continues exactly like the browser login: `GET /api/v1/me`, store, revoke a replaced
refresh token, `current` = this instance.

**Automatic choice** for plain `katalog login` (new `chooseFlow`): device flow when any of

- `SSH_CONNECTION` or `SSH_TTY` is set (the browser, if any, is on another machine);
- `WSL_DISTRO_NAME` is set (the Windows browser may not reach WSL's `127.0.0.1`, depending on WSL's
  networking mode);
- on Linux and the BSDs, neither `DISPLAY` nor `WAYLAND_DISPLAY` is set (no graphical session);
- listening on `127.0.0.1:0` fails;

and the metadata names a device endpoint; otherwise the loopback browser flow as today. The CLI
prints one line saying which it chose and why ("No local browser (SSH session); logging in with a
code instead."). `--device` forces the device flow; `--device` and `--with-token` exclude each other.

**Browser opening** gains WSL: `wslview <url>`, else `explorer.exe <url>` (explorer returns exit
code 1 even on success, so the result is ignored as all opener errors are). On Linux and the BSDs
the CLI does not try `xdg-open` at all over SSH or without `DISPLAY`/`WAYLAND_DISPLAY`: `xdg-open`
starts fine there and then fails silently, so the CLI would print "Opened your browser." when
nothing opened (seen in the end-to-end run).

**`katalog setup [<owner>/<workspace> [<dir>]]`** (new `backend/internal/cli/cmd_setup.go`), flags
`--instance`, `--no-browser`, `--json`:

0. **git preflight**: before anything else, the git check of Decision 20 (`git_missing` /
   `git_too_old`, exit 1, nothing changed). The script already checked; this is the safety net for
   a CLI run on its own.

1. **Login**: if the credentials file has an entry for the instance and `GET /api/v1/me` succeeds
   (refreshing as usual) → "Already logged in to … as bob." Otherwise the device login above.
   `setup` always uses the device flow, not the automatic choice: the page's "What this does" text
   promises "you confirm a code in your browser", and one behaviour is easier to explain than a
   heuristic.
2. **Owner check** (with a workspace): if `<owner>` differs from the logged-in handle → code
   `wrong_account`, exit 1: "bob/my-go-workspace belongs to bob, but the CLI is logged in to … as
   alice. Run `katalog logout --instance …` and run the setup again." Nothing else is changed.
3. **git**: the `setup-git` logic; "Configured git …" or "git already uses katalog for …".
4. **Workspace** (with a workspace): `GET /api/v1/workspaces`, the entry whose `name` is `<name>`;
   none → `not_found`, exit 1, "You have no workspace bob/my-go-workspace on …". `generatedCommit`
   null → warning "the workspace has not been generated yet; regenerate it on its page", and the
   clone continues.
5. **Clone** into `<dir>` or `./<name>`: if the directory exists and is a git repository whose
   `origin` is the workspace's `cloneUrl` → skipped with a message; if it exists and is anything
   else except an empty directory → `dir_exists`, exit 1, untouched. Otherwise cloned like every CLI
   clone (credential helper in the repository's own config, `GIT_TERMINAL_PROMPT=0`).
6. **Final line**: `Done. Open <absolute dir> in <agent title> and say: "start a kata".`
   Without a workspace: `Done. Create a workspace at <public URL>/workspaces/new, then run katalog
   setup <owner>/<name>.`
7. **PATH warning**: if `katalog` is not found on `PATH` (`exec.LookPath`), a warning that git needs
   it there for `!katalog git-credential`, naming the directory of the running binary.
8. **Version note**: if the instance reports a `cliVersion` different from this binary's, one line
   naming it and the install command (Decision 13).

`--json` prints one value: `{"instance","handle","login":"existing"|"new","git":"configured"|"unchanged",
"workspace":<api object>|null,"dir":<absolute path>|null,"cloned":true|false}`; device instructions
stay on stderr. Exit codes are the existing ones (3 for a refused or expired login, 4 for an
unreachable instance).

**Rejected:**
- **Making the device flow the only login**: one flow is simpler, but on a desktop the loopback
  login needs no code comparison and is already specified and tested. Kept as the default where it
  works.
- **`katalog setup` cloning by building the URL from `<owner>/<name>`** without the api: saves one
  request, but then the agent name for the final line and the "not generated yet" warning are lost,
  and a typo surfaces as git's "repository not found" instead of a Katalog message.
- **`setup` pulling an existing clone**: "already cloned → skip" is what the owner asked for, and a
  pull can fail on local changes in the middle of a setup. The message says `git pull` updates it.

### 11. Serving binaries from the instance

The api serves, from the directory `KATALOG_DOWNLOADS_DIR` (new, api only, **required**: unset or not
an existing directory, the api refuses to start naming the variable; see Decision 20 for why it is
not optional):

```
$KATALOG_DOWNLOADS_DIR/
  katalog/
    current                                   one line: dev-20261125T101200-a1b2c3d
    dev-20261125T101200-a1b2c3d/
      katalog-linux-amd64
      katalog-linux-arm64
      katalog-darwin-amd64
      katalog-darwin-arm64
      SHA256SUMS                              "<hex>  katalog-linux-amd64" per line (sha256sum format)
    dev-20261125T094512-9e8d7c6/              an older build, kept for scripts already in flight
      …
```

Routes on the root mux (`backend/internal/downloads/handler.go`, mounted in `backend/cmd/api/main.go`):

| Route | Answer |
|---|---|
| `GET /install.sh` | 200 the rendered script (Decision 12), `text/plain; charset=utf-8`, `Cache-Control: no-cache`, `X-Content-Type-Options: nosniff`; 503 with a one-line text when no build is current |
| `GET /downloads/katalog/{version}/{file}` | 200 the file via `http.ServeContent` (ranges, `Last-Modified`), `application/octet-stream` for binaries, `text/plain` for `SHA256SUMS`, `Cache-Control: public, max-age=31536000, immutable`; 404 for anything else |

`{version}` must match `^[0-9A-Za-z][0-9A-Za-z._+-]{0,63}$` and name an existing directory; `{file}`
must be one of the five names. Nothing else is ever opened, so there is no path traversal surface.
Any retained version is served, not only `current`: a script rendered a second before a new build
switched `current` still finds its binary.

A build is **current** when `katalog/current` names a version whose directory has a `SHA256SUMS`
listing all four binaries and all four files exist. Otherwise there is no current build:
`/install.sh` answers 503, `GET /api/v1/instance` reports `cliVersion` and `installScript` as `null`,
and the api logs one error per request explaining which part is missing. The store reads these
small files on each request (they are a few hundred bytes), so a dev rebuild needs no api restart.

The served `text/plain` type for `/install.sh` is deliberate: opening the URL in a browser shows the
script instead of downloading it, which is the "read it first" path (Decision 14).

**Rejected:**
- **GitLab releases or the package registry** on `gitlab.rand0m.me`: ties every instance to that
  server, and a self-hosted instance in a closed network could not install its own CLI. Serving from
  the instance also guarantees the CLI matches the api it talks to.
- **A separate static file server** (nginx/caddy container): another deployment and routing for five
  files the api can serve with `http.ServeContent`, and the script must be rendered with the public
  URL and checksums anyway.
- **Embedding the binaries in the api binary** (`go:embed`): four ~10 MB binaries inside the api make
  every api build cross-compile the CLI and quadruple its size; a directory keeps the two builds
  independent.
- **`/downloads/katalog/latest/…`**: a moving URL is uncacheable and races with rebuilds; the script
  already carries the exact version.

### 12. The install script

`backend/internal/downloads/install.sh.tmpl`, rendered with Go's `text/template` from four values:
`.Instance` (the public URL), `.Version`, and `.Sums` (platform → hex). Every value is checked
against a strict pattern before rendering (URL from configuration, version by the pattern above, sums
64 hex characters) and placed in single quotes, so nothing in them can break out into shell code.

Structure (abridged; the real file adds help text and comments):

```sh
#!/bin/sh
# Katalog CLI installer for https://www.katalog.acmealias.org
#   curl -fsSL https://www.katalog.acmealias.org/install.sh | sh                           install the CLI
#   curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- <owner>/<workspace> [dir]
# To read it first: curl -fsSL https://www.katalog.acmealias.org/install.sh -o katalog-install.sh
set -eu

instance='https://www.katalog.acmealias.org'
version='dev-20261125T101200-a1b2c3d'
sum_linux_amd64='9f2c…'   # and three more

say() { printf '%s\n' "$*"; }
die() { printf 'katalog installer: %s\n' "$*" >&2; exit 1; }
has() { command -v "$1" >/dev/null 2>&1; }

platform() { … }      # uname -s/-m → linux|darwin, amd64|arm64; Rosetta check on macOS
fetch() { … }         # curl -fsS -o "$2" "$1", else wget -q -O "$2" "$1"
sha256() { … }        # sha256sum, else shasum -a 256
ask() { … }           # yes/no on /dev/tty; returns "no" when there is no terminal
install_bin() { … }   # skip if same version; download to temp, verify, chmod, mv
fix_path() { … }      # PATH check, optional rc-file line

main() {
  workspace=${1-}; dir=${2-}
  # validate workspace as <owner>/<name> with the repository name rules
  …
  install_bin
  fix_path
  PATH="$bindir:$PATH"; export PATH
  if [ -z "$workspace" ]; then
    say "Next: katalog login --instance $instance"; exit 0
  fi
  exec "$bindir/katalog" setup --instance "$instance" "$workspace" ${dir:+"$dir"} </dev/null
}

main "$@"
```

Each part and why:

- **Nothing runs before the last line.** All work is in functions; the only top-level command after
  the assignments is `main "$@"`. If the download is cut off halfway, `sh` has only received
  function definitions and runs nothing. This is the standard defence against a truncated `curl | sh`.
- **Platform**: `uname -s` `Linux` → `linux`, `Darwin` → `darwin`; `MINGW*|MSYS*|CYGWIN*` → "Windows
  is not supported yet; run this in WSL"; anything else fails naming it. `uname -m` `x86_64|amd64` →
  `amd64`, `aarch64|arm64` → `arm64`. A macOS shell running under Rosetta reports `x86_64`;
  `sysctl -n sysctl.proc_translated` = `1` then selects `arm64`. WSL is Linux.
- **Preflight** (`preflight()`, the first thing `main` does, before any download or file change;
  Decision 20): the commands the script itself uses (`uname`, `mkdir`, `chmod`, `mv`, `rm`,
  `mktemp`), `curl` or else `wget` (Alpine and busybox systems have only `wget`), `sha256sum` (Linux)
  or else `shasum -a 256` (macOS) — with neither the script stops, it never skips verification —
  and `git` at version 2.11 or newer, **always**, with or without a workspace argument: the CLI is
  useless without git. Each missing tool fails with a sentence naming it and exits 1; a missing or
  old git prints a platform-specific hint (Decision 20). Nothing has been written at that point.
- **Install directory**: `$KATALOG_INSTALL_DIR`, else `$HOME/.local/bin` (the XDG convention for
  per-user executables, on `PATH` by default on Fedora and on Ubuntu after the next login). No `sudo`,
  ever: the CLI is per user and its credentials are per user.
- **Already installed**: if `<dir>/katalog version` prints exactly `katalog <version>`, the download
  is skipped. A different version (older or newer) is replaced: the instance's version is the right
  one for that instance.
- **Download and verify**: into `mktemp "<dir>/.katalog.XXXXXX"` (the same filesystem, so the final
  `mv` is an atomic rename and a running `katalog` is never half-overwritten), then compare the
  checksum with the embedded value; on mismatch delete the temp file and fail with both values.
  A `trap` removes the temp file on any exit.
- **Another `katalog` on PATH**: if `command -v katalog` finds a different file (an old
  `~/go/bin/katalog`), a warning names both and which one wins.
- **PATH**: if the install directory is not in `$PATH`, the script asks on the terminal "Add it in
  ~/.bashrc? [Y/n]" and appends one line marked `# added by the Katalog installer`
  (`export PATH="$HOME/.local/bin:$PATH"`); the rc file is chosen from `$SHELL`: `zsh` → `~/.zshrc`,
  `bash` → `~/.bashrc` (macOS: `~/.bash_profile`), `fish` → `~/.config/fish/conf.d/katalog.fish`
  with `fish_add_path`, anything else → `~/.profile`. A re-run finds the exact line and adds nothing
  (matching the line rather than only the marker lets a different `KATALOG_INSTALL_DIR` get its own
  line); the line says `$HOME/…` when the directory is under `$HOME`. An install directory whose name
  contains `"`, `\`, `$` or a backtick is never written into an rc file (the script warns instead),
  and `KATALOG_INSTALL_DIR` must be an absolute path. Without a
  terminal, or on "n", it only prints the line to add. Either way it exports the directory on its
  own `PATH` before handing over, because git (started by `katalog setup`) must find `katalog` for
  the credential helper.
- **Prompts never read from stdin.** In `curl … | sh`, standard input *is* the script. A `read`
  from stdin would swallow the rest of the script as the answer. `ask` therefore reads from
  `/dev/tty`, the controlling terminal, and first checks it can be opened
  (`(exec </dev/tty) 2>/dev/null`); in CI or a pipe without a terminal there is no prompt and the
  answer is "no". `KATALOG_INSTALL_YES=1` answers yes without asking (for scripted machines).
  `katalog setup` is started with `</dev/null` so it cannot read the pipe either; it needs no input
  (the device flow happens in the browser).
- **Hand-off**: `exec` replaces the script with `katalog setup`, so Ctrl-C and the exit code are the
  CLI's.
- **No token anywhere in the script**: the script has no secrets, takes none, and passes none on;
  the token arrives in the token endpoint's response body inside the CLI and goes only into
  `credentials.json`.

**Rejected:**
- **`sudo` install to `/usr/local/bin`**: needs a password prompt inside a pipe, changes the system
  for a per-user tool, and is what makes "curl | sudo sh" frightening.
- **Editing rc files without asking** (rustup asks; some installers do not): surprising, and wrong for
  people who manage dotfiles. Asking costs one keystroke.
- **Fetching `SHA256SUMS` in the script** instead of embedding the sums: same origin, same TLS
  connection trust, one more request and a parsing step; and the embedded sums can never be from a
  different version than the embedded version string. `SHA256SUMS` is still served for people
  downloading by hand.
- **Bash-only features** (`[[ ]]`, arrays, `pipefail`): Debian's and Ubuntu's `sh` is `dash`,
  Alpine's is busybox `ash`.

### 13. Versions

**Stamping.** `backend/internal/cli` gets `var version string`, set at build time with
`-ldflags "-X gitlab.rand0m.me/share/katalog/backend/internal/cli.version=<v>"`. `buildVersion()`
returns it when set, else the module version from `debug.ReadBuildInfo()` (what `go install …@v1.2.3`
produces), else `dev`. Dev builds are named `dev-<UTC yyyymmddTHHMMSS>-<short commit>[-dirty]`,
computed on the host by `development/dev`, e.g. `dev-20261125T101200-a1b2c3d`. A release build uses
its tag, e.g. `v0.3.0`.

**What the instance serves** is the version in `katalog/current`, reported as `cliVersion` by
`GET /api/v1/instance` (null when none) together with `installScript` (`<public URL>/install.sh`,
null when none).

**`katalog version`** stays offline and instant: `katalog dev-20261125T101200-a1b2c3d`. The
installer relies on that (Decision 12). `katalog version --check` additionally resolves the instance
as every command does and reads `GET /api/v1/instance`:

```
$ katalog version --check
katalog v0.3.0
https://www.katalog.acmealias.org serves katalog v0.4.0. To update: curl -fsSL https://www.katalog.acmealias.org/install.sh | sh
```

`--json`: `{"version":"v0.3.0","instance":{"url":"…","cliVersion":"v0.4.0"}}`. `katalog setup`
prints the same note when versions differ (it talks to the instance anyway).

**Rejected:** a version check on every command (like some CLIs' "a new version is available"
banners): an extra request per command, noise in agents' output, and the instance does not
promise backward compatibility yet in a way a nag would encode.

### 14. What `curl | sh` and the checksum do and do not protect

Piping a script from the internet into a shell is controversial, so the trade-off is written down.

- **Trust**: running the script trusts the instance (its TLS certificate and its server) exactly as
  much as running the CLI binary it installs does, and that binary will hold the learner's tokens.
  Downloading the script first, reading it and then running it adds a chance to read 150 lines, not
  a different trust root. The page offers that path in "What this does":
  `curl -fsSL https://www.katalog.acmealias.org/install.sh -o katalog-install.sh`, `less
  katalog-install.sh`, `sh katalog-install.sh bob/my-go-workspace`.
- **The checksum protects against**: a corrupted or truncated binary download (the binary request is
  separate from the script request), a cache or proxy serving a stale file for the versioned URL,
  and a binary and script of different versions.
- **The checksum does not protect against** a compromised instance: whoever can change the binary
  on the server can change the script and its embedded sums. Only a signature checked against a key
  the learner already has would, and on first install there is no such key (the script that would
  carry it comes from the same server). Signing is therefore a non-goal; it becomes meaningful with
  self-update (a later change), where the installed CLI can verify the next binary with a key it
  already contains.
- **Truncation of the script itself**: handled by the function structure (Decision 12).
- **Secrets**: none in the command, the script, URLs or process arguments; the device flow keeps the
  token in a response body (Decision 12).
- **`-L` and redirects**: the script's own requests use `curl -fsS` without `-L`: the URLs are
  exact and a redirect would be a misconfiguration to surface, not follow. The page's one-liner keeps
  `-L` so an apex-domain redirect (`https://katalog.acmealias.org` → `www`) still works.

### 15. `KATALOG_CLI_INSTALL`, the instance information, and production

**`KATALOG_CLI_INSTALL` is kept, with a derived default.** It remains "the command that installs the
CLI alone", rendered into `AGENTS.md` and returned as `cliInstall`. Its default becomes
`curl -fsSL <public URL>/install.sh | sh`, always (Decision 20: there is no `go install` fallback).
For `https://www.katalog.acmealias.org` that is
`curl -fsSL https://www.katalog.acmealias.org/install.sh | sh`.

An explicit value still wins (an operator with a Homebrew tap can say `brew install …`). This is a
default derived from the public URL, not from the profile, so the platform rule "profiles choose
defaults only" is untouched.

Why not delete it: the workspace templates need *some* install line for agents, and the operator
override costs nothing. Why not make
the workspace page use it for the one-liner: the one-liner adds the workspace argument and the setup;
`cliInstall` is the install-only line. The page uses `installScript` for the one-liner and `cliInstall`
in the manual steps.

**Effect on existing workspaces**: the rendered install line changes, so every workspace generated
before reports `outdated: true` once ("Newer templates are available"), and regeneration rewrites
`AGENTS.md`. Intended: their `AGENTS.md` should stop telling agents to `go install`.

**Instance information** (`GET /api/v1/instance`) gains `cliVersion` and `installScript`, both
`null` while the downloads directory holds no current build (a misconfigured instance; the page then
shows the step-by-step list, whose first step is still `cliInstall`, which fails at the 503 with the
operator message rather than suggesting another way).

**Production** (brief; there is no production image yet): the api image's build gets a stage that
cross-compiles the four binaries with the release tag as version (the same `go build` line as dev,
Decision 16), writes `SHA256SUMS` and `current` into `/usr/share/katalog/downloads/katalog/`, and the
runtime stage copies that tree and sets `KATALOG_DOWNLOADS_DIR=/usr/share/katalog/downloads`. The
production router must send `/install.sh` and `/downloads/` on the public host to the api, and the
`www` static serving must send `X-Frame-Options: DENY` and `frame-ancestors 'none'` (Decision 8).

### 16. Development stack

- **`development/dev downloads`** (new command): computes the version on the host
  (`dev-$(date -u +%Y%m%dT%H%M%S)-$(git rev-parse --short HEAD)` plus `-dirty` when `git status
  --porcelain` is non-empty; on the host because the tools container runs as another user and git
  refuses foreign-owned repositories), then in the tools container, for each of `linux darwin` ×
  `amd64 arm64`:
  `CGO_ENABLED=0 GOOS=… GOARCH=… go build -trimpath -ldflags "-s -w -X gitlab.rand0m.me/share/katalog/backend/internal/cli.version=$v" -o /app/development/data/downloads/katalog/$v/katalog-$os-$arch ./cmd/katalog`,
  then `sha256sum katalog-* > SHA256SUMS` in that directory, then writes `current` through a temp
  file and `mv` (so the api never reads a half-written pointer), and deletes all but the three
  newest version directories. Prints the version and `https://www.<domain>/install.sh`.
- **`development/dev up`** runs `downloads` first when `development/data/downloads/katalog/current`
  does not exist, so a fresh stack's workspace page works.
- **Compose** (`development/docker-compose.yml`, service `api`): `KATALOG_DOWNLOADS_DIR:
  /var/lib/katalog/downloads` and the volume `../development/data/downloads:/var/lib/katalog/downloads:ro`
  (the path relative to the compose file, as the other mounts are written); a Traefik router
  `katalog-downloads` with rule ``Host(`www.${BASE_DOMAIN}`) && (Path(`/install.sh`) || PathPrefix(`/downloads/`))``
  to `katalog-api`. Traefik picks the longer rule over the `ui` catch-all, as it already does for
  `/api`.
- **`docs/development.md`**: a section "CLI downloads and the installer": the layout, `dev downloads`,
  trying the one-liner against the local stack, and that `dev cli` still builds a `dev` binary for
  quick runs.

### 17. The workspace page

The section "Next steps" becomes "Set up on your computer" (a `kt-section`), with three parts:

```
Set up on your computer                                                     (kt-section, icon terminal)

Run this in a terminal on the computer you code on (Linux, macOS, or WSL on Windows):
┌──────────────────────────────────────────────────────────────────────────────────────┐
│ $ curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- bob/my-go-workspace  [⧉] │  kt-copy-command
└──────────────────────────────────────────────────────────────────────────────────────┘
Then open the folder my-go-workspace in Claude Code and say: "start a kata".

▸ What this does                                                          <details>
    1. Downloads the katalog CLI for your system from this site and checks its checksum.
    2. Installs it into ~/.local/bin (no sudo) and offers to add that folder to your PATH.
    3. Logs the CLI in: your browser opens a page where you confirm a code shown in the terminal.
    4. Lets git use the CLI for this site, so git clone and git push just work.
    5. Clones this workspace into ./my-go-workspace.
    Running it again skips what is already done.
    To read the script first:  [curl -fsSL …/install.sh -o katalog-install.sh]  then  [sh katalog-install.sh bob/my-go-workspace]

▸ Set it up step by step instead                                          <details>
    1. Install the CLI       [curl -fsSL https://www.katalog.acmealias.org/install.sh | sh]   (cliInstall)
    2. Log in                [katalog login --instance https://www.katalog.acmealias.org]
    3. Let git use the CLI   [katalog setup-git]
    4. Clone the workspace   [git clone https://www.katalog.acmealias.org/git/bob/my-go-workspace.git]
    5. Open the folder in Claude Code.
```

`<details>`/`<summary>` are native, keyboard-operable disclosures; no kit component is needed. The
one-liner's URL is `instance.installScript`; the workspace reference is `w.owner + '/' + w.name`.
When `installScript` is `null` (no CLI build published yet) the section shows only the step-by-step
list, open. Neither part ever mentions Go or `go install` (Decision 20). `shared/models.ts`'s `Instance` gains `cliVersion: string | null` and
`installScript: string | null`.

### 18. Testing

- **oauth** (`device_test.go`, against the test database like the other oauth tests): device
  authorization answers and errors (unknown client 401, dynamic client `unauthorized_client`,
  foreign resource `invalid_target`, scope normalisation); user code format and uniqueness retry;
  every row of the poll table in Decision 5 including `slow_down` raising the interval and the reuse
  revocation; two concurrent polls on an approved row yield exactly one token pair; metadata lists
  the endpoint and grant type; sweep deletes old rows.
- **approval api** (`device_approval_test.go`): lookup with `wdjb mjht` normalises; 404/410/409;
  the 11th failed lookup within the window is 429 and a success does not count; bearer request → 403
  `session_required`; approve then poll → tokens for the approving user; deny then poll →
  `access_denied`.
- **downloads** (`backend/internal/downloads/*_test.go`, temp directories): no `current` → 503 and
  null fields; incomplete `SHA256SUMS` → no current build; file route serves bytes with the cache
  header; `../`, unknown file names and unknown versions → 404; rendered script passes `sh -n`; a
  value that fails its pattern is never rendered.
- **installer end to end** (`backend/internal/downloads/install_test.go`, skipped when `sh` is
  missing): an `httptest` server serves the rendered script and a fake "binary" (a shell script that
  prints `katalog <version>` for `version` and records its arguments for `setup`) with its real
  checksum; the test runs `sh install.sh bob/my-go-workspace` with `HOME` and `KATALOG_INSTALL_DIR` in
  a temp dir and `PATH` limited to a directory of shims (including a fake `git` answering
  `git version 2.43.0`), and checks: binary installed and executable,
  `setup --instance <url> bob/my-go-workspace` recorded, stdin was not the script; a second run
  prints "already installed" and does not download (server counts requests); a wrong checksum fails
  and leaves no file; no terminal → no rc file written; a `curl` shim wrapping `wget` covers the curl
  branch. **Preflight** (Decision 20): with a `PATH` lacking `git`, with a fake `git` reporting
  `git version 2.10.0`, and with neither `sha256sum` nor `shasum`, the script exits non-zero, prints
  the named tool (and the git hint), makes no download request and leaves `KATALOG_INSTALL_DIR` and
  `HOME` empty. Runs in the go-dev image (busybox `ash`), which is the strictest `sh` likely to be met.
- **CLI** (`internal/cli`): device login against the fake AS (pending ×2, slow_down, success;
  denied → exit 3; expired → exit 3; metadata without the endpoint + `--device` → exit 1);
  `chooseFlow` table (SSH, WSL, no display, display, listen failure); the git preflight with a fake
  `PATH` (no git → `git_missing`; a fake `git` printing `git version 2.10.0` → `git_too_old`; both
  with the hint, exit 1, nothing written); `setup` against the fake api:
  fresh (device login, git config, clone, final line with agent title), second run (all skipped),
  wrong account (exit 1, nothing changed), unknown workspace, existing foreign directory, `--json`
  shape; `version` with and without `--check`.
- **www** (late wave): `/device` page specs (prefilled code looks up on load; Approve posts and
  shows done; `expired_user_code` message; framed → no buttons); workspace page specs (one-liner
  with `owner/name` when `installScript` is set; only steps when `null`).
- **On the stack** (last group): the one-liner in a throwaway `debian:stable-slim` container (curl,
  git installed) against `https://www.katalog.acmealias.org`, approval in a real browser, re-run.

### 19. Code layout

```
backend/migrations/00010_device_authorizations.sql
backend/internal/oauth/
  device.go             DeviceAuthorization model, POST /oauth/device_authorization, user codes, sweep
  device_token.go       the device_code grant in the token endpoint (called from token.go's switch)
  device_approval.go    GET/POST /api/v1/auth/device/{userCode}..., failed-lookup limiter
  metadata.go, routes.go, token.go, models.go, secret.go (prefix katalog_dc_)   small changes
backend/internal/downloads/
  store.go              Current(): read katalog/current and SHA256SUMS, validate
  handler.go            /install.sh, /downloads/katalog/{version}/{file}
  install.sh.tmpl       the script (go:embed)
backend/internal/config/config.go     KATALOG_DOWNLOADS_DIR (required), KATALOG_CLI_INSTALL default from the public URL
backend/internal/instance/instance.go cliVersion, installScript
backend/cmd/api/main.go               wire store and routes
backend/internal/cli/
  oauth.go              deviceLogin, metadata field device_authorization_endpoint
  cmd_auth.go           --device, chooseFlow
  cmd_setup.go          katalog setup
  cli.go                version var, version --check, WSL opener
  git.go                git preflight (git_missing, git_too_old, platform hint)
frontend/projects/www/src/app/pages/device/       (late wave)
frontend/projects/www/src/app/pages/workspace/    (late wave)
development/dev, development/docker-compose.yml, docs/development.md
```

### 20. Go is never assumed; every tool is checked before anything changes

The learner's machine is assumed to have a POSIX `sh`, `curl` (or `wget`), a SHA-256 tool and the
basic file utilities — and git, which a Katalog learner needs anyway, but which is *checked*, not
assumed. Go is never assumed: a beginner taking a Python kata has no reason to have it.

**No learner-facing `go install`.** Before this change the install hint defaulted to
`go install gitlab.rand0m.me/share/katalog/backend/cmd/katalog@latest`, so every generated
`AGENTS.md` told the agent to install Go first. Now:

- `KATALOG_CLI_INSTALL` defaults to the install script line, always (Decision 15);
- downloads are part of every deployment: `KATALOG_DOWNLOADS_DIR` is required by the api. A
  deployment without a published build still starts, but `GET /install.sh` answers 503 with
  `No katalog CLI build is published on this instance yet. Ask its operator to publish one.` —
  a clear server-side failure, not a hint to use Go;
- the workspace page, the CLI's messages and the workspace core templates
  (`backend/internal/workspaces/core/`) never mention Go or `go install`; `go install` stays only in
  `docs/development.md`, for people working on Katalog itself.

**Preflight in the script, safety net in the CLI.** `install.sh` runs `preflight()` before it
downloads or writes anything:

```
$ curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- bob/my-go-workspace
katalog installer: git is required but was not found.
  Install it with:  sudo apt install git
$ echo $?
1
```

The hint depends on the platform: macOS `xcode-select --install` (or `brew install git`);
Linux by `ID`/`ID_LIKE` in `/etc/os-release`: Debian/Ubuntu `sudo apt install git`, Fedora
`sudo dnf install git`, Arch `sudo pacman -S git`; anything else
`https://git-scm.com/downloads`. A git older than **2.11** fails the same way ("git 2.10.0 is too
old; katalog needs 2.11 or newer", plus the hint to upgrade). 2.11 is what the CLI actually uses:
`git status --porcelain=v2` (2.11) and resetting the credential helper list with an empty value
(2.9). The 2.31 mentioned in the git-hosting design is the *server's* `GIT_CONFIG_COUNT`, not the
client's. The same preflight names any missing tool the script itself uses (`curl`/`wget`,
`sha256sum`/`shasum`, `uname`, `mkdir`, `mktemp`, `chmod`, `mv`, `rm`); a missing SHA-256 tool
stops the script rather than skipping the checksum.

The CLI repeats the git check (`backend/internal/cli/git.go`, run first by `setup`, `setup-git`,
`start` and every clone path): `git_missing` or `git_too_old`, exit 1, with the same platform hint
(chosen with `runtime.GOOS` and `/etc/os-release`). The script's check is the early exit before
anything is downloaded; the CLI's is the safety net for a CLI run on its own or a git removed later.

**Rejected:**
- **Keeping `go install` as the fallback when downloads are not configured**: it was the only way a
  misconfigured instance could still hand out the CLI, but the price is a learner-facing path that
  silently requires a Go toolchain. A 503 naming the operator's job is the honest failure.
- **Checking git only with a workspace argument** (the earlier draft): the CLI cannot do anything
  useful without git (`start`, `submit` and the credential helper all need it), so installing it on
  a git-less machine only postpones the error.
- **Installing git from the script**: needs `sudo` and a package manager per distribution; the
  script stays a per-user, no-`sudo` installer.

## Risks / Trade-offs

- [Consent phishing through the device flow] → code comparison, request time, 10-minute expiry,
  warning text, verified client only (Decision 8); disconnect under Applications afterwards.
- [Clickjacking of `/device`] → frame check in the page and anti-framing headers on the dev server;
  production serving must add them (Decision 15).
- [`curl | sh` trusts the instance completely] → stated, with the read-first path on the page; the
  checksum protects transfer integrity only (Decision 14).
- [In-memory rate limit is per process and resets on restart] → 34.6-bit codes make it defence in
  depth; `ponytail:` upgrade to a stored counter.
- [`~/.local/bin` not on PATH breaks `git push` later] → the installer offers the rc line and
  exports it for its own run; `katalog setup` warns when `katalog` is not on PATH.
- [macOS Gatekeeper blocks unsigned binaries] → files downloaded by `curl` do not get the
  `com.apple.quarantine` attribute, so Gatekeeper does not check them; a learner who downloads the
  binary through Safari by hand will be blocked and must use the script. Notarisation is a non-goal.
- [Every existing workspace turns `outdated` once] → intended (Decision 15); regeneration is one click.
- [Device code lost after approval (network error on the 200)] → reuse revokes the grant; the user
  runs the command again (same trade-off as authorization codes).
- [Dev downloads take a few seconds of cross-compiling on `dev up`] → only when none exist; `dev cli`
  remains for quick local builds.

## Migration Plan

Deploy the api with migration `00010` (applied at startup as usual). `KATALOG_DOWNLOADS_DIR` is now
required, so every deployment must provide the directory (dev: `development/dev downloads`, run by
`dev up` when missing; production: the image stage of Decision 15) and route `/install.sh` and
`/downloads/` to the api. Populate the directory before switching traffic: the script answers 503
until a build is current, and the workspace page falls back to the step-by-step list whenever
`installScript` is `null`. Existing CLI installations keep working; they gain `--device` and `setup`
when reinstalled. Rollback: redeploy the previous api; the device table can stay.

## Open Questions

None. Two choices were put to the owner and decided as proposed (2026-11-26):

- **Login flow choice: decided, keep both.** Plain `katalog login` keeps the loopback browser login
  where a local browser exists and switches to the device flow by itself over SSH, under WSL, without
  a display, or when no local port can be opened (Decision 10); `--device` forces the device flow,
  and `katalog setup` always uses it. Rejected: the device flow everywhere. It would give one login
  path to explain, but costs desktop users a code to compare and a second browser tab for no gain.
- **PATH line: decided, offer on a terminal.** The installer offers, on a terminal and defaulting to
  yes, to append the `PATH` line to the shell's rc file; without a terminal it never writes an rc file
  and only prints the line (Decision 12). Rejected: never touching rc files. That is the more
  conservative choice, but leaves most first-time users with a `katalog: command not found` in the
  next shell.
