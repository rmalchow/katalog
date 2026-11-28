import { expect, test } from '../lib/fixtures';
import { createDraft, createUser, gitToken, kataName, pushKata, sessionApi } from '../lib/katalog';

test.describe('catalogue', () => {
  test('search finds a published kata and opens it', async ({ page, published }) => {
    // Scoped to the author: other workers publish hundreds of "E2E worker pool …" katas, and one whose
    // embedding is still queued ranks on full text alone, below page one. The author has fewer than 10.
    await page.goto(`/katas?owner=${published.owner}`);
    await expect(page.getByRole('heading', { level: 1, name: 'Katas' })).toBeVisible();
    await page.getByRole('textbox', { name: 'Search katas' }).fill(published.title);
    // The previous rows stay until the answer arrives: wait for it, or the old row is what matches.
    const answer = page.waitForResponse((r) => /\/api\/v1\/search\/katas\?.*\bq=/.test(r.url()));
    await page.getByRole('textbox', { name: 'Search katas' }).press('Enter');
    await answer;
    await expect(page.getByRole('list', { name: 'Katas' })).not.toHaveAttribute('aria-busy', 'true');
    const row = page.getByRole('link', { name: new RegExp(published.title) }).first();
    await expect(row).toBeVisible();
    await row.click();
    await expect(page).toHaveURL(new RegExp(`/katas/${published.owner}/${published.name}`));
  });

  test('filter by owner and sort', async ({ page, published }) => {
    await page.goto(`/katas?owner=${published.owner}`);
    await expect(page.getByRole('link', { name: new RegExp(published.title) }).first()).toBeVisible();
    await expect(page.getByRole('combobox', { name: 'Owner' })).toBeVisible();
    await page.getByRole('radiogroup', { name: 'Sort' }).getByRole('radio', { name: 'Title' }).click();
    await expect(page).toHaveURL(/sort=title/);
    await expect(page.getByRole('radio', { name: 'Title' })).toBeChecked();
    // Removing the owner filter widens the list again.
    await page.getByRole('button', { name: 'Remove Owner filter' }).click();
    await expect(page).not.toHaveURL(/owner=/);
  });

  test('drafts of others do not appear', async ({ page, api }) => {
    const r = await api.get('/api/v1/katas', { params: { limit: 50 } });
    const own = ((await r.json()).katas as { owner: string; draft: boolean }[]).filter((k) => k.draft);
    // Whatever drafts the list returns belong to the caller.
    const me = (await (await api.get('/api/v1/me')).json()).handle;
    for (const k of own) expect(k.owner).toBe(me);
    await page.goto('/katas');
    await expect(page.getByRole('list', { name: 'Katas' })).toBeVisible();
  });

  test('10 per page: Next page shows the 11th and writes page into the address', async ({ page }) => {
    test.setTimeout(180_000);
    const owner = await createUser();
    const api = await sessionApi(owner);
    const token = await gitToken(api);
    for (let i = 0; i < 11; i++) {
      const k = await createDraft(api, kataName('e2e-page'));
      pushKata(token, owner.handle, k.name, { title: `Paging ${i}`, tag: true });
    }
    await expect
      .poll(async () => ((await (await api.get('/api/v1/katas', { params: { owner: owner.handle, limit: 50 } })).json()).katas as { draft: boolean }[]).filter((k) => !k.draft).length, { timeout: 60_000 })
      .toBe(11);
    await api.dispose();
    // The page signs in as the worker's author; the list is public, so the owner filter suffices.
    await page.goto(`/katas?owner=${owner.handle}`);
    const rows = page.locator('li[ktKataRow]');
    await expect(rows).toHaveCount(10);
    // Numbered paging replaced Load more; the foot pager is the list's (the filter bar has one too).
    const pager = page.locator('kt-pager[foot]');
    await expect(pager.locator('.range')).toContainText('Showing 1–10 of 11');
    await pager.getByRole('button', { name: 'Next page' }).click();
    await expect(page).toHaveURL(/[?&]page=2/);
    await expect(rows).toHaveCount(1);
    await page.reload();
    await expect(rows).toHaveCount(1);
    await expect(pager.locator('.range')).toContainText('Showing 11–11 of 11');
  });
});
