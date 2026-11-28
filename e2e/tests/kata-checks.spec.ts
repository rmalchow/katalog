// openspec change kata-checks (design.md Decisions 9, 11, 20, 21). global-setup.ts switches kata checks off for the
// run (the suite must not depend on AI) and restores them afterwards. With checks not configured a pushed tag is
// published at once without a check (Decision 11, item 1), the author's Settings tab shows the off note, a dry
// run is refused with 409 ai_off, and the admin AI area shows its three tabs. No provider is ever called.
import type { Browser } from '@playwright/test';
import { expect, test } from '../lib/fixtures';
import { baseURL } from '../playwright.config';
import { createUser, storageStateFor } from '../lib/katalog';

async function pageAs(browser: Browser, state: string) {
  const ctx = await browser.newContext({ storageState: state, ignoreHTTPSErrors: true, baseURL });
  return { ctx, page: await ctx.newPage() };
}

test.describe('kata checks', () => {
  test('checks off: the pushed tag is published at once, unchecked, without a header notice', async ({ page, api, published }) => {
    const k = await (await api.get(`/api/v1/katas/${published.owner}/${published.name}`)).json();
    expect(k.draft).toBe(false);
    expect(k.checked ?? false).toBe(false);
    const versions = (await (await api.get(`/api/v1/katas/${published.owner}/${published.name}/versions`)).json()).versions;
    expect(versions[0].state ?? 'published').toBe('published');
    await page.goto(`/katas/${published.owner}/${published.name}`);
    await expect(page.locator('kt-subnav a')).toHaveText(['Overview', 'Files', 'Reviews', 'Settings']);
    await expect(page.getByTestId('version-notice')).toHaveCount(0);
    await expect(page.getByTestId('checked')).toHaveCount(0);
  });

  test('the Settings tab: the Checks section says checks are not enabled and offers no Check main', async ({ page, published }) => {
    await page.goto(`/katas/${published.owner}/${published.name}/settings#checks`);
    await expect(page.getByTestId('checks-off')).toHaveText('Kata checks are not enabled on this instance; tagged versions are published without a check.');
    await expect(page.getByTestId('check-main')).toHaveCount(0);
  });

  test('a dry run is refused with 409 ai_off', async ({ api, published }) => {
    const r = await api.post(`/api/v1/katas/${published.owner}/${published.name}/checks`, { data: {} });
    expect(r.status(), await r.text()).toBe(409);
    expect((await r.json()).error.code).toBe('ai_off');
  });

  test('the admin AI area: tabs Overview, Usage, Submissions and Settings, Overview current', async ({ browser }) => {
    const admin = await createUser('admin');
    const { ctx, page } = await pageAs(browser, await storageStateFor(admin));
    try {
      await page.goto('/admin/ai');
      await expect(page.getByRole('heading', { level: 1, name: 'AI' })).toBeVisible();
      const tabs = page.locator('kt-subnav a');
      // ai-usage-limits adds Usage after Overview.
      await expect(tabs).toHaveText(['Overview', 'Usage', 'Submissions', 'Settings']);
      await expect(tabs.first()).toHaveAttribute('aria-current', 'page');
      await tabs.filter({ hasText: 'Settings' }).click();
      await expect(page).toHaveURL(/\/admin\/ai\/settings$/);
      await expect(page.getByRole('region', { name: 'Provider' })).toBeVisible();
    } finally {
      await ctx.close();
    }
  });
});
