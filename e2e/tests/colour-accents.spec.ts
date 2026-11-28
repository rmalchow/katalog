import type { Page } from '@playwright/test';
import { expect, test } from '../lib/fixtures';

/** Screenshots go here; KATALOG_E2E_SHOTS points them elsewhere (e.g. a scratch folder). */
const shots = process.env.KATALOG_E2E_SHOTS ?? 'screenshots';
const WIDTHS = [1440, 390] as const;
const THEMES = ['light', 'dark'] as const;

/** Every width and theme of the current page, after `ready` holds in each. */
async function shoot(page: Page, name: string, ready: () => Promise<void>) {
  for (const width of WIDTHS) {
    await page.setViewportSize({ width, height: width === 390 ? 844 : 1000 });
    for (const theme of THEMES) {
      await page.emulateMedia({ colorScheme: theme, reducedMotion: 'reduce' });
      await page.waitForTimeout(500); // let the theme switch and the resize repaint everything
      await ready();
      await page.screenshot({ path: `${shots}/colour-accents-${name}-${width}-${theme}.png`, fullPage: true });
    }
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.emulateMedia({ colorScheme: 'light' });
}

/** The value of a custom property or colour, as the browser computes it. */
const computed = (page: Page, selector: string, prop: string) =>
  page.locator(selector).first().evaluate((e, p) => getComputedStyle(e).getPropertyValue(p).trim(), prop);

test.describe('colour accents', () => {
  test('kata page: header tinted in the lead technology, tile, ember Start attempt', async ({ page, published }) => {
    await page.goto(`/katas/${published.owner}/${published.name}`);
    await expect(page.getByRole('heading', { level: 1, name: published.title })).toBeVisible();
    const head = page.locator('kt-page.tinted');
    await expect(head).toHaveCount(1);
    await expect(page.locator('kt-page .head kt-tech-tile[data-tech="go"]')).toBeVisible();
    expect(await computed(page, 'kt-page.tinted', '--tech-tint')).toMatch(/^#[0-9a-f]{6}$/);
    // The current tab is underlined in the technology's ink.
    const ink = await computed(page, 'kt-page.tinted', '--tech-ink');
    const underline = await page.locator('kt-subnav a.current').evaluate((a) => getComputedStyle(a).borderBottomColor);
    const rgb = (hex: string) => `rgb(${[1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)).join(', ')})`;
    expect(underline).toBe(rgb(ink));
    const start = page.getByRole('button', { name: 'Start attempt' });
    await expect(start).toHaveAttribute('data-tone', 'ember');
    // About card: difficulty as a toned badge with its dot meter.
    await expect(page.locator('aside kt-difficulty[data-level="intermediate"]')).toHaveText('Intermediate');
    await shoot(page, 'kata-page', () => expect(start).toBeVisible());
  });

  test('catalogue and My attempts rows: strip, tile, difficulty; an open attempt in ember', async ({ page, api, published }) => {
    await api.post('/api/v1/attempts', { data: { kata: `${published.owner}/${published.name}`, version: 'v1.0.0' } });

    await page.goto(`/katas?owner=${published.owner}`);
    const row = page.locator('li[ktKataRow]', { hasText: published.title }).first();
    await expect(row).toBeVisible();
    await expect(row.locator('.media kt-tech-tile[data-tech="go"]')).toBeVisible();
    await expect(row.locator('kt-difficulty')).toHaveText('Intermediate');
    expect(await row.evaluate((e) => getComputedStyle(e).borderLeftWidth)).toBe('4px');
    await shoot(page, 'catalogue', () => expect(row).toBeVisible());

    await page.goto('/katas/attempts');
    const attempt = page.locator('li[ktAttemptRow]', { hasText: published.title }).first();
    await expect(attempt).toHaveClass(/\bopen\b/);
    await expect(attempt.locator('kt-progress')).toHaveAttribute('data-tone', 'ember');
    await shoot(page, 'attempts', () => expect(attempt).toBeVisible());
  });

  test('dashboard: accent bars, the streak tile in ember with the last seven days', async ({ page, published }) => {
    await page.goto(`/katas/${published.owner}/${published.name}`);
    await page.getByRole('button', { name: 'Start attempt' }).click();
    await expect(page).toHaveURL(/\/attempts\/[0-9a-f-]+$/);

    await page.goto('/dashboard');
    const streak = page.locator('kt-stat[data-tone="ember"]');
    await expect(streak).toContainText('Streak');
    const week = streak.getByRole('img', { name: /^Active on [1-7] of the last 7 days$/ });
    await expect(week).toBeVisible();
    await expect(week.locator('i.on').last()).toBeVisible(); // today: the attempt just started
    // Every tile carries an accent bar (the author's published version adds a sixth).
    await expect(page.locator('kt-stat:not(.accented)')).toHaveCount(0);
    expect(await page.locator('kt-stat.accented').count()).toBeGreaterThanOrEqual(5);
    const cont = page.getByRole('region', { name: 'Continue' });
    await shoot(page, 'dashboard', () => expect(cont.locator('li[ktAttemptRow]').first()).toBeVisible());
  });

  test('own profile on a phone: the current tab is scrolled into view on load and after a navigation', async ({ page, author }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const tabs = page.getByRole('navigation', { name: 'Profile' });
    /** The tab lies wholly inside the scrolling row. */
    const inView = (name: string) =>
      tabs.evaluate((nav, n) => {
        const row = nav.querySelector('ul')!.getBoundingClientRect();
        const a = [...nav.querySelectorAll('a')].find((x) => x.textContent!.trim().startsWith(n))!.getBoundingClientRect();
        return a.left >= row.left - 0.5 && a.right <= row.right + 0.5;
      }, name);

    await page.goto(`/${author.handle}/settings`);
    await expect(tabs.getByRole('link', { name: 'Settings' })).toHaveAttribute('aria-current', 'page');
    await expect.poll(() => inView('Settings'), { message: 'Settings visible on load' }).toBe(true);
    expect(await inView('Overview'), 'the row is narrower than its seven tabs').toBe(false);

    // Back to the Overview without a reload: the row scrolls back to the current tab.
    await page.goto(`/${author.handle}`);
    await expect.poll(() => inView('Overview')).toBe(true);
    await tabs.getByRole('link', { name: 'Settings' }).click();
    await expect(page).toHaveURL(new RegExp(`/${author.handle}/settings`));
    await page.goBack();
    await expect(tabs.getByRole('link', { name: 'Overview' })).toHaveAttribute('aria-current', 'page');
    await expect.poll(() => inView('Overview'), { message: 'Overview visible after going back' }).toBe(true);

    await page.goto(`/${author.handle}/workspaces`);
    await expect.poll(() => inView('Workspaces')).toBe(true);
    for (const theme of THEMES) {
      await page.emulateMedia({ colorScheme: theme });
      await page.waitForTimeout(500);
      await page.screenshot({ path: `${shots}/colour-accents-profile-390-${theme}.png`, fullPage: true });
    }
  });
});
