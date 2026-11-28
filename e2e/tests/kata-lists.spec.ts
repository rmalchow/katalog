import { expect, test } from '../lib/fixtures';
import { attemptWithSubmission, createDraft, createUser, gitToken, kataName, pushKata, sessionApi, storageStateFor } from '../lib/katalog';

/** A fresh user with one published kata, and a signed-in page of theirs: the test shares nothing with other tests. */
async function ownKata(browser: import('@playwright/test').Browser) {
  const user = await createUser();
  const api = await sessionApi(user);
  const k = await createDraft(api, kataName('e2e-own'));
  const title = `E2E own ${k.name.slice(-6)}`;
  pushKata(await gitToken(api), user.handle, k.name, { title, tag: true });
  await expect
    .poll(async () => (await (await api.get(`/api/v1/katas/${user.handle}/${k.name}`)).json()).draft, { timeout: 30_000 })
    .toBe(false);
  const ctx = await browser.newContext({ storageState: await storageStateFor(user) });
  return { user, api, kata: { owner: user.handle, name: k.name, title }, page: await ctx.newPage(), close: async () => { await ctx.close(); await api.dispose(); } };
}

test.describe('kata lists', () => {
  test('tabs: one heading, three links, the address follows', async ({ page }) => {
    await page.goto('/katas');
    const h1 = page.getByRole('heading', { level: 1, name: 'Katas' });
    const nav = page.getByRole('navigation', { name: 'Katas' });
    await expect(h1).toBeVisible();
    await expect(nav.getByRole('link', { name: 'All', exact: true })).toHaveAttribute('aria-current', 'page');
    await nav.getByRole('link', { name: 'My katas' }).click();
    await expect(page).toHaveURL(/\/katas\/mine$/);
    await expect(nav.getByRole('link', { name: 'My katas' })).toHaveAttribute('aria-current', 'page');
    await expect(nav.getByRole('link', { name: 'All', exact: true })).not.toHaveAttribute('aria-current', 'page');
    await nav.getByRole('link', { name: 'My attempts' }).click();
    await expect(page).toHaveURL(/\/katas\/attempts$/);
    await expect(nav.getByRole('link', { name: 'My attempts' })).toHaveAttribute('aria-current', 'page');
    await expect(h1).toBeVisible();
    await expect(page.getByRole('heading', { level: 1 })).toHaveCount(1);
  });

  test('rich rows, My katas without per-kata requests, My attempts filters, /attempts redirect', async ({ browser }) => {
    const { page, api, user: author, kata: published, close } = await ownKata(browser);
    // One attempt of the author's own on the published kata, and a draft.
    const r = await api.post('/api/v1/attempts', { data: { kata: `${published.owner}/${published.name}`, version: 'v1.0.0' } });
    expect(r.status(), await r.text()).toBe(201);
    const draft = await createDraft(api);

    // All: owner link to the profile, version line, counts.
    await page.goto(`/katas?owner=${author.handle}`);
    const row = page.locator('li[ktKataRow]', { hasText: published.title });
    await expect(row.getByRole('link', { name: `@${author.handle}` })).toHaveAttribute('href', `/${author.handle}`);
    await expect(row).toContainText('v1.0.0 · published');
    await expect(row).toContainText('1 started');

    // My katas: the Draft badge and counts, from one listing request.
    const urls: string[] = [];
    page.on('request', (q) => urls.push(new URL(q.url()).pathname));
    await page.goto('/katas/mine');
    const mine = page.locator('li[ktKataRow]', { hasText: draft.name });
    await expect(mine).toContainText('Draft');
    await expect(page.locator('li[ktKataRow]', { hasText: published.title })).toContainText('1 started');
    expect(urls.filter((u) => /\/attempts$/.test(u) && u.startsWith('/api/v1/katas/')), 'no per-kata attempts request').toEqual([]);

    // My attempts: status, progress, version; Open/Completed filter.
    await page.goto('/katas/attempts');
    const att = page.locator('li[ktAttemptRow]', { hasText: published.title });
    await expect(att).toBeVisible();
    await expect(att).toContainText('v1.0.0');
    await expect(att).toContainText(/\d+\/\d+/);
    await expect(att.getByRole('progressbar')).toBeVisible();
    await expect(att.getByText(/open|in progress/i).first()).toBeVisible();
    const show = page.getByRole('radiogroup', { name: 'Show' });
    await show.getByRole('radio', { name: 'Completed' }).click();
    await expect(page).toHaveURL(/state=completed/);
    await expect(page.getByText('No matches.')).toBeVisible();
    await show.getByRole('radio', { name: 'Open' }).click();
    await expect(page.locator('li[ktAttemptRow]', { hasText: published.title })).toBeVisible();

    // The old address redirects, keeping the query.
    await page.goto('/attempts?state=open');
    await expect(page).toHaveURL(/\/katas\/attempts\?state=open$/);
    await expect(show.getByRole('radio', { name: 'Open' })).toBeChecked();
    await close();
  });

  test('an open review request shows on My katas and links to Reviews', async ({ browser }) => {
    const { page, kata: published, close } = await ownKata(browser);
    const { learner, attempt, submission } = await attemptWithSubmission(published.owner, published.name);
    const lapi = await sessionApi(learner);
    const rr = await lapi.post(`/api/v1/submissions/${submission.id}/review-requests`, { data: { message: 'please' } });
    expect(rr.status(), await rr.text()).toBeLessThan(300);
    await lapi.dispose();
    void attempt;
    await page.goto('/katas/mine');
    const link = page.locator('li[ktKataRow]', { hasText: published.title }).getByRole('link', { name: '1 review request' });
    await expect(link).toHaveAttribute('href', `/katas/${published.owner}/${published.name}/reviews`);
    await link.click();
    await expect(page).toHaveURL(/\/reviews$/);
    await close();
  });

  test('screenshots of the three tabs', async ({ browser }) => {
    const { page, api, kata: published, close } = await ownKata(browser);
    await api.post('/api/v1/attempts', { data: { kata: `${published.owner}/${published.name}`, version: 'v1.0.0' } });
    for (const [w, h] of [[1440, 1000], [390, 844]]) {
      await page.setViewportSize({ width: w, height: h });
      for (const [tab, path] of [['all', `/katas?owner=${published.owner}`], ['mine', '/katas/mine'], ['attempts', '/katas/attempts']]) {
        await page.goto(path);
        await expect(page.locator('li[ktKataRow], li[ktAttemptRow]').first()).toBeVisible();
        await page.screenshot({ path: `screenshots/katas-${tab}-${w}.png`, fullPage: true });
      }
    }
    await close();
  });
});
