// The admin app at /admin of the public host (openspec change admin-path): reached from the avatar
// menu by admins, signed in on the same origin; "Not an admin" for everyone else. Admins here are
// suite-created (createUser('admin')), never the dev stack's own admin.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { request, type Browser, type Page } from '@playwright/test';
import { anonymous, expect, test } from '../lib/fixtures';
import { baseURL } from '../playwright.config';
import { createUser, storageStateFor, type TestUser } from '../lib/katalog';

const bar = (page: Page) => page.locator('header.top');
const menuButton = (page: Page, handle: string) => bar(page).getByRole('button', { name: `Account menu, @${handle}` });
const menuItems = (page: Page) => page.locator('[role=menu] [role=menuitem], [role=menu] [role=menuitemradio]');

let admin: TestUser;
let adminState: string;
test.beforeAll(async () => {
  admin = await createUser('admin');
  adminState = await storageStateFor(admin);
});

async function adminPage(browser: Browser, opts: Parameters<Browser['newContext']>[0] = {}) {
  const ctx = await browser.newContext({ storageState: adminState, ignoreHTTPSErrors: true, baseURL, ...opts });
  return { ctx, page: await ctx.newPage() };
}

test.describe('admin app at /admin', () => {
  test('an admin opens it from the avatar menu and finds a freshly invited user', async ({ browser }) => {
    const invited = await createUser();
    const { ctx, page } = await adminPage(browser);
    await page.goto('/dashboard');
    await menuButton(page, admin.handle).click();
    await expect(menuItems(page)).toHaveText(['Profile', 'Account', 'Admin', 'Follow your agent', 'System', 'Light', 'Dark', 'Sign out']);
    await expect(page.getByRole('menuitem', { name: 'Admin' })).toHaveAttribute('href', '/admin');
    await page.getByRole('menuitem', { name: 'Admin' }).click();

    // Same origin, same session: the admin app opens on its users page.
    await expect(page).toHaveURL(/\/admin\/users$/);
    await expect(page.getByRole('heading', { level: 1, name: 'Users' })).toBeVisible();
    await page.getByRole('textbox', { name: 'Search users' }).fill(invited.handle);
    await page.getByRole('textbox', { name: 'Search users' }).press('Enter');
    await expect(page).toHaveURL(new RegExp(`/admin/users\\?q=${invited.handle}$`));
    const row = page.getByRole('listitem').filter({ hasText: `@${invited.handle}` });
    await expect(row).toHaveCount(1);
    await expect(row).toContainText(invited.email);
    await expect(row.locator('[data-label="Katas"]')).toHaveText('0');
    await expect(row.locator('[data-label="Attempts"]')).toHaveText('0');

    // Router links stay below /admin/.
    await row.getByRole('link').click();
    await expect(page).toHaveURL(/\/admin\/users\/[0-9a-f-]{36}$/);
    await expect(page.getByRole('heading', { level: 1 })).toContainText(invited.handle);
    await ctx.close();
  });

  test('the role filter lists admins only', async ({ browser }) => {
    const { ctx, page } = await adminPage(browser);
    await page.goto('/admin/users');
    await page.getByRole('combobox', { name: 'Role' }).selectOption('admin');
    await expect(page).toHaveURL(/\/admin\/users\?role=admin$/);
    // Parallel runs add admins: narrow to this one so it is on the first page.
    await page.getByRole('textbox', { name: 'Search users' }).fill(admin.handle);
    await expect(page.getByRole('listitem').filter({ hasText: `@${admin.handle}` })).toHaveCount(1);
    await expect(page.locator('li [data-label="Role"]').filter({ hasNotText: 'admin' })).toHaveCount(0);
    await ctx.close();
  });

  test('a regular user has no Admin entry and gets "Not an admin" at /admin without any admin request', async ({ page, author }) => {
    await page.goto('/dashboard');
    await menuButton(page, author.handle).click();
    await expect(menuItems(page)).toHaveText(['Profile', 'Account', 'Follow your agent', 'System', 'Light', 'Dark', 'Sign out']);
    await page.keyboard.press('Escape');

    const adminCalls: string[] = [];
    page.on('request', (r) => {
      if (new URL(r.url()).pathname.startsWith('/api/v1/admin/')) adminCalls.push(r.url());
    });
    await page.goto('/admin/users');
    await expect(page).toHaveURL(/\/admin\/forbidden$/);
    await expect(page.getByRole('heading', { level: 1, name: 'Not an admin' })).toBeVisible();
    await expect(page.getByText(`Signed in as @${author.handle}, who is not an admin.`)).toBeVisible();
    await expect(page.getByRole('navigation', { name: /admin|People/i })).toHaveCount(0);
    expect(adminCalls).toEqual([]);
  });

  test('signed out: sign-in on the same origin returns to the admin page', async ({ browser }) => {
    const ctx = await browser.newContext({ storageState: anonymous, ignoreHTTPSErrors: true, baseURL });
    const page = await ctx.newPage();
    await page.goto('/admin/approvals');
    await expect(page).toHaveURL(/\/signin\?returnTo=%2Fadmin%2Fapprovals$/);
    await page.getByLabel('Email').fill(admin.email);
    await page.getByLabel('Password').fill(admin.password);
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page).toHaveURL(/\/admin\/approvals$/);
    await expect(page.getByRole('heading', { level: 1, name: 'Approvals' })).toBeVisible();
    await ctx.close();
  });

  test('the former admin host redirects to /admin on the public host', async () => {
    const ctx = await request.newContext({ ignoreHTTPSErrors: true });
    const old = new URL(baseURL);
    old.hostname = old.hostname.replace(/^www\./, 'admin.');
    const r = await ctx.get(new URL('/users?status=pending', old).toString(), { maxRedirects: 0 });
    expect(r.status()).toBe(302);
    expect(r.headers()['location']).toBe(new URL('/admin/users?status=pending', baseURL).toString());
    await ctx.dispose();
  });
});

// Screenshots for the change (tasks 6.x): the users page and the avatar menu with Admin.
// KATALOG_E2E_SHOTS names an absolute directory; default e2e/screenshots.
const shots = process.env.KATALOG_E2E_SHOTS ?? 'screenshots';
test.describe('screenshots', () => {
  test.beforeAll(() => mkdirSync(shots, { recursive: true }));
  for (const scheme of ['light', 'dark'] as const) {
    for (const w of [1440, 390]) {
      test(`admin, ${scheme}, ${w}px`, async ({ browser }) => {
        await createUser(); // at least one fresh row besides the admin
        const viewport = { width: w, height: w === 390 ? 844 : 900 };
        const { ctx, page } = await adminPage(browser, { colorScheme: scheme, viewport });
        await page.goto('/dashboard');
        await menuButton(page, admin.handle).click();
        await expect(page.getByRole('menuitem', { name: 'Admin' })).toBeVisible();
        await page.screenshot({ path: join(shots, `admin-menu-${scheme}-${w}.png`) });
        await page.goto('/admin/users');
        await expect(page.locator('li [data-label="Katas"]').first()).toBeVisible();
        await page.screenshot({ path: join(shots, `admin-users-${scheme}-${w}.png`), fullPage: w === 390 ? false : true });
        await ctx.close();
      });
    }
  }
});
