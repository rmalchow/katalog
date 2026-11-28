// Numbered paging (openspec change numbered-paging): the pager's controls must not move while page
// numbers and counts have at most three digits (design.md Decision 2). Measured on the admin users
// list at 5 per page, where every suite run adds users; pages the data does not reach are skipped.
import { type Browser, type Page } from '@playwright/test';
import { expect, test } from '../lib/fixtures';
import { baseURL } from '../playwright.config';
import { createUser, storageStateFor } from '../lib/katalog';

let adminState: string;
test.beforeAll(async () => {
  adminState = await storageStateFor(await createUser('admin'));
});

async function adminPage(browser: Browser, viewport = { width: 1440, height: 900 }) {
  const ctx = await browser.newContext({ storageState: adminState, ignoreHTTPSErrors: true, baseURL, viewport });
  return { ctx, page: await ctx.newPage() };
}

// The list's foot pager; the filter bar carries a second one (pager-in-filter-bar).
const pager = (page: Page) => page.locator('kt-pager[foot]');

/** x and width of `[<]`, every position and `[>]`, rounded to a tenth of a pixel. */
async function boxes(page: Page): Promise<number[][]> {
  return pager(page).evaluate((el) =>
    [...el.querySelectorAll('nav .arrow, nav .slots > .slot')].map((n) => {
      const r = n.getBoundingClientRect();
      return [Math.round(r.x * 10) / 10, Math.round(r.width * 10) / 10];
    }),
  );
}

/** The number of pages, from the compact "page / pages" text (only previous, current and next are buttons). */
async function last(page: Page): Promise<number> {
  const text = (await pager(page).locator('.compact').textContent()) ?? '';
  return Number(text.split('/')[1]?.trim());
}

test.describe('numbered paging', () => {
  test('pager controls stay in place from page 1 to 2, 9, 10, 99 and 100', async ({ browser }) => {
    const { ctx, page } = await adminPage(browser);
    await page.goto('/admin/users?size=5');
    await expect(pager(page)).toBeVisible();
    const pages = await last(page);
    const reference = await boxes(page);
    expect(reference).toHaveLength(5); // [<], previous, current, next, [>]
    const rangeWidth = await pager(page).locator('.range').evaluate((e) => e.getBoundingClientRect().width);

    const visited = [1];
    for (const p of [2, 9, 10, 99, 100].filter((p) => p <= pages)) {
      await page.goto(`/admin/users?size=5&page=${p}`);
      await expect(pager(page).locator('[aria-current=page]')).toHaveAttribute('aria-label', `Page ${p}`);
      expect(await boxes(page), `page ${p}`).toEqual(reference);
      expect(await pager(page).locator('.range').evaluate((e) => e.getBoundingClientRect().width), `range on page ${p}`).toBe(rangeWidth);
      visited.push(p);
    }
    test.info().annotations.push({ type: 'pages', description: `${pages} pages; measured ${visited.join(', ')}` });
    await ctx.close();
  });

  test('Next page moves focus to the list, announces the page and adds a history entry', async ({ browser }) => {
    const { ctx, page } = await adminPage(browser);
    await page.goto('/admin/users?size=5');
    test.skip((await last(page)) < 2, 'needs two pages of users');
    await pager(page).getByRole('button', { name: 'Next page' }).click();
    await expect(page).toHaveURL(/[?&]page=2/);
    await expect(pager(page).locator('[aria-live=polite]')).toHaveText(/^Page 2 of \d+$/);
    await expect(page.locator('kt-list > ul')).toBeFocused();
    await page.goBack();
    await expect(page).not.toHaveURL(/page=/);
    await expect(pager(page).locator('[aria-current=page]')).toHaveAttribute('aria-label', 'Page 1');
    await ctx.close();
  });

  test('a phone shows "previous, page / pages, next" without horizontal scrolling', async ({ browser }) => {
    const { ctx, page } = await adminPage(browser, { width: 390, height: 844 });
    await page.goto('/admin/users?size=5');
    await expect(pager(page).locator('.compact')).toBeVisible();
    await expect(pager(page).locator('.slots')).toBeHidden();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await ctx.close();
  });
});
