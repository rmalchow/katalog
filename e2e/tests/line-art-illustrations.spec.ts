import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../lib/fixtures';
import { createUser, storageStateFor } from '../lib/katalog';

/** Screenshots go here; KATALOG_E2E_SHOTS points them elsewhere (e.g. a scratch folder). */
const shots = process.env.KATALOG_E2E_SHOTS ?? 'screenshots';
const WIDTHS = [1440, 390] as const;
const THEMES = ['light', 'dark'] as const;

/** Every width and theme of the current page; `target` is shot on its own when given, else the full page. */
async function shoot(page: Page, name: string, target?: Locator) {
  for (const width of WIDTHS) {
    await page.setViewportSize({ width, height: width === 390 ? 844 : 1000 });
    for (const theme of THEMES) {
      await page.emulateMedia({ colorScheme: theme, reducedMotion: 'reduce' });
      await page.waitForTimeout(500); // let the theme switch and the resize repaint everything
      const path = `${shots}/line-art-${name}-${width}-${theme}.png`;
      // A section on its own: clipped from the full page, so the sticky top bar stays at the top.
      const clip = target ? await target.evaluate((e) => { const r = e.getBoundingClientRect(); return { x: r.x, y: r.y + scrollY, width: r.width, height: r.height }; }) : undefined;
      await page.screenshot({ path, fullPage: true, clip });
    }
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.emulateMedia({ colorScheme: 'light' });
}

/** The empty state of a list shows the decorative drawing, modest in size, above its text. */
async function expectDrawn(empty: Locator, text: string | RegExp) {
  await expect(empty).toContainText(text);
  const drawing = empty.locator('kt-illustration[data-name="empty"]');
  await expect(drawing).toBeVisible();
  await expect(drawing).toHaveAttribute('aria-hidden', 'true');
  const box = (await drawing.boundingBox())!;
  expect(box.width).toBeLessThanOrEqual(161);
  // The line follows the theme: its stroke is --la-line.
  const stroke = await drawing.locator('svg rect.ln').first().evaluate((e) => getComputedStyle(e).stroke);
  const line = await drawing.evaluate((e) => getComputedStyle(e).color);
  expect(stroke).toBe(line);
}

test.describe('line-art illustrations', () => {
  test('/_kit shows every drawing in both themes and the line ratios', async ({ page }) => {
    await page.goto('/_kit');
    const section = page.getByRole('region', { name: 'Illustrations' });
    for (const theme of THEMES) {
      const panel = section.locator(`[data-theme-scope="${theme}"][data-testid="illustrations"]`);
      await expect(panel.locator('kt-illustration')).toHaveCount(5);
    }
    // Both themes keep the line at 3:1 or more on every backdrop, read live from the running tokens.
    const ratios = await section.locator('[data-testid="line-ratios"] span').allTextContents();
    const lines = ratios.filter((r) => r.startsWith('line/'));
    expect(lines.length).toBe(8);
    for (const r of lines) expect(Number(r.split(' ').at(-1))).toBeGreaterThanOrEqual(3);
    await section.scrollIntoViewIfNeeded();
    await shoot(page, 'kit', section);
  });

  test('empty lists of a fresh user: dashboard Continue, My attempts, My katas', async ({ browser }) => {
    const fresh = await createUser();
    const ctx = await browser.newContext({ storageState: await storageStateFor(fresh) });
    try {
      const page = await ctx.newPage();
      await page.goto('/dashboard');
      const cont = page.getByRole('region', { name: 'Continue' });
      await expectDrawn(cont.locator('.kt-list-empty'), 'No open attempts.');
      await expect(page.getByRole('region', { name: 'Covered' }).locator('kt-illustration')).toHaveCount(0);
      await shoot(page, 'dashboard');

      await page.goto('/katas/attempts');
      await expectDrawn(page.locator('.kt-list-empty'), 'No attempts yet.');
      await shoot(page, 'attempts');

      await page.goto('/katas/mine');
      await expectDrawn(page.locator('.kt-list-empty'), 'You have no katas yet.');
      await shoot(page, 'my-katas');
    } finally {
      await ctx.close();
    }
  });

  test('catalogue: a search without results', async ({ page }) => {
    await page.goto('/katas?q=zzqx-nothing-like-this&owner=nobody-e2e');
    const empty = page.locator('.kt-list-empty');
    await expectDrawn(empty, 'No matches.');
    await expect(empty.getByRole('button', { name: 'Clear filters' })).toBeVisible();
    await shoot(page, 'catalogue-empty');
  });
});
