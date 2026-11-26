All paths are relative to the repository root. Read `design.md` first: the seam between script and
CLI (Decision 1), the argument (2), the device grant, its table and user codes (3–7), phishing and
framing (8), the approval api and `/device` page (9), the CLI (10), downloads (11), the script (12),
versions (13), the security notes (14), `KATALOG_CLI_INSTALL` and production (15), the dev stack
(16), the workspace page (17), tests (18), the file layout (19) and the tool preflight with no Go
assumed (20). Each group ends green:
`development/dev check` and `development/dev test`, and from group 8 on also
`development/dev ui-check`. **No new dependencies**: `golang.org/x/oauth2` (already direct) provides
`DeviceAuth`/`DeviceAccessToken`.

**The frontend groups (8, 9) start only after the `ui-kit` work (archived as
`openspec/changes/archive/2026-11-25-ui-kit/`) has fully landed in `frontend/`**:
they build on its components (`kt-page`, `kt-section`, `kt-props`, `kt-field`, `kt-notice`,
`kt-copy-command`, `button[ktAction]`) and on its layouts, and must not touch `frontend/` while
ui-kit edits are still in flight.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 oauth: device table, device authorization, device_code grant, metadata (opus)
         2 downloads: config, store, /install.sh and /downloads/, instance fields, install hint (opus)
         3 CLI: device login, flow choice, WSL opener, version stamping and --check (opus)
wave 2:  4 oauth: approval api and failed-lookup limiter (sonnet; needs 1)
         5 CLI: katalog setup (opus; needs 3)
         6 dev stack: dev downloads, dev up, compose, Traefik, docs (sonnet; needs 2)
wave 3:  7 installer end-to-end test and script hardening (sonnet; needs 2, 5)
wave 4 (after the ui-kit frontend work has landed):
         8 www /device page (sonnet; needs 4)
         9 www workspace page one-liner, instance model, frame headers (sonnet; needs 2)
wave 5: 10 verification on the stack (sonnet; needs all)
```

## 1. OAuth: device table, device authorization, device_code grant, metadata (opus) — `backend/migrations/00010_device_authorizations.sql`, `backend/internal/oauth/{device.go,device_token.go,device_test.go,token.go,metadata.go,metadata_test.go,routes.go,models.go,secret.go,clients.go}`

- [x] 1.1 Migration `00010_device_authorizations.sql` exactly as design.md Decision 3 (goose Up/Down)
- [x] 1.2 `models.go`: `DeviceAuthorization` GORM model with UUIDv7 id; statuses `pending|approved|denied|redeemed`; `secret.go`: prefix `katalog_dc_` for device codes (256 bits, SHA-256 stored)
- [x] 1.3 `device.go`: user code generation (8 of `BCDFGHJKLMNPQRSTVWXZ`, `crypto/rand`, retry ≤ 5 on unique violation), `normalizeUserCode` (upper-case, drop non-letters, exact 8 from the alphabet), `formatUserCode` (`WDJB-MJHT`)
- [x] 1.4 `device.go`: `POST /oauth/device_authorization` handler: form parse with the token endpoint's size limit; `invalid_client` 401 / `unauthorized_client` (only `katalog-cli`) / `invalid_target`; scope and resource normalisation reusing the authorization request helpers; insert row (`expires_at` +600 s, `interval_seconds` 5); JSON answer of Decision 3 with `Cache-Control: no-store`; RFC 6749 error format via `writeOAuthError`
- [x] 1.5 `device_token.go`: the `urn:ietf:params:oauth:grant-type:device_code` case in `Token`'s switch; one transaction with `SELECT … FOR UPDATE`; the answer table of Decision 5 in that order; `slow_down` raises `interval_seconds` by 5 up to 60; `last_polled_at` on every poll; approved → new grant + `issueTokens`, row `redeemed` with `grant_id`; redeemed again → `invalid_grant` and `revokeGrant`
- [x] 1.6 `metadata.go`: `device_authorization_endpoint` and the grant type in `grant_types_supported`; `routes.go`: mount `POST`/`OPTIONS /oauth/device_authorization` beside `/oauth/token`
- [x] 1.7 Sweep: delete device authorizations whose `expires_at` is more than one hour past, inline on each device authorization request, as `sweepDynamicClients` runs on registration (no periodic job exists)
- [x] 1.8 Tests (`device_test.go`, `metadata_test.go`): every scenario of the oauth delta's "Device authorization", "Device code exchange", "Authorization server metadata", "Built-in CLI client", "Token secrecy" (hash only for device codes); concurrent polls on an approved row yield exactly one token pair; sweep. Approvals in tests are set directly on the row until group 4 exists

## 2. Downloads: config, store, `/install.sh` and `/downloads/`, instance fields, install hint (opus) — `backend/internal/config/{config.go,config_test.go}`, `backend/internal/downloads/{store.go,handler.go,install.sh.tmpl,store_test.go,handler_test.go}`, `backend/internal/instance/{instance.go,instance_test.go}`, `backend/cmd/api/main.go`

- [x] 2.1 `config.go`: `DownloadsDir` from `KATALOG_DOWNLOADS_DIR` (required for the api; must be an existing directory, error names the variable); `KATALOG_CLI_INSTALL` default `curl -fsSL <public URL>/install.sh | sh` always, no `go install` branch (Decisions 15, 20); `config_test.go` for both defaults, explicit override, missing directory
- [x] 2.2 `store.go`: `Store{Dir}`, `Current() (*Release, error)` reading `katalog/current` (trimmed, version pattern `^[0-9A-Za-z][0-9A-Za-z._+-]{0,63}$`), parsing `SHA256SUMS` in `sha256sum` format, requiring the four binaries listed and present; `nil, nil` when the directory is unset or `current` missing; errors logged by callers
- [x] 2.3 `install.sh.tmpl` (`go:embed`): the script of design.md Decision 12 in full, POSIX `sh` only: function structure with `main "$@"` as the last line; platform incl. Rosetta and Windows message; `curl -fsS` / `wget -q`; `sha256sum` / `shasum -a 256`; `preflight()` before any download or write (Decision 20): file utilities, curl/wget, sha256sum/shasum (none → abort), git present and ≥ 2.11 always, platform-specific git hint; workspace argument validated as `<owner>/<name>` with the repository name rules; install dir; same-version skip via `katalog version`; `mktemp` in the target dir, verify, `chmod 755`, `mv -f`, `trap` cleanup; other-`katalog`-on-PATH warning; PATH check with `/dev/tty` prompt, rc file by `$SHELL`, marker line, `KATALOG_INSTALL_YES=1`; export PATH; `exec … setup --instance … </dev/null` or the "Next: katalog login" line. Values single-quoted
- [x] 2.4 `handler.go`: `GET /install.sh` (render with validated instance URL, version and the four sums; `text/plain; charset=utf-8`, `Cache-Control: no-cache`, `X-Content-Type-Options: nosniff`; 503 plain text "no CLI build is published" without a current build, never a Go hint) and `GET /downloads/katalog/{version}/{file}` (pattern + existing directory + one of five names, `http.ServeContent`, content types and immutable cache header of Decision 11, 404 plain text otherwise)
- [x] 2.5 `instance.go`: public JSON gains `cliVersion` and `installScript` (`<public URL>/install.sh`), both `null` without a current build; `Handler` takes the store
- [x] 2.6 `backend/cmd/api/main.go`: build the store from `cfg.DownloadsDir`, mount both routes on the root mux (outside `/api/v1`, no session middleware), pass the store to `instance.Handler`
- [x] 2.7 Tests: `store_test.go` (missing `current`, bad version, incomplete sums, missing file, good release), `handler_test.go` (503; rendered script contains URL, version and sums and passes `sh -n`; a version failing the pattern is never rendered; download bytes and headers; traversal and unknown names → 404; HEAD works), `instance_test.go` (both new fields set and null) — the scenarios of the cli-distribution delta "CLI downloads", "Install script endpoint", "Install hint" and platform "Instance settings"

## 3. CLI: device login, flow choice, WSL opener, version (opus) — `backend/internal/cli/{oauth.go,oauth_test.go,cmd_auth.go,cli.go,fakeas_test.go,main_test.go}`

- [x] 3.1 `oauth.go`: metadata field `device_authorization_endpoint`; `deviceLogin(c, instance, md, noBrowser)` with x/oauth2 `DeviceAuth` (resource param) and `DeviceAccessToken`; stderr text of design.md's worked example; denial/expiry → `login_failed` exit 3; missing endpoint → `device_unsupported` exit 1; success path shared with `browserLogin` (me, store, revoke replaced, `current`)
- [x] 3.2 `cmd_auth.go`: `--device` flag (excludes `--with-token`); `chooseFlow(env, md)` per Decision 10 (SSH_CONNECTION/SSH_TTY, WSL_DISTRO_NAME, no DISPLAY/WAYLAND_DISPLAY on linux/bsd, listen failure; only when the metadata names the device endpoint) with the one-line reason on stderr
- [x] 3.3 `cli.go`: `openBrowser` on WSL tries `wslview`, then `explorer.exe`, errors ignored; `var version string` stamped by `-ldflags -X`; `buildVersion()` order stamped → module → `dev`; `version --check` resolving the instance (no usage error when none is known) and reading `GET /api/v1/instance` with a 3 s timeout; JSON shape of Decision 13
- [x] 3.4 `fakeas_test.go`: device authorization endpoint and device-code polling with a scripted answer sequence; `oauth_test.go`/`main_test.go`: the cli delta's "Device login" scenarios, the "Over SSH" scenario, a `chooseFlow` table, `version` with stamped value and `--check` against a fake instance info

## 4. OAuth: approval api and failed-lookup limiter (sonnet; needs 1) — `backend/internal/oauth/{device_approval.go,device_approval_test.go,routes.go}`

- [x] 4.1 `device_approval.go`: `GET /api/v1/auth/device/{userCode}` (JSON of design.md Decision 9, scope descriptions from `scopeDescription`, resource name as the consent page builds it), `POST …/approve` and `…/deny` (pending only, bind `user_id`, `decided_at`); error codes `invalid_user_code` 404, `expired_user_code` 410, `already_decided` 409, `too_many_attempts` 429 in the api envelope
- [x] 4.2 Limiter: in-memory, per user id, 10 failed lookups (404/410) per 15 minutes, mutex-guarded map swept on use; a `ponytail:` comment naming the per-process limitation and the upgrade path
- [x] 4.3 `routes.go`: register in `MountAPI` with `identity.RequireUser` and the `session_required` refusal for bearer requests used by the token and application routes
- [x] 4.4 Tests: every scenario of the oauth delta's "Device approval" and the "Token cannot approve devices" scenario; approve-then-poll and deny-then-poll through group 1's token endpoint; a success does not count toward the limit

## 5. CLI: `katalog setup` and the git preflight (opus; needs 3) — `backend/internal/cli/{cmd_setup.go,setup_test.go,fakeapi_test.go,cli.go,git.go,git_test.go}` and the command files of `setup-git` and `start` (one-line preflight call)

- [x] 5.1 `cmd_setup.go`: command registered with usage; arguments `[<owner>/<workspace> [<dir>]]` validated locally; steps 1–8 of design.md Decision 10 in that order (login check via `GET /api/v1/me` with refresh, else `deviceLogin`; `wrong_account` before any change; the `setup-git` logic with "already" message; `GET /api/v1/workspaces` lookup by name, `not_found`; not-generated warning; clone or skip or `dir_exists`, empty directory allowed; final line with absolute path and `agent.title`; PATH warning via `exec.LookPath`; version note from `cliVersion`)
- [x] 5.2 `--json` value of Decision 10; device instructions on stderr; never reads stdin (test feeds a stdin that fails the test when read)
- [x] 5.3 `fakeapi_test.go`: `GET /api/v1/workspaces` with an agent title; `setup_test.go`: every scenario of the cli delta's "Setup", plus no-workspace mode and the JSON shape
- [x] 5.4 `git.go`: git preflight per design.md Decision 20 (`git_missing`/`git_too_old`, minimum 2.11 parsed from `git --version`, platform hint from `runtime.GOOS` and `/etc/os-release`), run first by `setup`, `setup-git`, `start` and every clone path; tests with a fake `PATH` (no git; fake git printing `git version 2.10.0`), exit 1, nothing written

## 6. Dev stack (sonnet; needs 2) — `development/dev`, `development/docker-compose.yml`, `docs/development.md`

- [x] 6.1 `development/dev`: command `downloads` per design.md Decision 16 (version computed on the host; four `go build` runs in the tools container with `-trimpath -ldflags "-s -w -X …/internal/cli.version=$v"`; `SHA256SUMS`; `current` via temp file and `mv`; keep three newest); `up` runs it when `development/data/downloads/katalog/current` is missing; `usage` lists it
- [x] 6.2 `docker-compose.yml` service `api`: `KATALOG_DOWNLOADS_DIR: /var/lib/katalog/downloads`, read-only mount of `development/data/downloads` there (path written like the other mounts), router `katalog-downloads` (``Host(`www.${BASE_DOMAIN}`) && (Path(`/install.sh`) || PathPrefix(`/downloads/`))``, tls, service `katalog-api`) with a comment
- [x] 6.3 `docs/development.md`: section "CLI downloads and the installer" (layout, `dev downloads`, the one-liner against the local stack, `dev cli` for quick builds)
- [x] 6.4 Run `development/dev downloads` and `curl -fsSL https://www.<domain>/install.sh | head`; record the output in the group's handover

## 7. Installer end-to-end test and script hardening (sonnet; needs 2, 5) — `backend/internal/downloads/{install_test.go,install.sh.tmpl}`

- [x] 7.1 `install_test.go` per design.md Decision 18 (skipped without `sh`): `httptest` server with rendered script and a fake binary script; `HOME`, `KATALOG_INSTALL_DIR` in temp dirs; `PATH` restricted to a shim directory (`wget`, `sha256sum`, `uname` printing `Linux`/`x86_64`, `git`); runs the script via `sh -c 'cat install.sh | sh -s -- bob/my-go-workspace'` so stdin is the pipe
- [x] 7.2 Cases: preflight failures (no `git`; fake `git` printing `git version 2.10.0`; neither `sha256sum` nor `shasum`) exit non-zero with the message and git hint, make no download request and leave install dir and `HOME` empty; fresh install records `setup --instance <url> bob/my-go-workspace` and the fake saw no bytes on stdin; second run skips the download (server request count); checksum mismatch fails with both digests and leaves no file; no terminal → no rc file written and the line printed; `curl` shim branch; `uname -s` `MINGW64_NT-10.0` → WSL message; truncated script (all but the last line) runs nothing
- [x] 7.3 Fix whatever the test finds in `install.sh.tmpl`; keep it free of bash-isms (the go-dev image's busybox `ash` is the reference)

## 8. www `/device` page (sonnet; needs 4; after ui-kit has landed) — `frontend/projects/www/src/app/pages/device/**`, `frontend/projects/www/src/app/app.routes.ts`, `frontend/projects/shared/src/{messages.ts,models.ts}`

- [x] 8.1 Route `/device` with `authGuard`, in the focused centred layout ui-kit gives the sign-in pages if a route can select it, else the signed-in layout; a `DeviceAuthorization` model in `models.ts`
- [x] 8.2 `pages/device/`: the five states of design.md Decision 9 with kit components only (`kt-page`, one `kt-section`, `kt-field`, `kt-props`, `kt-notice` warning, `button[ktAction]` neutral Deny and primary Approve, busy while posting); lookup on load when `user_code` is present; code displayed large in the mono face; `history.replaceState` after a decision; framed check (`window.top !== window.self`) hides the decision
- [x] 8.3 `messages.ts`: sentences for `invalid_user_code`, `expired_user_code`, `already_decided`, `too_many_attempts` (Decision 9)
- [x] 8.4 Specs: every scenario of the web-app delta's "Device approval page" (signed-out redirect via the existing guard test pattern; prefilled lookup; approve posts and shows done; expired message; framed → no Approve)

## 9. www workspace page one-liner, instance model, frame headers (sonnet; needs 2; after ui-kit has landed) — `frontend/projects/www/src/app/pages/workspace/**`, `frontend/projects/shared/src/models.ts`, `frontend/angular.json`

- [x] 9.1 `models.ts`: `Instance` gains `cliVersion: string | null` and `installScript: string | null`
- [x] 9.2 `pages/workspace/`: section "Set up on your computer" per design.md Decision 17 (one `kt-copy-command` with `curl -fsSL <installScript> | sh -s -- <owner>/<name>`, the "then open" line with the agent title, `<details>` "What this does" with the read-first commands, `<details>` "Set it up step by step instead" with the four commands incl. `cliInstall`); with `installScript` `null` only the steps, not folded
- [x] 9.3 `angular.json`: www `serve` options `headers` `X-Frame-Options: DENY` and `Content-Security-Policy: frame-ancestors 'none'` (design.md Decision 8); confirm the dev server still loads through Traefik
- [x] 9.4 Specs: the web-app delta's "One-line setup" and "No install script" scenarios; existing workspace page specs updated where markup changed

## 10. Verification on the stack (sonnet; needs all) — no new files except fixes and `docs/development.md` notes

- [x] 10.1 `development/dev up` on a stack without downloads builds them; `https://www.<domain>/install.sh` shows the script in a browser; `GET /api/v1/instance` has `cliVersion` and `installScript`
- [x] 10.2 In a throwaway `docker run --rm -it debian:stable-slim` with `curl git ca-certificates` installed: create a workspace in the web app, paste its one-liner, approve on `/device` in the host browser (sign-in round trip included), see the clone and the final line; run it again and see every step skipped; `git push` from the clone works through the credential helper
- [x] 10.3 `katalog login` over `ssh localhost` (or with `SSH_CONNECTION` set) picks the device flow; plain `katalog login` on the desktop keeps the browser flow
- [x] 10.4 An existing workspace shows `Outdated` once; regeneration puts the `curl … | sh` install line into its `AGENTS.md`
- [x] 10.5 `npx openspec validate one-step-setup --strict` still passes; note anything surprising in `docs/development.md`
