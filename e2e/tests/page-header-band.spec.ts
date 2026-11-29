import type { Page } from '@playwright/test';
import { expect, test } from '../lib/fixtures';

// page-header-band: every kt-page head is one band of one geometry, so breadcrumb row, headline and tab row stand at
// the same place on the kata page, the owner's profile, its Katas tab, /katas and the own settings.

interface Marks {
  crumbs: { x: number; y: number };
  h1: { x: number; y: number };
  tabs: { x: number; y: number } | null;
}

/** The page's band marks, once its headline and (where it has one) its tab row are shown. */
async function marks(page: Page, path: string, heading: string | RegExp): Promise<Marks> {
  await page.goto(path);
  await expect(page.locator('kt-page h1')).toHaveText(heading);
  const tabs = page.locator('kt-page .tabs kt-subnav');
  await expect(tabs).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(200); // late labels and the avatar settle
  const box = async (selector: string) => {
    const b = await page.locator(selector).first().boundingBox();
    return b ? { x: b.x, y: b.y } : null;
  };
  return { crumbs: (await box('kt-page .crumbs'))!, h1: (await box('kt-page h1'))!, tabs: await box('kt-page .tabs') };
}

const near = (a: number, b: number) => Math.abs(a - b) <= 0.5;

test.describe('page header band', () => {
  for (const width of [1440, 390]) {
    test(`breadcrumb row, headline and tab row do not move between pages at ${width} px`, async ({ page, author, published }) => {
      await page.setViewportSize({ width, height: width === 390 ? 844 : 1000 });
      const own = /\S/; // the display name or @handle; other tests may name the shared author
      const pages: [string, string, string | RegExp][] = [
        ['kata page', `/katas/${published.owner}/${published.name}`, published.title],
        ['owner profile', `/${author.handle}`, own],
        ['profile Katas tab', `/${author.handle}/katas`, own],
        ['katas list', '/katas', 'Katas'],
        ['own settings', `/${author.handle}/settings`, own],
      ];
      const measured: [string, Marks][] = [];
      for (const [name, path, heading] of pages) measured.push([name, await marks(page, path, heading)]);
      const [refName, ref] = measured[0];
      // On a phone the kata head is taller than the others: its title wraps and its version control and "Start
      // attempt" take a row of their own (page-header-band design.md Decision 8). There its tab row is compared
      // with the others' only for the left edge; the other pages' tab rows must still start at one height.
      const tabRef = width === 390 ? measured[1] : measured[0];
      for (const [name, m] of measured.slice(1)) {
        const vs = `${name} vs ${refName} at ${width} px`;
        expect(near(m.crumbs.y, ref.crumbs.y), `breadcrumb top, ${vs}: ${m.crumbs.y} / ${ref.crumbs.y}`).toBe(true);
        expect(near(m.h1.y, ref.h1.y), `headline top, ${vs}: ${m.h1.y} / ${ref.h1.y}`).toBe(true);
        expect(near(m.h1.x, ref.h1.x), `headline left, ${vs}: ${m.h1.x} / ${ref.h1.x}`).toBe(true);
        if (m.tabs && ref.tabs) expect(near(m.tabs.x, ref.tabs.x), `tab row left, ${vs}: ${m.tabs.x} / ${ref.tabs.x}`).toBe(true);
        const [tName, t] = tabRef;
        if (m.tabs && t.tabs && name !== tName) {
          expect(near(m.tabs.y, t.tabs.y), `tab row top, ${name} vs ${tName} at ${width} px: ${m.tabs.y} / ${t.tabs.y}`).toBe(true);
        }
      }
      expect(await page.evaluate(() => document.scrollingElement!.scrollWidth <= innerWidth)).toBe(true);
    });
  }

  test('kata breadcrumb is Katas / <name> / <Tab>, the author is linked in the line under the title', async ({ page, author, published }) => {
    await page.goto(`/katas/${published.owner}/${published.name}`);
    const crumbs = page.getByRole('navigation', { name: 'Breadcrumb' });
    await expect(crumbs.getByRole('listitem')).toHaveText(['Katas', published.name, 'Overview']);
    await expect(crumbs.getByRole('link', { name: 'Katas' })).toHaveAttribute('href', '/katas');
    await expect(crumbs.getByRole('link', { name: published.name })).toHaveAttribute('href', `/katas/${published.owner}/${published.name}`);
    const meta = page.getByTestId('version-meta');
    await expect(meta).toHaveText(/^\s*by @\S+\s+·\s+v1\.0\.0\s+·\s+published \d{4}-\d{2}-\d{2}\s+·\s+commit [0-9a-f]{7}\s*$/);
    await meta.getByRole('link', { name: `@${author.handle}` }).click();
    await expect(page).toHaveURL(new RegExp(`/${author.handle}$`));
    // The profile (profile-crumbs): `@handle / Overview`, `@handle` linking to the profile; a neutral band (no technology colour).
    await expect(crumbs.getByRole('listitem')).toHaveText([`@${author.handle}`, 'Overview']);
    await expect(crumbs.getByRole('link')).toHaveAttribute('href', `/${author.handle}`);
    await expect(page.locator('kt-page.tinted')).toHaveCount(0);
  });
});
