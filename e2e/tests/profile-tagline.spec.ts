import { baseURL } from '../playwright.config';
import { anonymous, expect, test } from '../lib/fixtures';

test('tagline shows on the public profile and goes away when cleared', async ({ page, browser, author }) => {
  const joined = `Joined ${new Date().toLocaleString('en-US', { month: 'short', year: 'numeric', timeZone: 'UTC' })}`;
  const visitor = await browser.newContext({ baseURL, ignoreHTTPSErrors: true, storageState: anonymous });
  const anon = await visitor.newPage();
  const save = async (tagline: string) => {
    await page.goto(`/${author.handle}/settings/profile`);
    await page.getByLabel('Tagline').fill(tagline);
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByLabel('Tagline')).toHaveValue(tagline);
  };
  try {
    await save('I like trains');
    await expect(async () => {
      await anon.goto(`/${author.handle}`);
      await expect(anon.getByText(`I like trains | ${joined}`)).toBeVisible({ timeout: 2_000 });
    }).toPass({ timeout: 15_000 });

    await save('');
    await expect(async () => {
      await anon.goto(`/${author.handle}`);
      await expect(anon.getByText(joined)).toBeVisible({ timeout: 2_000 });
    }).toPass({ timeout: 15_000 });
    await expect(anon.getByText(joined)).not.toContainText('|');
    await expect(anon.getByText('I like trains')).toHaveCount(0);
  } finally {
    await visitor.close();
  }
});
