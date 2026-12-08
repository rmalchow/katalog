## Context

### What exists today

- The www app (`frontend/projects/www`, Angular) is served in production by the **web image**:
  nginx with both Angular apps as static files (`deployment/Dockerfile`, target `web`;
  `deployment/web/nginx.conf`). Traefik in front sends `/api`, `/oauth/`, `/k/`, `/install.sh`,
  `/downloads/` to the api, `/mcp` to mcp, `/git/` to git, `/relay/` to the relay, `/vm/` to the VM
  image server, and **everything else** to the web image
  (`deployment/traefik-katalog.example.yml`).
- Every www document carries `Cross-Origin-Opener-Policy: same-origin` and
  `Cross-Origin-Embedder-Policy: credentialless` (nginx `location /`, and in development the Traefik
  middleware `katalog-isolated` on the `ui` router).
- On the development stack, `www.<domain>` is the Angular dev server (`ui`, port 4400) for every
  path not claimed by another router; `/admin` is the admin dev server.
- The app's look lives in `frontend/projects/shared/src/styles/_tokens.scss` (colours, type scale,
  spacing, light and dark) and `_base.scss` (body, headings, links, the `.prose` class for rendered
  Markdown). The fonts are the npm packages `@fontsource-variable/roboto-condensed` and
  `@fontsource-variable/jetbrains-mono`, bundled by the Angular build, never loaded from a CDN.
- The owner's other project, the idp (`~/Git/gitlab.rand0m.me/share/idp`), has a documentation site
  built the same way this change proposes: Astro, static, base `/docs`, Markdown pages outside the
  Astro project (`docs/users/*.md`, `docs/admin/*.md`), a post-build link checker, a strict CSP. It
  embeds the build into its Go binary, which serves `/docs/`. This change reuses its structure and
  its link checker, and differs where Katalog's deployment differs (Decision 1) and where two dev
  servers share one host (Decision 6).

### The worked example used below

A learner, Alice, reads about the workbench before trying it. She opens
`https://www.ktlg.dev/docs/learn/browser-workbench/`. In production the request goes:

```
browser ──► Traefik (www.ktlg.dev, path /docs/…: not api/mcp/git/relay/vm)
        ──► web image, nginx  location ^~ /docs/  alias /usr/share/nginx/docs/
        ──► /usr/share/nginx/docs/learn/browser-workbench/index.html
            + headers: CSP (self only, nothing inline), COOP same-origin, COEP credentialless
```

The page then loads `/docs/theme.js` (applies Alice's Dark choice from the app), one CSS file
`/docs/_astro/<hash>.css` (tokens, base, docs layout, the @font-face rules), the font files
`/docs/_astro/roboto-condensed-latin-wght-normal.<hash>.woff2` and the screenshots
`/docs/img/workbench.webp`. All same-origin; COEP has nothing to object to.

On the development stack the same URL goes to the `docs` service (`astro dev` on port 4402) through a
Traefik router for `Path(/docs) || PathPrefix(/docs/)`, which outranks the `ui` catch-all because
Traefik prefers longer rules.

## Goals / Non-Goals

**Goals**

- Learners understand what Katalog is, how a lesson runs, how to install the CLI, and, before they
  try it, what the browser workbench does with their machine, their code and their agent login.
- Authors can write a valid kata from the docs alone.
- The docs look like Katalog, light and dark, and keep working under the www isolation headers.
- Broken internal links fail the build; nothing in the docs weakens the www pages' security posture.
- `development/dev up` gives a live-reloading preview at `https://www.<domain>/docs/`.

**Non-Goals**

- No search, no versioned docs, no translations, no comments.
- No API reference: the specs and the JSON Schema at `/api/v1/schemas/kata-manifest/v<n>.json`
  remain the reference for integrators.
- No operator guide (installing an instance) yet: `deployment/README.md` stays the operator's
  document. A fourth section can be added later without changing the contract.

## Decisions

### 1. Served by the web image's nginx, not embedded in a Go binary

The built site (`docs/site/dist/`) is copied into the web image at `/usr/share/nginx/docs/` by a new
build stage `docsbuild`, and nginx serves it at `/docs/`.

Why: the web image is already "the static files of www". It already has the isolation headers, the
caching rules for hashed files and the catch-all route in Traefik. Adding `/docs/` there needs one
nginx `location`, no route, no service, no environment variable, and the site ships in the same
image tag as the app that links to it.

Rejected:

- **Embedding into the api binary, as the idp does** (`backend/internal/docs`, `go:embed`). The idp
  has one binary that serves everything, so embedding is its simplest option. Here it would make
  the api image depend on a Node build, add a Go handler that re-implements what nginx already does
  (directory index, 404 page, caching, headers), and need a new Traefik route for `/docs` to the api,
  in development and in the production file outside the repo. More moving parts for no gain.
- **A separate `katalog-docs` image and compose service.** One more image to build, push, pin and
  route, for a few hundred kilobytes of files.
- **Pages inside the Angular app** (routes `/docs/...` rendering Markdown at runtime with the app's
  `marked`). The pages would need the whole app bundle, would not work without JavaScript, would be
  invisible to the link checker, and every docs edit would be an app release with unit tests.

### 2. The content contract: `docs/<section>/<slug>.md`, screenshots in `docs/site/public/img/`

Each page is one Markdown file with front matter:

```yaml
---
title: "The browser workbench"
description: "Take katas in a browser tab: …"
order: 3
---
```

Three sections, each a directory and a collection in `docs/site/src/content.config.ts`:

| Directory | URL | For |
|---|---|---|
| `docs/learn/` | `/docs/learn/<slug>/` | learners: how it works, CLI, workbench, agents, reviews |
| `docs/write/` | `/docs/write/<slug>/` | kata authors: manifest, publishing |
| `docs/about/` | `/docs/about/<slug>/` | everyone: the project, privacy and security, FAQ |

The slug is the file name; a name that is not lowercase letters, digits and dashes fails the build.
The schema (`title`, `description`, `order`) is checked by Astro; a missing field fails the build
with the file named. The pages live outside the Astro project so they read as plain Markdown in the
repository, next to `docs/development.md`, as the idp's do.

Screenshots are WebP files in `docs/site/public/img/`, linked from Markdown as
`/docs/img/workbench.webp`. They are committed at their final size; there is no image pipeline
(`passthroughImageService`).

Rejected: **images next to the Markdown** (`![…](./workbench.webp)`), which Astro resolves through
its image service. In the build that works, but in development the service answers at `/_image`,
a path Astro builds from its own base, which in development is `/` (Decision 6). `/_image` on
`www.<domain>` belongs to the Angular dev server, so every screenshot was broken in the preview.
Routing `/_image` to the docs service in Traefik would have fixed it, at the price of one more
special path on a host shared with the app.

### 3. Build checks: links, images, nothing inline

`docs/site/astro.config.mjs` adds a post-build step (from the idp's) that reads every built page and
fails the build when:

- a link `href="/docs/…"` names no built page, or names a `#fragment` that is no `id` on that page.
  Example: `/docs/learn/browser-workbench/#your-agents-login-stays-in-this-browser` must match the
  heading id Astro generates for "Your agent's login stays in this browser";
- an image `src="/docs/…"` names no built file;
- a page contains `style="…"`, `<style>` or an inline `<script>` (all blocked by the CSP of
  Decision 4). GFM table alignment, which Markdown renders as `style="text-align: …"`, is rewritten
  to `class="align-…"` first;
- a built stylesheet contains a `data:` URL. This one was found the hard way: Vite inlines asset
  files below 4 KiB into the CSS as `url(data:font/woff2;base64,…)`, and the smallest subsets of
  Roboto Condensed (Greek, Vietnamese) are that small. The first web image built for this change
  showed seven "violates the following Content Security Policy directive: font-src 'self'" errors
  in the console. `vite.build.assetsInlineLimit: 0` makes every asset a file, and the check keeps it
  that way.

The build is `docs/site/check.sh` (install if needed, then `astro build`), run by CI's job
`docs:check`, by `development/dev ui-check` (in the `docs` service's container), and by the
`docsbuild` Docker stage. So a broken link cannot reach an image.

Rejected: an external link checker (lychee, linkinator) over the built site. It would add a tool to
CI for what thirty lines over the build output already do, and checking external links makes builds
depend on other sites being up.

### 4. A strict CSP, the isolation headers, and one external script

nginx answers every `/docs/` path with:

```
Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self';
  font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'
Cross-Origin-Opener-Policy: same-origin
Cross-Origin-Embedder-Policy: credentialless
X-Content-Type-Options: nosniff
Referrer-Policy: strict-origin-when-cross-origin
```

The isolation headers are the www rule: every www document is isolated, so that a tab opened from
the docs (Help → workbench, Open Katalog) and the app share a browsing context group policy and the
workbench keeps its CPUs. The docs load nothing cross-origin, so COEP costs nothing.

The only script is `/docs/theme.js`, eight lines that read the app's theme choice
(`localStorage['katalog.theme']`, written by `frontend/projects/shared/src/theme.ts`, same origin) and
set `data-theme` on `<html>` before the first paint, exactly as the app's `index.html` does inline.
Hence `script-src 'self'` rather than the idp's no-script policy.

Rejected:

- **No script at all** (the idp's choice). The docs would then always follow the system theme, so a
  learner who chose Dark in the app and opens Documentation from its footer would get a white page.
- **A theme switch on the docs pages.** It needs more script, and a second place where the choice is
  made; the app's user menu already is that place.
- **An inline script with a hash in the CSP.** Works, but a hash in nginx's config has to be updated
  by hand whenever the script changes.

### 5. Katalog's look, from the app's own tokens

`docs/site/src/styles/docs.scss` starts with

```scss
@use '../../../../frontend/projects/shared/src/styles/tokens';
@use '../../../../frontend/projects/shared/src/styles/base';
```

so colours, type scale, spacing, the light and dark sets, links, focus rings and the `.prose`
reading styles are the app's, compiled by Sass in the docs build. Below them, only the docs layout:
the app's top bar (logo, "Katalog", a muted "Docs"), the app's dark side navigation column (as in
the admin app), a content column of 60rem, cards on the overview. The fonts come from the same
`@fontsource-variable` packages and versions as the frontend, imported in the layout; Vite bundles
the `woff2` files under `/docs/_astro/`.

Rejected:

- **A copy of the tokens in plain CSS**, as the idp's `docs.css` carries ("change a colour there,
  change it here"). Two copies drift; importing costs one Sass dependency.
- **The Angular kit components** (top bar, side nav). They are Angular components; the docs have no
  framework at runtime.

### 6. Development: every path of the docs server below `/docs/`

The idp routes `/docs`, `/@vite/`, `/@id/`, `/@fs/`, `/src/` and `/node_modules/` on its www host to
`astro dev`, because Astro's dev server runs Vite with base `/` and its pages load Vite's client and
modules from those root paths. On Katalog's www host the Angular dev server is Vite too, and needs
exactly the same paths for itself. Routing them to one server breaks the other.

So in development (`astro dev`, detected from `process.argv` in `astro.config.mjs`):

- Vite's `base` is `/docs/`. Vite then serves its client at `/docs/@vite/client`, modules at
  `/docs/node_modules/…` and `/docs/src/…`, public files at `/docs/theme.js`, and **strips `/docs`**
  from the URL before Astro routes it;
- Astro's own `base` is `/` (Astro sees `/learn/how-it-works/` after the strip; with base `/docs` it
  would redirect to `/docs/` forever);
- the HMR socket is `server.ws.path: '/__hmr'`, which Vite puts below its base: `/docs/__hmr`;
- a small dev-only Vite middleware redirects `/docs` to `/docs/` and collapses the `/docs//…` that
  Astro writes for the page's own module tags.

The build keeps Astro's base `/docs` and no Vite base. Because Astro's base differs between dev and
build, the templates never use `import.meta.env.BASE_URL`; every link is written as `/docs/…`
(`href()` in `docs/site/src/sections.ts`).

The compose service `docs` (profile `ui`, like the other dev servers) mounts the repository whole at
`/src` (the site reads `frontend/projects/shared`), keeps `node_modules` in
`development/data/docs/node_modules`, and has one Traefik router for `Path(/docs) ||
PathPrefix(/docs/)` on both www hosts with the `katalog-isolated` middleware, so the preview is
isolated like production. `development/dev status` prints its URL.

Rejected: **the idp's root-path routing**, for the collision above; **Referer-based routing** of
Vite's paths (a request for `/@vite/client` from a `/docs/` page has that page as Referer, but the
modules it then imports have `/@vite/client` as Referer, so the chain breaks after one hop).

### 7. Links from the app

- **Footer**: `Documentation` first among the footer links of `www`
  (`frontend/projects/www/src/app/app.ts`). The shell's footer rendered every link with
  `routerLink`; `/docs/` is not an Angular route, so the router would show the not-found page. The
  footer link type gains `external?: boolean`; an external link renders as a plain `href`.
- **Workbench**: `Help` at the right end of the status bar
  (`frontend/projects/www/src/app/workbench/status-bar.ts`), opening
  `/docs/learn/browser-workbench/` with `target="_blank"`. Leaving the page would stop the machine,
  so the docs open in a new tab.
- **Browser setup**: `How this works` after the one-line login promise in the setup panel
  (`browser-setup.ts`), to the section that explains it.

Rejected: a **Docs item in the top bar**. The `Application layout` requirement fixes the top bar's
items one by one, and the bar is already full on phones. The footer is where the other "about this
site" pages (AI on this instance, Browser workbench software) already are.

### 8. Content: written from the code, not from memory

Every statement about behaviour was checked against the specs and the code, for example:

| Statement in the docs | Source |
|---|---|
| The installer needs git ≥ 2.11, never Go, and stops with an install command for the system | `backend/internal/downloads/install.sh.tmpl` (`git_fix`, version check) |
| The relay allows port 443 to Anthropic, the Go proxy, Alpine, PyPI, Maven Central and npm | `backend/internal/relay/policy.go` (`DefaultEgress`, `egressPort`) |
| Two tunnels per account, 30 minutes idle | `backend/internal/relay/limits.go` |
| The agent's home is a separate disk whose contents the page never reads | `frontend/projects/www/src/app/workbench/machine/device-store.ts` |
| "Forget Claude Code login", "Forget local copy …", "Forget everything in this browser" | `browser-setup.ts`, the `BrowserStorageCard` |
| Layers base, go, node, python, java and their sizes | `vm/provides`, `vm/README.md` |
| JSPI, no phones or tablets, no private windows | `workbench/machine/unkernel.ts` (`unsupportedReason`) |
| Personas beginner-coach, socratic-questioner, senior-reviewer | `backend/internal/workspaces/defaults/personas/` |
| Agents Claude Code, Codex, opencode; only Claude Code in the browser | `backend/internal/cli/harness.go`, `workbench/browser-agents.ts` |
| Review ranks human > platform > agent | `openspec/specs/reviews/spec.md` |

The **login promise** is explained, not just repeated: the agent's home (`/home/user`, holding
`~/.claude/`) is its own disk in the browser's origin-private storage, keyed by Katalog user and
agent; the page syncs and pushes only `/work`; and the relay carries the TLS bytes the machine itself
encrypts to Anthropic. The page also says what follows from it: don't set it up on a shared
computer; how to forget the login.

The **About** page names no person. The source repository is linked because
`https://gitlab.rand0m.me/api/v4/projects/share%2Fkatalog` answers an unauthenticated request with
`"visibility": "public"` (checked 2026-12-08).

Screenshots were taken with Playwright on `https://www.katalog.localhost` with a user created for
the purpose (an `e2e-…` handle, deleted with the run), never an owner account.

## Risks / Trade-offs

- **Docs drift from the code.** Nothing tests that a sentence is still true. Mitigation: the pages
  name the UI labels and commands exactly as they are, so a rename shows up in a grep; the
  `docs-site` spec makes accuracy a requirement, so a change that alters learner-visible behaviour
  should carry a docs edit.
- **The screenshots show the dev instance** (`katalog.acmealias.org` in paths, an `e2e-…` handle).
  Acceptable for now; they show no email address.
- **Two `base` settings** (dev `/`, build `/docs`) is unusual. It is confined to `astro.config.mjs`
  and explained there; the e2e test runs against the dev server, the Docker build against the build.
- **A Sass import across projects** ties the docs build to the frontend's file layout. If
  `_tokens.scss` moves, the docs build fails loudly, which is the desired outcome.
