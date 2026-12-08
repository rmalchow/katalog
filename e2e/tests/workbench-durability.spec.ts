// workbench durability (workbench-machine design.md "Crash-safe /work mirror"): a git repository in /work keeps
// being written and committed to while the page is reloaded, closed or crashed at random moments; after each launch
// `git fsck` passes and the last commit seen before the kill (or the one before it) is there. Then a 50 MB checkout:
// change-to-stored latency and restore time.
// Needs the VM images on the stack (/vm/index.json: development/dev vm-build) and a Chromium with WebAssembly JSPI.
import type { BrowserContext, Page } from '@playwright/test';
import { expect, test } from '../lib/fixtures';
import { run } from '../lib/workbench';

const ITERATIONS = Number(process.env.KATALOG_E2E_DURABILITY_ROUNDS ?? 21);
type Kill = 'reload' | 'close' | 'crash';

/** The loop: 12 files rewritten and one appended to, then a commit, without pause. */
const LOOP = [
  'cd "$(dirname "$0")/dur" || exit 1',
  'i=$(git log -1 --format=%s | tr -dc 0-9)',
  'while :; do',
  '  i=$((i+1)); j=0',
  '  while [ $j -lt 12 ]; do j=$((j+1)); head -c 3000 /dev/urandom > "f$(( (i + j) % 60 ))"; done',
  '  echo "$i" >> log',
  '  git add -A && git commit -q -m "c$i" || exit 1',
  'done',
].join('\n');

const measure = (page: Page, name: string) =>
  page.evaluate((n) => performance.getEntriesByName(n).at(-1)?.duration ?? null, name);

const accepting = new WeakSet<Page>();

async function launched(page: Page): Promise<number> {
  const t0 = Date.now();
  // Leaving with unpushed work asks first (beforeunload): yes.
  if (!accepting.has(page)) {
    accepting.add(page);
    page.on('dialog', (d) => void d.accept().catch(() => undefined));
  }
  await expect(page.locator('kt-workbench-frame')).toBeVisible({ timeout: 3 * 60_000 });
  return Date.now() - t0;
}

async function shell(page: Page): Promise<void> {
  await page.getByRole('button', { name: 'New terminal', exact: true }).click();
  await expect(page.locator('[data-terminal="shell"]').last()).toBeVisible();
}

/** Kill the page as `how` says and open the workbench again in a new page where needed. */
async function kill(context: BrowserContext, page: Page, how: Kill, name: string): Promise<Page> {
  if (how === 'reload') {
    await page.reload({ waitUntil: 'commit' });
    return page;
  }
  if (how === 'close') await page.close({ runBeforeUnload: false });
  else {
    const crashed = page.waitForEvent('crash', { timeout: 15_000 });
    const cdp = await context.newCDPSession(page);
    void cdp.send('Page.crash').catch(() => undefined);
    await crashed;
    await page.close().catch(() => undefined);
  }
  const next = await context.newPage();
  await next.goto(`/workbench/${name}`, { waitUntil: 'commit' });
  return next;
}

test.describe('browser workbench: durability of /work', () => {
  test.describe.configure({ timeout: 60 * 60_000 });

  test('reloads, closes and crashes while git writes never break the repository', async ({ page, api, author, context }) => {
    const jspi = await page.evaluate(() => typeof (WebAssembly as unknown as { Suspending?: unknown }).Suspending === 'function');
    test.skip(!jspi, 'this Chromium has no WebAssembly JSPI, which the in-browser machine needs');
    test.skip(!(await api.get('/vm/index.json')).ok(), 'no VM images on this stack (development/dev vm-build)');

    const name = `wbd-${Math.random().toString(16).slice(2, 8)}`;
    const created = await api.post('/api/v1/workspaces', { data: { name, persona: 'socratic-questioner', agent: 'claude-code' } });
    expect(created.status(), await created.text()).toBe(201);
    const ws = await created.json();
    await page.goto('/');
    // The stub agent (dev stack only): bash, so that nothing waits for a Claude login.
    await page.evaluate(() => localStorage.setItem('katalog-workbench:agent-command', 'bash'));
    await page.goto(`/${author.handle}/workspaces/${ws.id}`);
    await page.getByTestId('setup-in-browser').click();
    await expect(page.getByRole('button', { name: 'Continue' })).toBeEnabled({ timeout: 20_000 });
    await page.getByRole('button', { name: 'Continue' }).click();
    await page.getByTestId('store-and-download').click();
    await page.getByTestId('launch-after-setup').click();
    await expect(page).toHaveURL(new RegExp(`/workbench/${name}$`));
    await launched(page);
    await shell(page);

    const loop = `echo ${Buffer.from(`${LOOP}\n`).toString('base64')} | base64 -d > ../../attempts/loop.sh`;
    const init = await run(page, `mkdir -p ../../attempts/dur && git -C ../../attempts/dur init -q -b main && echo 0 > ../../attempts/dur/log && git -C ../../attempts/dur add -A && git -C ../../attempts/dur commit -q -m c0 && ${loop}`);
    expect(init.code, init.out).toBe(0);

    const kills: Kill[] = ['reload', 'close', 'crash'];
    const rows: string[] = [];
    let current = page;
    for (let it = 0; it < ITERATIONS; it++) {
      const how = kills[it % kills.length];
      const started = await run(current, '(nohup sh ../../attempts/loop.sh >/dev/null 2>&1 &); sleep 0.3');
      expect(started.code).toBe(0);
      await current.waitForTimeout(500 + Math.random() * 3000);
      const seen = await run(current, 'git -C ../../attempts/dur log -1 --format=%s');
      const before = Number(/c(\d+)/.exec(seen.out.split('\n').filter((l) => /^c\d+\s*$/.test(l.trim())).pop() ?? '')?.[1] ?? NaN);
      expect(Number.isFinite(before), seen.out).toBe(true);
      await current.waitForTimeout(Math.random() * 1500);
      current = await kill(context, current, how, name);
      const bootMs = await launched(current);
      await shell(current);
      const check = await run(
        current,
        'cd ../../attempts/dur && git fsck --no-dangling --no-progress 2>/tmp/fsck && git status --porcelain >/dev/null && git log -1 --format=%s; r=$?; [ $r = 0 ] || { sort -u /tmp/fsck | head -5; ls -la .git/objects/pack; }; cd - >/dev/null; (exit $r)',
        120_000,
      );
      expect(check.code, `round ${it} (${how}): ${check.out}`).toBe(0);
      const after = Number(/^c(\d+)\s*$/m.exec(check.out)?.[1] ?? NaN);
      const restore = await measure(current, 'katalog-mirror-restore');
      const repoCheck = await measure(current, 'katalog-repo-check');
      rows.push(`${it}\t${how}\tseen c${before}\trestored c${after}\trestore ${restore?.toFixed(0)} ms\tcheck ${repoCheck?.toFixed(0)} ms\tboot ${bootMs} ms`);
      console.log(rows.at(-1));
      // The last commit seen before the kill, or the one before it, is there (and anything after it is fine).
      expect(after, `round ${it} (${how})`).toBeGreaterThanOrEqual(before - 1);
      await expect(current.getByTestId('notice-recovered')).toHaveCount(0);
    }
    console.log(`durability rounds:\n${rows.join('\n')}`);

    // 50 MB checkout: what a flush of it costs, then the change-to-stored latency of small edits next to it, then
    // the restore.
    const big = await run(
      current,
      'mkdir -p ../../attempts/big && cd ../../attempts/big && git init -q -b main && i=0; while [ $i -lt 500 ]; do i=$((i+1)); head -c 100000 /dev/urandom > "f$i"; done; git add -A && git commit -q -m big; r=$?; du -sh .; cd - >/dev/null; (exit $r)',
      10 * 60_000,
    );
    expect(big.code, big.out).toBe(0);
    await current.waitForTimeout(5000);
    const lat: number[] = [];
    for (let i = 0; i < 8; i++) {
      await current.evaluate(() => performance.clearMeasures('katalog-mirror-commit'));
      expect((await run(current, `echo probe-${i} > ../../attempts/big/probe`)).code).toBe(0);
      await expect.poll(() => measure(current, 'katalog-mirror-commit'), { timeout: 10_000 }).not.toBeNull();
      lat.push((await measure(current, 'katalog-mirror-commit'))!);
    }
    current = await kill(context, current, 'reload', name);
    const bootBig = await launched(current);
    await shell(current);
    const ok = await run(current, 'cd ../../attempts/big && git fsck --no-dangling --no-progress && cat probe; r=$?; cd - >/dev/null; (exit $r)', 5 * 60_000);
    expect(ok.code, ok.out).toBe(0);
    expect(ok.out).toContain('probe-7');
    const restoreBig = await measure(current, 'katalog-mirror-restore');
    const checkBig = await measure(current, 'katalog-repo-check');
    lat.sort((a, b) => a - b);
    console.log(
      `50 MB checkout: small edits stored after ` +
        `${lat.map((x) => x.toFixed(0)).join(', ')} ms (median ${lat[lat.length >> 1].toFixed(0)}); restore ${restoreBig?.toFixed(0)} ms; ` +
        `repository check ${checkBig?.toFixed(0)} ms; reload to workbench ${bootBig} ms`,
    );

    // A repository damaged in the stored copy itself (its HEAD commit's object deleted, as a cut-off write could):
    // the launch puts it back to an earlier stored state and says so.
    const broke = await run(current, 'cd ../../attempts/dur && h=$(git rev-parse HEAD) && rm -f .git/objects/${h%${h#??}}/${h#??} && ! git fsck --no-progress >/dev/null 2>&1; r=$?; cd - >/dev/null; (exit $r)');
    expect(broke.code, broke.out).toBe(0);
    await current.waitForTimeout(2000);
    current = await kill(context, current, 'reload', name);
    await launched(current);
    await expect(current.getByTestId('notice-recovered')).toContainText('was put back', { timeout: 30_000 });
    await shell(current);
    const fixed = await run(current, 'git -C ../../attempts/dur fsck --no-dangling --no-progress');
    expect(fixed.code, fixed.out).toBe(0);
    await current.getByTestId('dismiss-recovered').click();
    await expect(current.getByTestId('notice-recovered')).toHaveCount(0);
  });
});
