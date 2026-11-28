// Task: "an author cannot delete their draft". Every way into the danger zone of a draft (on its Settings tab), each
// ending in the draft being gone. Network failures and console errors are attached to the report.
import type { Page } from '@playwright/test';
import { expect, test } from '../lib/fixtures';
import { createDraft, gitToken, kataName, pushKata, scrollFixtures } from '../lib/katalog';

function watch(page: Page): string[] {
  const problems: string[] = [];
  page.on('console', (m) => m.type() === 'error' && problems.push(`console: ${m.text()}`));
  page.on('pageerror', (e) => problems.push(`pageerror: ${e.message}`));
  page.on('response', (r) => r.url().includes('/api/') && r.status() >= 400 && problems.push(`${r.request().method()} ${r.url()} → ${r.status()}`));
  return problems;
}

/** kt-confirm ignores a confirm click within 400 ms of arming (CONFIRM_GUARD_MS); act like a person. */
async function confirmPause(page: Page): Promise<void> {
  await page.waitForTimeout(600);
}

/** The danger zone is on the Settings tab (kata-settings-tab): follow the tab from wherever the page is. */
async function openSettings(page: Page): Promise<void> {
  await page.getByRole('navigation', { name: 'Kata' }).getByRole('link', { name: 'Settings' }).click();
  await expect(page).toHaveURL(/\/settings$/);
}

async function deleteThroughDangerZone(page: Page, name: string): Promise<void> {
  await openSettings(page);
  await page.getByRole('textbox', { name: new RegExp(`Type ${name} to unlock`) }).fill(name);
  await page.getByRole('button', { name: 'Delete draft' }).click();
  await confirmPause(page);
  const del = page.waitForResponse((r) => r.request().method() === 'DELETE' && r.url().includes(`/api/v1/katas/`));
  await page.getByRole('button', { name: `Delete ${name}` }).click();
  const res = await del;
  expect(res.status(), `DELETE ${res.url()}`).toBe(204);
  await expect(page).toHaveURL(/\/katas\/mine$/);
}

async function expectGone(api: import('@playwright/test').APIRequestContext, owner: string, name: string) {
  expect((await api.get(`/api/v1/katas/${owner}/${name}`, { maxRedirects: 0 })).status()).toBe(404);
}

test.describe('delete a draft', () => {
  test('created via the api, from a direct URL', async ({ page, api, author }, info) => {
    const problems = watch(page);
    const k = await createDraft(api);
    await page.goto(`/katas/${author.handle}/${k.name}`);
    await deleteThroughDangerZone(page, k.name);
    await expectGone(api, author.handle, k.name);
    await info.attach('problems', { body: problems.join('\n') });
  });

  test('entered from /katas/mine', async ({ page, api, author }, info) => {
    const problems = watch(page);
    const k = await createDraft(api);
    await page.goto('/katas/mine');
    await page.getByRole('link', { name: new RegExp(k.name) }).first().click();
    await expect(page).toHaveURL(new RegExp(`/katas/${author.handle}/${k.name}`));
    await deleteThroughDangerZone(page, k.name);
    await expectGone(api, author.handle, k.name);
    await info.attach('problems', { body: problems.join('\n') });
  });

  test('with commits pushed to main', async ({ page, api, author }, info) => {
    const problems = watch(page);
    const k = await createDraft(api);
    pushKata(await gitToken(api), author.handle, k.name, { title: `Pushed draft ${k.name}` });
    await page.goto(`/katas/${author.handle}/${k.name}`);
    await deleteThroughDangerZone(page, k.name);
    await expectGone(api, author.handle, k.name);
    await info.attach('problems', { body: problems.join('\n') });
  });

  test('from the Files tab', async ({ page, api, author }, info) => {
    const problems = watch(page);
    const k = await createDraft(api);
    pushKata(await gitToken(api), author.handle, k.name, { title: `Files draft ${k.name}` });
    await page.goto(`/katas/${author.handle}/${k.name}/files`);
    await deleteThroughDangerZone(page, k.name);
    await expectGone(api, author.handle, k.name);
    await info.attach('problems', { body: problems.join('\n') });
  });

  test('after a rename', async ({ page, api, author }, info) => {
    const problems = watch(page);
    const k = await createDraft(api);
    const renamed = kataName('e2e-renamed');
    await page.goto(`/katas/${author.handle}/${k.name}/settings`);
    await page.getByRole('textbox', { name: 'New name' }).fill(renamed);
    await page.getByRole('button', { name: 'Rename' }).click();
    await expect(page).toHaveURL(new RegExp(`/katas/${author.handle}/${renamed}/settings$`));
    await deleteThroughDangerZone(page, renamed);
    await expectGone(api, author.handle, renamed);
    await info.attach('problems', { body: problems.join('\n') });
  });

  test('after a rename, from the old URL', async ({ page, api, author }, info) => {
    const problems = watch(page);
    const k = await createDraft(api);
    const renamed = kataName('e2e-renamed');
    expect((await api.patch(`/api/v1/katas/${author.handle}/${k.name}`, { data: { name: renamed } })).ok()).toBe(true);
    await page.goto(`/katas/${author.handle}/${k.name}`);
    await expect(page).toHaveURL(new RegExp(`/katas/${author.handle}/${renamed}(/files)?$`));
    await deleteThroughDangerZone(page, renamed);
    await expectGone(api, author.handle, renamed);
    await info.attach('problems', { body: problems.join('\n') });
  });

  test('typed name in upper case', async ({ page, api, author }, info) => {
    const problems = watch(page);
    const k = await createDraft(api);
    await page.goto(`/katas/${author.handle}/${k.name}/settings`);
    await page.getByRole('textbox', { name: new RegExp(`Type ${k.name} to unlock`) }).fill(k.name.toUpperCase());
    await page.getByRole('button', { name: 'Delete draft' }).click();
    await confirmPause(page);
    await page.getByRole('button', { name: `Delete ${k.name}` }).click();
    await expect(page).toHaveURL(/\/katas\/mine$/);
    await expectGone(api, author.handle, k.name);
    await info.attach('problems', { body: problems.join('\n') });
  });

  for (const viewport of [{ width: 1920, height: 1080 }, { width: 1024, height: 768 }, { width: 390, height: 844 }]) {
    test(`from a file view with many files, ${viewport.width}px`, async ({ page, api, author }, info) => {
      await page.setViewportSize(viewport);
      const problems = watch(page);
      const k = await createDraft(api);
      pushKata(await gitToken(api), author.handle, k.name, { title: `Big draft ${k.name}`, files: scrollFixtures() });
      await page.goto(`/katas/${author.handle}/${k.name}/files/internal/long/long.go`);
      await expect(page.getByText('line 3: filler').first()).toBeVisible();
      await deleteThroughDangerZone(page, k.name);
      await expectGone(api, author.handle, k.name);
      await info.attach('problems', { body: problems.join('\n') });
    });
  }

  test('with the keyboard only', async ({ page, api, author }, info) => {
    const problems = watch(page);
    const k = await createDraft(api);
    await page.goto(`/katas/${author.handle}/${k.name}/settings`);
    const box = page.getByRole('textbox', { name: new RegExp(`Type ${k.name} to unlock`) });
    await box.focus();
    await page.keyboard.type(k.name, { delay: 30 });
    const start = page.getByRole('button', { name: 'Delete draft' });
    await start.focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('button', { name: `Delete ${k.name}` })).toBeFocused();
    await confirmPause(page);
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/\/katas\/mine$/);
    await expectGone(api, author.handle, k.name);
    await info.attach('problems', { body: problems.join('\n') });
  });

  // Regression: the danger op's controls are right-aligned, and kt-confirm used to arm as
  // [✓ Delete <name>] [Cancel], putting Cancel exactly where "Delete draft" was. A second click
  // on the same spot (or a double click) cancelled, so the draft could not be deleted that way.
  test('a second click on the same spot confirms', async ({ page, api, author }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    const k = await createDraft(api);
    await page.goto(`/katas/${author.handle}/${k.name}/settings`);
    await page.getByRole('textbox', { name: new RegExp(`Type ${k.name} to unlock`) }).fill(k.name);
    // Mouse coordinates are viewport coordinates: bring the button on screen first (the tinted kata header is taller).
    const start = page.getByRole('button', { name: 'Delete draft' });
    await start.scrollIntoViewIfNeeded();
    const box = (await start.boundingBox())!;
    const [x, y] = [box.x + box.width / 2, box.y + box.height / 2];
    // A double click arms and must not cancel.
    await page.mouse.dblclick(x, y);
    await expect(page.getByRole('button', { name: `Delete ${k.name}` })).toBeVisible();
    await confirmPause(page);
    const del = page.waitForResponse((r) => r.request().method() === 'DELETE');
    await page.mouse.click(x, y);
    expect((await del).status()).toBe(204);
    await expect(page).toHaveURL(/\/katas\/mine$/);
    await expectGone(api, author.handle, k.name);
  });
});
