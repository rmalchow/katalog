// Regression checks for the browser workbench's UAT findings (2026-12-07): '/' typed in Monaco stays in Monaco (2);
// the agent survives going offline once it was read ahead, and a stopped agent is detected with a Restart (3); Claude
// Code's local-callback sign-in URL is never offered and "Sign in on claude.ai" is ticked only once opened (4); the
// workspace page never claims a stored login nobody made (7).
// Needs the VM images on the stack (/vm/index.json: development/dev vm-build) and a Chromium with WebAssembly JSPI.
import { expect, test } from '../lib/fixtures';
import { run, shot, terminalText } from '../lib/workbench';

const LOCAL_SIGN_IN = 'https://claude.ai/oauth/authorize?code=true&client_id=e2e&redirect_uri=http%3A%2F%2Flocalhost%3A54545%2Fcallback&state=s';
const CODE_SIGN_IN = 'https://claude.ai/oauth/authorize?code=true&client_id=e2e&redirect_uri=https%3A%2F%2Fplatform.claude.com%2Foauth%2Fcode%2Fcallback&state=s';

test.describe('browser workbench: UAT regressions', () => {
  test.describe.configure({ timeout: 20 * 60_000 });

  test("'/' in Monaco, sign-in path, agent stop and offline, workspace login state", async ({ page, api, author, context }) => {
    const jspi = await page.evaluate(() => typeof (WebAssembly as unknown as { Suspending?: unknown }).Suspending === 'function');
    test.skip(!jspi, 'this Chromium has no WebAssembly JSPI, which the in-browser machine needs');
    test.skip(!(await api.get('/vm/index.json')).ok(), 'no VM images on this stack (development/dev vm-build)');
    // Never leave the dev stack: Claude's sign-in pages are answered locally.
    await context.route(/^https:\/\/(claude\.ai|platform\.claude\.com|console\.anthropic\.com)\//, (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<p>stub</p>' }));

    const name = `uat-${Math.random().toString(16).slice(2, 8)}`;
    const created = await api.post('/api/v1/workspaces', { data: { name, persona: 'socratic-questioner', agent: 'claude-code' } });
    expect(created.status(), await created.text()).toBe(201);
    const ws = await created.json();
    const workspacePage = `/${author.handle}/workspaces/${ws.id}`;

    // Finding 7: before any machine ran, the login is not "stored".
    await page.goto(workspacePage);
    await page.getByTestId('setup-in-browser').click();
    await expect(page.getByRole('button', { name: 'Continue' })).toBeEnabled({ timeout: 20_000 });
    await page.getByRole('button', { name: 'Continue' }).click();
    await page.getByTestId('store-and-download').click();
    await expect(page.getByTestId('launch-after-setup')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('agent-login')).toHaveText('not signed in');
    await expect(page.getByTestId('this-browser')).not.toContainText(/login\s*stored/);

    await page.goto(`/workbench/${name}`);
    await expect(page.locator('kt-workbench-frame')).toBeVisible({ timeout: 8 * 60_000 });

    // Finding 2: '/' in Monaco is a character, not the global search; Enter stays in the editor.
    await page.locator('nav[aria-label="Workbench views"] [data-view="files"]').click();
    await page.locator('kt-files-view').getByText('CLAUDE.md', { exact: true }).click();
    await expect(page.locator('kt-editor-area .view-lines')).toBeVisible();
    await page.locator('kt-editor-area .view-lines').click();
    await page.keyboard.press('Control+End');
    await page.keyboard.type('\n/slash-stays\n');
    await expect(page.getByRole('combobox', { name: 'Search katas and people' })).not.toBeFocused();
    await expect(page).toHaveURL(new RegExp(`/workbench/${name}`));
    await expect(page.locator('kt-editor-area .view-lines')).toContainText('/slash-stays');
    await shot(page, 'uat-01-slash');

    // Finding 4: the local-callback sign-in is not offered; the code flow is, and its first step is ticked once opened.
    await page.getByRole('button', { name: 'New terminal', exact: true }).click();
    expect((await run(page, `xdg-open '${LOCAL_SIGN_IN}'`)).code).toBe(0);
    await page.waitForTimeout(1500);
    await expect(page.locator('kt-workbench-frame .offer')).toHaveCount(0);
    expect((await run(page, `xdg-open '${CODE_SIGN_IN}'`)).code).toBe(0);
    await expect(page.locator('kt-workbench-frame .offer')).toHaveCount(0);
    await expect(page.getByTestId('agent-menu')).toContainText('not signed in');
    await page.locator('[data-terminal="agent"]').click();
    const strip = page.getByTestId('agent-connect');
    await expect(strip.getByText('Sign in on claude.ai')).not.toHaveClass(/done/);
    await expect(strip.getByTestId('open-sign-in')).toHaveAttribute('href', CODE_SIGN_IN);
    const popup = page.waitForEvent('popup');
    await strip.getByTestId('open-sign-in').click();
    await (await popup).close();
    await expect(strip.getByText('Sign in on claude.ai')).toHaveClass(/done/);
    await shot(page, 'uat-02-sign-in');

    // Finding 3a: the agent read ahead, then offline: it keeps running, or the page offers a clean restart.
    await expect(page.locator('kt-status-bar')).toHaveAttribute('data-warmed', 'true', { timeout: 5 * 60_000 });
    await context.setOffline(true);
    await expect(page.getByTestId('notice-offline')).toContainText('keep working');
    // Make the agent run code it had not run yet: keys on its first screen, then wait past the UAT's 30 s.
    await page.locator('kt-terminal-view.shown .xterm-helper-textarea').focus();
    for (const k of ['ArrowDown', 'ArrowDown', 'ArrowUp']) await page.keyboard.press(k);
    await page.waitForTimeout(40_000);
    const offlineText = await terminalText(page);
    const stopped = await page.getByTestId('notice-agent-stopped').count();
    if (stopped) await expect(page.getByTestId('restart-agent')).toBeVisible();
    else expect(offlineText).not.toMatch(/Bus error|has crashed/);
    await shot(page, 'uat-03-offline');
    await context.setOffline(false);
    await expect(page.getByTestId('notice-offline')).toHaveCount(0, { timeout: 30_000 });

    // Finding 3b: an agent that ends is detected: the status bar says stopped, the notice restarts it.
    await page.locator('[data-terminal="shell"]').last().click();
    await run(page, 'pkill -f /usr/local/lib/claude/claude; true');
    await expect(page.getByTestId('notice-agent-stopped')).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId('agent-menu')).toContainText('stopped');
    await page.getByTestId('restart-agent').click();
    await expect(page.getByTestId('notice-agent-stopped')).toHaveCount(0);
    await expect(page.getByTestId('agent-menu')).not.toContainText('stopped');
    await shot(page, 'uat-04-restarted');

    // Finding 7: back on the workspace page, the login is what the workbench saw (no credentials: not signed in).
    page.on('dialog', (d) => void d.accept());
    await page.goto(workspacePage);
    await expect(page.getByTestId('agent-login')).toHaveText('not signed in');
  });
});
