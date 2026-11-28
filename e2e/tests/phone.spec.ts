import { anonymous, expect, test } from '../lib/fixtures';

test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });

async function noSideScroll(page: import('@playwright/test').Page) {
  const { sw, w } = await page.evaluate(() => ({ sw: document.documentElement.scrollWidth, w: innerWidth }));
  expect(sw, 'no horizontal page scroll').toBeLessThanOrEqual(w);
}

test.describe('phone width', () => {
  test('catalogue', async ({ page, published }) => {
    await page.goto(`/katas?owner=${published.owner}`);
    await expect(page.getByRole('link', { name: new RegExp(published.title) }).first()).toBeVisible();
    await noSideScroll(page);
  });

  test('kata page, Overview and Files', async ({ page, published }) => {
    await page.goto(`/katas/${published.owner}/${published.name}`);
    await expect(page.getByRole('heading', { level: 1, name: published.title })).toBeVisible();
    await noSideScroll(page);
    await page.getByRole('link', { name: 'Files' }).click();
    const toggle = page.getByRole('button', { name: /^Files/ });
    await toggle.click();
    await page.getByRole('tree').getByRole('treeitem', { name: /pool\.go/ }).click();
    await expect(page).toHaveURL(/\/files\/pool\.go/);
    await noSideScroll(page);
  });

  test('the three Katas tabs and their rows', async ({ page, api, published }) => {
    await api.post('/api/v1/attempts', { data: { kata: `${published.owner}/${published.name}`, version: 'v1.0.0' } });
    for (const [path, row] of [[`/katas?owner=${published.owner}`, 'li[ktKataRow]'], ['/katas/mine', 'li[ktKataRow]'], ['/katas/attempts', 'li[ktAttemptRow]']]) {
      await page.goto(path);
      const first = page.locator(row, { hasText: published.title }).first();
      await expect(first).toBeVisible();
      await expect(first.locator('.title')).toBeVisible();
      await expect(first.getByRole('link', { name: `@${published.owner}` })).toBeVisible();
      await expect(first).toContainText(row === 'li[ktKataRow]' ? /\d+ started/ : /\d+\/\d+/);
      await noSideScroll(page);
      const wide = await page.evaluate((sel) => [...document.querySelectorAll(sel)].some((e) => e.scrollWidth > e.clientWidth), row);
      expect(wide, `${path}: a row scrolls sideways`).toBe(false);
    }
  });

  test('the filter bars of My katas and My attempts wrap', async ({ page, published }) => {
    for (const path of ['/katas/mine?language=go&maxMinutes=60', '/katas/attempts?state=open&language=go&owner=' + published.owner]) {
      await page.goto(path);
      const bar = page.locator('kt-filter-bar');
      await expect(bar.getByRole('combobox', { name: 'Language' })).toBeVisible();
      await expect(bar.getByRole('button', { name: 'Clear', exact: true })).toBeVisible();
      expect(await bar.evaluate((e) => e.scrollWidth <= e.clientWidth), `${path}: filter bar scrolls sideways`).toBe(true);
      const right = await bar.evaluate((e) => Math.max(...[...e.querySelectorAll('input,button')].map((x) => x.getBoundingClientRect().right)));
      expect(right, `${path}: a control sticks out`).toBeLessThanOrEqual(390);
      await noSideScroll(page);
    }
  });

  test('the filter bars of the profile Katas and Workspaces tabs wrap', async ({ page, author }) => {
    for (const [path, control] of [
      [`/${author.handle}/katas?language=go&maxMinutes=60`, page.getByRole('combobox', { name: 'Language' })],
      [`/${author.handle}/workspaces?q=coach&outdated=true`, page.getByRole('radio', { name: 'Up to date' })],
    ] as const) {
      await page.goto(path);
      const bar = page.locator('kt-filter-bar');
      await expect(control).toBeVisible();
      await expect(bar.getByRole('button', { name: 'Clear', exact: true })).toBeVisible();
      expect(await bar.evaluate((e) => e.scrollWidth <= e.clientWidth), `${path}: filter bar scrolls sideways`).toBe(true);
      const right = await bar.evaluate((e) => Math.max(...[...e.querySelectorAll('input,button')].map((x) => x.getBoundingClientRect().right)));
      expect(right, `${path}: a control sticks out`).toBeLessThanOrEqual(390);
      await noSideScroll(page);
    }
  });

  test('own profile: tab rows scroll inside themselves, no page scroll', async ({ page, author }) => {
    await page.goto(`/${author.handle}`);
    const tabs = page.getByRole('navigation', { name: 'Profile' });
    await expect(tabs.getByRole('link', { name: 'Settings' })).toHaveCount(1);
    await noSideScroll(page);
    const inner = await tabs.evaluate((e) => {
      const el = [e, ...e.querySelectorAll('*')].find((x) => x.scrollWidth > x.clientWidth && ['auto', 'scroll'].includes(getComputedStyle(x).overflowX));
      return !!el;
    });
    expect(inner, 'the tab row scrolls inside itself').toBe(true);

    await page.goto(`/${author.handle}/settings/notifications`);
    const sub = page.getByRole('navigation', { name: 'Settings' });
    await expect(sub.getByRole('link', { name: 'Notifications' })).toHaveAttribute('aria-current', 'page');
    await expect(page.getByRole('heading', { level: 2, name: 'Notifications' })).toBeVisible();
    await noSideScroll(page);
    const below = await page.evaluate(() => {
      const [p, s] = ['Profile', 'Settings'].map((n) => document.querySelector(`nav[aria-label="${n}"]`)!.getBoundingClientRect());
      return s.top >= p.bottom - 1 && s.height <= p.height;
    });
    expect(below, 'the settings row sits below the profile row and is not taller').toBe(true);
  });

  test('the Search button opens the box and suggestions fit', async ({ page, published }) => {
    await page.goto('/dashboard');
    const toggle = page.getByRole('button', { name: 'Search' });
    await expect(toggle).toBeVisible({ timeout: 15_000 });
    await toggle.click();
    const box = page.getByRole('combobox', { name: 'Search katas and people' });
    await expect(box).toBeVisible();
    await expect(box).toBeFocused();
    await box.fill(published.owner);
    await expect(page.getByRole('option').first()).toBeVisible();
    await noSideScroll(page);
    const out = await page.getByRole('option').evaluateAll((els) => els.some((e) => e.getBoundingClientRect().right > innerWidth + 1));
    expect(out, 'a suggestion overflows the viewport').toBe(false);
  });

  test('top bar signed in: items fit, no navigation button, the handle is hidden beside the avatar', async ({ page, author }) => {
    await page.goto('/dashboard');
    const bar = page.locator('header.top');
    const menu = bar.getByRole('button', { name: `Account menu, @${author.handle}` });
    await expect(menu).toBeVisible({ timeout: 15_000 });
    await expect(bar.getByRole('link', { name: 'Katalog' })).toBeVisible();
    await expect(bar.getByRole('button', { name: 'Search' })).toBeVisible();
    await expect(bar.getByRole('link', { name: /^Inbox/ })).toBeVisible();
    await expect(bar.getByRole('button', { name: 'Navigation' })).toHaveCount(0);
    await expect(menu.locator('.name')).toBeHidden().catch(async () => {
      // Visually hidden (1px, clipped) rather than display:none: it must not take room.
      expect((await menu.locator('.name').boundingBox())!.width).toBeLessThanOrEqual(1);
    });
    await noSideScroll(page);
  });

  test.describe('signed out', () => {
    test.use({ storageState: anonymous });
    test('top bar: items fit, no navigation button', async ({ page }) => {
      await page.goto('/');
      const bar = page.locator('header.top');
      await expect(bar.getByRole('link', { name: 'Katalog' })).toBeVisible();
      await expect(bar.getByRole('button', { name: 'Search' })).toBeVisible({ timeout: 15_000 });
      await expect(bar.getByRole('link', { name: 'Sign in' })).toBeVisible();
      await expect(bar.getByRole('button', { name: /^Theme:/ })).toBeVisible();
      await expect(bar.getByRole('button', { name: 'Navigation' })).toHaveCount(0);
      await noSideScroll(page);
    });
  });
});
