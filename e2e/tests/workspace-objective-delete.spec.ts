// workspace-objective-delete: create a workspace with an objective, change it on the workspace page
// (the workspace becomes outdated), find it in the list, then delete it through the danger zone.
import type { Page } from '@playwright/test';
import { expect, test } from '../lib/fixtures';

/** kt-confirm ignores a confirm click within 400 ms of arming (CONFIRM_GUARD_MS); act like a person. */
async function confirmPause(page: Page): Promise<void> {
  await page.waitForTimeout(600);
}

test.describe('workspace objective and delete', () => {
  test('objective from creation to the list, edit makes it outdated, delete through the danger zone', async ({ page, api, author }) => {
    const name = `obj-${Date.now().toString(36)}`;

    await page.goto(`/${author.handle}/workspaces/new`);
    await page.getByRole('textbox', { name: 'Name' }).fill(name);
    await page.getByRole('textbox', { name: 'What do you want to achieve?' }).fill('  I want to learn Python  ');
    const created = page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/api/v1/workspaces'));
    await page.getByRole('button', { name: 'Create workspace' }).click();
    const res = await created;
    expect(res.status()).toBe(201);
    expect(res.request().postDataJSON().objective).toBe('I want to learn Python');
    await expect(page).toHaveURL(new RegExp(`/${author.handle}/workspaces/[0-9a-f-]+$`));
    const id = page.url().split('/').pop()!;
    await expect(page.getByText('I want to learn Python', { exact: true })).toBeVisible();

    // Edit: saved, and the page marks the workspace outdated.
    const objective = page.getByRole('textbox', { name: 'What do you want to achieve?' });
    await objective.fill('I want to automate spreadsheets with Python');
    const patched = page.waitForResponse((r) => r.request().method() === 'PATCH' && r.url().endsWith(`/api/v1/workspaces/${id}`));
    await page.getByRole('button', { name: 'Save' }).click();
    expect((await patched).status()).toBe(200);
    await expect(page.locator('.objective')).toHaveText('I want to automate spreadsheets with Python');
    await expect(page.getByText('Outdated').first()).toBeVisible();

    // The list row shows the objective, and the filter finds it.
    await page.goto(`/${author.handle}/workspaces?q=spreadsheets`);
    await expect(page.getByRole('listitem').filter({ hasText: name })).toContainText('I want to automate spreadsheets with Python');

    // Delete through the danger zone.
    await page.goto(`/${author.handle}/workspaces/${id}`);
    await page.getByRole('textbox', { name: new RegExp(`Type ${name} to unlock`) }).fill(name);
    await page.getByRole('button', { name: 'Delete workspace' }).click();
    await confirmPause(page);
    const del = page.waitForResponse((r) => r.request().method() === 'DELETE' && r.url().endsWith(`/api/v1/workspaces/${id}`));
    await page.getByRole('button', { name: `Delete ${name}` }).click();
    expect((await del).status()).toBe(204);
    await expect(page).toHaveURL(new RegExp(`/${author.handle}/workspaces$`));
    await expect(page.getByRole('listitem').filter({ hasText: name })).toHaveCount(0);
    expect((await api.get(`/api/v1/workspaces/${id}`)).status()).toBe(404);

    // The name is free again.
    const again = await api.post('/api/v1/workspaces', { data: { name, persona: 'socratic-questioner', agent: 'claude-code' } });
    expect(again.status(), await again.text()).toBe(201);
    expect((await api.delete(`/api/v1/workspaces/${(await again.json()).id}`)).status()).toBe(204);
  });
});
