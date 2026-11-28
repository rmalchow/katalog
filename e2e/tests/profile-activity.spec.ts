import { baseURL } from '../playwright.config';
import { attemptWithSubmission, storageStateFor } from '../lib/katalog';
import { anonymous, expect, test } from '../lib/fixtures';

// profile-activity 4.1-4.3: the Activity section of the public profile and its sharing switch.
test('profile Activity: heatmap without kata names, switch off and on, no other learner stats', async ({ browser, page, published }) => {
  const { learner } = await attemptWithSubmission(published.owner, published.name);
  const ownerCtx = await browser.newContext({ baseURL, ignoreHTTPSErrors: true, storageState: await storageStateFor(learner) });
  const anonCtx = await browser.newContext({ baseURL, ignoreHTTPSErrors: true, storageState: anonymous });
  const own = await ownerCtx.newPage();
  const anon = await anonCtx.newPage();
  const section = (p: typeof anon) => p.locator('kt-section', { has: p.getByRole('heading', { name: 'Activity' }) });
  const hasSection = async (p: typeof anon, want: boolean) => {
    await p.goto(`/${learner.handle}`);
    await expect(p.getByText('Newest katas').first()).toBeVisible(); // the rest of the Overview shows
    if (want) await expect(section(p)).toBeVisible();
    else await expect(section(p)).toHaveCount(0);
  };
  const setShared = async (on: boolean) => {
    await own.goto(`/${learner.handle}/settings/profile`);
    const box = own.getByLabel('Show my activity on my profile');
    await box.setChecked(on);
    await own.getByRole('button', { name: 'Save' }).click();
    await expect(async () => {
      await own.reload();
      expect(await own.getByLabel('Show my activity on my profile').isChecked()).toBe(on);
    }).toPass({ timeout: 15_000 });
  };
  try {
    // 4.1 and 4.3
    await hasSection(anon, true);
    const sec = section(anon);
    await expect(sec.locator('[role=gridcell][aria-label*="1 submitted"]')).toHaveCount(1);
    await expect(sec).not.toContainText(published.name);
    await expect(sec).not.toContainText(published.title);
    for (const t of ['Katas passed', 'Open attempts', 'Practice', 'Languages']) {
      await expect(anon.getByText(t)).toHaveCount(0);
    }

    // 4.2
    await setShared(false);
    await expect(async () => {
      await hasSection(anon, false);
    }).toPass({ timeout: 15_000 });
    await hasSection(page, false); // another signed-in user (the suite's author)
    await hasSection(own, true);
    await expect(section(own).getByText('Only you can see this')).toBeVisible();

    await setShared(true);
    await hasSection(anon, true);
    await expect(section(own).getByText('Only you can see this')).toHaveCount(0);
  } finally {
    await ownerCtx.close();
    await anonCtx.close();
  }
});
