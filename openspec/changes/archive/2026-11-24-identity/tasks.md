All paths are relative to the repository root. Read `design.md` first; it fixes names, SQL, JSON
shapes and error codes. Each group ends green: `development/dev check` and `development/dev test`
pass. Requires F1 `platform-core` to be fully implemented.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 config   2 mail   3 schema+helpers   4 dev stack
wave 2:  5 sessions core (needs 3)   6 instance default (needs 1)
wave 3:  7 password flows (needs 2,5)   8 OIDC (needs 1,5)   9 me+admin (needs 2,5,6)   10 profiles endpoint (needs 5,6)
wave 4:  11 wiring + verification (needs all)
```

Only groups 3 and 8 edit `backend/go.mod`/`backend/go.sum`, in different waves.

## 1. Configuration (sonnet) — `backend/internal/config/`

- [x] 1.1 `backend/internal/config/config.go`: loader methods `integer(key, def, min, max)` and `list(key)` (comma split, trim, drop empties)
- [x] 1.2 Same file: `API.PublicURL` (`KATALOG_PUBLIC_URL`, default `http://localhost:8080`, `httpURL`, trailing `/` trimmed), `API.SessionTTL` (`KATALOG_SESSION_TTL`, default `720h`, must be > 0), `API.BootstrapAdmins []string` (`KATALOG_BOOTSTRAP_ADMINS`, each `net/mail.ParseAddress`, lowercased)
- [x] 1.3 Same file: `SMTP{Host, Port, TLS, Username, Password, From}` in `API.SMTP` per design.md "Mail" table; errors: username without password or vice versa; username with `TLS=none` names `KATALOG_SMTP_TLS`; `From` default `noreply@<PublicURL host>`
- [x] 1.4 Same file: `OIDCProvider{ID, Name, Issuer, ClientID, ClientSecret, Provisioning}` and `API.OIDC []OIDCProvider` from `KATALOG_OIDC_PROVIDERS` and `KATALOG_OIDC_<ID>_*`; id regexp `^[a-z][a-z0-9]{0,30}$`, duplicates rejected, issuer `httpURL` required, client id/secret required, name defaults to id, provisioning `off|on|approval` default `approval`
- [x] 1.5 Same file: `InstanceSeed.ProfileVisibility` from `KATALOG_PROFILE_VISIBILITY` (`public|signed_in|private`), default `public` for `saas`, `signed_in` for `selfhosted`
- [x] 1.6 `backend/internal/config/config_test.go`: defaults (public URL, TTL, empty SMTP host, no providers, `signed_in` under selfhosted, `public` under saas); explicit visibility overrides profile; invalid visibility; two providers parsed; missing `KATALOG_OIDC_DEX_CLIENT_SECRET` named; bad provider id; bad provisioning; SMTP username with `TLS=none` names `KATALOG_SMTP_TLS`; bad port; bootstrap list lowercased and trimmed; bad bootstrap address

## 2. Mail (sonnet) — `backend/internal/mail/`

- [x] 2.1 `backend/internal/mail/mail.go`: `Message{To, Subject, Body}`, `Sender` interface, `NewLog()` (one `slog.Info("mail (no SMTP configured)", to, subject, body)`)
- [x] 2.2 `backend/internal/mail/smtp.go`: `SMTPOptions`, `NewSMTP(o)`; `net/smtp` client over `net.Dialer` (10 s dial timeout, 30 s deadline); TLS modes `starttls` (fail if not offered), `tls` (`tls.Dial`), `none`; `smtp.PlainAuth` when username set; headers per design.md (Q-encoded subject, `Date`, `Message-ID`, quoted-printable UTF-8 body)
- [x] 2.3 `backend/internal/mail/messages.go`: `text/template` constructors returning `Message`: `VerifyEmail(to, instance, link)`, `ResetPassword(...)`, `Invite(...)`, `SignupExisting(to, instance, resetLink)`, `Approved(to, instance, signinLink)`
- [x] 2.4 `backend/internal/mail/mailtest/mailtest.go`: `Recorder` (`Sender` storing messages behind a mutex; `Sent() []Message`, `Last(to) (Message, bool)`)
- [x] 2.5 `backend/internal/mail/mail_test.go`: in-test SMTP server (`net.Listen` + `net/textproto`) receives one message in `none` mode with correct headers and decoded body; non-ASCII subject is Q-encoded; each constructor's body contains the link

## 3. Schema and pure helpers (sonnet) — migrations, `backend/internal/db/`, `backend/internal/identity/` (models, handles, passwords)

- [x] 3.1 `backend/go.mod`/`backend/go.sum`: add `golang.org/x/crypto`; `github.com/jackc/pgx/v5` becomes direct (`go mod tidy` once code imports both)
- [x] 3.2 `backend/migrations/00002_identity.sql`: exactly the SQL in design.md "Schema"
- [x] 3.3 `backend/internal/db/errors.go`: `UniqueViolation(err) (constraint string, ok bool)` via `errors.As(err, **pgconn.PgError)` and code `23505`; `backend/internal/db/errors_test.go` (`dbtest`): duplicate insert into a test table reports the constraint name, other errors report false
- [x] 3.4 `backend/internal/db/db_test.go`: `TestMigrateIsIdempotent` compares the applied count with the number of `*.sql` files in `migrations.FS` instead of the literal 1
- [x] 3.5 `backend/internal/identity/models.go`: `Role`, `Status`, `Visibility` string types with constants; `User` (`Email`, `PasswordHash`, `ProfileVisibility`, `EmailVerifiedAt` as pointers), `OIDCIdentity`, `Session`, `EmailToken` (purposes `verify_email`, `reset_password`), all embedding `db.Model` with explicit `TableName()`
- [x] 3.6 `backend/internal/identity/handle.go`: `NormalizeHandle`, `ValidHandle` (length, regexp, reserved map from design.md), `DeriveHandle(candidates ...string) string` (base only; suffixing happens at insert time in group 8); `handle_test.go`: table of valid/invalid/reserved handles; derivation examples from design.md (`Alice.Smith` → `alice-smith`, `admin@…` local part → `admin` base, empty → `user`, 60-char input cut to 39 without trailing hyphen)
- [x] 3.7 `backend/internal/identity/password.go`: `HashPassword`, `CheckPassword` (PHC parse, `subtle.ConstantTimeCompare`), `ValidPassword` (10–256 chars), exported `DummyHash` for timing-equal misses; `password_test.go`: round trip, wrong password, two hashes of one password differ, tampered/unknown-format string errors, length bounds

## 4. Dev stack (sonnet) — `development/`, `docs/development.md`

- [x] 4.1 `development/dex/config.yaml` per design.md "Dev stack: Dex" (issuer `https://dex.${BASE_DOMAIN}`, memory storage, `skipApprovalScreen`, static client `katalog` with `${DEV_DEX_CLIENT_SECRET}` and redirect URI, static users `admin@example.com` and `alice@example.com` with password `password`, fixed UUID user ids)
- [x] 4.2 `development/docker-compose.yml`: service `dex` (`ghcr.io/dexidp/dex`, pin a current release tag and verify it exists; `dex serve /etc/dex/config.yaml`; env `BASE_DOMAIN`, `DEV_DEX_CLIENT_SECRET`; config mounted read-only; traefik labels for `dex.${BASE_DOMAIN}` → 5556); traefik gets network alias `dex.${BASE_DOMAIN}` on `default`
- [x] 4.3 Same file, api environment: `KATALOG_SMTP_TLS: none`, `KATALOG_BOOTSTRAP_ADMINS: ${KATALOG_BOOTSTRAP_ADMINS:-admin@example.com}`, `KATALOG_OIDC_PROVIDERS: dex`, `KATALOG_OIDC_DEX_ISSUER: https://dex.${BASE_DOMAIN}`, `_CLIENT_ID: katalog`, `_CLIENT_SECRET: ${DEV_DEX_CLIENT_SECRET:?set in development/.env}`, `_NAME: Dex (dev)`, `_PROVISIONING: ${KATALOG_OIDC_DEX_PROVISIONING:-on}`; api `depends_on` is unchanged (discovery is lazy)
- [x] 4.4 `development/.env.example`: `DEV_DEX_CLIENT_SECRET=katalog-dev` with a comment (local in-memory Dex only)
- [x] 4.5 `development/dev`: `status` prints `dex       https://dex.$domain   (OIDC test users: admin@example.com, alice@example.com / password)`
- [x] 4.6 `docs/development.md`: dex in the services and routes tables; a "Signing in locally" section: password signup → link in Mailpit (`https://mail.$BASE_DOMAIN`) → `curl` verify → login; Dex login via `/api/v1/auth/oidc/dex/start` in the browser; bootstrap admin; note that OIDC needs the real certificate (`development/traefik.env`)
- [x] 4.7 Check `docker compose config` renders (via `development/dev`), `dev up` starts dex healthy and `https://dex.$BASE_DOMAIN/.well-known/openid-configuration` answers

## 5. Sessions and service core (opus) — `backend/internal/identity/` (service, session, tokens)

- [x] 5.1 `backend/internal/identity/service.go`: `Config{PublicURL string; SessionTTL time.Duration; BootstrapAdmins []string}`, `Service{DB *gorm.DB; Mail mail.Sender; Cfg Config}`, `NewService`; `secureCookies()` (public URL is https); `link(path, token)` building `${PublicURL}/verify-email?token=…` etc.; `settings(ctx)` via `instance.Get`
- [x] 5.2 Same file: `signIn(w, r, *User) error` — refuse pending/disabled (sentinel errors `ErrPending`, `ErrDisabled`), bootstrap promotion (verified listed email and no active admin), create session, set cookie; `bootstrapAdmits(ctx, email) bool` (listed and no active admin) for signup/provisioning
- [x] 5.3 `backend/internal/identity/session.go`: random 32-byte token (base64url), `sha256` storage; `createSession` (also sweeps expired rows), cookie `katalog_session` attributes per design.md; `Authenticate(s, next)` (lookup live session of active user, sliding refresh when `updated_at` > 1 h old, clear stale cookie); `UserFrom(ctx)`; `RequireUser`, `RequireAdmin` (envelopes `unauthorized` 401, `forbidden` 403); `deleteSessions(ctx, userID, except *uuid.UUID)`; `currentSessionID(ctx)`
- [x] 5.4 `backend/internal/identity/tokens.go`: `issueToken(ctx, tx, user, purpose, ttl) (token string, issued bool, err)` (deletes older same-purpose tokens, 60 s throttle → `issued=false`, sweeps expired), `consumeToken(ctx, tx, purpose, token) (*User, error)` (single use, checks expiry and `email` match; `ErrInvalidToken`)
- [x] 5.5 `backend/internal/identity/helpers_test.go`: `newTestService(t)` (`dbtest.New`, `mailtest.Recorder`, http public URL), `createUser(t, …)` builder, `signedInClient(t, …)` returning a cookie; `backend/internal/identity/session_test.go`: sign-in sets cookie with HttpOnly/SameSite=Lax (Secure only for https URL); authenticated request sees user; expired session anonymous; disabled user's session anonymous; sliding refresh moves `expires_at`; pending user cannot get a session; bootstrap promotes only while no active admin and only with verified email; `RequireAdmin` 401/403
- [x] 5.6 `backend/internal/identity/tokens_test.go`: issue+consume; second consume fails; expired fails; newer token voids older; throttle within 60 s; email mismatch fails

## 6. Instance default visibility (sonnet) — `backend/migrations/00003…`, `backend/internal/instance/`

- [x] 6.1 `backend/migrations/00003_profile_visibility.sql`: exactly as in design.md
- [x] 6.2 `backend/internal/instance/instance.go`: `Settings.ProfileVisibility string`; `EnsureSeeded` copies `seed.ProfileVisibility`; `GET /api/v1/instance` unchanged
- [x] 6.3 `backend/internal/instance/instance_test.go`: seeding stores the configured visibility; a later seed keeps it; the column rejects `friends`; instance JSON shape unchanged

## 7. Password flows (opus) — `backend/internal/identity/auth.go`

- [x] 7.1 `backend/internal/identity/auth.go`: `Signup` per design.md (switch checks incl. `bootstrapAdmits`, validation order, insert user + token in one transaction, `handle_taken` via `db.UniqueViolation` on `users_handle_key`, existing email → 202 + `mail.SignupExisting` with a reset link, otherwise `mail.VerifyEmail`); mail sent after commit, failures logged
- [x] 7.2 Same file: `Login` (table in design.md, `DummyHash` on miss), `Logout`
- [x] 7.3 Same file: `Verify`, `ResendVerification`, `RequestPasswordReset`, `ConfirmPasswordReset` (sets hash, verifies email, deletes all sessions)
- [x] 7.4 `backend/internal/identity/auth_test.go`: every spec scenario of Self-signup, Email verification, Password sign-in, Password reset; signup with self-signup off but bootstrap email and no admin → 202; the design.md Mallory/Ruben walkthrough end to end; successful login answers 204 with the session cookie

## 8. OIDC (opus) — `backend/go.mod`, `backend/go.sum`, `backend/internal/identity/oidc.go`

- [x] 8.1 `backend/go.mod`/`go.sum`: add `github.com/coreos/go-oidc/v3` and `golang.org/x/oauth2`
- [x] 8.2 `backend/internal/identity/oidc.go`: `OIDC` type built from `*Service` and `[]config.OIDCProvider`; per-provider lazy discovery under a mutex with `oidc.ClientContext(context.Background(), &http.Client{Timeout: 10s})`, failures not cached; `Providers` handler (`{"providers":[{id,name}]}`); log each provider's redirect URI at construction
- [x] 8.3 Same file: `Start` (mode, `safeReturnTo`, state/nonce/PKCE verifier, `katalog_oidc` cookie, 302 with `S256ChallengeOption` and `oidc.Nonce`)
- [x] 8.4 Same file: `Callback` (cookie/state check, IdP `error`, exchange with `VerifierOption`, ID token verification, nonce, claims) and the outcome table from design.md incl. link mode; redirects to `${PublicURL}${returnTo}` or `${PublicURL}/signin?error=<code>`
- [x] 8.5 Same file: provisioning (`off`/`on`/`approval`, verified email only, `email_in_use`, bootstrap → active, handle from `DeriveHandle` with `-2`, `-3`… suffixes retried on `users_handle_key` violations up to 20 times, user + identity in one transaction); new active users go through `signIn`
- [x] 8.6 `backend/internal/identity/oidc_test.go`: fake IdP (`httptest.Server` with discovery, JWKS, token endpoint; RS256 signing with stdlib); scenarios: known identity signs in; state mismatch; nonce mismatch → `idp_error`; open-redirect values become `/`; provisioning off/on/approval; `alice` taken → `alice-2`; unverified email not stored; verified email of another user → `email_in_use`; pending user → `account_pending`, no cookie; link mode attaches, `identity_in_use` for another user's subject, `link_requires_session` without session; discovery failure → `idp_unavailable`, then succeeds once the fake is up; provider list hides provisioning

## 9. Account self-service and admin (sonnet) — `backend/internal/identity/me.go`, `admin.go`

- [x] 9.1 `backend/internal/identity/me.go`: `GetMe` (JSON shape in design.md, `profileVisibilityDefault` from instance settings), `PatchMe` (`json.RawMessage` for `profileVisibility` to tell null from absent; handle/displayName rules; 409 `handle_taken`), `ChangePassword` (rules in design.md; deletes other sessions), `UnlinkIdentity` (404 for foreign ids, 409 `last_identity`)
- [x] 9.2 `backend/internal/identity/admin.go`: `ListUsers` (status filter, `after`, `limit` 1–100), `InviteUser` (201; 7-day reset token; `mail.Invite`; 409 `password_auth_disabled`/`handle_taken`/`email_taken`), `PatchUser` (role, status active|disabled; disabling deletes sessions; `last_admin`), `ApproveUser` (`mail.Approved`), `RejectUser`; malformed `{id}` → 404
- [x] 9.3 `backend/internal/identity/me_test.go`: Account self-service scenarios; clearing visibility with `null`; first password for an OIDC-only user; `email_required`; unlink rules
- [x] 9.4 `backend/internal/identity/admin_test.go`: Roles and administration scenarios; pagination with `after`; invite then confirm reset → user can log in with verified email; rejecting deletes the user and identities

## 10. Profiles endpoint (sonnet) — `backend/internal/profiles/`

- [x] 10.1 `backend/internal/profiles/profiles.go`: `Effective(user, instanceDefault) identity.Visibility`; `CanSee(viewer *identity.User, target identity.User, effective) bool` per the design.md table (pending/disabled only for admins); `Handler(gdb)` for `GET /api/v1/users/{handle}` (lowercased lookup, `{handle, displayName, createdAt}`, 404 `not_found` when missing or not visible); `Mount(mux, gdb)`
- [x] 10.2 `backend/internal/profiles/profiles_test.go`: unit table for `CanSee` (3 visibilities × anonymous/user/owner/admin, plus pending); handler tests with `dbtest` (users inserted directly, viewer put in context via a request through `identity.Authenticate` with a session row) for each Profile visibility and Instance default scenario; no `email` key in the JSON

## 11. Wiring and verification (sonnet) — `backend/internal/identity/routes.go`, `backend/cmd/api/main.go`

- [x] 11.1 `backend/internal/identity/routes.go`: `Mount(mux, s, o)` with exactly the route table of design.md, `RequireUser`/`RequireAdmin` applied there
- [x] 11.2 `backend/cmd/api/main.go`: mail sender (`mail.NewSMTP` from `cfg.SMTP` or `mail.NewLog` plus the startup warning); `identity.NewService` with `identity.Config` from `cfg`; `identity.OIDC` from `cfg.OIDC`; inner mux with instance, identity, profiles routes and catch-all `/api/v1/` → `httpx.NotFound`; root mux `"/api/v1/"` → `http.NewCrossOriginProtection()` (deny handler writes the `cross_origin` envelope) → `identity.Authenticate` → inner mux; startup log adds `profileVisibility`
- [x] 11.3 `backend/internal/identity/routes_test.go`: a cross-site POST (`Sec-Fetch-Site: cross-site`) to `/api/v1/auth/login` through the full stack gets 403 `cross_origin`; a POST without fetch headers is not refused; unknown `/api/v1/auth/nope` → 404 envelope
- [x] 11.4 (password path verified; live Dex login deferred until development/traefik.env holds the DNS-01 credentials — covered by httptest OIDC tests) Verify on the dev stack: `development/dev check` and `development/dev test` pass; signup via `curl` → verification link in Mailpit → verify → login sets cookie → `GET /api/v1/me`; `https://www.$BASE_DOMAIN/api/v1/auth/oidc/dex/start` in a browser, log in as `admin@example.com` → redirected to `/`, `GET /api/v1/me` shows handle `admin-2`, role `admin`; `alice@example.com` with `KATALOG_OIDC_DEX_PROVISIONING=approval` lands pending, admin approves via `curl`, alice signs in; `GET /api/v1/users/admin-2` anonymously answers per the instance default
