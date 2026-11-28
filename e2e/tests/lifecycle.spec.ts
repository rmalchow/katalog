// A kata's life as its author sees it: a draft made through the api, its page, rename with the old
// URL redirecting, short links, making a published kata private, deleting a draft.
import { anonymous, expect, test } from '../lib/fixtures';
import { createDraft, createUser, gitToken, kataName, pushKata, sessionApi } from '../lib/katalog';

test.describe('kata lifecycle', () => {
  test('a draft created through the api has its own page', async ({ page, api, author }) => {
    const k = await createDraft(api);
    expect(k.draft).toBe(true);
    await page.goto('/katas/mine');
    await page.getByRole('link', { name: new RegExp(k.name) }).first().click();
    // A draft has nothing on Overview yet and opens on Files.
    await expect(page).toHaveURL(new RegExp(`/katas/${author.handle}/${k.name}/files$`));
    await expect(page.getByRole('heading', { level: 1, name: `${author.handle}/${k.name}` })).toBeVisible();
    await expect(page.getByText('Draft', { exact: true })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Nothing pushed yet' })).toBeVisible();
    // The publish guidance is on Settings, not on Files or Overview.
    await expect(page.getByRole('heading', { name: 'Publish this draft' })).toBeHidden();
    await page.getByRole('link', { name: 'Overview' }).click();
    await expect(page.getByRole('heading', { name: 'README' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Publish this draft' })).toBeHidden();
    await page.getByRole('link', { name: 'Settings' }).click();
    await expect(page.getByRole('heading', { name: 'Publish this draft' })).toBeVisible();
  });

  test('a draft is hidden from other users', async ({ api, author }) => {
    const k = await createDraft(api);
    const other = await sessionApi(await createUser());
    expect((await other.get(`/api/v1/katas/${author.handle}/${k.name}`)).status()).toBe(404);
    await other.dispose();
  });

  test('rename: the old URL redirects to the new name', async ({ page, api, author }) => {
    const k = await createDraft(api);
    const renamed = kataName('e2e-renamed');
    await page.goto(`/katas/${author.handle}/${k.name}/settings`);
    await page.getByRole('textbox', { name: 'New name' }).fill(renamed);
    await page.getByRole('button', { name: 'Rename' }).click();
    await expect(page).toHaveURL(new RegExp(`/katas/${author.handle}/${renamed}/settings$`));
    await expect(page.getByRole('heading', { level: 1 })).toContainText(renamed);

    await page.goto(`/katas/${author.handle}/${k.name}/files`);
    await expect(page).toHaveURL(new RegExp(`/katas/${author.handle}/${renamed}/files$`));
    // The api answers the old name with a redirect too.
    const r = await api.get(`/api/v1/katas/${author.handle}/${k.name}`, { maxRedirects: 0 });
    expect(r.status()).toBe(302);
    expect(r.headers()['location']).toBe(`/api/v1/katas/${author.handle}/${renamed}`);
  });

  test('a taken name is refused', async ({ page, api, author }) => {
    const [a, b] = [await createDraft(api), await createDraft(api)];
    await page.goto(`/katas/${author.handle}/${a.name}/settings`);
    await page.getByRole('textbox', { name: 'New name' }).fill(b.name);
    await page.getByRole('button', { name: 'Rename' }).click();
    await expect(page.getByText('This name is taken.')).toBeVisible();
    await expect(page).toHaveURL(new RegExp(`/katas/${author.handle}/${a.name}`));
  });

  test('short link /k/<id> leads to the kata page, path kept', async ({ browser, page, api, author }) => {
    const k = await createDraft(api);
    expect(k.shortId).toMatch(/^[0-9a-hjkmnp-tv-z]{8}$/);
    expect(k.shortUrl).toMatch(new RegExp(`/k/${k.shortId}$`));
    await page.goto(`/k/${k.shortId}/files`);
    await expect(page).toHaveURL(new RegExp(`/katas/${author.handle}/${k.name}/files$`));
    // Upper case works too; strangers get 404 for a draft.
    await page.goto(`/k/${k.shortId!.toUpperCase()}`);
    await expect(page).toHaveURL(new RegExp(`/katas/${author.handle}/${k.name}`));
    const anon = await browser.newContext({ storageState: anonymous });
    const res = await (await anon.newPage()).goto(`/k/${k.shortId}`);
    expect(res?.status(), res?.url()).toBe(404);
    await anon.close();
  });

  test('make a published kata private, then readable again', async ({ page, api, author }) => {
    const k = await createDraft(api, kataName('e2e-priv'));
    pushKata(await gitToken(api), author.handle, k.name, { title: `Private me ${k.name}`, tag: true });
    await expect.poll(async () => (await (await api.get(`/api/v1/katas/${author.handle}/${k.name}`)).json()).draft, { timeout: 30_000 }).toBe(false);
    const other = await sessionApi(await createUser());
    expect((await other.get(`/api/v1/katas/${author.handle}/${k.name}`)).status()).toBe(200);

    await page.goto(`/katas/${author.handle}/${k.name}/settings`);
    await page.getByRole('button', { name: 'Make private' }).click();
    await page.waitForTimeout(600); // kt-confirm ignores a confirm within 400 ms of arming
    await page.getByRole('button', { name: `Make ${k.name} private` }).click();
    await expect(page.getByText('Private', { exact: true })).toBeVisible();
    expect((await other.get(`/api/v1/katas/${author.handle}/${k.name}`)).status()).toBe(404);

    await page.getByRole('button', { name: 'Make readable' }).click();
    await expect(page.getByText('Private', { exact: true })).toBeHidden();
    expect((await other.get(`/api/v1/katas/${author.handle}/${k.name}`)).status()).toBe(200);
    await other.dispose();
  });

  test('delete a draft from its Settings tab', async ({ page, api, author }) => {
    const k = await createDraft(api);
    await page.goto(`/katas/${author.handle}/${k.name}/settings`);
    await page.getByRole('textbox', { name: new RegExp(`Type ${k.name} to unlock`) }).fill(k.name);
    await page.getByRole('button', { name: 'Delete draft' }).click();
    await page.waitForTimeout(600); // kt-confirm ignores a confirm within 400 ms of arming
    await page.getByRole('button', { name: `Delete ${k.name}` }).click();
    await expect(page).toHaveURL(/\/katas\/mine$/);
    await expect(page.getByRole('link', { name: new RegExp(k.name) })).toHaveCount(0);
    expect((await api.get(`/api/v1/katas/${author.handle}/${k.name}`)).status()).toBe(404);
  });
});
