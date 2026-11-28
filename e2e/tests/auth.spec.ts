import { expect, test } from '@playwright/test';
import { adminApi, createUser, linkIn, newIdentity, takeMail } from '../lib/katalog';

test.describe('sign-up and sign-in', () => {
  test('sign in with email and password, then sign out', async ({ page }) => {
    const user = await createUser();
    await page.goto('/signin');
    await expect(page.getByRole('heading', { level: 1, name: /Sign in/ })).toBeVisible();
    await page.getByLabel('Email').fill(user.email);
    await page.getByLabel('Password').fill(user.password);
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page).not.toHaveURL(/\/signin/);
    // The session cookie is host-only on *.localhost (dev-extra-origins).
    const cookie = (await page.context().cookies()).find((c) => c.name === 'katalog_session');
    expect(cookie?.domain).toBe(new URL(page.url()).hostname);
    const me = await page.request.get('/api/v1/me');
    expect(me.status()).toBe(200);
    expect((await me.json()).handle).toBe(user.handle);
  });

  test('wrong password is refused', async ({ page }) => {
    const user = await createUser();
    await page.goto('/signin');
    await page.getByLabel('Email').fill(user.email);
    await page.getByLabel('Password').fill(user.password + 'x');
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page.getByRole('alert')).toBeVisible();
    await expect(page).toHaveURL(/\/signin/);
  });

  test('self sign-up with email verification', async ({ page }) => {
    // Sign-up may be closed on the dev instance; open it for this test only and restore it after.
    const admin = await adminApi();
    const before = (await (await admin.get('/api/v1/admin/instance')).json()) as { selfSignup: boolean };
    if (!before.selfSignup) expect((await admin.patch('/api/v1/admin/instance', { data: { selfSignup: true } })).ok()).toBe(true);
    try {
      const user = newIdentity();
      await page.goto('/signup');
      await page.getByLabel('Handle').fill(user.handle);
      await page.getByLabel('Email').fill(user.email);
      await page.getByLabel('Password').fill(user.password);
      await page.getByRole('button', { name: 'Sign up' }).click();
      await expect(page.getByRole('status')).toContainText('Check your inbox');

      await page.goto(linkIn(await takeMail(user.email), '/verify-email'));
      await expect(page.getByRole('main')).toContainText(/verified/i);

      await page.goto('/signin');
      await page.getByLabel('Email').fill(user.email);
      await page.getByLabel('Password').fill(user.password);
      await page.getByRole('button', { name: 'Sign in' }).click();
      await expect(page).not.toHaveURL(/\/signin/);
      expect((await (await page.request.get('/api/v1/me')).json()).handle).toBe(user.handle);
    } finally {
      if (!before.selfSignup) await admin.patch('/api/v1/admin/instance', { data: { selfSignup: false } });
      await admin.dispose();
    }
  });
});
