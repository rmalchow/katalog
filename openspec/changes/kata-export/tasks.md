All paths are relative to the repository root. Read `design.md` first: capability split (Decision 1),
permissions (2), the single-kata endpoint and its resolution (3), the git commands and what was
verified about them (4), "export all" with `index.json` and `README.txt` (5), spooling in the git
binary (6), the internal endpoints (7), limits, timeouts, cancellation and mid-stream failure (8),
the audit line (9), the CLI (10), the web (11), the code layout (12), restoring (13) and the tests
(14). Each group ends green: `development/dev check` (backend and `ui-check`) and, for backend
groups, `development/dev test`.
**No new dependencies, no migration, no new environment variable.** `archive/tar`, `compress/gzip`,
`crypto/sha256` are standard library; `@angular/cdk` is already a dependency.

**Other work in flight:** implement only after `live-events` is archived (it edits
`backend/internal/katas/`, `my-katas.ts` and `backend/cmd/api/main.go`). Archive after
`cli-self-update`: the MODIFIED `Command-line client` in `specs/cli/spec.md` starts from its text.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 git binary: archive and bundle endpoints (opus)
         4 shared kit: MenuItem.download, li[ktRow] [actions] slot (sonnet)
         5 CLI: katalog kata export (opus; against the fake api, contract from design.md)
wave 2:  2 api: single-kata export, limiter, audit (opus; needs 1)
wave 3:  3 api: export all (sonnet; needs 2)
         6 web: kata page and /katas/mine (sonnet; needs 4; its smoke needs 2, 3)
wave 4:  7 verification on the stack (sonnet; needs all)
```

## 1. Git binary: archive and bundle endpoints (opus) — `backend/internal/gitserver/{export.go,export_test.go,server.go}`

- [ ] 1.1 `export.go`: `spool(ctx, env, max, args...)`: `os.CreateTemp(RepoRoot, ".tmp-export-")`, `os.Remove` at once (keep the `*os.File`), git's stdout through a counting writer that also feeds `sha256`; over `max` → kill (cancel the command context) and report too large; 5-minute `exec.CommandContext` deadline; returns file (seeked to 0), size, hex digest
- [ ] 1.2 `export.go`: a semaphore of 4 (`chan struct{}`) acquired with `select` on `r.Context().Done()`; released after the response was written or abandoned
- [ ] 1.3 `export.go`: `archive` handler for `GET /internal/v1/repos/{id}/archive?rev=&prefix=&max=` per design.md Decision 7: validate (`hexObject`, prefix `^[a-z0-9][a-z0-9.-]*/$`, `max` > 0) → 400; `readRepo`; `rev-parse --verify --end-of-options <rev>^{commit}` → 422 `not_a_commit`; spool `git archive --format=zip --prefix=<prefix> <commit>`; 413 `export_too_large`; 200 with `Content-Type: application/zip`, `Content-Length`, `X-Katalog-Sha256`, body copied from the spool
- [ ] 1.4 `export.go`: `bundle` handler for `GET /internal/v1/repos/{id}/bundle?max=`: `for-each-ref --count=1` empty → 409 `empty_repository`; spool `git bundle create - --all HEAD` (this order, design.md Decision 4); answers as 1.3 with `application/octet-stream`
- [ ] 1.5 `server.go`: both routes behind `httpx.InternalOnly`, next to `…/tree` and `…/blobs`
- [ ] 1.6 `export_test.go` (real git, temp root as the other gitserver tests): every case of design.md Decision 14 "git binary", including cancel mid-body (no `git` child left, no `.tmp-export-*` in the root) and the fifth concurrent request waiting for a slot

## 2. Api: single-kata export (opus) — `backend/internal/repos/{gitclient.go,export.go}`, `backend/internal/katas/{export.go,export_test.go,routes.go}`

- [ ] 2.1 `repos/gitclient.go`: `openArchive(ctx, id, rev, prefix, max)` and `openBundle(ctx, id, max)` returning `(body io.ReadCloser, size int64, sha256 string, err)`; a copy of the client with `Timeout = 0` (as `postRaw`); 409 → `ErrEmpty`, 413 → `ErrTooLarge`, 422 → `ErrNotCommit`, everything else (404 included) → `ErrGitUnavailable`
- [ ] 2.2 `repos/export.go`: `ErrEmpty`, `ErrTooLarge`; `Service.OpenArchive`/`OpenBundle` (git hosting disabled → `ErrGitUnavailable`); `Service.Refs` exported if `katas` needs it for `main` (reuse `gitClient.refs`)
- [ ] 2.3 `katas/export.go`: constants `maxKataExport = 200 << 20`, `maxAllExport = 1 << 30`, `exportStall = 60 * time.Second`, `exportDeadline = time.Hour`; the per-user limiter (`map[uuid.UUID]struct{}` + mutex, acquire/release, 429 `export_in_progress`), released on every path
- [ ] 2.4 `katas/export.go`: handler `Export` for `GET /api/v1/katas/{owner}/{name}/export`: `find`, `repos.CanWrite` → 403; parameters and resolution of design.md Decision 3 (`latest` on a draft → 400; `main` via refs: no refs → 409 `empty_repository`, no `main` → 404); file names and zip prefixes of Decisions 3–4 (draft: `<name>-main-<7 hex>`); headers (`Content-Type`, `Content-Disposition: attachment; filename="…"`, `Content-Length` from the git binary, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`)
- [ ] 2.5 `katas/export.go`: the copy loop: `http.NewResponseController(w).SetWriteDeadline(now+exportStall)` before each write, context deadline `exportDeadline`; error before headers → envelope (`413 export_too_large` with the message of Decision 8, `409`, `503 git_unavailable`); error after the first byte, or fewer bytes than announced → `panic(http.ErrAbortHandler)`
- [ ] 2.6 `katas/export.go`: the audit line of design.md Decision 9 (`slog.InfoContext`, `msg="kata export"`, outcome `ok|too_large|empty|busy|canceled|failed`, token kind/client id when bearer-authenticated) emitted exactly once per request, refusals included
- [ ] 2.7 `katas/routes.go`: `user("GET /api/v1/katas/{owner}/{name}/export", h.Export)`
- [ ] 2.8 `katas/export_test.go` (fake git binary with `httptest`): every "api" case of design.md Decision 14 and every scenario of `specs/kata-export/spec.md` requirements "Export permission", "Single kata export", "Export limits" (single-kata parts) and "Export audit"

## 3. Api: export all (sonnet) — `backend/internal/katas/{export_all.go,export_all_test.go,export_e2e_test.go,routes.go}`

- [ ] 3.1 `export_all.go`: list the user's own kata repositories (owner id = user, kind `kata`, by name) with their `katas` row and `kata_versions` (highest precedence first); the top directory/file name `katalog-export-<handle>-<yyyymmddTHHMMSSZ>` from one `time.Now().UTC()`
- [ ] 3.2 `export_all.go`: handler `ExportAll` for `GET /api/v1/me/katas/export`: limiter of 2.3; headers (`application/gzip`, `Content-Disposition`, `no-store`, no length); `gzip.NewWriterLevel(w, gzip.BestSpeed)` + `tar.Writer`; `README.txt` (text of design.md Decision 5) first; per kata `OpenBundle(max = min(maxKataExport, maxAllExport − sent))`, header with the size, copy; `ErrEmpty`/`ErrTooLarge` → `skipped` (`empty_repository`, `export_too_large` or `export_total_too_large` as Decision 8); any other error → abort (`http.ErrAbortHandler`); `index.json` (shape of Decision 5, `formatVersion` 1, `null` title for drafts, `[]` versions never `null`) last; stall and deadline as 2.5
- [ ] 3.3 `export_all.go`: the audit line `msg="kata export all"` with `katas`, `exported`, `skipped`, `bytes`, `durationMs`, `outcome`
- [ ] 3.4 `routes.go`: `user("GET /api/v1/me/katas/export", h.ExportAll)`
- [ ] 3.5 `export_all_test.go`: the "export all" cases of design.md Decision 14 (entry order and names, index content for the worked example, both skip codes with a later smaller kata included, an admin's export without platform katas, mid-archive git failure aborts)
- [ ] 3.6 `export_e2e_test.go` (real git binary and database as `e2e_test.go`): publish `v1.0.0`, export bundle, `git clone` it, the tag and `main` are there; zip of `v1.0.0` unpacks to the committed files; export all of that user contains the bundle and an index listing `v1.0.0`

## 4. Shared kit: `MenuItem.download`, row actions slot (sonnet) — `frontend/projects/shared/src/kit/shell/{nav.ts,menu.ts,menu.spec.ts}`, `frontend/projects/shared/src/kit/data/{list.ts,data.spec.ts}`

- [ ] 4.1 `nav.ts`: `MenuItem.download?: boolean` with a doc comment ("href items only: the browser saves the response")
- [ ] 4.2 `menu.ts`: the `href` branch renders `[attr.download]="item.download ? '' : null"`
- [ ] 4.3 `list.ts`: `li[ktRow]` gains an `[actions]` slot rendered after `.body` (outside the row link), vertically centred at the row's end, hidden when empty; doc comment updated
- [ ] 4.4 Specs: `menu.spec.ts` (href item with `download` has the attribute, without it has none); `data.spec.ts` (a button projected as `[actions]` in a linked row is not a descendant of the row's `<a>`)

## 5. CLI: `katalog kata export` (opus) — `backend/internal/cli/{cmd_kata_export.go,api.go,cmd_kata.go,kata_export_test.go,fakeapi_test.go}`

- [ ] 5.1 `api.go`: `download(ctx, path, query) (*http.Response, error)`: the request and token-refresh-once of `do`, an `http.Client` without `Timeout`; non-2xx → the usual `apiError` from the (capped) body; 2xx → the open response for the caller to read and close
- [ ] 5.2 `cmd_kata_export.go`: command `kata export` registered with usage; argument and flag rules of design.md Decision 10 (usage errors exit 2 before any request)
- [ ] 5.3 `cmd_kata_export.go`: target name from `-o` or `Content-Disposition` (`mime.ParseMediaType`, `filepath.Base`, refuse empty/`.`/`..`), existing file → exit 1 unless `--force`; write `<file>.part` through `sha256`, rename on success; remove on error and on interrupt (the command's context); fewer bytes than `Content-Length` or a body read error → exit 4 with "the instance ended the download early"; `-o -` streams to stdout
- [ ] 5.4 `cmd_kata_export.go`: progress on stderr only when it is a terminal (in place, at most every 200 ms), final `wrote <file> (<size>)` line; for `--all` a `gzip`+`tar` reader on an `io.TeeReader` collecting `index.json` for the summary line and `--json` (shapes of Decision 10)
- [ ] 5.5 `fakeapi_test.go`: export routes (bundle bytes, zip bytes, a tar.gz built in the test, a truncated body, 409/413/429 envelopes)
- [ ] 5.6 `kata_export_test.go`: every scenario of `specs/cli/spec.md` "Kata export" and the CLI cases of design.md Decision 14; `katalog --help` lists `kata export`

## 6. Web: kata page and `/katas/mine` (sonnet) — `frontend/projects/www/src/app/pages/kata/{kata.ts,kata.html,kata.spec.ts}`, `frontend/projects/www/src/app/pages/my-katas/{my-katas.ts,my-katas.spec.ts}`

- [ ] 6.1 `kata.ts`: `canExport` computed from the session (`me.handle === owner`, or `owner === 'katalog' && me.role === 'admin'`); `exportItems` computed: zip of the selected version (`main` on a draft) and bundle, `href` with encoded owner/name and `download: true`, icon `download`
- [ ] 6.2 `kata.html`: `kt-menu` with trigger "Export" (download icon) in the `[actions]` wrapper between the version select and "Start attempt", only when `canExport()`
- [ ] 6.3 `my-katas.ts`: "Export all" `a[ktAction] icon="download" href="/api/v1/me/katas/export" download` in `kt-page` `[actions]` while the list has rows; per row a `kt-menu` (icon trigger, `label="Export <owner>/<name>"`) in the row's `[actions]` slot with "Download latest as .zip" / "Download main as .zip" and "Download git bundle"; a muted note "Exports are limited to 200 MiB per kata and 1 GiB in total."
- [ ] 6.4 Specs: the four scenarios of `specs/web-app/spec.md` "Kata export controls" (hrefs follow `?version=`, `download` attribute present, no menu for another user, admin sees it on a `katalog/…` kata, draft row items, "Export all" link)

## 7. Verification on the stack (sonnet)

- [ ] 7.1 `development/dev check`, `development/dev test`, `npx openspec validate kata-export --strict` pass
- [ ] 7.2 As `alice@example.com` on `https://www.katalog.acmealias.org` with a kata pushed and tagged `v1.0.0` and a second empty draft: `curl` with a `katalog` token: `…/export` → `.bundle` that `git clone`s with `main` checked out; `?format=zip` unzips to `<name>-v1.0.0/…`; the empty draft → 409; Bob's token → 403/404 per design.md Decision 2; a `git:read`-only token → 403 `insufficient_scope`
- [ ] 7.3 `GET /api/v1/me/katas/export`: `tar tzf` shows the layout of design.md Decision 5; `index.json` lists the empty draft as skipped; two parallel requests → one 429; `dev logs api` shows one `kata export` / `kata export all` line each
- [ ] 7.4 Interrupt a bundle download with `curl` after the first bytes (`--limit-rate 1k`, Ctrl-C): `dev logs api` shows outcome `canceled`; no `git bundle` process left in the `git` container and no `.tmp-export-*` open (`ls -l /proc/*/fd` in the container)
- [ ] 7.5 `development/dev cli kata export alice/<kata> --format zip`, `… --all --json`: files written, summary correct
- [ ] 7.6 In the browser: the kata page and `/katas/mine` menus download the files; "Export all" downloads the `.tar.gz`; Bob sees no export menu on Alice's kata
