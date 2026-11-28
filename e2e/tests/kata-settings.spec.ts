// kata-settings-tab: the Settings tab (only for who may write the kata), the Overview's fixed sections
// Clone / Summary / README, and the sidebar beside the full content column where there is room.
import type { Page } from '@playwright/test';
import { anonymous, expect, test } from '../lib/fixtures';
import { createDraft, createUser, storageStateFor } from '../lib/katalog';

const shots = process.env.KATALOG_E2E_SHOTS ?? 'screenshots';
const tabs = (page: Page) => page.getByRole('navigation', { name: 'Kata' });
const aside = (page: Page) => page.getByRole('complementary', { name: 'About this kata' });

test.describe('kata settings tab', () => {
  test('the owner sees Settings with publish, rename and danger zone on a draft; visibility on a published kata', async ({ page, api, author, published }) => {
    const k = await createDraft(api);
    await page.goto(`/katas/${author.handle}/${k.name}/settings`);
    await expect(tabs(page).getByRole('link', { name: 'Settings' })).toHaveAttribute('aria-current', 'page');
    await expect(page.getByRole('heading', { name: 'Publish this draft' })).toBeVisible();
    await expect(page.getByText('git tag v1.0.0 && git push origin v1.0.0')).toBeVisible();
    await expect(page.getByRole('textbox', { name: 'New name' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Danger zone' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Make private' })).toHaveCount(0);

    await page.goto(`/katas/${published.owner}/${published.name}/settings`);
    await expect(page.getByRole('heading', { name: 'General' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Make private' })).toBeVisible();
    await expect(page.getByRole('textbox', { name: 'New name' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Publish this draft' })).toHaveCount(0);
    await expect(page.getByRole('heading', { name: 'Danger zone' })).toHaveCount(0);

    // None of it on the other tabs.
    for (const tab of ['', '/files', '/reviews']) {
      await page.goto(`/katas/${published.owner}/${published.name}${tab}`);
      await expect(tabs(page).getByRole('link', { name: 'Settings' })).toBeVisible();
      await expect(page.getByRole('heading', { name: 'Danger zone' })).toHaveCount(0);
      await expect(page.getByRole('button', { name: 'Make private' })).toHaveCount(0);
      await expect(page.getByRole('textbox', { name: 'New name' })).toHaveCount(0);
    }
  });

  test('another user has no Settings tab and gets the not-found page at its address', async ({ browser, published }) => {
    const other = await createUser();
    const ctx = await browser.newContext({ storageState: await storageStateFor(other) });
    const page = await ctx.newPage();
    await page.goto(`/katas/${published.owner}/${published.name}`);
    await expect(tabs(page).getByRole('link', { name: 'Reviews' })).toBeVisible();
    await expect(tabs(page).getByRole('link', { name: 'Settings' })).toHaveCount(0);
    await page.goto(`/katas/${published.owner}/${published.name}/settings`);
    await expect(page.getByRole('heading', { level: 1, name: 'Page not found' })).toBeVisible();
    await expect(tabs(page)).toHaveCount(0);
    await ctx.close();
  });

  test('signed out, the address leads to sign-in', async ({ browser, published }) => {
    const ctx = await browser.newContext({ storageState: anonymous });
    const page = await ctx.newPage();
    await page.goto(`/katas/${published.owner}/${published.name}/settings`);
    await expect(page).toHaveURL(/\/signin\?returnTo=/);
    await ctx.close();
  });

  test('Overview: full-width clone command, Summary and README; the About card has no clone command', async ({ page, published }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto(`/katas/${published.owner}/${published.name}`);
    const headings = page.locator('.content kt-section h2');
    await expect(headings.nth(2)).toHaveText('README');
    await expect(headings.nth(0)).toHaveText('Clone');
    await expect(headings.nth(1)).toHaveText('Summary');
    const clone = page.getByTestId('clone').locator('kt-copy-command');
    await expect(clone).toContainText(`git clone`);
    // Full width: the command block spans the content column, on one line.
    const [c, col] = [(await clone.boundingBox())!, (await page.locator('.content').boundingBox())!];
    expect(c.width).toBeGreaterThan(col.width - 2 * 24 - 2);
    expect(c.height).toBeLessThan(50);
    await expect(aside(page)).not.toContainText('git clone');
    await expect(aside(page).locator('kt-copy-command')).toHaveCount(0);
  });

  test('a draft without summary or README shows the three sections with their empty texts', async ({ page, api, author }) => {
    const k = await createDraft(api);
    await page.goto(`/katas/${author.handle}/${k.name}/files`);
    await tabs(page).getByRole('link', { name: 'Overview' }).click();
    await expect(page.locator('.content kt-section h2')).toHaveText(['Clone', 'Summary', 'README']);
    await expect(page.getByTestId('clone')).toContainText('git clone');
    await expect(page.getByTestId('summary-empty')).toHaveText('No summary yet.');
    await expect(page.getByTestId('readme-empty')).toHaveText('No README yet.');
  });

  test('wide viewport: the tab panel keeps the tab bar width and the sidebar stands right of it; 1440 px: above the content, cards side by side', async ({ page, published }) => {
    await page.setViewportSize({ width: 1920, height: 1000 });
    for (const tab of ['', '/files']) {
      await page.goto(`/katas/${published.owner}/${published.name}${tab}`);
      await expect(aside(page).getByTestId('stats')).toBeVisible();
      const bar = (await tabs(page).boundingBox())!;
      const panel = (await page.locator('.content').boundingBox())!;
      const side = (await aside(page).boundingBox())!;
      expect(Math.abs(panel.width - bar.width)).toBeLessThan(1);
      expect(Math.abs(panel.x - bar.x)).toBeLessThan(1);
      expect(bar.width).toBeGreaterThanOrEqual(1279); // the full content column, 80rem
      expect(side.x).toBeGreaterThanOrEqual(bar.x + bar.width);
      expect(Math.abs(side.y - panel.y)).toBeLessThan(2); // top-aligned with the tab's content
      // The column lines up with every other page's: same left edge and width as the dashboard's content.
      expect(Math.abs(bar.x + bar.width / 2 - 960)).toBeLessThan(1);
    }
    for (const w of [1920, 1440, 1100]) {
      await page.setViewportSize({ width: w, height: 1000 });
      await page.goto('/dashboard');
      const ref = (await page.locator('kt-page h1').first().boundingBox())!;
      await page.goto(`/katas/${published.owner}/${published.name}`);
      // The kata header is a tinted band (colour-accents design.md Decision 6): its edge, not the inset title, is the column's.
      const band = (await page.locator('kt-page .head').first().boundingBox())!;
      expect(Math.abs(band.x - ref.x), `left edge at ${w}px`).toBeLessThan(1);
    }
    await page.setViewportSize({ width: 1920, height: 1000 });
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto(`/katas/${published.owner}/${published.name}`);
    await expect(aside(page).getByTestId('stats')).toBeVisible();
    const bar = (await tabs(page).boundingBox())!;
    const panel = (await page.locator('.content').boundingBox())!;
    const side = (await aside(page).boundingBox())!;
    expect(Math.abs(panel.width - bar.width)).toBeLessThan(1); // never squeezed
    expect(side.y + side.height).toBeLessThanOrEqual(panel.y); // inline, above the tab's content
    expect(side.y).toBeGreaterThanOrEqual(bar.y + bar.height);
    const [stats, about] = [(await aside(page).locator('kt-card').nth(0).boundingBox())!, (await aside(page).locator('kt-card').nth(1).boundingBox())!];
    expect(Math.abs(stats.y - about.y)).toBeLessThan(1); // side by side
    expect(await page.evaluate(() => document.scrollingElement!.scrollWidth <= innerWidth)).toBe(true);
  });
});

// Screenshots for the change (tasks 3.3): Overview and Settings, light and dark, phone to wide.
test.describe('screenshots', () => {
  for (const scheme of ['light', 'dark'] as const) {
    for (const w of [1920, 1440, 390]) {
      test(`kata settings, ${scheme}, ${w}px`, async ({ page, api, author, published }) => {
        await page.emulateMedia({ colorScheme: scheme });
        await page.setViewportSize({ width: w, height: w === 390 ? 844 : 1000 });
        await page.goto(`/katas/${published.owner}/${published.name}`);
        await expect(page.getByTestId('readme').locator('.prose')).toBeVisible();
        await page.screenshot({ path: `${shots}/overview-${scheme}-${w}.png`, fullPage: true });
        await page.goto(`/katas/${published.owner}/${published.name}/settings`);
        await expect(page.getByRole('button', { name: 'Make private' })).toBeVisible();
        await page.screenshot({ path: `${shots}/settings-published-${scheme}-${w}.png`, fullPage: true });
        const k = await createDraft(api);
        await page.goto(`/katas/${author.handle}/${k.name}/settings`);
        await page.getByRole('textbox', { name: new RegExp(`Type ${k.name} to unlock`) }).fill(k.name);
        await expect(page.getByRole('button', { name: 'Delete draft' })).toBeVisible();
        await page.screenshot({ path: `${shots}/settings-draft-${scheme}-${w}.png`, fullPage: true });
        await tabs(page).getByRole('link', { name: 'Overview' }).click(); // a draft's address opens on Files
        await expect(page.getByTestId('readme-empty')).toBeVisible();
        await page.screenshot({ path: `${shots}/overview-draft-${scheme}-${w}.png`, fullPage: true });
      });
    }
  }
});
