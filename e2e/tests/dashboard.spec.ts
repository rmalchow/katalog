import { expect, test } from '../lib/fixtures';
import { attemptWithSubmission, storageStateFor } from '../lib/katalog';

test.describe('dashboard', () => {
  test('stat tiles, heatmap keyboard focus, Continue strip', async ({ page, author, published }) => {
    // An open attempt for the Continue strip: start one on the author's published kata.
    await page.goto(`/katas/${published.owner}/${published.name}`);
    await page.getByRole('button', { name: 'Start attempt' }).click();
    await expect(page).toHaveURL(/\/attempts\/[0-9a-f-]+$/);

    await page.goto('/dashboard');
    await expect(page.getByRole('heading', { level: 1, name: `Welcome back, @${author.handle}` })).toBeVisible();
    for (const label of ['Katas passed', 'Open attempts', 'Submissions', 'Streak', 'Practice (estimated)']) {
      await expect(page.getByText(label, { exact: true })).toBeVisible();
    }

    // The heatmap is one tab stop (role grid, roving tabindex); arrows move by day and week.
    const grid = page.getByRole('grid');
    await expect(grid).toBeVisible();
    const tabbable = grid.locator('[role=gridcell][tabindex="0"]');
    await expect(tabbable).toHaveCount(1);
    await tabbable.focus();
    const start = await tabbable.getAttribute('data-date');
    await page.keyboard.press('ArrowLeft');
    const focused = page.locator('[role=gridcell]:focus');
    await expect(focused).toHaveCount(1);
    await expect(focused).not.toHaveAttribute('data-date', start!);
    const left = await focused.getAttribute('data-date');
    expect(Date.parse(start!) - Date.parse(left!)).toBe(7 * 86400_000);
    await page.keyboard.press('Home');
    await expect(page.locator('[role=gridcell]:focus')).toHaveAttribute('tabindex', '0');
    await expect(grid.locator('[role=gridcell][tabindex="0"]')).toHaveCount(1);

    // Continue lists the open attempt.
    const cont = page.getByRole('region', { name: 'Continue' });
    await expect(cont.locator('li[ktAttemptRow]', { hasText: published.title }).first()).toBeVisible();
    const all = cont.getByRole('link', { name: 'All attempts' });
    await expect(all).toHaveAttribute('href', '/katas/attempts');
    await all.click();
    await expect(page).toHaveURL(/\/katas\/attempts$/);
  });

  test('Covered: a learner who passed a kata sees it as coloured, linked tags', async ({ browser, api, published }) => {
    // A fresh learner submits the author's kata; the author passes it.
    const { learner, submission } = await attemptWithSubmission(published.owner, published.name);
    const r = await api.post(`/api/v1/submissions/${submission.id}/reviews`, {
      data: {
        reviewerKind: 'human',
        verdict: 'passed',
        summary: 'e2e',
        objectives: [{ id: 'bounded-concurrency', met: true }, { id: 'all-results', met: true }, { id: 'clean-cancellation', met: true }],
      },
    });
    expect(r.status(), await r.text()).toBe(201);

    const ctx = await browser.newContext({ storageState: await storageStateFor(learner) });
    try {
      const page = await ctx.newPage();
      await page.goto('/dashboard');
      const covered = page.getByRole('region', { name: 'Covered' });
      // go-worker-pool: languages [go], topics [concurrency, …], difficulty intermediate
      const go = covered.getByRole('link', { name: 'Go, language, 1 kata', exact: true });
      await expect(go).toHaveAttribute('href', '/katas?language=go');
      await expect(go.locator('.count')).toHaveText('1');
      await expect(covered.getByRole('link', { name: 'concurrency, topic, 1 kata' })).toHaveAttribute('href', '/katas?topic=concurrency');
      const level = covered.getByRole('link', { name: 'Intermediate, difficulty, 1 kata' });
      await expect(level).toHaveAttribute('href', '/katas?difficulty=intermediate');
      const colour = (tag: typeof go) => tag.locator('xpath=..').evaluate((li) => (li as HTMLElement).style.getPropertyValue('--tag-color'));
      expect(await colour(go)).toBe('var(--chart-1)');
      expect(await colour(level)).toBe('var(--chart-3)');
      await expect(covered.getByText('Languages and tools', { exact: true })).toBeVisible();
      await go.click();
      await expect(page).toHaveURL(/\/katas\?language=go$/);
    } finally {
      await ctx.close();
    }
  });

  for (const scheme of ['light', 'dark'] as const) {
    test(`screenshot, ${scheme} mode`, async ({ page }, info) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.setViewportSize({ width: 1440, height: 1000 });
      await page.goto('/dashboard');
      await expect(page.getByRole('grid')).toBeVisible();
      const bg = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
      const [r, g, b] = bg.match(/\d+/g)!.map(Number);
      const light = (r + g + b) / 3 > 128;
      expect(light, `body background ${bg}`).toBe(scheme === 'light');
      const shot = await page.screenshot({ path: `screenshots/dashboard-${scheme}.png`, fullPage: true });
      await info.attach(`dashboard-${scheme}`, { body: shot, contentType: 'image/png' });
    });
  }
});
