// The documentation site at /docs/ (openspec change docs-site): reachable from the app's footer, every page of
// its navigation loads under the www isolation headers with no console error and no blocked resource, and the
// workbench's setup links to the page about the agent's login. Anonymous: the docs need no account.
import { anonymous, expect, test } from '../lib/fixtures';

test.use({ storageState: anonymous });

test.describe('documentation site', () => {
  test('footer link from the app, every navigation page loads cleanly, cross-origin isolated', async ({ page }) => {
    const problems: string[] = [];
    page.on('console', (m) => {
      if (m.type() === 'error') problems.push(`${page.url()}: ${m.text()}`);
    });
    page.on('response', (r) => {
      if (r.url().includes('/docs/') && r.status() >= 400) problems.push(`${r.status()} ${r.url()}`);
    });

    await page.goto('/katas');
    await page.locator('footer').getByRole('link', { name: 'Documentation' }).click();
    await expect(page).toHaveURL(/\/docs\/$/);
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Learn to code with your AI agent');
    expect(await page.evaluate(() => crossOriginIsolated)).toBe(true);
    // The page's fonts are Katalog's own, self-hosted.
    await expect.poll(() => page.evaluate(() => document.fonts.check('16px "Roboto Condensed Variable"'))).toBe(true);

    // Every section and every page in the navigation.
    const nav = page.getByRole('navigation', { name: 'Documentation' });
    const sections = await nav.locator('a.top-link').evaluateAll((as) => as.map((a) => (a as HTMLAnchorElement).pathname));
    expect(sections).toEqual(['/docs/', '/docs/learn/', '/docs/write/', '/docs/about/']);
    for (const s of sections.slice(1)) {
      await page.goto(s);
      const pages = await nav.locator('.sub-list a').evaluateAll((as) => as.map((a) => (a as HTMLAnchorElement).pathname));
      expect(pages.length, s).toBeGreaterThan(0);
      for (const p of pages) {
        await page.goto(p);
        await expect(page.locator('article.prose h1'), p).toBeVisible();
        await expect(nav.locator(`a[href="${p}"]`)).toHaveAttribute('aria-current', 'page');
      }
    }

    await page.goto('/docs/learn/browser-workbench/#your-agents-login-stays-in-this-browser');
    await expect(page.locator('#your-agents-login-stays-in-this-browser')).toBeInViewport();
    await page.getByRole('link', { name: 'Open Katalog' }).click();
    await expect(page).toHaveURL(/\/$/);
    expect(problems).toEqual([]);
  });

  test('an unknown docs page answers with the docs 404 page', async ({ page }) => {
    const r = await page.goto('/docs/no-such-page/');
    expect(r?.status()).toBe(404);
    await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible();
    await page.locator('main').getByRole('link', { name: 'overview' }).click();
    await expect(page).toHaveURL(/\/docs\/$/);
  });
});
