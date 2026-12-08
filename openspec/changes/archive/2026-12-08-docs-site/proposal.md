## Why

Katalog has no place that explains itself. A visitor who lands on `https://www.ktlg.dev/` sees the
catalogue and a sign-in button, but nothing tells them what a *kata* is, why an AI agent is involved,
what `curl -fsSL https://www.ktlg.dev/install.sh | sh` will do to their machine, or what happens to
their code. The only explanations today are scattered across the app (the dashboard's install box,
the setup dialog of the browser workbench, the footer pages **AI on this instance** and **Browser
workbench software**) and across `openspec/specs/`, which is written for implementers, not learners.

Two things make this pressing now:

- **The browser workbench is about to ship** (the change set archived in commit `1081266`). It runs
  a whole Linux machine in a browser tab, asks the learner to sign Claude Code in inside that tab,
  and connects the machine to the internet through Katalog's relay. The setup dialog makes one
  promise in a single line: *"Your agent's login will be stored in this browser only. Katalog's
  servers never receive it."* A careful learner will want to know **why** that is true, what the
  relay can reach, and what "Forget" removes. That needs a page, not a tooltip.
- **Authors have no guide.** Writing a kata means writing a `katalog.yaml` manifest with
  `formatVersion`, objectives and *checks* (plain-language statements a reviewer judges; see the
  `kata-manifest` spec). The only example is `examples/katas/go-worker-pool/`, which a newcomer will
  not find from the web app.

This change adds a documentation site at `/docs/` on the www host, written for learners and
authors, and links it from the app.

A note on vocabulary used throughout:

- A **static site** is a set of plain HTML, CSS and image files produced once at build time; serving
  it needs no program, only a web server that returns files. The site here is built with
  **Astro**, a static-site generator that turns Markdown pages and a few `.astro` templates into
  such files (the owner's other project, the idp, uses the same tool for its docs at `/docs`).
- **CSP** (Content-Security-Policy) is a response header that tells the browser which sources a page
  may load scripts, styles, images and fonts from. A strict CSP without `'unsafe-inline'` means no
  `<script>…</script>` and no `style="…"` in the HTML: everything must come from files.
- **COOP/COEP** are the two headers (`Cross-Origin-Opener-Policy: same-origin`,
  `Cross-Origin-Embedder-Policy: credentialless`) that make a page *cross-origin isolated*, which the
  workbench needs for `SharedArrayBuffer` and so for more than one CPU in the in-browser machine.
  Every page on www sends them (workbench-machine design.md Decision 1); a page under them may only
  embed cross-origin resources that agree to it, which is one more reason for the docs to load
  nothing from elsewhere.

## What Changes

- **New: the documentation site** in `docs/site/` (Astro 7, static output under base `/docs`),
  with its pages as Markdown in three sections: `docs/learn/` (how it works, getting started with the
  CLI, the browser workbench, your agent and Katalog, reviews and questionnaires), `docs/write/`
  (writing a kata, publishing a kata) and `docs/about/` (about the project, privacy and security,
  questions and answers). Screenshots in `docs/site/public/img/`.
- **Look**: Katalog's own design tokens and base styles, imported as they are from
  `frontend/projects/shared/src/styles/` (`_tokens.scss`, `_base.scss`), the self-hosted fonts
  Roboto Condensed and JetBrains Mono from the same `@fontsource-variable` packages as the app, light
  and dark following the theme chosen in the app (one external script, `docs/site/public/theme.js`).
- **Build checks**: a post-build step fails the build on a `/docs/…` link that does not resolve to a
  page or heading, on a `/docs/…` image that does not exist, and on any inline style or script.
- **Serving**: the web image's nginx serves the built site at `/docs/` with a strict CSP and the
  COOP/COEP headers; no new image, service or route in production (Traefik already sends every
  path that is not api, mcp, git, relay or vm to the web image).
- **Build**: a `docsbuild` stage in `deployment/Dockerfile`; a CI job `docs:check` running
  `docs/site/check.sh`; `development/dev ui-check` runs it too.
- **Development**: a `docs` service in `development/docker-compose.yml` runs `astro dev` with live
  reload at `https://www.<domain>/docs/`, every path of it (Vite's own included) below `/docs/`.
- **Links from the app**: **Documentation** in the www footer; **Help** in the workbench's status
  bar (opens the workbench page in a new tab, so the machine keeps running); **How this works** next
  to the login promise in the browser setup.
- **Tests**: `e2e/tests/docs.spec.ts` (footer link, every page loads without console errors under
  the isolation headers, the 404 page); a unit test for the footer's plain link.

## Capabilities

### New Capabilities
- `docs-site`: the documentation site: its content contract, build checks, serving and development
  serving.

### Modified Capabilities
- `deployment`: *Production images*: the web image also serves the documentation site.
- `web-app`: new requirement *Documentation links* (footer, workbench help, setup note).

## Impact

- New: `docs/site/` (Astro project, `package.json`, lockfile, `check.sh`), `docs/learn/`,
  `docs/write/`, `docs/about/`, `e2e/tests/docs.spec.ts`.
- Changed: `deployment/Dockerfile` (+ `Dockerfile.dockerignore`), `deployment/web/nginx.conf`, `docs/development.md`,
  `.gitlab-ci.yml`, `development/docker-compose.yml`, `development/dev`,
  `frontend/projects/shared/src/kit/shell/shell.{ts,html,spec.ts}`,
  `frontend/projects/www/src/app/app.ts`, `.../workbench/status-bar.ts`,
  `.../pages/profile/workspaces/browser-setup.ts`.
- No backend change, no migration, no new environment variable, no new production service, no
  change to Traefik's production routes.
- New dependency (docs only): `astro` 7.4.14 and `sass` (same version as the frontend's), in their
  own `docs/site/package.json`, not in the Angular workspace.
