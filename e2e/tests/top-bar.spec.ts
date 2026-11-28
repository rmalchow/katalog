import { type Page } from '@playwright/test';
import { anonymous, expect, test } from '../lib/fixtures';
import { baseURL } from '../playwright.config';
import { adminApi, createUser, sessionApi, storageStateFor } from '../lib/katalog';

const bar = (page: Page) => page.locator('header.top');
const menuButton = (page: Page, handle: string) => bar(page).getByRole('button', { name: `Account menu, @${handle}` });
const noSideNav = async (page: Page) => {
  await expect(page.getByRole('navigation', { name: 'Main' })).toHaveCount(0);
  await expect(page.locator('#kt-sidenav, kt-side-nav, header.top > button.toggle')).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Navigation' })).toHaveCount(0);
};

test.describe('top bar, signed in', () => {
  test('no side navigation on dashboard, katas, profile and attempt pages; logo leads to the dashboard', async ({ page, api, published, author }) => {
    const r = await api.post('/api/v1/attempts', { data: { kata: `${published.owner}/${published.name}`, version: 'v1.0.0' } });
    expect(r.ok(), await r.text()).toBe(true);
    const attempt = (await r.json()) as { id: string };
    for (const path of ['/dashboard', '/katas', '/katas/mine', `/${author.handle}`, `/${author.handle}/settings`, `/attempts/${attempt.id}`]) {
      await page.goto(path);
      await expect(bar(page)).toBeVisible();
      await noSideNav(page);
      const main = (await page.locator('main').boundingBox())!;
      expect(main.x, `${path}: no side column`).toBeLessThan(40);
    }
    await page.goto('/katas');
    await bar(page).getByRole('link', { name: 'Katalog' }).click();
    await expect(page).toHaveURL(/\/dashboard$/);
  });

  for (const [name, size] of [['desktop', { width: 1440, height: 900 }], ['phone', { width: 390, height: 800 }]] as const) {
    test(`${name}: inbox bubble gray 0 then red 1 after another user starts an attempt, link to the inbox`, async ({ page, api, published, author }) => {
      // The author is per worker: earlier tests (e.g. the other viewport) leave unread notifications.
      expect((await api.patch('/api/v1/me/notifications', { data: { read: true } })).ok()).toBe(true);
      await page.setViewportSize(size);
      await page.goto('/dashboard');
      const inbox = bar(page).getByRole('link', { name: 'Inbox, no unread' });
      await expect(inbox).toHaveAttribute('href', `/${author.handle}/inbox`);
      await expect(inbox.locator('.badge')).toHaveText('0');
      await expect(inbox.locator('.badge')).toHaveClass(/muted/);

      const bob = await createUser();
      const bobApi = await sessionApi(bob);
      const r = await bobApi.post('/api/v1/attempts', { data: { kata: `${published.owner}/${published.name}`, version: 'v1.0.0' } });
      expect(r.ok(), await r.text()).toBe(true);
      await bobApi.dispose();

      const red = bar(page).getByRole('link', { name: 'Inbox, 1 unread' });
      await expect(red).toBeVisible({ timeout: 15_000 });
      await expect(red.locator('.badge')).toHaveText('1');
      await expect(red.locator('.badge')).not.toHaveClass(/muted/);
      await red.click();
      await expect(page).toHaveURL(new RegExp(`/${author.handle}/inbox$`));
    });
  }

  test('inbox page: two equal-height cards side by side on desktop, one at a time on a phone', async ({ page, author }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto(`/${author.handle}/inbox`);
    const list = page.getByRole('region', { name: 'Inbox', exact: true });
    const message = page.getByRole('region', { name: 'Message' });
    await expect(message.getByText('Select a notification.')).toBeVisible();
    const [a, b] = [(await list.boundingBox())!, (await message.boundingBox())!];
    expect(a.x + a.width).toBeLessThanOrEqual(b.x);
    expect(Math.abs(a.y - b.y)).toBeLessThan(2);
    expect(Math.abs(a.height - b.height)).toBeLessThan(2);
    expect(a.width / (a.width + b.width)).toBeGreaterThan(0.2);
    expect(a.width / (a.width + b.width)).toBeLessThan(0.3);
    await page.setViewportSize({ width: 390, height: 800 });
    await expect(list).toBeVisible();
    await expect(message).toBeHidden();
  });

  test('avatar menu: Profile, Account, Follow your agent, Theme System/Light/Dark, Sign out; Dark by keyboard persists', async ({ page, author }) => {
    await page.emulateMedia({ colorScheme: 'light' });
    await page.goto('/dashboard');
    await menuButton(page, author.handle).click();
    const items = page.locator('[role=menu] [role=menuitem], [role=menu] [role=menuitemradio]');
    await expect(items).toHaveText(['Profile', 'Account', 'Follow your agent', 'System', 'Light', 'Dark', 'Sign out']);
    await expect(page.getByRole('menuitem', { name: 'Profile' })).toHaveAttribute('href', `/${author.handle}`);
    await expect(page.getByRole('menuitem', { name: 'Account' })).toHaveAttribute('href', `/${author.handle}/settings`);
    await expect(page.getByRole('menuitemradio', { name: 'System' })).toHaveAttribute('aria-checked', 'true');

    // Keyboard: the first item has focus; Down x5 reaches Dark (Profile, Account, Follow your agent, System, Light, Dark).
    for (let i = 0; i < 5; i++) await page.keyboard.press('ArrowDown');
    await expect(page.getByRole('menuitemradio', { name: 'Dark' })).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
    await page.reload();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
    await menuButton(page, author.handle).click();
    await expect(page.getByRole('menuitemradio', { name: 'Dark' })).toHaveAttribute('aria-checked', 'true');
    await page.keyboard.press('Escape');
    await expect(bar(page).getByRole('button', { name: /^Theme:/ })).toHaveCount(0);
  });

  test('avatar menu destinations: Profile, Account and Sign out', async ({ page, author }) => {
    await page.goto('/dashboard');
    await menuButton(page, author.handle).click();
    await page.getByRole('menuitem', { name: 'Profile' }).click();
    await expect(page).toHaveURL(new RegExp(`/${author.handle}$`));
    await menuButton(page, author.handle).click();
    await page.getByRole('menuitem', { name: 'Account' }).click();
    await expect(page).toHaveURL(new RegExp(`/${author.handle}/settings/profile$`));
  });

  test('sign out ends the session', async ({ browser }) => {
    // A user of its own: signing out revokes the session the worker's author shares.
    const author = await createUser();
    const ctx = await browser.newContext({ storageState: await storageStateFor(author), ignoreHTTPSErrors: true, baseURL });
    const page = await ctx.newPage();
    await page.goto('/dashboard');
    await menuButton(page, author.handle).click();
    await page.getByRole('menuitem', { name: 'Sign out' }).click();
    await expect(bar(page).getByRole('link', { name: 'Sign in' })).toBeVisible();
    await ctx.close();
  });

  test('every former side-nav destination: dashboard Browse katas, empty search Enter, avatar menu, inbox', async ({ page, author }) => {
    await page.goto('/dashboard');
    await page.getByRole('link', { name: 'Browse katas' }).click();
    await expect(page).toHaveURL(/\/katas$/);
    await page.goto('/dashboard');
    const search = page.getByRole('combobox', { name: 'Search katas and people' });
    await expect(search).toBeVisible({ timeout: 15_000 });
    await search.press('Enter');
    await expect(page).toHaveURL(/\/katas$/);
    await bar(page).getByRole('link', { name: /^Inbox/ }).click();
    await expect(page).toHaveURL(new RegExp(`/${author.handle}/inbox$`));
    await bar(page).getByRole('link', { name: 'Katalog' }).click();
    await expect(page).toHaveURL(/\/dashboard$/);
  });
});

test.describe('top bar, signed out', () => {
  test.use({ storageState: anonymous });

  test('logo, search, Sign in and the theme button only; the theme button cycles; sign-up is offered while open', async ({ page }) => {
    await page.emulateMedia({ colorScheme: 'light' });
    await page.goto('/');
    await noSideNav(page);
    await expect(bar(page).getByRole('link', { name: 'Katalog' })).toHaveAttribute('href', '/');
    await expect(bar(page).getByRole('combobox', { name: 'Search katas and people' })).toBeVisible({ timeout: 15_000 });
    await expect(bar(page).getByRole('combobox', { name: 'Search katas and people' })).toHaveAttribute('placeholder', 'Search');
    await expect(bar(page).getByRole('link', { name: 'Sign in' })).toBeVisible();
    await expect(bar(page).getByRole('button', { name: /^Account menu/ })).toHaveCount(0);
    await expect(bar(page).getByRole('link', { name: /^Inbox/ })).toHaveCount(0);

    const theme = bar(page).getByRole('button', { name: /^Theme:/ });
    await expect(theme).toHaveAttribute('aria-label', /^Theme: System\. Switch to Light/);
    await theme.click();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
    await expect(theme).toHaveAttribute('aria-label', /^Theme: Light\. Switch to Dark/);
    await theme.click();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
    await theme.click();
    await expect(theme).toHaveAttribute('aria-label', /^Theme: System/);

    const admin = await adminApi();
    const before = (await (await admin.get('/api/v1/admin/instance')).json()) as { selfSignup: boolean };
    try {
      if (!before.selfSignup) expect((await admin.patch('/api/v1/admin/instance', { data: { selfSignup: true } })).ok()).toBe(true);
      await bar(page).getByRole('link', { name: 'Sign in' }).click();
      await expect(page).toHaveURL(/\/signin/);
      await page.getByRole('link', { name: 'Sign up' }).click();
      await expect(page).toHaveURL(/\/signup/);
    } finally {
      if (!before.selfSignup) await admin.patch('/api/v1/admin/instance', { data: { selfSignup: false } });
      await admin.dispose();
    }
  });
});

test.describe('Administration section', () => {
  test('an admin sees it on the settings page, linking to /admin', async ({ browser }) => {
    const admin = await createUser('admin');
    const ctx = await browser.newContext({ storageState: await storageStateFor(admin), ignoreHTTPSErrors: true, baseURL });
    const page = await ctx.newPage();
    await page.goto(`/${admin.handle}/settings`);
    await page.getByRole('navigation', { name: 'Settings' }).getByRole('link', { name: 'Administration' }).click();
    await expect(page).toHaveURL(new RegExp(`/${admin.handle}/settings/administration$`));
    await expect(page.getByRole('heading', { name: 'Administration' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Open the admin application' })).toHaveAttribute('href', '/admin');
    await ctx.close();
  });

  test('a regular user does not', async ({ page, author }) => {
    await page.goto(`/${author.handle}/settings`);
    const tabs = page.getByRole('navigation', { name: 'Settings' });
    await expect(tabs.getByRole('link', { name: 'Security' })).toBeVisible();
    await expect(tabs.getByRole('link', { name: 'Administration' })).toHaveCount(0);
    await page.goto(`/${author.handle}/settings/administration`);
    await expect(page).toHaveURL(new RegExp(`/${author.handle}/settings/profile$`));
    await expect(page.getByRole('heading', { name: 'Administration' })).toHaveCount(0);
  });
});

// Screenshots for the top-bar change (tasks 5.1): the bar and the open avatar menu, signed in and out.
test.describe('screenshots', () => {
  for (const scheme of ['light', 'dark'] as const) {
    for (const w of [1440, 390]) {
      test(`signed in, ${scheme}, ${w}px`, async ({ page, author }) => {
        await page.emulateMedia({ colorScheme: scheme });
        await page.setViewportSize({ width: w, height: w === 390 ? 844 : 500 });
        await page.goto('/dashboard');
        await menuButton(page, author.handle).click();
        await expect(page.getByRole('menuitem', { name: 'Profile' })).toBeVisible();
        await page.screenshot({ path: `screenshots/top-bar-in-${scheme}-${w}.png` });
      });
      test(`signed out, ${scheme}, ${w}px`, async ({ browser }) => {
        const ctx = await browser.newContext({ storageState: anonymous, ignoreHTTPSErrors: true, baseURL, colorScheme: scheme, viewport: { width: w, height: w === 390 ? 844 : 500 } });
        const page = await ctx.newPage();
        await page.goto('/');
        await expect(bar(page).getByRole('link', { name: 'Sign in' })).toBeVisible({ timeout: 15_000 });
        await page.screenshot({ path: `screenshots/top-bar-out-${scheme}-${w}.png` });
        await ctx.close();
      });
    }
  }
});
