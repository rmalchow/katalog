// The kata page of a published kata: Overview and Files. These tests rely on roles and names, not on layout.
import { expect, test } from '../lib/fixtures';
import { attemptWithSubmission, createDraft, gitToken, pushKata, sessionApi, storageStateFor } from '../lib/katalog';

test.describe('kata page', () => {
  test('Overview shows the instructions and objectives', async ({ page, published }) => {
    await page.goto(`/katas/${published.owner}/${published.name}`);
    await expect(page.getByRole('heading', { level: 1, name: published.title })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Overview' })).toBeVisible();
    // The summary is a section of its own, above the README (here also the learner instructions, so no
    // separate Instructions section: kata-settings-tab design.md Decision 4).
    const summary = page.getByTestId('summary');
    await expect(page.getByRole('heading', { name: 'Summary', exact: true })).toBeVisible();
    await expect(summary).toBeVisible();
    const readme = page.getByRole('heading', { name: 'README', exact: true });
    await expect(readme).toBeVisible();
    expect((await summary.boundingBox())!.y).toBeLessThan((await readme.boundingBox())!.y);
    await expect(page.getByTestId('readme')).toContainText('What is a worker pool?');
    await expect(page.getByRole('heading', { name: 'Instructions', exact: true })).toHaveCount(0);
    await expect(page.getByRole('heading', { name: 'Objectives' })).toBeVisible();
    await expect(page.getByText('At most N jobs run at the same time')).toBeVisible();
    await expect(page.getByRole('combobox', { name: 'Version' })).toHaveValue('v1.0.0');
  });

  test('Files: tree, file view, Preview/Source tabs', async ({ page, published }) => {
    // Wide enough for tree and file side by side.
    await page.setViewportSize({ width: 1600, height: 1000 });
    await page.goto(`/katas/${published.owner}/${published.name}`);
    await page.getByRole('link', { name: 'Files' }).click();
    await expect(page).toHaveURL(/\/files/);
    const tree = page.getByRole('tree');
    await expect(tree.getByRole('treeitem', { name: /README\.md/ })).toBeVisible();
    // README.md opens by default, rendered, with a Source tab beside it.
    const tabs = page.getByRole('tablist', { name: 'Show Markdown' });
    await expect(tabs.getByRole('tab', { name: 'README.md' })).toHaveAttribute('aria-selected', 'true');
    await expect(page.getByRole('tabpanel')).not.toContainText('# ');
    await tabs.getByRole('tab', { name: 'Source' }).click();
    await expect(tabs.getByRole('tab', { name: 'Source' })).toHaveAttribute('aria-selected', 'true');
    // Arrow keys move between the tabs (editor-style tablist).
    await tabs.getByRole('tab', { name: 'Source' }).press('ArrowLeft');
    await expect(tabs.getByRole('tab', { name: 'README.md' })).toHaveAttribute('aria-selected', 'true');

    // A folder opens and a file in it is shown, with its path in the address.
    await tree.getByRole('treeitem', { name: 'internal' }).click();
    await tree.getByRole('treeitem', { name: 'long' }).click();
    await tree.getByRole('treeitem', { name: /long\.go/ }).click();
    await expect(page).toHaveURL(/\/files\/internal\/long\/long\.go/);
    await expect(page.getByText('line 3: filler').first()).toBeVisible();
  });

  test('Files: in a narrow column the tree sits behind a disclosure', async ({ page, published }) => {
    // The tab keeps the full content column (kata-settings-tab): only a narrow viewport makes it narrow.
    await page.setViewportSize({ width: 800, height: 900 });
    await page.goto(`/katas/${published.owner}/${published.name}/files`);
    const toggle = page.getByRole('button', { name: /^Files/ });
    await expect(toggle).toHaveAttribute('aria-expanded', 'false');
    await expect(page.getByRole('tree')).toBeHidden();
    await toggle.click();
    await expect(page.getByRole('tree')).toBeVisible();
    await page.getByRole('tree').getByRole('treeitem', { name: /pool\.go/ }).click();
    await expect(page).toHaveURL(/\/files\/pool\.go/);
    await expect(page.getByRole('tree')).toBeHidden();
  });

  test('Files: tree and code scroll inside their panes, not the page', async ({ page, published }) => {
    await page.setViewportSize({ width: 1600, height: 900 });
    await page.goto(`/katas/${published.owner}/${published.name}/files/internal/long/long.go`);
    await expect(page.getByText('line 3: filler').first()).toBeVisible();
    const tree = page.getByRole('tree');
    await tree.getByRole('treeitem', { name: 'fixtures' }).click();
    await expect(tree.getByRole('treeitem', { name: /case-40\.txt/ })).toBeAttached();
    const scrolls = async (selector: string) =>
      page.locator(selector).first().evaluate((el) => {
        // Some element of it, inside it or around it (below the page) scrolls vertically.
        const scrolling = (e: Element) => /(auto|scroll)/.test(getComputedStyle(e).overflowY) && e.scrollHeight > e.clientHeight + 1;
        if ([el, ...el.querySelectorAll('*')].some(scrolling)) return true;
        for (let e = el.parentElement; e && e !== document.scrollingElement; e = e.parentElement) if (scrolling(e)) return true;
        return false;
      });
    expect(await scrolls('[role=tree]'), 'the tree scrolls in its pane').toBe(true);
    expect(await scrolls('kt-code-block'), 'the code scrolls in its pane').toBe(true);
    // The page itself does not grow with the 300-line file.
    const page_ = await page.evaluate(() => ({ h: document.scrollingElement!.scrollHeight, vh: innerHeight }));
    expect(page_.h).toBeLessThan(page_.vh * 2.5);
  });

  test('a pushed draft has the tabs and sidebar, publish guidance on Settings, empty Reviews', async ({ page, api, author }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    const k = await createDraft(api);
    pushKata(await gitToken(api), author.handle, k.name, { title: `Draft layout ${k.name}` });
    await page.goto(`/katas/${author.handle}/${k.name}`);
    // Opens on Files with the tab row and the sidebar.
    await expect(page).toHaveURL(new RegExp(`/katas/${author.handle}/${k.name}/files$`));
    const nav = page.getByRole('navigation', { name: 'Kata' });
    await expect(nav.getByRole('link', { name: 'Overview' })).toBeVisible();
    await expect(nav.getByRole('link', { name: 'Files' })).toHaveAttribute('aria-current', 'page');
    await expect(nav.getByRole('link', { name: 'Reviews' })).toBeVisible();
    const aside = page.getByRole('complementary', { name: 'About this kata' });
    await expect(aside.getByTestId('stats')).toContainText('0 attempts');
    await expect(aside.getByTestId('short-url')).toBeVisible();
    await expect(aside).not.toContainText(`git clone`);
    await expect(page.getByRole('heading', { name: 'Publish this draft' })).toBeHidden();

    await nav.getByRole('link', { name: 'Reviews' }).click();
    await expect(page.getByTestId('reviews-empty')).toContainText('No review requests yet');

    await nav.getByRole('link', { name: 'Overview' }).click();
    await expect(page).toHaveURL(new RegExp(`/katas/${author.handle}/${k.name}$`));
    await expect(page.getByTestId('clone')).toContainText('git clone');
    await expect(page.getByRole('heading', { name: 'Publish this draft' })).toBeHidden();

    await nav.getByRole('link', { name: 'Settings' }).click();
    await expect(page).toHaveURL(new RegExp(`/katas/${author.handle}/${k.name}/settings$`));
    await expect(page.getByRole('heading', { name: 'Publish this draft' })).toBeVisible();
    await expect(page.getByText('git tag v1.0.0 && git push origin v1.0.0')).toBeVisible();
  });

  test('review request: the learner asks on the attempt page, the author sees it on Reviews and in the inbox, the answer reaches the learner', async ({ page, api, author, published, browser }) => {
    test.setTimeout(120_000);
    const { learner, attempt, submission } = await attemptWithSubmission(published.owner, published.name);
    const learnerCtx = await browser.newContext({ storageState: await storageStateFor(learner) });
    const lp = await learnerCtx.newPage();
    await lp.goto(`/attempts/${attempt.id}`);
    await lp.getByText('Request a human review').click();
    await lp.getByRole('textbox', { name: 'Message (optional)' }).fill('Is my cancellation handling idiomatic?');
    await lp.getByRole('button', { name: 'Request review' }).click();
    await expect(lp.getByTestId('review-request')).toContainText('Review requested');

    // The author: Reviews tab with the count, the request, and the inbox entry.
    await page.goto(`/katas/${published.owner}/${published.name}/reviews`);
    await expect(page.getByRole('link', { name: 'Reviews (1)' })).toBeVisible();
    const row = page.getByRole('link', { name: new RegExp(`@${learner.handle}.*submission 1`) });
    await expect(row).toContainText('Is my cancellation handling idiomatic?');
    await expect(page.getByTestId('open-reviews')).toContainText('1 open review request');
    await page.goto(`/${author.handle}/inbox`);
    await expect(page.getByText(/review/i).first()).toBeVisible();
    expect(((await (await api.get('/api/v1/me/notifications')).json()).items as { type: string }[]).some((n) => n.type === 'review_requested')).toBe(true);

    // The author answers on the attempt page.
    await page.goto(`/attempts/${attempt.id}`);
    await expect(page.getByTestId('review-request-message')).toContainText('idiomatic');
    const posted = await api.post(`/api/v1/submissions/${submission.id}/reviews`, {
      data: { reviewerKind: 'human', verdict: 'needs_work', summary: 'Close the feeder.', objectives: [{ id: 'bounded-concurrency', met: true }, { id: 'all-results', met: true }, { id: 'clean-cancellation', met: false }] },
    });
    expect(posted.status(), await posted.text()).toBe(201);

    // Live: the learner's open page shows the request answered; the learner gets review_posted.
    await expect(lp.getByTestId('review-request')).toContainText('Review request answered');
    const lapi = await sessionApi(learner);
    const types = ((await (await lapi.get('/api/v1/me/notifications')).json()).items as { type: string }[]).map((n) => n.type);
    expect(types).toContain('review_posted');
    await lapi.dispose();
    await learnerCtx.close();
  });
});
