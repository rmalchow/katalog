// attempt-abandon: an attempt without submissions is abandoned and deleted for good through the danger
// zone; one with submissions can only be abandoned (hidden), shows up again behind "Show abandoned" with
// its badge, and comes back with Restore.
import type { Page } from '@playwright/test';
import { expect, test } from '../lib/fixtures';
import { attemptWithSubmission, storageStateFor } from '../lib/katalog';

/** kt-confirm ignores a confirm click within 400 ms of arming (CONFIRM_GUARD_MS); act like a person. */
async function confirmPause(page: Page): Promise<void> {
  await page.waitForTimeout(600);
}

test.describe('abandoning attempts', () => {
  test('without submissions: Abandon and delete removes the attempt completely', async ({ page, api, published }) => {
    const r = await api.post('/api/v1/attempts', { data: { kata: `${published.owner}/${published.name}` } });
    expect(r.status(), await r.text()).toBe(201);
    const attempt = (await r.json()) as { id: string; name: string };

    await page.goto(`/attempts/${attempt.id}`);
    await expect(page.getByText('Nothing was submitted, so abandoning deletes this attempt', { exact: false })).toHaveCount(0); // locked
    await page.getByRole('textbox', { name: new RegExp(`Type ${attempt.name} to unlock`) }).fill(attempt.name);
    await expect(page.getByText('Nothing was submitted, so abandoning deletes this attempt', { exact: false })).toBeVisible();
    await page.getByRole('button', { name: 'Abandon and delete' }).click();
    await confirmPause(page);
    const del = page.waitForResponse((x) => x.request().method() === 'DELETE' && x.url().endsWith(`/api/v1/attempts/${attempt.id}`));
    await page.getByRole('button', { name: `Delete ${attempt.name}` }).click();
    expect((await del).status()).toBe(204);
    await expect(page).toHaveURL(/\/katas\/attempts$/);
    expect((await api.get(`/api/v1/attempts/${attempt.id}`)).status()).toBe(404);
    const listed = (await (await api.get('/api/v1/attempts?abandoned=include')).json()) as { attempts: { id: string }[] };
    expect(listed.attempts.map((a) => a.id)).not.toContain(attempt.id);
  });

  test('with submissions: Abandon hides it, Show abandoned lists it with its badge, Restore brings it back', async ({ browser, published }) => {
    const { learner, attempt } = await attemptWithSubmission(published.owner, published.name);
    const ctx = await browser.newContext({ storageState: await storageStateFor(learner) });
    try {
      const page = await ctx.newPage();
      await page.goto(`/attempts/${attempt.id}`);
      await expect(page.getByText('has submissions, so it cannot be deleted', { exact: false })).toBeVisible();
      await expect(page.getByRole('button', { name: 'Abandon and delete' })).toHaveCount(0);
      await page.getByRole('button', { name: 'Abandon', exact: true }).click();
      await confirmPause(page);
      const put = page.waitForResponse((x) => x.request().method() === 'PUT' && x.url().endsWith(`/api/v1/attempts/${attempt.id}/abandoned`));
      await page.getByRole('button', { name: `Abandon ${attempt.name}` }).click();
      expect((await put).status()).toBe(200);
      await expect(page.getByTestId('abandoned').first()).toHaveText('Abandoned');

      // Hidden from My attempts by default; listed with its badge behind the toggle.
      await page.goto('/katas/attempts');
      await expect(page.getByRole('link', { name: published.title })).toHaveCount(0);
      await page.getByRole('button', { name: 'Show abandoned' }).click();
      await expect(page).toHaveURL(/\/katas\/attempts\?abandoned=true$/);
      const row = page.getByRole('listitem').filter({ hasText: published.title });
      await expect(row.getByTestId('abandoned')).toHaveText('Abandoned');

      const del = page.waitForResponse((x) => x.request().method() === 'DELETE' && x.url().endsWith(`/api/v1/attempts/${attempt.id}/abandoned`));
      await row.getByRole('button', { name: `Restore ${attempt.name}` }).click();
      expect((await del).status()).toBe(200);
      await expect(row.getByTestId('abandoned')).toHaveCount(0);
      await page.goto('/katas/attempts');
      await expect(page.getByRole('link', { name: published.title })).toBeVisible();
    } finally {
      await ctx.close();
    }
  });
});
