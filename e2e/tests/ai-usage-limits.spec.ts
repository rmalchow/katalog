// openspec change ai-usage-limits (design.md Decisions 9, 11, 12): the admin AI area's Usage tab and the new Limits
// fields. The admin is suite-created (createUser('admin')). Nothing is saved and no provider is called: the tab only
// reads the ledger, whose content depends on the dev stack, so the checks are about structure, URL and requests.
import type { Browser } from '@playwright/test';
import { expect, test } from '../lib/fixtures';
import { baseURL } from '../playwright.config';
import { createUser, storageStateFor } from '../lib/katalog';

let adminState: string;
test.beforeAll(async () => {
  adminState = await storageStateFor(await createUser('admin'));
});

async function adminPage(browser: Browser) {
  const ctx = await browser.newContext({ storageState: adminState, ignoreHTTPSErrors: true, baseURL });
  return { ctx, page: await ctx.newPage() };
}

test.describe('AI usage', () => {
  test('the Usage tab sits after Overview and shows totals, caps, two charts, the breakdown and the calls', async ({ browser }) => {
    const { ctx, page } = await adminPage(browser);
    try {
      await page.goto('/admin/ai');
      const tabs = page.locator('kt-subnav a');
      await expect(tabs).toHaveText(['Overview', 'Usage', 'Submissions', 'Settings']);
      await tabs.filter({ hasText: 'Usage' }).click();
      await expect(page).toHaveURL(/\/admin\/ai\/usage$/);
      await expect(tabs.nth(1)).toHaveAttribute('aria-current', 'page');

      await expect(page.getByRole('region', { name: 'Totals' })).toBeVisible();
      await expect(page.getByTestId('total-today')).toBeVisible();
      await expect(page.getByTestId('total-7d')).toBeVisible();
      await expect(page.getByTestId('total-month')).toBeVisible();
      await expect(page.getByRole('region', { name: 'Caps' })).toBeVisible();
      await expect(page.getByTestId('rate')).toContainText('calls in the last minute');
      await expect(page.getByTestId('chart-cost')).toContainText('UTC');
      await expect(page.getByTestId('chart-tokens')).toBeVisible();
      // Last 30 days by default: 30 daily rows in each chart's text alternative.
      await expect(page.getByTestId('chart-cost').locator('tbody tr')).toHaveCount(30);
      await expect(page.getByRole('region', { name: 'By model and task' })).toBeVisible();
    } finally {
      await ctx.close();
    }
  });

  test('choosing Today puts range=today into the URL, asks both endpoints for it and draws 24 hourly bars', async ({ browser }) => {
    const { ctx, page } = await adminPage(browser);
    try {
      await page.goto('/admin/ai/usage');
      await expect(page.getByTestId('filter-range')).toBeVisible();
      const usage = page.waitForRequest((r) => r.url().includes('/api/v1/admin/ai/usage?range=today'));
      const calls = page.waitForRequest((r) => r.url().includes('/api/v1/admin/ai/calls?range=today&offset=0&limit=20'));
      await page.getByTestId('filter-range').selectOption('today');
      await usage;
      await calls;
      await expect(page).toHaveURL(/\/admin\/ai\/usage\?range=today$/);
      await expect(page.getByTestId('chart-cost').locator('tbody tr')).toHaveCount(24);
      await expect(page.getByTestId('chart-tokens').locator('tbody tr')).toHaveCount(24);

      // A task filter joins the range in the URL; Clear drops both.
      await page.getByTestId('filter-task').selectOption('repair');
      await expect(page).toHaveURL(/range=today/);
      await expect(page).toHaveURL(/task=repair/);
      await page.getByRole('button', { name: 'Clear' }).click();
      await expect(page).toHaveURL(/\/admin\/ai\/usage$/);
    } finally {
      await ctx.close();
    }
  });

  test('the Settings tab offers the daily cap and the two call limits', async ({ browser }) => {
    const { ctx, page } = await adminPage(browser);
    try {
      await page.goto('/admin/ai/settings');
      const limits = page.getByRole('region', { name: 'Limits' });
      await expect(limits.getByRole('spinbutton', { name: 'Daily budget (USD)' })).toBeVisible();
      await expect(limits.getByRole('spinbutton', { name: 'Calls per minute (instance)' })).toBeVisible();
      await expect(limits.getByRole('spinbutton', { name: 'Calls per job' })).toBeVisible();
      await expect(limits).toContainText('Applies to both caps.');
    } finally {
      await ctx.close();
    }
  });

  test('the Overview money card links to the Usage tab', async ({ browser }) => {
    const { ctx, page } = await adminPage(browser);
    try {
      await page.goto('/admin/ai');
      await expect(page.getByTestId('spend-today')).toContainText('Today:');
      await page.getByTestId('usage-link').click();
      await expect(page).toHaveURL(/\/admin\/ai\/usage$/);
    } finally {
      await ctx.close();
    }
  });
});
