import { baseURL } from '../playwright.config';
import { anonymous, expect, test } from '../lib/fixtures';
import { createDraft, createUser, gitToken, kataName, pushKata, sessionApi, storageStateFor, type TestUser } from '../lib/katalog';
import type { Browser, Page } from '@playwright/test';

// Every test here makes its own users and katas: the worker-scoped `author`/`published` are shared with
// parallel tests and these assert counts, inbox numbers and handle changes.

async function fresh(browser: Browser, user?: TestUser) {
  const u = user ?? (await createUser());
  const ctx = await browser.newContext({ baseURL, ignoreHTTPSErrors: true, storageState: await storageStateFor(u) });
  return { user: u, ctx, page: await ctx.newPage() };
}

/** A user with one published kata. */
async function authorWithKata(prefix = 'e2e-prof') {
  const user = await createUser();
  const api = await sessionApi(user);
  const k = await createDraft(api, kataName(prefix));
  const title = `Profile kata ${k.name.slice(-6)}`;
  pushKata(await gitToken(api), user.handle, k.name, { title, tag: true });
  await expect
    .poll(async () => (await (await api.get(`/api/v1/katas/${user.handle}/${k.name}`)).json()).draft, { timeout: 30_000 })
    .toBe(false);
  return { user, api, kata: k, title };
}

const tabNames = (page: Page) => page.getByRole('navigation', { name: 'Profile' }).getByRole('link').allInnerTexts();
const notFound = (page: Page) => page.getByRole('heading', { name: /not found/i }).first();

test.describe('profile hub', () => {
  test('another user sees header, Overview and Katas tabs only, stats and the kata', async ({ browser }) => {
    const a = await authorWithKata();
    const b = await fresh(browser);
    try {
      await b.page.goto(`/${a.user.handle}`);
      await expect(b.page.getByRole('heading', { level: 1, name: `@${a.user.handle}` })).toBeVisible();
      await expect(b.page.getByText(/Joined /)).toBeVisible();
      await expect.poll(() => tabNames(b.page)).toEqual(['Overview', 'Katas']);
      await expect(b.page.getByText('kata', { exact: true }).first()).toBeVisible();
      await expect(b.page.getByText('attempts', { exact: true })).toBeVisible();
      await expect(b.page.locator('li[ktKataRow]', { hasText: a.title })).toHaveCount(1);
      // Spacing: tiles and the Newest katas card are apart, and the tab row is no further from the tiles than that.
      const box = async (l: import('@playwright/test').Locator) => (await l.boundingBox())!;
      const tabsBox = await box(b.page.getByRole('navigation', { name: 'Profile' }));
      const tiles = await box(b.page.locator('.stats').first());
      const card = await box(b.page.locator('kt-section', { hasText: 'Newest katas' }).first());
      const gap = card.y - (tiles.y + tiles.height);
      expect(gap, 'gap between tiles and Newest katas card').toBeGreaterThan(0);
      expect(tiles.y - (tabsBox.y + tabsBox.height), 'gap between tab row and tiles').toBeLessThanOrEqual(gap + 1);

      await b.page.getByRole('navigation', { name: 'Profile' }).getByRole('link', { name: 'Katas' }).click();
      await expect(b.page).toHaveURL(new RegExp(`/${a.user.handle}/katas$`));
      await expect(b.page.locator('li[ktKataRow]', { hasText: a.title })).toHaveCount(1);
    } finally {
      await b.ctx.close();
      await a.api.dispose();
    }
  });

  test('own profile: six tabs, Inbox count after an attempt, attempts filter, new workspace', async ({ browser }) => {
    test.setTimeout(120_000);
    const a = await authorWithKata();
    const own = await fresh(browser, a.user);
    const bob = await createUser();
    try {
      await own.page.goto(`/${a.user.handle}`);
      await expect.poll(() => tabNames(own.page)).toEqual(['Overview', 'Katas', 'Inbox', 'Attempts', 'Questionnaires', 'Workspaces', 'Settings']);

      const bapi = await sessionApi(bob);
      const r = await bapi.post('/api/v1/attempts', { data: { kata: `${a.user.handle}/${a.kata.name}`, version: 'v1.0.0' } });
      expect(r.ok(), await r.text()).toBe(true);
      await bapi.dispose();
      await expect(own.page.getByRole('navigation', { name: 'Profile' }).getByRole('link', { name: 'Inbox (1)' })).toBeVisible({ timeout: 15_000 });

      // A's own attempt at the same kata.
      const r2 = await a.api.post('/api/v1/attempts', { data: { kata: `${a.user.handle}/${a.kata.name}`, version: 'v1.0.0' } });
      expect(r2.ok(), await r2.text()).toBe(true);
      await own.page.goto(`/${a.user.handle}/attempts`);
      await expect(own.page.locator('li[ktAttemptRow]')).toHaveCount(1);
      const answered = own.page.waitForResponse((x) => x.url().includes('/api/v1/attempts') && x.url().includes('state=completed'));
      await own.page.getByRole('radio', { name: 'Completed' }).check({ force: true }).catch(() => own.page.getByText('Completed', { exact: true }).click());
      await answered;
      await expect(own.page.locator('li[ktAttemptRow]')).toHaveCount(0);
      await own.page.getByText('Open', { exact: true }).click();
      await expect(own.page).toHaveURL(/state=open/);
      await expect(own.page.locator('li[ktAttemptRow]')).toHaveCount(1);

      await own.page.goto(`/${a.user.handle}/workspaces/new`);
      await own.page.getByRole('button', { name: 'Create workspace' }).click();
      await expect(own.page).toHaveURL(new RegExp(`/${a.user.handle}/workspaces/[0-9a-f-]+$`));
      await expect(own.page.getByRole('heading', { name: 'my-workspace' })).toBeVisible();
    } finally {
      await own.ctx.close();
      await a.api.dispose();
    }
  });

  test('privacy: own-only tabs of another user are the not-found page without loading notifications; signed out goes to sign-in', async ({ browser }) => {
    const a = await createUser();
    const b = await fresh(browser);
    const calls: string[] = [];
    b.page.on('request', (r) => calls.push(new URL(r.url()).pathname));
    const anon = await browser.newContext({ baseURL, ignoreHTTPSErrors: true, storageState: anonymous });
    try {
      for (const tab of ['inbox', 'settings', 'workspaces']) {
        await b.page.goto(`/${a.handle}/${tab}`);
        await expect(notFound(b.page)).toBeVisible();
        await expect(b.page.getByRole('navigation', { name: 'Profile' })).toHaveCount(0);
      }
      const nobody = `e2e-nobody-${Date.now().toString(16)}`;
      await b.page.goto(`/${nobody}/inbox`);
      await expect(notFound(b.page)).toBeVisible();
      expect(calls.filter((p) => p.includes(`/users/${a.handle}`)), 'the profile of A is not requested').toEqual([]);
      expect(calls.filter((p) => p.includes('/me/notifications') && calls.indexOf(p) > calls.lastIndexOf('/api/v1/me')), 'no notifications request for the not-found pages').toEqual([]);

      const p = await anon.newPage();
      await p.goto(`/${a.handle}/settings`);
      await expect(p).toHaveURL(/\/signin\?returnTo=/);
      expect(decodeURIComponent(new URL(p.url()).searchParams.get('returnTo')!)).toBe(`/${a.handle}/settings`);
    } finally {
      await b.ctx.close();
      await anon.close();
    }
  });

  test('settings: #tokens lands on the Tokens tab, token shown once, display name in the header, handle change lands on the new address', async ({ browser }) => {
    test.setTimeout(120_000);
    const u = await createUser();
    const own = await fresh(browser, u);
    const { page } = own;
    try {
      await page.goto(`/${u.handle}/settings#tokens`);
      await expect(page).toHaveURL(new RegExp(`/${u.handle}/settings/tokens$`));
      const tabs = page.getByRole('navigation', { name: 'Settings' });
      await expect(tabs.getByRole('link', { name: 'Tokens' })).toHaveAttribute('aria-current', 'page');
      await expect(page.getByRole('heading', { level: 2, name: 'Tokens' })).toBeVisible();
      await expect(page.getByRole('heading', { name: 'Settings' })).toHaveCount(0);
      await expect(page.getByRole('heading', { name: 'Password' })).toHaveCount(0);
      await page.getByRole('button', { name: 'New token' }).click();
      await page.getByRole('textbox', { name: 'Name', exact: true }).fill('e2e token');
      await page.getByRole('button', { name: 'Create token' }).click();
      await expect(page.getByText('It is shown only once.')).toBeVisible();

      await tabs.getByRole('link', { name: 'Profile' }).click();
      await expect(page).toHaveURL(new RegExp(`/${u.handle}/settings/profile$`));
      await page.getByLabel('Display name').fill('Pat Profile');
      await page.getByRole('button', { name: 'Save' }).click();
      await expect(page.getByRole('heading', { level: 1, name: 'Pat Profile' })).toBeVisible();

      const next = `${u.handle}-x`;
      await page.getByLabel('Handle').fill(next);
      await page.getByRole('button', { name: 'Save' }).click();
      await expect(page).toHaveURL(new RegExp(`/${next}/settings/profile$`));
      await expect(page.getByText(`@${next}`).first()).toBeVisible();
    } finally {
      await own.ctx.close();
    }
  });

  test('old addresses redirect to the own profile and keep query and fragment', async ({ browser }) => {
    const u = await createUser();
    const own = await fresh(browser, u);
    const { page } = own;
    try {
      const cases: [string, RegExp][] = [
        ['/account/notifications', new RegExp(`/${u.handle}/settings/notifications$`)],
        ['/account/inbox', new RegExp(`/${u.handle}/inbox$`)],
        ['/workspaces/new?persona=katalog/socratic-questioner', new RegExp(`/${u.handle}/workspaces/new\\?persona=katalog%2Fsocratic-questioner$`)],
        ['/attempts?state=open', /\/katas\/attempts\?state=open$/],
      ];
      for (const [from, to] of cases) {
        await page.goto(from);
        await expect(page, from).toHaveURL(to);
      }
    } finally {
      await own.ctx.close();
    }
  });

  test('screenshots: another user\'s profile, the own profile and the settings Tokens tab at 1440 and 390 px', async ({ browser }) => {
    test.setTimeout(120_000);
    const a = await authorWithKata();
    const own = await fresh(browser, a.user);
    const b = await fresh(browser);
    try {
      for (const [w, h] of [[1440, 900], [390, 844]]) {
        for (const c of [own, b]) await c.page.setViewportSize({ width: w, height: h });
        await b.page.goto(`/${a.user.handle}`);
        await expect(b.page.locator('li[ktKataRow]', { hasText: a.title })).toHaveCount(1);
        await b.page.screenshot({ path: `screenshots/profile-other-${w}.png`, fullPage: true });
        await own.page.goto(`/${a.user.handle}`);
        await expect(own.page.locator('li[ktKataRow]', { hasText: a.title })).toHaveCount(1);
        await own.page.screenshot({ path: `screenshots/profile-own-${w}.png`, fullPage: true });
        await own.page.goto(`/${a.user.handle}/settings/tokens`);
        await expect(own.page.getByRole('button', { name: 'New token' })).toBeVisible();
        await own.page.screenshot({ path: `screenshots/settings-tokens-${w}.png`, fullPage: true });
      }
    } finally {
      await own.ctx.close();
      await b.ctx.close();
      await a.api.dispose();
    }
  });
});
