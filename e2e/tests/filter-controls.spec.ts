import { expect, test } from '@playwright/test';
import type { APIRequestContext, Locator, Page } from '@playwright/test';
import { createDraft, createUser, gitToken, kataName, pushKata, sessionApi, storageStateFor, type TestUser } from '../lib/katalog';

/** Screenshots go here; KATALOG_E2E_SHOTS points them elsewhere (e.g. a scratch folder). */
const shots = process.env.KATALOG_E2E_SHOTS ?? 'screenshots';

async function publish(api: APIRequestContext, token: string, owner: string, title: string, minutes: number, difficulty: 'beginner' | 'advanced') {
  const k = await createDraft(api, kataName('e2e-fc'));
  pushKata(token, owner, k.name, { title, minutes, difficulty, tag: true });
  await expect
    .poll(async () => (await (await api.get(`/api/v1/katas/${owner}/${k.name}`)).json()).draft, { timeout: 30_000 })
    .toBe(false);
}

/** A user with a short beginner kata (20 min) and a long advanced one (90 min). */
async function aliceWithKatas(): Promise<{ alice: TestUser; api: APIRequestContext }> {
  const alice = await createUser();
  const api = await sessionApi(alice);
  const token = await gitToken(api);
  await publish(api, token, alice.handle, `Short one ${alice.handle.slice(-5)}`, 20, 'beginner');
  await publish(api, token, alice.handle, `Long one ${alice.handle.slice(-5)}`, 90, 'advanced');
  return { alice, api };
}

type Box = { name: string; x: number; y: number; width: number; height: number };

/** The bounding box of every control in the filter bar, in order. */
function boxes(page: Page): Promise<Box[]> {
  return page.locator('kt-filter-bar').evaluate((bar) =>
    [...bar.children].map((e) => {
      const r = e.getBoundingClientRect();
      // The pager's text is its page count, which a filter changes; its box must not.
      const tag = e.tagName.toLowerCase();
      const name = tag === 'kt-pager' ? tag : `${tag} ${e.getAttribute('label') ?? e.textContent?.trim().slice(0, 20) ?? ''}`;
      return { name, x: r.x, y: r.y, width: r.width, height: r.height };
    }),
  );
}

/** Every control keeps its x, y, width and height within half a pixel. */
async function expectStable(page: Page, base: Box[], step: string) {
  const now = await boxes(page);
  expect(now.map((b) => b.name), step).toEqual(base.map((b) => b.name));
  for (const [i, b] of now.entries()) {
    for (const k of ['x', 'y', 'width', 'height'] as const) {
      expect(Math.abs(b[k] - base[i]![k]), `${step}: ${b.name} ${k} ${base[i]![k]} → ${b[k]}`).toBeLessThanOrEqual(0.5);
    }
  }
}

/**
 * For each combobox: focus, blur, open and close, choose its first suggestion (Max minutes: `≤ 30 min`),
 * focus and blur the chip, remove it; the bar's controls never move or resize.
 */
async function checkStable(page: Page, rows: Locator, labels: string[]) {
  const base = await boxes(page);
  for (const label of labels) {
    const cb = page.getByRole('combobox', { name: label });
    await cb.focus();
    await expectStable(page, base, `${label} focused`);
    await cb.blur();
    await expectStable(page, base, `${label} blurred`);
    await cb.click();
    const list = page.getByRole('listbox', { name: label });
    await expect(list.getByRole('option').or(list.getByText('No suggestions')).first()).toBeVisible();
    await expectStable(page, base, `${label} open`);
    if (await list.getByText('No suggestions').isVisible()) { // e.g. Tool: the user's katas name none
      await cb.press('Escape');
      await cb.blur();
      await expectStable(page, base, `${label} closed`);
      continue;
    }
    const option = label === 'Max minutes' ? page.getByRole('option', { name: '≤ 30 min' }) : page.getByRole('option').first();
    await expect(option).toBeVisible();
    await option.click();
    await expect(page).toHaveURL(/\?.+=/);
    await expect(page.getByRole('button', { name: `Remove ${label} filter` })).toBeVisible();
    await expect(rows.first()).toBeVisible();
    await expectStable(page, base, `${label} chosen, focused`);
    await cb.blur();
    await expectStable(page, base, `${label} chosen, blurred`);
    await cb.focus();
    await expectStable(page, base, `${label} chosen, focused again`);
    await page.getByRole('button', { name: `Remove ${label} filter` }).click();
    await expect(page).not.toHaveURL(/\?.+=/);
    await expect(cb).toHaveValue('');
    await expectStable(page, base, `${label} removed`);
    await cb.blur();
    await expectStable(page, base, `${label} removed, blurred`);
  }
}

test.describe('filter controls', () => {
  test('Katas tab: Max minutes filters; Difficulty shows its display name; controls never move', async ({ browser }) => {
    test.setTimeout(150_000);
    const { alice, api } = await aliceWithKatas();
    const ctx = await browser.newContext({ storageState: await storageStateFor(alice), viewport: { width: 1440, height: 1000 } });
    const page = await ctx.newPage();
    const rows = page.locator('kt-section li[ktKataRow]');
    await page.goto(`/${alice.handle}/katas`);
    await expect(rows).toHaveCount(2);
    await page.screenshot({ path: `${shots}/profile-katas-1440.png` });

    // Max minutes: a preset, then a typed number.
    const mm = page.getByRole('combobox', { name: 'Max minutes' });
    await mm.click();
    await page.getByRole('option', { name: '≤ 30 min' }).click();
    await expect(page).toHaveURL(/[?&]maxMinutes=30(&|$)/);
    await expect(rows).toHaveCount(1);
    await expect(rows.first()).toContainText('Short one');
    await mm.blur();
    await expect(mm).toHaveValue('≤ 30 min');
    await page.screenshot({ path: `${shots}/profile-katas-max-minutes-1440.png` });
    // Reopening the chip offers every preset, not only the chosen one.
    await mm.click();
    await expect(page.getByRole('option')).toHaveCount(4);
    await page.getByRole('option', { name: '≤ 120 min' }).click();
    await expect(page).toHaveURL(/[?&]maxMinutes=120(&|$)/);
    await expect(rows).toHaveCount(2);
    await mm.fill('10');
    await mm.press('Enter');
    await expect(page).toHaveURL(/[?&]maxMinutes=10(&|$)/);
    await expect(page.getByText('No katas match.')).toBeVisible();
    await expect(mm).toHaveValue('≤ 10 min');
    await page.getByRole('button', { name: 'Remove Max minutes filter' }).click();
    await expect(rows).toHaveCount(2);

    // Difficulty: always the display form, focused or not.
    const diff = page.getByRole('combobox', { name: 'Difficulty' });
    await diff.click();
    await page.getByRole('option', { name: /^advanced/ }).click();
    await expect(page).toHaveURL(/[?&]difficulty=advanced(&|$)/);
    await expect(rows).toHaveCount(1);
    await expect(diff).toBeFocused();
    await expect(diff).toHaveValue('Advanced');
    await diff.blur();
    await expect(diff).toHaveValue('Advanced');
    await diff.focus();
    await expect(diff).toHaveValue('Advanced');
    await page.screenshot({ path: `${shots}/profile-katas-difficulty-focused-1440.png` });
    await diff.blur();
    await page.reload();
    await expect(diff).toHaveValue('Advanced');
    await diff.focus();
    await expect(diff).toHaveValue('Advanced');
    await page.getByRole('button', { name: 'Remove Difficulty filter' }).click();
    await expect(rows).toHaveCount(2);
    await diff.blur();

    await checkStable(page, rows, ['Language', 'Tool', 'Topic', 'Difficulty', 'Max minutes']);
    await ctx.close();
    await api.dispose();
  });

  test('Catalogue: Max minutes filters; controls never move on desktop and phone', async ({ browser }) => {
    test.setTimeout(150_000);
    const { alice, api } = await aliceWithKatas();
    const ctx = await browser.newContext({ storageState: await storageStateFor(alice), viewport: { width: 1440, height: 1000 } });
    const page = await ctx.newPage();
    const rows = page.locator('li[ktKataRow]');
    await page.goto(`/katas?owner=${alice.handle}`);
    await expect(rows).toHaveCount(2);
    const mm = page.getByRole('combobox', { name: 'Max minutes' });
    await mm.click();
    await page.getByRole('option', { name: '≤ 30 min' }).click();
    await expect(page).toHaveURL(/[?&]maxMinutes=30(&|$)/);
    await expect(rows).toHaveCount(1);
    await expect(rows.first()).toContainText('Short one');
    await mm.blur();
    await expect(mm).toHaveValue('≤ 30 min');
    await page.screenshot({ path: `${shots}/katas-max-minutes-1440.png` });

    await page.goto('/katas');
    await expect(rows.first()).toBeVisible();
    await page.screenshot({ path: `${shots}/katas-1440.png` });
    await checkStable(page, rows, ['Language', 'Tool', 'Topic', 'Difficulty', 'Max minutes', 'Owner']);

    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto('/katas');
    await expect(rows.first()).toBeVisible();
    await page.screenshot({ path: `${shots}/katas-390.png`, fullPage: true });
    await checkStable(page, rows, ['Difficulty', 'Max minutes']);
    await ctx.close();
    await api.dispose();
  });
});
