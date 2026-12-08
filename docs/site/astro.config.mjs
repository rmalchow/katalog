// @ts-check
// Katalog's documentation site (openspec change docs-site, design.md). Static output under /docs,
// written to dist/ and served by the web image's nginx at /docs/ under a CSP that allows no inline
// script or style (design.md Decision 4). The pages are Markdown outside this project: ../learn,
// ../write and ../about (design.md Decision 2).
import { access, readdir, readFile, writeFile } from 'node:fs/promises';
import { join, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig, passthroughImageService } from 'astro/config';

// `astro dev` runs behind Traefik on the same host as the Angular dev server, which owns /@vite/,
// /@fs/, /node_modules/ and /src/ there. So in dev every path of this site, Vite's own included,
// lives below /docs/: Vite's base is /docs/ (it strips the prefix before Astro routes), Astro's base
// is / and the pages link /docs/… themselves. The build has Astro's base /docs (design.md Decision 6).
const dev = process.argv.includes('dev');

/**
 * Dev only: /docs redirects to /docs/ (as nginx does), and Astro writes the page's own module tags
 * as /docs//…, whose double slash is collapsed so they reach Vite.
 * @type {import('vite').Plugin}
 */
const devSlashes = {
  name: 'katalog-docs-dev-slashes',
  configureServer(server) {
    server.middlewares.use((req, res, next) => {
      if (req.url === '/docs' || req.url?.startsWith('/docs?')) {
        res.writeHead(301, { Location: '/docs/' + req.url.slice(5) });
        res.end();
        return;
      }
      if (req.url?.startsWith('/docs//')) req.url = '/docs/' + req.url.slice(7);
      next();
    });
  },
};

/**
 * After the build, over every built page: GFM table alignment, which renders as
 * style="text-align: …" and is blocked by the CSP, becomes class="align-…"; any other inline
 * style or script, and any data: URL in a stylesheet, fails the build; every link to /docs/… must name a built page and, with a
 * #fragment, an id on it; and every image /docs/… must name a built file. Otherwise the build fails
 * listing what is broken (design.md Decision 3).
 * @type {import('astro').AstroIntegration}
 */
const postBuild = {
  name: 'katalog-docs-post-build',
  hooks: {
    'astro:build:done': async ({ dir, logger }) => {
      const root = fileURLToPath(dir);
      /** @type {Map<string, string>} page URL (/docs/learn/x/) → its HTML */
      const pages = new Map();
      const inline = [];
      for (const name of await readdir(root, { recursive: true })) {
        // A data: URL in a stylesheet (a small font Vite inlined) is blocked by font-src/img-src 'self'.
        if (name.endsWith('.css') && /url\(\s*["']?data:/.test(await readFile(join(root, name), 'utf8'))) {
          inline.push(`${name.split(sep).join('/')} (data: URL)`);
        }
        if (!name.endsWith('.html')) continue;
        const file = join(root, name);
        const html = await readFile(file, 'utf8');
        const out = html.replace(/ style="text-align: ?(left|center|right);?"/g, ' class="align-$1"');
        if (out !== html) await writeFile(file, out);
        const rel = name.split(sep).join('/');
        if (/ style="|<style[\s>]|<script(?![^>]*\ssrc=)[\s>]/.test(out)) inline.push(rel);
        pages.set('/docs/' + rel.replace(/(^|\/)index\.html$/, '$1'), out);
      }
      if (inline.length) throw new Error(`inline style, script or data: URL (blocked by the CSP) in:\n  ${inline.join('\n  ')}`);
      const broken = [];
      for (const [page, html] of pages) {
        for (const [, href] of html.matchAll(/<a\s[^>]*?\bhref="(\/docs\/[^"]*)"/g)) {
          const [path, fragment] = href.split('#');
          const target = pages.get(path) ?? pages.get(path + '/');
          const ids = target && new Set([...target.matchAll(/ id="([^"]*)"/g)].map((m) => m[1]));
          if (!target || (fragment && !ids.has(decodeURIComponent(fragment)))) broken.push(`${page} → ${href}`);
        }
        for (const [, src] of html.matchAll(/<img\s[^>]*?\bsrc="(\/docs\/[^"]*)"/g)) {
          try {
            await access(join(root, decodeURIComponent(src.slice('/docs/'.length))));
          } catch {
            broken.push(`${page} → image ${src}`);
          }
        }
      }
      if (broken.length) throw new Error(`broken documentation links or images:\n  ${[...new Set(broken)].join('\n  ')}`);
      logger.info(`${pages.size} pages, no inline style or script, every /docs/ link and image resolves`);
    },
  },
};

export default defineConfig({
  base: dev ? '/' : '/docs',
  build: { format: 'directory', inlineStylesheets: 'never' },
  // Screenshots are files of public/img, committed as WebP at their final size and linked as
  // /docs/img/…: no image pipeline (whose dev endpoint would sit at /_image, outside /docs).
  image: { service: passthroughImageService() },
  // Shiki writes style="" on every token; fenced code is styled by docs.scss instead.
  markdown: { syntaxHighlight: false },
  integrations: [postBuild],
  devToolbar: { enabled: false },
  vite: {
    base: dev ? '/docs/' : undefined,
    // Every font and image a file of its own: the CSP allows no data: URLs (design.md Decision 4).
    build: { assetsInlineLimit: 0 },
    plugins: dev ? [devSlashes] : [],
    // The design tokens live outside the project, and dev serves files only from allowed directories.
    server: {
      // Below Vite's base: the socket is at /docs/__hmr.
      ws: { path: '/__hmr' },
      fs: { allow: ['.', '../../frontend/projects/shared/src/styles'] },
    },
  },
});
