All paths are relative to the repository root. Read `design.md` first. Builds: `cd backend && go build ./...
&& go vet ./...`, `npx openspec validate consent-page --strict`. DB tests run through `development/dev test`.
Never edit the owner-staged files.

## 1. identity

- [x] 1.1 `backend/internal/identity/auth.go`: `PasswordSignIn` (old `Login` body) with `ErrPasswordAuthDisabled`, `ErrInvalidCredentials`, `ErrEmailUnverified`; `SignOut` (old `Logout` body); `Login` and `Logout` use them, unchanged responses (Decision 6)

## 2. oauth pages

- [x] 2.1 `backend/internal/oauth/web/layout.html` replaces `head.html`: top bar with the dumbbell mark and "Katalog", centred card (Decision 2)
- [x] 2.2 `backend/internal/oauth/web/oauth.css`: tokens from `_tokens.scss` light and dark, system font stack, card, controls, consent card (Decision 8)
- [x] 2.3 `backend/internal/oauth/web.go`: `icon` template function with inline lucide SVG, `pageCSP` without scripts, connections, images; assets serve only `oauth.css`; delete `web/oauth.js` (Decision 7)
- [x] 2.4 `backend/internal/oauth/web/consent.html`, `authorize.go`: client name, origin line (`originOf`), avatar initial and `@handle`, sign-out button `form="consent" formaction="/oauth/signout"`, permission list (`scopePermission` plus the fixed "cannot" line), details with `redirectTarget` note, Allow/Deny side by side (Decisions 3, 4, 5)
- [x] 2.5 `backend/internal/oauth/web/signin.html`, `error.html`: in the layout; password form posts to `/oauth/signin` with the request as hidden fields, error message and email kept

## 3. Form endpoints

- [x] 3.1 `backend/internal/oauth/server.go`: `Sessions` interface and field; `backend/cmd/api/main.go` sets it to the identity service
- [x] 3.2 `backend/internal/oauth/authorize.go`: `SignIn` and `SignOut` handlers, `authorizeURL`, `hiddenFields`; `routes.go` mounts `POST /oauth/signin` and `POST /oauth/signout` behind the session wrapper (Decision 6)

## 4. Web device page

- [x] 4.1 `frontend/projects/www/src/app/pages/device/device.ts`: code input large and monospaced (Decision 8)

## 5. Tests

- [x] 5.1 `backend/internal/oauth/authorize_test.go`: consent page elements, exact CSP, no script or inline style, verified marks for metadata-document and built-in clients, `TestRedirectTarget`, `oauth.js` 404
- [x] 5.2 `backend/internal/oauth/signin_test.go`: form sign-in success (303, cookie), wrong password (401, message, email kept), pending (403), cross-site refused, unknown client; sign-out (303, page headers), cross-site refused, GET not allowed
- [x] 5.3 Build, vet, `development/dev test`, `npx openspec validate consent-page --strict`
