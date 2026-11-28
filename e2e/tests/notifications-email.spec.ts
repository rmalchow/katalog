import { expect, test } from '../lib/fixtures';
import { createUser, mailpitURL, sessionApi, takeMail, type TestUser } from '../lib/katalog';
import { request } from '@playwright/test';

async function startAttemptAt(owner: string, name: string): Promise<void> {
  const bob: TestUser = await createUser();
  const api = await sessionApi(bob);
  const r = await api.post('/api/v1/attempts', { data: { kata: `${owner}/${name}`, version: 'v1.0.0' } });
  expect(r.ok(), await r.text()).toBe(true);
  await api.dispose();
}

test.describe('notification email', () => {
  test('email on: top-bar inbox icon and a mail with an absolute attempt link; email off: no mail', async ({ page, author, published }) => {
    test.setTimeout(150_000);
    await page.goto(`/${author.handle}/settings/notifications`);
    const email = page.locator('input[role=switch][aria-label="Email: Attempt started at your kata"]');
    await expect(email).not.toBeChecked();
    await email.check();
    await expect(page.getByRole('status')).toContainText('Saved: email on');

    await startAttemptAt(published.owner, published.name);
    // Sender wakes on poke or every 30 s.
    const text = await takeMail(author.email, /^\[.+\] /);
    expect(text).toMatch(/https?:\/\/[^\s"<>]+\/attempts\/[0-9a-f-]+/);
    await page.goto('/dashboard');
    await expect(page.locator('header.top').getByRole('link', { name: /^Inbox, [1-9]\d* unread$/ })).toBeVisible();

    await page.goto(`/${author.handle}/settings/notifications`);
    await email.uncheck();
    await expect(page.getByRole('status')).toContainText('Saved: email off');
    // The author fixture is shared with parallel tests (review-request mails), so count only attempt-started mails.
    const started = async (): Promise<number> => {
      const ctx = await request.newContext({ baseURL: mailpitURL });
      const msgs = (await (await ctx.get('/api/v1/search', { params: { query: `to:"${author.email}"` } })).json()).messages ?? [];
      await ctx.dispose();
      return msgs.filter((m: { Subject: string }) => /started an attempt at/.test(m.Subject)).length;
    };
    const before = await started();
    await startAttemptAt(published.owner, published.name);
    await page.waitForTimeout(8_000);
    expect(await started()).toBe(before);
  });
});
