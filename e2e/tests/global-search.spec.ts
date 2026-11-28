import { randomBytes } from 'node:crypto';
import type { Browser, Page } from '@playwright/test';
import { baseURL } from '../playwright.config';
import { anonymous, expect, test } from '../lib/fixtures';
import { createDraft, createUser, gitToken, pushKata, sessionApi, storageStateFor } from '../lib/katalog';

// The box is loaded with @defer (on idle): wait for it before pressing keys.
const box = (page: Page) => page.getByRole('combobox', { name: 'Search katas and people' });
// A person's option: the People group only, since the author's katas (e.g. the worker's `published`)
// carry "@handle" as meta in the Katas group.
const person = (page: Page, handle: string) => page.getByRole('group', { name: 'People' }).getByRole('option', { name: new RegExp(`@${handle}`) });
async function ready(page: Page, path = '/dashboard') {
  await page.goto(path);
  await expect(box(page)).toBeVisible({ timeout: 15_000 });
}
async function visitor(browser: Browser, state: typeof anonymous | string) {
  const ctx = await browser.newContext({ baseURL, ignoreHTTPSErrors: true, storageState: state });
  return { ctx, page: await ctx.newPage() };
}

test.describe('global search', () => {
  test('a kata is found by a title prefix and opens its page', async ({ browser, author }) => {
    const word = `Zorblax${randomBytes(3).toString('hex')}`;
    const api = await sessionApi(author);
    const k = await createDraft(api);
    pushKata(await gitToken(api), author.handle, k.name, { title: `${word} lesson`, tag: true });
    await expect.poll(async () => (await (await api.get(`/api/v1/katas/${author.handle}/${k.name}`)).json()).draft, { timeout: 30_000 }).toBe(false);
    await api.dispose();

    const other = await createUser();
    const v = await visitor(browser, await storageStateFor(other));
    try {
      await ready(v.page);
      await box(v.page).fill(word.slice(0, -1));
      const opt = v.page.getByRole('option', { name: new RegExp(`${word} lesson`) });
      await expect(opt).toBeVisible();
      await opt.click();
      await expect(v.page).toHaveURL(new RegExp(`/katas/${author.handle}/${k.name}$`));
      await expect(v.page.getByRole('heading', { level: 1, name: `${word} lesson` })).toBeVisible();
    } finally {
      await v.ctx.close();
    }
  });

  test('a person is found by display-name prefix and by handle prefix', async ({ page, api, author }) => {
    const name = `Quillfeather${randomBytes(3).toString('hex')}`;
    expect((await api.patch('/api/v1/me', { data: { displayName: `${name} Jones` } })).ok()).toBe(true);
    await ready(page);
    await box(page).fill(name.slice(0, -1));
    await expect(person(page, author.handle)).toBeVisible();
    await box(page).fill(author.handle);
    const opt = person(page, author.handle);
    await expect(opt).toBeVisible();
    await opt.click();
    await expect(page).toHaveURL(new RegExp(`/${author.handle}$`));
  });

  test('profile visibility signed_in hides the person from signed-out search', async ({ browser, api, author }) => {
    expect((await api.patch('/api/v1/me', { data: { profileVisibility: 'signed_in' } })).ok()).toBe(true);
    const anon = await visitor(browser, anonymous);
    try {
      await ready(anon.page, '/katas');
      await box(anon.page).fill(author.handle);
      await expect(anon.page.getByRole('option', { name: /Search all katas for/ })).toBeVisible();
      await expect(person(anon.page, author.handle)).toHaveCount(0);
    } finally {
      await anon.ctx.close();
    }
    const me = await visitor(browser, await storageStateFor(author));
    try {
      await ready(me.page);
      await box(me.page).fill(author.handle);
      await expect(person(me.page, author.handle)).toBeVisible();
    } finally {
      await me.ctx.close();
      // The author is per worker: later tests (e.g. profile-tagline) expect a public profile again.
      expect((await api.patch('/api/v1/me', { data: { profileVisibility: null } })).ok()).toBe(true);
    }
  });

  test('Enter opens the catalogue search, empty Enter the catalogue, / focuses the box', async ({ page, published }) => {
    void published; // ensures a kata matching "worker" exists
    await ready(page);
    await page.locator('body').click({ position: { x: 5, y: 400 } });
    await page.keyboard.press('/');
    await expect(box(page)).toBeFocused();

    const q = 'worker';
    await box(page).fill(q);
    await expect(page.getByRole('option', { name: /Search all katas for/ })).toBeVisible();
    // No active option yet: Enter submits the typed text.
    await box(page).press('Enter');
    await expect(page).toHaveURL(new RegExp(`/katas\\?q=${q}$`));
    await expect(page.locator('li[ktKataRow]').first()).toBeVisible();

    await ready(page);
    await box(page).press('Enter');
    await expect(page).toHaveURL(/\/katas$/);
  });

  for (const scheme of ['light', 'dark'] as const) {
    for (const w of [1440, 390]) {
      test(`screenshot of the open popup, ${scheme}, ${w}px`, async ({ page, published }) => {
        await page.emulateMedia({ colorScheme: scheme });
        await page.setViewportSize({ width: w, height: w === 390 ? 844 : 700 });
        await page.goto('/dashboard');
        if (w === 390) await page.getByRole('button', { name: 'Search' }).click();
        await expect(box(page)).toBeVisible({ timeout: 15_000 });
        await box(page).fill(published.owner.slice(0, 6));
        await expect(page.getByRole('option').first()).toBeVisible();
        // The results are at least as wide as the search field.
        const field = (await page.locator('kt-global-search kt-combobox .box').boundingBox())!;
        const list = (await page.getByRole('listbox').boundingBox())!;
        expect(list.width).toBeGreaterThanOrEqual(field.width - 0.5);
        expect(Math.abs(list.x - field.x)).toBeLessThan(1);
        await page.screenshot({ path: `screenshots/global-search-${scheme}-${w}.png` });
      });
    }
  }
});
