## 1. CLI

- [x] 1.1 `cmd_auth.go`: `katalog login` without `--with-token` always calls `deviceLogin`; delete `chooseFlow`; `--device` stays accepted (help text says it is the default), `--device` + `--with-token` stays a usage error; usage line reads "log in with a code shown in the browser, or --with-token from stdin"
- [x] 1.2 `oauth.go`: delete `browserLogin`, `listenLoopback`, `callbackPage`, `loginTimeout` and anything only they use; `device_unsupported` hint points to `katalog login --with-token`
- [x] 1.3 Tests: remove loopback/`chooseFlow` tests and fake-AS loopback support; cover plain `katalog login` via the device grant, `--device` as no-op, issuer mismatch, denial, expiry, `device_unsupported` with the new hint, replace-and-revoke of an earlier login

## 2. Texts

- [x] 2.1 `backend/internal/workspaces/core/files/AGENTS.md.tmpl`: login wording matches the code flow
- [x] 2.2 `docs/development.md`: `katalog login` section describes the code flow

## 3. Verify

- [x] 3.1 `development/dev check` and `development/dev test` pass
- [x] 3.2 `npx openspec validate cli-device-login --strict` passes
- [ ] 3.3 Owner: `development/dev cli login --instance https://www.katalog.acmealias.org` in a real browser
