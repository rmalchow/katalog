import { expect, test } from '@playwright/test';
import type { APIRequestContext, Browser, Page } from '@playwright/test';
import { createDraft, createUser, gitToken, kataName, pushKata, remoteHead, sessionApi, storageStateFor, type TestUser } from '../lib/katalog';

/** Creates a kata of the user's, pushes it with the title and tag v1.0.0, and waits until it is published. */
async function publish(api: APIRequestContext, token: string, owner: string, title: string, languages?: string) {
  const k = await createDraft(api, kataName('e2e-lf'));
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

const clear = (page: Page) => page.getByRole('button', { name: 'Clear', exact: true });

/** A user with a Go, a Rust and a private (Python) published kata and a draft; titles share a suffix. */
export async function aliceWithKatas(browser: Browser) {
  const alice = await createUser();
  const api = await sessionApi(alice);
  const token = await gitToken(api);
  const sfx = alice.handle.slice(-5);
  // Oldest first: Title order (Alpha first) differs from newest first (the draft first).
  await publish(api, token, alice.handle, `Alpha crate ${sfx}`, 'rust');
  const go = await publish(api, token, alice.handle, `Bravo pool ${sfx}`);
  const priv = await publish(api, token, alice.handle, `Charlie pool ${sfx}`, 'python');
  const patched = await api.patch(`/api/v1/katas/${alice.handle}/${priv.name}`, { data: { visibility: 'private' } });
  expect(patched.status(), await patched.text()).toBeLessThan(300);
  const draft = await createDraft(api, kataName('e2e-lf-draft'));
  return { alice, api, sfx, draft, go, ...(await signedIn(browser, alice)) };
}

test.describe('kata list filters', () => {
  test('My katas: language, search, order, Clear', async ({ browser }) => {
    test.setTimeout(120_000);
    const { page, api, sfx, draft, close } = await aliceWithKatas(browser);
    const rows = page.locator('li[ktKataRow]');
    await page.goto('/katas/mine');
    await expect(rows).toHaveCount(4);

    // Only her own languages, with counts.
    const lang = page.getByRole('combobox', { name: 'Language' });
    await lang.click();
    for (const l of ['go', 'rust', 'python']) await expect(page.getByRole('option', { name: new RegExp(`^${l}\\s*1$`) })).toBeVisible();
    await expect(page.getByRole('option')).toHaveCount(3);
    await lang.fill('g');
    await page.getByRole('option', { name: /^go\s*1$/ }).click();
    await expect(page).toHaveURL(/[?&]language=go(&|$)/);
    await expect(rows).toHaveCount(1);
    await expect(rows.first()).toContainText(`Bravo pool ${sfx}`);
    await page.reload();
    await expect(page).toHaveURL(/language=go/);
    await expect(rows).toHaveCount(1);

    // Clear, then search.
    await clear(page).click();
    await expect(page).not.toHaveURL(/language=/);
    await expect(rows).toHaveCount(4);
    const q = page.getByRole('textbox', { name: 'Filter your katas' });
    await q.fill('pool');
    await q.press('Enter');
    await expect(page).toHaveURL(/q=pool/);
    await expect(rows).toHaveCount(2);
    await expect(page.locator('li[ktKataRow]', { hasText: `Alpha crate ${sfx}` })).toHaveCount(0);

    // Title order.
    await page.getByRole('radiogroup', { name: 'Sort' }).getByRole('radio', { name: 'Title' }).click();
    await expect(page).toHaveURL(/sort=title/);
    await expect(rows.first()).toContainText(`Bravo pool ${sfx}`);
    await expect(rows.last()).toContainText(`Charlie pool ${sfx}`);

    // Clear removes the text and keeps the order.
    await clear(page).click();
    await expect(page).not.toHaveURL(/q=/);
    await expect(page).toHaveURL(/sort=title/);
    await expect(rows).toHaveCount(4);
    await expect(rows.first()).toContainText(`Alpha crate ${sfx}`);
    await expect(page.locator('li[ktKataRow]', { hasText: draft.name })).toContainText('Draft');

    // No match: the kit's empty text with Clear.
    await q.fill('zzzznothing');
    await q.press('Enter');
    await expect(page.getByText('No matches.')).toBeVisible();
    await page.getByRole('button', { name: 'Clear filters' }).click();
    await expect(rows).toHaveCount(4);
    await close();
    await api.dispose();
  });

  test('My attempts: Needs corrections and Owner stay across tabs', async ({ browser }) => {
    test.setTimeout(150_000);
    const alice = await createUser();
    const bob = await createUser();
    const aapi = await sessionApi(alice);
    const atoken = await gitToken(aapi);
    const sfx = alice.handle.slice(-5);
    const open = await publish(aapi, atoken, alice.handle, `Open one ${sfx}`);
    const fix = await publish(aapi, atoken, alice.handle, `Fix one ${sfx}`);
    const done = await publish(aapi, atoken, alice.handle, `Done one ${sfx}`);
    const bapi = await sessionApi(bob);
    const bobToken = await gitToken(bapi);
    const start = async (name: string) => {
      const r = await bapi.post('/api/v1/attempts', { data: { kata: `${alice.handle}/${name}`, version: 'v1.0.0' } });
      expect(r.status(), await r.text()).toBe(201);
      return (await r.json()) as { id: string; name: string };
    };
    // Bob submits, alice (the kata's owner) reviews.
    const reviewed = async (name: string, verdict: 'passed' | 'needs_work') => {
      const a = await start(name);
      const s = await bapi.post(`/api/v1/attempts/${a.id}/submissions`, { data: { commit: remoteHead(bobToken, bob.handle, a.name) } });
      expect(s.status(), await s.text()).toBe(201);
      const sub = (await s.json()) as { id: string };
      const r = await aapi.post(`/api/v1/submissions/${sub.id}/reviews`, {
        data: {
          reviewerKind: 'human',
          verdict,
          summary: 'e2e',
          objectives: [{ id: 'bounded-concurrency', met: true }, { id: 'all-results', met: true }, { id: 'clean-cancellation', met: verdict === 'passed' }],
        },
      });
      expect(r.status(), await r.text()).toBe(201);
    };
    await start(open.name);
    await reviewed(fix.name, 'needs_work');
    await reviewed(done.name, 'passed');

    const { page, close } = await signedIn(browser, bob);
    const rows = page.locator('li[ktAttemptRow]');
    await page.goto('/katas/attempts');
    await expect(rows).toHaveCount(3);
    const show = page.getByRole('radiogroup', { name: 'Show' });
    await show.getByRole('radio', { name: 'Needs corrections' }).click();
    await expect(page).toHaveURL(/state=needs_corrections/);
    await expect(rows).toHaveCount(1);
    await expect(rows.first()).toContainText(`Fix one ${sfx}`);

    const owner = page.getByRole('combobox', { name: 'Owner' });
    await owner.click();
    await owner.fill(alice.handle.slice(0, 6));
    await page.getByRole('option', { name: new RegExp(alice.handle) }).click();
    await expect(page).toHaveURL(/state=needs_corrections/);
    await expect(page).toHaveURL(new RegExp(`owner=${alice.handle}`));
    await expect(rows).toHaveCount(1);

    // Another tab and back: the tab remembers the filters.
    const nav = page.getByRole('navigation', { name: 'Katas' });
    await nav.getByRole('link', { name: 'All', exact: true }).click();
    await expect(nav.getByRole('link', { name: 'All', exact: true })).toHaveAttribute('aria-current', 'page');
    await nav.getByRole('link', { name: 'My attempts' }).click();
    await expect(page).toHaveURL(/state=needs_corrections/);
    await expect(page).toHaveURL(new RegExp(`owner=${alice.handle}`));
    await expect(show.getByRole('radio', { name: 'Needs corrections' })).toBeChecked();
    await expect(rows).toHaveCount(1);
    await close();
    await Promise.all([aapi.dispose(), bapi.dispose()]);
  });

  test('screenshots with active filters', async ({ browser }) => {
    test.setTimeout(150_000);
    const { page, api, alice, go, close } = await aliceWithKatas(browser);
    const r = await api.post('/api/v1/attempts', { data: { kata: `${alice.handle}/${go.name}`, version: 'v1.0.0' } });
    expect(r.status(), await r.text()).toBe(201);
    for (const [w, h] of [[1440, 1000], [390, 844]]) {
      await page.setViewportSize({ width: w, height: h });
      await page.goto('/katas/mine?language=go&q=pool&sort=title');
      await expect(page.locator('li[ktKataRow]')).toHaveCount(1);
      await page.screenshot({ path: `screenshots/katas-mine-filtered-${w}.png`, fullPage: true });
      await page.goto(`/katas/attempts?state=open&language=go&owner=${alice.handle}`);
      await expect(page.locator('li[ktAttemptRow]')).toHaveCount(1);
      await page.screenshot({ path: `screenshots/katas-attempts-filtered-${w}.png`, fullPage: true });
    }
    await close();
    await api.dispose();
  });
});
