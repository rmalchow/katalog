import { expect, test } from '@playwright/test';
import type { APIRequestContext, Browser, Page } from '@playwright/test';
import { createDraft, createUser, gitToken, kataName, pushKata, sessionApi, storageStateFor, type TestUser } from '../lib/katalog';

async function publish(api: APIRequestContext, token: string, owner: string, title: string, languages?: string) {
  const k = await createDraft(api, kataName('e2e-pl'));
  pushKata(token, owner, k.name, { title, languages, tag: true });
  await expect
    .poll(async () => (await (await api.get(`/api/v1/katas/${owner}/${k.name}`)).json()).draft, { timeout: 30_000 })
    .toBe(false);
  return k;
}

async function signedIn(browser: Browser, user: TestUser): Promise<{ page: Page; close: () => Promise<void> }> {
  const ctx = await browser.newContext({ storageState: await storageStateFor(user) });
  return { page: await ctx.newPage(), close: () => ctx.close() };
}

/** `alice` with a Go kata, a Rust kata and a draft. */
async function aliceWithKatas() {
  const alice = await createUser();
  const api = await sessionApi(alice);
  const token = await gitToken(api);
  const sfx = alice.handle.slice(-5);
  await publish(api, token, alice.handle, `Rust crate ${sfx}`, 'rust');
  await publish(api, token, alice.handle, `Go pool ${sfx}`);
  const draft = await createDraft(api, kataName('e2e-pl-draft'));
  return { alice, api, sfx, draft };
}

/**
 * `bob` with two workspaces of the same persona: the first made outdated by renaming him (the handle is a
 * template variable), the second created after the rename. Returns his new handle.
 */
async function bobWithWorkspaces() {
  const bob = await createUser();
  const api = await sessionApi(bob);
  const persona = ((await (await api.get('/api/v1/personas')).json()).personas as { owner: string; name: string; title: string }[])[0];
  const agent = ((await (await api.get('/api/v1/agents')).json()).agents as { owner: string; name: string }[])[0];
  const create = async (name: string) => {
    const r = await api.post('/api/v1/workspaces', { data: { name, persona: `${persona.owner}/${persona.name}`, agent: `${agent.owner}/${agent.name}` } });
    expect(r.status(), await r.text()).toBe(201);
  };
  await create('old-practice');
  bob.handle = `${bob.handle}r`;
  const r = await api.patch('/api/v1/me', { data: { handle: bob.handle } });
  expect(r.status(), await r.text()).toBe(200);
  await create('new-practice');
  return { bob, api, persona };
}

const clear = (page: Page) => page.getByRole('button', { name: 'Clear', exact: true });

test.describe('profile lists', () => {
  test('Katas tab: Language filter in the address, Clear; another user sees the bar without the draft', async ({ browser }) => {
    test.setTimeout(120_000);
    const { alice, api, sfx, draft } = await aliceWithKatas();
    const own = await signedIn(browser, alice);
    const page = own.page;
    const rows = page.locator('kt-section li[ktKataRow]');
    await page.goto(`/${alice.handle}/katas`);
    await expect(page.getByRole('heading', { level: 2, name: 'Katas' })).toBeVisible();
    await expect(rows).toHaveCount(3);
    await expect(page.locator('li[ktKataRow]', { hasText: draft.name })).toContainText('Draft');

    const lang = page.getByRole('combobox', { name: 'Language' });
    await lang.click();
    await lang.fill('g');
    await page.getByRole('option', { name: /^go\s*1$/ }).click();
    await expect(page).toHaveURL(/[?&]language=go(&|$)/);
    await expect(rows).toHaveCount(1);
    await expect(rows.first()).toContainText(`Go pool ${sfx}`);
    await page.reload();
    await expect(page).toHaveURL(/language=go/);
    await expect(rows).toHaveCount(1);
    await clear(page).click();
    await expect(page).not.toHaveURL(/language=/);
    await expect(rows).toHaveCount(3);
    await own.close();

    const bob = await createUser();
    const other = await signedIn(browser, bob);
    await other.page.goto(`/${alice.handle}/katas`);
    await expect(other.page.locator('kt-filter-bar').getByRole('combobox', { name: 'Language' })).toBeVisible();
    await expect(other.page.locator('li[ktKataRow]')).toHaveCount(2);
    await expect(other.page.locator('li[ktKataRow]', { hasText: draft.name })).toHaveCount(0);
    await other.close();
    await api.dispose();
  });

  test('Workspaces tab: search by persona title, Outdated', async ({ browser }) => {
    test.setTimeout(120_000);
    const { bob, api, persona } = await bobWithWorkspaces();
    const { page, close } = await signedIn(browser, bob);
    const rows = page.locator('kt-section li[ktRow]');
    await page.goto(`/${bob.handle}/workspaces`);
    await expect(page.getByRole('heading', { level: 2, name: 'Workspaces' })).toBeVisible();
    await expect(rows).toHaveCount(2);

    const q = page.getByRole('textbox', { name: 'Filter your workspaces' });
    await q.fill(persona.title);
    await q.press('Enter');
    await expect(page).toHaveURL(/[?&]q=/);
    await expect(rows).toHaveCount(2);
    await page.getByRole('radiogroup', { name: 'Show' }).getByRole('radio', { name: 'Outdated' }).click();
    await expect(page).toHaveURL(/outdated=true/);
    await expect(rows).toHaveCount(1);
    await expect(rows.first()).toContainText('old-practice');
    await expect(rows.first()).toContainText('Outdated');
    await page.reload();
    await expect(rows).toHaveCount(1);
    await expect(page.getByRole('radio', { name: 'Outdated' })).toHaveAttribute('aria-checked', 'true');

    await q.fill('zzzznothing');
    await q.press('Enter');
    await expect(page.getByText('No workspaces match.')).toBeVisible();
    await page.getByRole('button', { name: 'Clear filters' }).click();
    await expect(page).not.toHaveURL(/[?&](q|outdated)=/);
    await expect(rows).toHaveCount(2);
    await close();
    await api.dispose();
  });

  test('screenshots with active filters', async ({ browser }) => {
    test.setTimeout(150_000);
    const { alice, api } = await aliceWithKatas();
    const { bob, api: bapi, persona } = await bobWithWorkspaces();
    const own = await signedIn(browser, alice);
    const ws = await signedIn(browser, bob);
    for (const [w, h] of [[1440, 1000], [390, 844]]) {
      await own.page.setViewportSize({ width: w, height: h });
      await own.page.goto(`/${alice.handle}/katas?language=go&q=pool&sort=title`);
      await expect(own.page.locator('li[ktKataRow]')).toHaveCount(1);
      await own.page.screenshot({ path: `screenshots/profile-katas-filtered-${w}.png`, fullPage: true });
      await ws.page.setViewportSize({ width: w, height: h });
      await ws.page.goto(`/${bob.handle}/workspaces?q=${encodeURIComponent(persona.title)}&outdated=true`);
      await expect(ws.page.locator('kt-section li[ktRow]')).toHaveCount(1);
      await ws.page.screenshot({ path: `screenshots/profile-workspaces-filtered-${w}.png`, fullPage: true });
    }
    await Promise.all([own.close(), ws.close(), api.dispose(), bapi.dispose()]);
  });
});
