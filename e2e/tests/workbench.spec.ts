// workbench (workbench-machine task group 4): set a workspace up in the browser, launch the Linux machine, use the
// bridged CLI and Katalog's MCP server from a shell, edit in Monaco, push, reload and launch again; a second tab gets
// the handover choice; a signed-out session is re-attached through the sign-in popup.
// Needs the VM images on the stack (/vm/index.json: development/dev vm-build) and a Chromium with WebAssembly JSPI.
import { execFileSync } from 'node:child_process';
import { join } from 'node:path';
import { expect, test } from '../lib/fixtures';
import { repoRoot } from '../lib/katalog';
import { run, shot, terminalText } from '../lib/workbench';

test.describe('browser workbench', () => {
  test.describe.configure({ timeout: 15 * 60_000 });

  test('set up, launch, CLI and MCP through the bridge, edit, push, reload, second tab', async ({ page, api, author, context }) => {
    const jspi = await page.evaluate(() => typeof (WebAssembly as unknown as { Suspending?: unknown }).Suspending === 'function');
    test.skip(!jspi, 'this Chromium has no WebAssembly JSPI, which the in-browser machine needs');
    const index = await api.get('/vm/index.json');
    test.skip(!index.ok(), 'no VM images on this stack (development/dev vm-build)');

    const name = `wb-${Math.random().toString(16).slice(2, 8)}`;
    const created = await api.post('/api/v1/workspaces', { data: { name, persona: 'socratic-questioner', agent: 'claude-code' } });
    expect(created.status(), await created.text()).toBe(201);
    const ws = await created.json();

    // Workspace page: "In your browser" is selected; first-time setup dialog.
    await page.goto(`/${author.handle}/workspaces/${ws.id}`);
    expect(await page.evaluate(() => crossOriginIsolated)).toBe(true);
    await expect(page.getByRole('radio', { name: 'In your browser' })).toHaveAttribute('aria-checked', 'true');
    await page.getByTestId('setup-in-browser').click();
    await expect(page.getByTestId('setup-checks')).toContainText('Browser can run Linux');
    await expect(page.getByRole('button', { name: 'Continue' })).toBeEnabled({ timeout: 20_000 });
    await shot(page, '01-setup-check');
    await page.getByRole('button', { name: 'Continue' }).click();
    await expect(page.getByText('Your agent\'s login will be stored')).toBeVisible();
    await shot(page, '02-setup-storage');
    await page.getByTestId('store-and-download').click();
    await page.getByTestId('launch-after-setup').click();

    // Boot.
    await expect(page).toHaveURL(new RegExp(`/workbench/${name}$`));
    const t0 = Date.now();
    await expect(page.locator('[data-step="kernel"]')).toHaveAttribute('data-state', /active|done/, { timeout: 120_000 });
    await shot(page, '03-boot-steps');
    await expect(page.locator('kt-workbench-frame')).toBeVisible({ timeout: 6 * 60_000 });
    const firstBootMs = Date.now() - t0;
    console.log(`first boot to workbench: ${(firstBootMs / 1000).toFixed(1)} s`);
    // The Kata view comes first (workbench-katas-and-questions): the picker, as no attempt is open yet.
    await expect(page.getByTestId('kata-picker')).toBeVisible();
    await page.locator('nav[aria-label="Workbench views"] [data-view="files"]').click();
    await expect(page.locator('kt-files-view')).toContainText('AGENTS.md');
    await shot(page, '04-workbench');

    // A shell: git, the bridged CLI, Katalog's MCP server through the bridge.
    await page.getByRole('button', { name: 'New terminal', exact: true }).click();
    await expect(page.locator('[data-terminal="shell"]').last()).toBeVisible();
    expect((await run(page, 'git --version')).out).toMatch(/git version \d/);
    const who = await run(page, 'katalog whoami');
    expect(who.code).toBe(0);
    expect(who.out).toContain(author.handle);
    expect(who.out).toContain('bridged');
    const mcpHeaders = `-H 'content-type: application/json' -H 'accept: application/json, text/event-stream'`;
    await run(
      page,
      `curl -s -D /tmp/h -o /dev/null -X POST http://katalog.internal/mcp ${mcpHeaders} -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"e2e","version":"1"}}}'`,
    );
    const tools = await run(
      page,
      `curl -s -X POST http://katalog.internal/mcp ${mcpHeaders} -H "mcp-session-id: $(tr -d '\\r' </tmp/h | sed -n 's/^[Mm]cp-[Ss]ession-[Ii]d: //p')" -d '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' | grep -o '"name":"get_kata"'`,
    );
    expect(tools.code).toBe(0);
    await shot(page, '05-shell');

    // The agent's sign-in: the URL reaches the page (here through $BROWSER, the page's xdg-open), the status shows
    // "not signed in"; a login appearing in the agent's home flips it within seconds, without a reload.
    const agentStatus = page.getByTestId('agent-menu');
    expect((await run(page, "xdg-open 'https://claude.ai/oauth/authorize?code=true&client_id=e2e'")).code).toBe(0);
    await expect(agentStatus).toContainText('not signed in');
    expect((await run(page, `mkdir -p ~/.claude && echo '{"claudeAiOauth":{}}' > ~/.claude/.credentials.json`)).code).toBe(0);
    await expect(agentStatus).not.toContainText('not signed in', { timeout: 5_000 });
    await page.locator('[data-terminal="agent"]').click();
    await expect(page.getByTestId('agent-connect')).toContainText('is connected');
    await shot(page, '05b-agent-connected');
    await page.locator('[data-terminal="shell"]').last().click();
    expect((await run(page, 'rm ~/.claude/.credentials.json')).code).toBe(0);

    // Start the seeded example kata in the shell: the attempt appears in the Files view and the Sync view.
    const started = await run(page, 'katalog start katalog/go-worker-pool --no-editor', 120_000);
    expect(started.code, started.out).toBe(0);
    // UAT round 3: the started kata is the Files view's root, its README open in the editor (paths from the attempt
    // on); the "Terminal" shell from the boot changed into it; a new terminal starts there, Go works there.
    const filesAttempt = page.getByTestId('files-attempt');
    // The user may hold an earlier attempt of the kata (another test of the run): go-worker-pool-<n>.
    await expect(filesAttempt).toHaveAttribute('data-attempt', /^go-worker-pool-\d+$/, { timeout: 60_000 });
    const pool = (await filesAttempt.getAttribute('data-attempt'))!;
    await expect(filesAttempt.locator('[data-path="pool.go"]')).toBeVisible();
    await expect(page.getByTestId('files-workspace')).not.toHaveAttribute('open', /.*/);
    await expect(page.locator('kt-editor-area [role="tab"][aria-selected="true"]')).toHaveAttribute('data-path', new RegExp(`/attempts/${pool}/README\\.md$`));
    await expect(page.getByTestId('editor-path')).toHaveText(`${pool} › README.md`);
    await expect(filesAttempt.locator('[data-path="README.md"]')).toHaveAttribute('aria-selected', 'true');
    const terminalTabs = page.locator('kt-terminal-panel [role="tab"]');
    await expect(terminalTabs.first()).toHaveText('Claude Code');
    await expect(page.locator('[data-terminal="shell"]').first()).toHaveText('Terminal');
    await page.locator('[data-terminal="shell"]').first().click();
    await expect.poll(() => terminalText(page), { timeout: 30_000 }).toContain('cd /work/');
    const pwd = await run(page, 'pwd && go version');
    expect(pwd.code, pwd.out).toBe(0);
    expect(pwd.out).toMatch(new RegExp(`/work/[^/\\s]+/[^/\\s]+/attempts/${pool}\\n`));
    expect(pwd.out).toMatch(/go version go\d/);
    await shot(page, 'fix3-01-kata-on-top');
    const shells = await page.locator('[data-terminal="shell"]').count();
    await page.getByRole('button', { name: 'New terminal', exact: true }).click();
    await expect(page.locator('[data-terminal="shell"]')).toHaveCount(shells + 1);
    await expect(page.locator('[data-terminal="shell"]').last()).toHaveAttribute('aria-selected', 'true');
    const pwd2 = await run(page, 'pwd');
    expect(pwd2.out).toMatch(new RegExp(`/attempts/${pool}\\n`));
    // Ctrl+Shift+` too, from the terminal (xterm.js) and from the editor (Monaco).
    await page.keyboard.press('Control+Shift+Backquote');
    await expect(page.locator('[data-terminal="shell"]')).toHaveCount(shells + 2);
    await page.locator('kt-editor-area .monaco-editor').click({ position: { x: 120, y: 20 } }); // the lines run below the fold
    await expect.poll(() => page.evaluate(() => !!document.activeElement?.closest('kt-editor-area .monaco-editor'))).toBe(true);
    await page.keyboard.press('Control+Shift+Backquote');
    await expect(page.locator('[data-terminal="shell"]')).toHaveCount(shells + 3);
    await expect(page.getByTestId('terminal-menu')).toBeVisible();
    await shot(page, 'fix3-02-new-terminals');
    expect((await run(page, `cd /work/*/*/workspaces/${name}`)).code).toBe(0);
    // Timings in the attempt (task 4.4): git status, and the first go test (fresh build cache).
    const timed = await run(page, `(cd ../../attempts/${pool} && time -p git status >/dev/null && time -p go test ./... >/dev/null 2>&1); true`, 10 * 60_000);
    const reals = [...timed.out.matchAll(/real ([\d.]+)/g)].map((x) => Number(x[1]));
    console.log(`git status in the attempt: ${reals[0]} s; first go test: ${reals[1]} s`);
    // The machine has the Go layer the kata needs: no tools notice.
    await page.waitForTimeout(3000);
    await expect(page.getByTestId('notice-tools')).toHaveCount(0);
    await expect(page.getByTestId('notice-unsupported')).toHaveCount(0);

    // Data that is not pushed: an agent-home file (the data disk) and an untracked workspace file (the /work mirror).
    expect((await run(page, 'mkdir -p ~/.claude && echo kept > ~/.claude/e2e-marker && echo local > notes-local.txt')).code).toBe(0);

    // Monaco: edit CLAUDE.md, saved into /work within a second or two.
    await page.getByTestId('files-workspace').locator('summary').click();
    await page.locator('kt-files-view').getByText('CLAUDE.md', { exact: true }).click();
    const editor = page.locator('kt-editor-area .monaco-editor textarea');
    await expect(page.locator('kt-editor-area .view-lines')).toBeVisible();
    await page.locator('kt-editor-area .view-lines').click();
    await page.keyboard.press('Control+End');
    await page.keyboard.type('\nedited-in-monaco\n');
    await expect(page.locator('kt-status-bar')).toContainText('saved to machine', { timeout: 10_000 });
    await shot(page, '06-monaco');
    await page.locator('[data-terminal="shell"]').last().click();
    expect((await run(page, 'grep -c edited-in-monaco CLAUDE.md')).code).toBe(0);
    void editor;

    // Sync: the workspace has changes; Commit & push puts them on Katalog.
    await expect(page.getByTestId('sync-status')).toContainText('not on Katalog', { timeout: 15_000 });
    await page.getByTestId('sync-status').click();
    await expect(page.locator(`kt-sync-view [data-repo="${name}"]`)).toBeVisible();
    await shot(page, '07-sync');
    await page.locator(`kt-sync-view [data-repo="${name}"]`).getByRole('button', { name: 'Commit & push' }).click();
    await page.getByTestId('commit-message').fill('e2e: edit in the browser');
    await page.getByRole('dialog').getByRole('button', { name: 'Commit & push' }).click();
    await expect(page.getByRole('dialog')).toBeHidden({ timeout: 60_000 });
    await expect(page.getByTestId('sync-status')).toContainText('Everything on Katalog', { timeout: 30_000 });
    // Katalog has the commit; the agent's home is in no repository.
    const pushed = await run(page, 'test "$(git rev-parse HEAD)" = "$(git ls-remote origin refs/heads/$(git branch --show-current) | cut -f1)" && ! git ls-files | grep -q e2e-marker');
    expect(pushed.code, pushed.out).toBe(0);

    // Reload: launch again from this browser's copy; the unpushed files are still there.
    page.once('dialog', (d) => void d.accept());
    const t1 = Date.now();
    await page.reload();
    await expect(page.locator('kt-workbench-frame')).toBeVisible({ timeout: 3 * 60_000 });
    console.log(`warm boot to workbench: ${((Date.now() - t1) / 1000).toFixed(1)} s`);
    await page.getByRole('button', { name: 'New terminal', exact: true }).click();
    const kept = await run(page, `cd /work/*/*/workspaces/${name} && cat notes-local.txt ~/.claude/e2e-marker && grep -c edited-in-monaco CLAUDE.md && go version`);
    expect(kept.code, kept.out).toBe(0);
    expect(kept.out).toContain('local');
    expect(kept.out).toContain('kept');
    expect(kept.out).toMatch(/go version go\d/); // after the reload the layers come from the attempt's languages

    // A second tab on the same workspace gets the handover choice, and can take the machine over.
    const second = await context.newPage();
    await second.goto(`/workbench/${name}`);
    await expect(second.locator('[data-blocker="in-use"]')).toBeVisible({ timeout: 30_000 });
    await shot(second, '08-second-tab');
    await second.getByRole('button', { name: 'Run here instead' }).click();
    await expect(second.locator('kt-workbench-frame')).toBeVisible({ timeout: 3 * 60_000 });
    await expect(page.getByText(`${name} is stopped`)).toBeVisible({ timeout: 30_000 });
    await shot(page, '09-first-tab-stopped');

    // The Katalog session ends: the CLI says so, the page offers the sign-in popup, and after it the tunnel is
    // re-attached to the new session, so the CLI works again in the same machine.
    await page.close();
    await second.getByRole('button', { name: 'New terminal', exact: true }).click();
    execFileSync(join(repoRoot, 'development', 'dev'), ['psql', '-q', '-c', `DELETE FROM sessions WHERE user_id = (SELECT id FROM users WHERE handle = '${author.handle}')`]);
    // The relay re-checks a tunnel's session at most once a minute (relay limits SessionCheck).
    const ended = await run(second, 'for i in $(seq 45); do katalog whoami >/dev/null 2>&1; c=$?; [ $c = 3 ] && break; sleep 2; done; katalog whoami; (exit $c)', 120_000);
    expect(ended.code, ended.out).toBe(3);
    await expect(second.getByTestId('notice-signed-out')).toBeVisible({ timeout: 15_000 });
    await shot(second, '10-signed-out');
    const popupOpened = second.waitForEvent('popup');
    await second.getByTestId('notice-signed-out').getByRole('button', { name: 'Sign in' }).click();
    const popup = await popupOpened;
    await popup.getByLabel('Email').fill(author.email);
    await popup.getByLabel('Password').fill(author.password);
    await popup.getByRole('button', { name: 'Sign in' }).click();
    await expect(second.getByTestId('notice-signed-out')).toBeHidden({ timeout: 30_000 });
    const again = await run(second, 'katalog whoami');
    expect(again.code, again.out).toBe(0);
    expect(again.out).toContain(author.handle);
  });
});
