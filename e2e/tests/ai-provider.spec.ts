// openspec change ai-provider: the admin AI page and the public disclosure page. The admin is suite-created
// (createUser('admin')). Nothing here saves a provider, and no provider is ever called (no Test connection). The
// settings form is the AI area's Settings tab (kata-checks design.md Decision 20); the dev stack may have a
// provider configured, so the test only checks that nothing it typed was saved.
import type { Browser } from '@playwright/test';
import { anonymous, expect, test } from '../lib/fixtures';
import { baseURL } from '../playwright.config';
import { createUser, storageStateFor } from '../lib/katalog';

let adminState: string;
test.beforeAll(async () => {
  adminState = await storageStateFor(await createUser('admin'));
});

async function adminPage(browser: Browser) {
  const ctx = await browser.newContext({ storageState: adminState, ignoreHTTPSErrors: true, baseURL });
  return { ctx, page: await ctx.newPage() };
}

test.describe('AI provider', () => {
  test('the admin AI settings: current in the navigation, and an OpenAI-compatible protocol without base URL is refused', async ({ browser }) => {
    const { ctx, page } = await adminPage(browser);
    const providerCalls: string[] = [];
    page.on('request', (r) => {
      if (new URL(r.url()).pathname === '/api/v1/admin/ai/test') providerCalls.push(r.url());
    });

    await page.goto('/admin/ai/settings');
    await expect(page.getByRole('heading', { level: 1, name: 'AI' })).toBeVisible();
    const nav = page.getByRole('navigation', { name: 'Main' });
    await expect(nav.getByRole('link', { name: 'AI', exact: true })).toHaveAttribute('aria-current', 'page');
    const instanceGroup = nav.getByRole('list').filter({ has: page.getByRole('link', { name: 'OIDC providers' }) });
    await expect(instanceGroup.getByRole('link')).toHaveText(['Settings', 'AI', 'OIDC providers']);

    const provider = page.getByRole('region', { name: 'Provider' });
    await expect(provider.getByRole('radio').first()).toBeVisible();
    // The Provider section also holds the data policy radios: read the protocol choice only.
    const protocol = provider.locator('input[formcontrolname=provider]:checked');
    // A protocol set by environment (KATALOG_AI_PROVIDER) cannot be changed here: the refusal is not testable.
    const locked = await provider.locator('input[formcontrolname=provider]').first().isDisabled();
    test.skip(locked, 'the protocol is set by environment on this stack');
    const before = await protocol.getAttribute('value');
    const baseUrlBefore = await page.getByRole('textbox', { name: 'Base URL' }).inputValue();

    await provider.getByRole('radio', { name: /^OpenAI-compatible/ }).check();
    await page.getByRole('textbox', { name: 'Base URL' }).fill('');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByRole('textbox', { name: 'Base URL' })).toHaveAttribute('aria-invalid', 'true');

    // Nothing was saved: a reload shows the protocol and base URL as before.
    await page.reload();
    await expect(protocol).toHaveAttribute('value', before ?? 'off');
    await expect(page.getByRole('textbox', { name: 'Base URL' })).toHaveValue(baseUrlBefore);
    expect(providerCalls).toEqual([]);
    await ctx.close();
  });

  test.describe('anonymous', () => {
    test.use({ storageState: anonymous });

    // Independent of the dev stack's AI state: the expected text follows the public `ai` block.
    test('the footer links "AI on this instance", which states what is sent', async ({ page }) => {
      const ai = (await (await page.request.get('/api/v1/instance')).json()).ai as
        | { reviews: string; kataChecks: string | boolean; provider: string | null; local: boolean }
        | undefined;
      const off = !ai || (ai.reviews === 'off' && (ai.kataChecks === 'off' || ai.kataChecks === false));
      await page.goto('/katas');
      await page.getByRole('contentinfo').getByRole('link', { name: 'AI on this instance' }).click();
      await expect(page).toHaveURL(/\/legal\/ai$/);
      await expect(page.getByRole('heading', { level: 1, name: 'AI on this instance' })).toBeVisible();
      if (off) {
        await expect(page.getByText('Nothing is sent to a language model.')).toBeVisible();
      } else if (ai!.local) {
        await expect(page.getByText("The language model runs on this instance's own infrastructure")).toBeVisible();
      } else {
        await expect(page.getByText(`Requests go to ${ai!.provider}.`)).toBeVisible();
      }
    });
  });
});
