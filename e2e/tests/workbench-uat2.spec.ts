// Regression checks for the browser workbench's UAT round 2 findings (2026-12-08): Claude Code 2.1.337's sign-in URLs
// (claude.com/cai) never offered, the strip's link is the code flow (A); the workbench never exceeds the viewport, the
// status bar is not cut at 768 px (1, 7); no keyboard trap in the terminal (2); build output ignored by default (5);
// a plain Push for commits only (6); the relay unreachable at boot: plain words, the browser's copy keeps working (3);
// a Katalog sign-out stops the bridge within seconds and the status bar says so (4, B).
// Needs the VM images on the stack (/vm/index.json: development/dev vm-build) and a Chromium with WebAssembly JSPI.
import { execFileSync } from 'node:child_process';
import { join } from 'node:path';
import type { Page } from '@playwright/test';
import { expect, test } from '../lib/fixtures';
import { repoRoot } from '../lib/katalog';
import { run, shot } from '../lib/workbench';

// The shapes Claude Code 2.1.337 builds: CLAUDE_AI_AUTHORIZE_URL, the local callback or MANUAL_REDIRECT_URL.
const PARAMS = (redirect: string) =>
  'code=true&client_id=9d1c250a-e61b-44d9-88ed-5944d1962f5e&response_type=code&redirect_uri=' + encodeURIComponent(redirect) +
  '&scope=org%3Acreate_api_key+user%3Aprofile+user%3Ainference+user%3Asessions%3Aclaude_code+user%3Amcp_servers' +
  '&code_challenge=Fz2d1q3kq0Xv2hS5n1oQm0B3cXw8Ykq3n0QJb2zT4aE&code_challenge_method=S256&state=Qm9vbGVhbi1zdGF0ZS12YWx1ZQ';
const LOCAL = `https://claude.com/cai/oauth/authorize?${PARAMS('http://localhost:39401/callback')}`;
const CODE = `https://claude.com/cai/oauth/authorize?${PARAMS('https://platform.claude.com/oauth/code/callback')}`;

/** The page fits the viewport: no document scrolling, the status bar and the terminal panel inside it. */
async function fitsViewport(page: Page): Promise<void> {
  const m = await page.evaluate(() => {
    const r = (s: string) => document.querySelector(s)?.getBoundingClientRect();
    return {
      vh: innerHeight,
      doc: document.scrollingElement!.scrollHeight,
      status: r('kt-status-bar')?.bottom ?? Infinity,
      panel: r('kt-terminal-panel')?.bottom ?? Infinity,
      chain: ['kt-shell', 'kt-shell .body', 'main', 'kt-workbench-page', 'kt-workbench-frame', 'kt-workbench-frame > .main', 'aside.sidebar', 'kt-kata-view', 'kt-workbench-frame .column']
        .map((s) => `${s}=${Math.round(r(s)?.height ?? -1)}`).join(' ') +
        ` shell.class=${document.querySelector('kt-shell')?.className} main.css=${(() => { const c = getComputedStyle(document.querySelector('main')!); return [c.height, c.overflow, c.maxWidth, c.flex].join('/'); })()}`,
    };
  });
  expect(m.doc, JSON.stringify(m)).toBeLessThanOrEqual(m.vh + 1);
  expect(m.status, JSON.stringify(m)).toBeLessThanOrEqual(m.vh + 1);
  expect(m.panel, JSON.stringify(m)).toBeLessThanOrEqual(m.vh + 1);
}

const inTerminal = (page: Page) => page.evaluate(() => !!document.activeElement?.closest('kt-terminal-view'));

test.describe('browser workbench: UAT round 2 regressions', () => {
  test.describe.configure({ timeout: 25 * 60_000 });

  test('sign-in URLs, layout, keyboard, Push, relay down, sign-out', async ({ page, api, author, context }) => {
    const jspi = await page.evaluate(() => typeof (WebAssembly as unknown as { Suspending?: unknown }).Suspending === 'function');
    test.skip(!jspi, 'this Chromium has no WebAssembly JSPI, which the in-browser machine needs');
    test.skip(!(await api.get('/vm/index.json')).ok(), 'no VM images on this stack (development/dev vm-build)');
    // Never leave the dev stack: Claude's sign-in pages are answered locally.
    await context.route(/^https:\/\/(claude\.ai|claude\.com|platform\.claude\.com|console\.anthropic\.com)\//, (r) =>
      r.fulfill({ status: 200, contentType: 'text/html', body: '<p>stub</p>' }),
    );
    await page.setViewportSize({ width: 1440, height: 900 });
    // A session of this test's own: the sign-out at its end must not end the worker's session other tests use.
    expect((await page.request.post('/api/v1/auth/login', { data: { email: author.email, password: author.password } })).ok()).toBe(true);

    const name = `uat2-${Math.random().toString(16).slice(2, 8)}`;
    const created = await api.post('/api/v1/workspaces', { data: { name, persona: 'socratic-questioner', agent: 'claude-code' } });
    expect(created.status(), await created.text()).toBe(201);
    const ws = await created.json();
    await page.goto(`/${author.handle}/workspaces/${ws.id}`);
    await page.getByTestId('setup-in-browser').click();
    await expect(page.getByRole('button', { name: 'Continue' })).toBeEnabled({ timeout: 20_000 });
    await page.getByRole('button', { name: 'Continue' }).click();
    await page.getByTestId('store-and-download').click();
    await page.getByTestId('launch-after-setup').click();
    await expect(page.locator('kt-workbench-frame')).toBeVisible({ timeout: 8 * 60_000 });

    // 2: nothing in the terminal has focus after the load.
    await page.waitForTimeout(1500);
    expect(await inTerminal(page)).toBe(false);

    // 1: the Kata view's picker scrolls inside its panel; the workbench fits the viewport.
    await expect(page.getByTestId('kata-picker')).toBeVisible();
    await fitsViewport(page);
    await page.setViewportSize({ width: 1280, height: 640 });
    await fitsViewport(page);
    // 7: at 768 px nothing on the status bar's right is cut ("Editor focu").
    await page.setViewportSize({ width: 768, height: 700 });
    await fitsViewport(page);
    const presets = await page.evaluate(() => {
      const b = [...document.querySelectorAll('kt-status-bar .presets button')].map((e) => e.getBoundingClientRect());
      return { right: Math.max(...b.map((r) => r.right)), bar: document.querySelector('kt-status-bar')!.getBoundingClientRect().right };
    });
    expect(presets.right).toBeLessThanOrEqual(presets.bar);
    await shot(page, 'uat2-01-768');
    await page.setViewportSize({ width: 1440, height: 900 });

    // 2: Ctrl+M in a terminal: Tab leaves it; the terminal's header says so.
    await page.locator('kt-terminal-view.shown .xterm-screen').click();
    expect(await inTerminal(page)).toBe(true);
    await page.keyboard.press('Control+m');
    await expect(page.getByTestId('terminal-keys')).toHaveClass(/on/);
    await page.keyboard.press('Tab');
    expect(await inTerminal(page)).toBe(false);
    await page.locator('kt-terminal-view.shown .xterm-screen').click();
    await page.keyboard.press('Control+m');
    await expect(page.getByTestId('terminal-keys')).not.toHaveClass(/on/);

    // A: Claude Code 2.1.337's local-callback URL (claude.com/cai) is never offered; the strip links its code flow.
    await page.getByRole('button', { name: 'New terminal', exact: true }).click();
    await expect.poll(() => inTerminal(page), { timeout: 10_000 }).toBe(true); // a new shell is focused
    expect((await run(page, `xdg-open '${LOCAL}'`)).code).toBe(0);
    await page.waitForTimeout(1500);
    await expect(page.locator('kt-workbench-frame .offer')).toHaveCount(0);
    await expect(page.getByTestId('agent-menu')).toContainText('not signed in');
    await page.locator('[data-terminal="agent"]').click();
    await expect(page.getByTestId('agent-connect').getByTestId('open-sign-in')).toHaveAttribute('href', CODE);
    await shot(page, 'uat2-02-sign-in');

    // 5 and 6: build output stays out of git without a .gitignore; commits only get a plain Push.
    await page.locator('[data-terminal="shell"]').last().click();
    const ignored = await run(page, 'mkdir -p target __pycache__ && touch target/app __pycache__/m.pyc && git status --porcelain --untracked-files=all | grep -c -e target/ -e __pycache__/; git commit -q --allow-empty -m "e2e: push only"');
    expect(ignored.out).toMatch(/^0$/m);
    await page.getByTestId('sync-status').click();
    const card = page.locator(`kt-sync-view [data-repo="${name}"]`);
    await expect(card.getByTestId('push-only')).toBeVisible({ timeout: 15_000 });
    await expect(card.getByRole('button', { name: 'Commit & push' })).toHaveCount(0);
    await card.getByTestId('push-only').click();
    await expect(page.getByTestId('sync-status')).toContainText('Everything on Katalog', { timeout: 60_000 });

    // 3: the relay unreachable at boot: no Go error, the browser's copy keeps working. The machine's WebSocket is
    // opened in its worker, out of reach of page.routeWebSocket and of the DevTools URL blocking, so this stops the
    // dev stack's relay for a minute: only with KATALOG_E2E_RELAY_DOWN=1.
    let tab = page;
    if (process.env.KATALOG_E2E_RELAY_DOWN === '1') {
      const compose = ['compose', '-f', join(repoRoot, 'development', 'docker-compose.yml'), '--project-directory', join(repoRoot, 'development')];
      execFileSync('docker', [...compose, 'stop', 'relay'], { stdio: 'ignore' });
      try {
        page.once('dialog', (d) => void d.accept());
        await page.reload();
        await expect(page.locator('kt-workbench-frame')).toBeVisible({ timeout: 5 * 60_000 });
        await expect(page.getByTestId('notice-relay')).toBeVisible({ timeout: 30_000 });
        await expect(page.locator('body')).not.toContainText('address family not supported');
        await expect(page.locator('body')).not.toContainText('katalog setup failed');
        await shot(page, 'uat2-03-relay-down');
      } finally {
        execFileSync('docker', [...compose, 'start', 'relay'], { stdio: 'ignore' });
      }
      await expect.poll(async () => (await api.get('/relay/v1/ping')).status(), { timeout: 120_000 }).toBe(204);
      // Back with the network, in a fresh tab (the closed one released the machine).
      tab = await context.newPage();
      await page.close();
      await tab.setViewportSize({ width: 1440, height: 900 });
      await tab.goto(`/workbench/${name}`);
      await expect(tab.locator('kt-workbench-frame')).toBeVisible({ timeout: 5 * 60_000 });
      await tab.getByRole('button', { name: 'New terminal', exact: true }).click();
    } else {
      await tab.locator('[data-terminal="shell"]').last().click();
    }
    expect((await run(tab, 'katalog whoami')).code).toBe(0);

    // 4 and B: signed out of Katalog (the shell's own sign-out): the bridge refuses within seconds, git too.
    expect(await tab.evaluate(async () => (await fetch('/api/v1/auth/logout', { method: 'POST', credentials: 'same-origin' })).status)).toBe(204);
    const t0 = Date.now();
    const who = await run(tab, 'katalog whoami', 30_000);
    expect(who.code, who.out).toBe(3);
    expect(Date.now() - t0).toBeLessThan(20_000);
    const ls = await run(tab, 'GIT_TERMINAL_PROMPT=0 git ls-remote origin >/dev/null 2>&1', 30_000);
    expect(ls.code).not.toBe(0);
    await expect(tab.getByTestId('sync-status')).toContainText('Signed out of Katalog', { timeout: 15_000 });
    await expect(tab.getByTestId('status-sign-in')).toBeVisible();
    await expect(tab.locator('kt-status-bar')).not.toContainText('Nothing to push');
    await shot(tab, 'uat2-04-signed-out');
  });
});
