// Follow your agent (follow-agent design.md Decisions 1, 6, 9, 11): the tab turns following on in the
// user menu, the agent (here a PAT of the e2e author) calls POST /api/v1/navigate, the tab lands on
// the attempt with the notice; Go back returns.
import { request } from '@playwright/test';
import { baseURL } from '../playwright.config';
import { expect, test } from '../lib/fixtures';

test.describe('follow your agent', () => {
  test('turn on, agent shows the attempt with the notice, Go back returns, the pill ✕ turns it off', async ({ page, api, author, published }) => {
    const started = await api.post('/api/v1/attempts', { data: { kata: `${published.owner}/${published.name}`, version: 'v1.0.0' } });
    expect(started.ok(), await started.text()).toBe(true);
    const attempt = (await started.json()) as { id: string };
    const t = await api.post('/api/v1/me/tokens', { data: { name: 'e2e follow', scopes: ['katalog'], expiresInDays: 1 } });
    expect(t.status(), await t.text()).toBe(201);
    const agent = await request.newContext({
      baseURL,
      ignoreHTTPSErrors: true,
      extraHTTPHeaders: { Authorization: `Bearer ${(await t.json()).token}` },
    });

    try {
      await page.goto('/dashboard');
      const bar = page.locator('header.top');
      await bar.getByRole('button', { name: `Account menu, @${author.handle}` }).click();
      const follows = page.waitForRequest((r) => r.url().includes('/api/v1/events?follow=1'));
      await page.getByRole('menuitem', { name: 'Follow your agent' }).click();
      await follows;
      const pill = bar.locator('kt-follow-pill');
      await expect(pill).toHaveAttribute('role', 'status');
      await expect(pill).toContainText('Following your agent');

      // Remembered for this tab across a reload.
      await page.reload();
      await expect(pill).toBeVisible();

      // The agent asks; the following tab moves (the stream may take a moment to register its presence).
      await expect
        .poll(async () => (await (await agent.post('/api/v1/navigate', { data: { target: 'attempt', id: attempt.id } })).json()).shown, {
          timeout: 15_000,
        })
        .toBe(true);
      await expect(page).toHaveURL(new RegExp(`/attempts/${attempt.id}$`));
      const notice = page.locator('kt-follow-notice [role=status]');
      await expect(notice).toContainText(/^\s*Opened by your agent/);
      await expect(page.locator('h1')).toBeFocused();

      await notice.getByRole('button', { name: 'Go back' }).click();
      await expect(page).toHaveURL(/\/dashboard$/);
      await expect(notice).toHaveCount(0);

      // The pill's ✕ turns following off; the menu offers it again.
      const plain = page.waitForRequest((r) => /\/api\/v1\/events$/.test(r.url()));
      await pill.getByRole('button', { name: 'Stop following your agent' }).click();
      await plain;
      await expect(pill).toHaveCount(0);
      await bar.getByRole('button', { name: `Account menu, @${author.handle}` }).click();
      await expect(page.getByRole('menuitem', { name: 'Follow your agent' })).toBeVisible();
    } finally {
      await agent.dispose();
    }
  });

  test('a new tab does not follow', async ({ page, context }) => {
    await page.goto('/dashboard');
    await page.evaluate(() => sessionStorage.setItem('katalog.follow', '1'));
    await page.reload();
    await expect(page.locator('header.top kt-follow-pill')).toBeVisible();
    const other = await context.newPage();
    await other.goto('/katas');
    await expect(other.locator('main h1')).toBeVisible();
    await expect(other.locator('header.top kt-follow-pill')).toHaveCount(0);
    await other.close();
  });
});
