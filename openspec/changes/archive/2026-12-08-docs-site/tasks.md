Read `design.md` first. All paths are relative to the repository root.

## 1. The site

- [x] 1.1 `docs/site/`: Astro 7 project (`package.json`, lockfile, `.gitignore`), `astro.config.mjs` with the dev/build bases, the dev middleware and the post-build checks (links, images, inline style or script) (Decisions 3, 6)
- [x] 1.2 Content collections `learn`, `write`, `about` from `docs/<section>/*.md`; layout with top bar, side navigation and footer; overview, section index, page and 404 templates (Decision 2)
- [x] 1.3 `docs.scss` on the app's `_tokens.scss` and `_base.scss`; fonts from `@fontsource-variable`; `public/theme.js` (Decisions 4, 5)
- [x] 1.4 `docs/site/check.sh`

## 2. Content

- [x] 2.1 `docs/learn/`: how-it-works, getting-started, browser-workbench, agents, reviews-and-questionnaires
- [x] 2.2 `docs/write/`: writing-katas, publishing
- [x] 2.3 `docs/about/`: about, privacy-and-security, faq
- [x] 2.4 Screenshots in `docs/site/public/img/`, taken with a self-created user on `www.katalog.localhost`
- [x] 2.5 Every behavioural statement checked against specs and code (Decision 8)

## 3. Build and serving

- [x] 3.1 `deployment/Dockerfile`: stage `docsbuild`, copied into the web image; `Dockerfile.dockerignore`
- [x] 3.2 `deployment/web/nginx.conf`: `location ^~ /docs/` with CSP, isolation headers, 404 page, caching (Decision 4)
- [x] 3.3 `.gitlab-ci.yml`: job `docs:check`, needed by `images`
- [x] 3.4 `development/docker-compose.yml`: service `docs` with its router; `development/dev`: data dir, status line, `ui-check` runs the docs build (Decision 6)

## 4. Links from the app

- [x] 4.1 Shell footer links may be external (plain `href`); unit test
- [x] 4.2 Footer link Documentation in `www`; Help in the workbench status bar; How this works in the browser setup (Decision 7)

## 5. Verification

- [x] 5.1 `e2e/tests/docs.spec.ts`: footer link, every page without console errors and cross-origin isolated, the 404 page
- [x] 5.2 `development/dev ui-check` green; the web image serves `/docs/` with the headers; `npx openspec validate --strict`
